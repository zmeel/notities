// Package files keeps attachment files in a folder, named after the SHA-256
// of their content. Equal files are stored once, and a stored file never
// changes, so it is always safe to cache or back up.
package files

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// ErrBadHash means a name is not a SHA-256 in hexadecimal.
var ErrBadHash = errors.New("not a file hash")

var validHash = regexp.MustCompile(`^[0-9a-f]{64}$`)

// Store is a folder with files, in subfolders by the first two characters
// of their hash: "ab/abcdef…".
type Store struct {
	dir string
}

// New returns a store in dir. The folder is made on the first Save.
func New(dir string) *Store {
	return &Store{dir: dir}
}

// Save copies r into the store and returns its hash and size. It writes to
// a temporary file first, so a broken upload never leaves a half file
// under a real name.
func (s *Store) Save(r io.Reader) (hash string, size int64, err error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return "", 0, fmt.Errorf("create files folder: %w", err)
	}
	temp, err := os.CreateTemp(s.dir, "upload-*")
	if err != nil {
		return "", 0, fmt.Errorf("create temporary file: %w", err)
	}
	defer os.Remove(temp.Name()) // fails harmlessly once the file is renamed
	hash, size, err = copyAndHash(temp, r)
	if err != nil {
		return "", 0, err
	}
	return hash, size, s.keep(temp.Name(), hash)
}

func copyAndHash(temp *os.File, r io.Reader) (string, int64, error) {
	hasher := sha256.New()
	size, err := io.Copy(io.MultiWriter(temp, hasher), r)
	if err == nil {
		err = temp.Sync()
	}
	err = errors.Join(err, temp.Close())
	if err != nil {
		return "", 0, fmt.Errorf("store file: %w", err)
	}
	return hex.EncodeToString(hasher.Sum(nil)), size, nil
}

// keep moves a finished temporary file to its final name, unless the same
// content is already there.
func (s *Store) keep(tempPath, hash string) error {
	final := s.path(hash)
	if _, err := os.Stat(final); err == nil {
		// Mark the file as new, so RemoveUnused leaves it alone until the
		// attachment that now uses it is saved.
		now := time.Now()
		return os.Chtimes(final, now, now)
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		return fmt.Errorf("create files folder: %w", err)
	}
	if err := os.Rename(tempPath, final); err != nil {
		return fmt.Errorf("store file: %w", err)
	}
	return nil
}

// Open opens a stored file for reading.
func (s *Store) Open(hash string) (*os.File, error) {
	if !validHash.MatchString(hash) {
		return nil, ErrBadHash
	}
	return os.Open(s.path(hash))
}

// Remove deletes a stored file. A file that is already gone is no error.
func (s *Store) Remove(hash string) error {
	if !validHash.MatchString(hash) {
		return ErrBadHash
	}
	if err := os.Remove(s.path(hash)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove file: %w", err)
	}
	return nil
}

// Hashes lists the hashes of all stored files.
func (s *Store) Hashes() ([]string, error) {
	var hashes []string
	err := filepath.WalkDir(s.dir, func(path string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return fs.SkipAll
		}
		if err == nil && !entry.IsDir() && validHash.MatchString(entry.Name()) {
			hashes = append(hashes, entry.Name())
		}
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("list files: %w", err)
	}
	return hashes, nil
}

// RemoveUnused deletes the files that are not in keep and were stored
// before cutoff, and returns how many it removed. The cutoff protects
// files that were just uploaded and are not yet saved as an attachment.
func (s *Store) RemoveUnused(keep map[string]bool, cutoff time.Time) (int, error) {
	hashes, err := s.Hashes()
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, hash := range hashes {
		info, err := os.Stat(s.path(hash))
		if err != nil || keep[hash] || info.ModTime().After(cutoff) {
			continue
		}
		if err := s.Remove(hash); err != nil {
			return removed, err
		}
		removed++
	}
	return removed, nil
}

func (s *Store) path(hash string) string {
	return filepath.Join(s.dir, hash[:2], hash)
}
