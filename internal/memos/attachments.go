package memos

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"strings"
	"time"
)

// Where a Memos attachment keeps its content.
const (
	inDatabase = "database" // in the blob column of the attachment table
	localFile  = "local"    // a file in the data folder of Memos
	external   = "external" // a link or S3 object; not imported
)

// Attachment is a file of a memo in the Memos database.
type Attachment struct {
	UID       string
	MemoID    int64
	Filename  string
	Type      string
	Storage   string // inDatabase, localFile or external
	Reference string // the path of a local file
	Created   time.Time
}

// attachments returns the attachments of the memos in owners, without
// their content, oldest first.
func (s *Source) attachments(ctx context.Context, owners map[int64]string) ([]Attachment, error) {
	all, err := s.allAttachments(ctx)
	var list []Attachment
	for _, a := range all {
		if _, wanted := owners[a.MemoID]; wanted {
			list = append(list, a)
		}
	}
	return list, err
}

func (s *Source) allAttachments(ctx context.Context) ([]Attachment, error) {
	const query = `SELECT uid, memo_id, filename, type, storage_type, reference,
		COALESCE(length(blob), 0), created_ts
		FROM attachment WHERE memo_id IS NOT NULL ORDER BY created_ts, id`
	rows, err := s.db.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("read attachments: %w", err)
	}
	defer rows.Close()
	var list []Attachment
	for rows.Next() {
		a, err := scanAttachment(rows)
		if err != nil {
			return nil, fmt.Errorf("read attachment: %w", err)
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func scanAttachment(row rowScanner) (Attachment, error) {
	var a Attachment
	var storageType string
	var blobSize, created int64
	err := row.Scan(&a.UID, &a.MemoID, &a.Filename, &a.Type, &storageType, &a.Reference, &blobSize, &created)
	a.Created = time.Unix(created, 0)
	a.Storage = storageOf(storageType, a.Reference, blobSize)
	return a, err
}

// storageOf decides where the content of an attachment is. Memos keeps
// small files in the database by default, and can be set to keep them as
// files on disk or in S3.
func storageOf(storageType, reference string, blobSize int64) string {
	switch {
	case blobSize > 0:
		return inDatabase
	case storageType == "S3" || strings.Contains(reference, "://") || reference == "":
		return external
	default:
		return localFile
	}
}

// owners maps the id of every memo and comment to the UID of the memo
// that becomes the note: the attachments of a comment go to the note it
// reacts to.
func owners(memos []*Memo) map[int64]string {
	result := make(map[int64]string)
	for _, memo := range memos {
		result[memo.ID] = memo.UID
		for _, comment := range memo.comments {
			result[comment.ID] = memo.UID
		}
	}
	return result
}

// open returns the content of an attachment. Local files are looked for
// in LocalDir, see findLocalFile.
func (s *Source) open(ctx context.Context, a Attachment) (io.ReadCloser, error) {
	if a.Storage == localFile {
		return s.findLocalFile(a.Reference)
	}
	var blob []byte
	err := s.db.QueryRowContext(ctx, `SELECT blob FROM attachment WHERE uid = ?`, a.UID).Scan(&blob)
	if err != nil {
		return nil, fmt.Errorf("read attachment %s: %w", a.UID, err)
	}
	return io.NopCloser(bytes.NewReader(blob)), nil
}

// errNoLocalFile means a file that Memos kept on disk was not copied to
// LocalDir.
var errNoLocalFile = errors.New("local attachment file not found")

// findLocalFile opens a file that Memos kept on disk. Memos stores a path
// such as "assets/1700000000_foto.jpg", relative to its data folder, or an
// absolute path. The user copies that data folder, or just its assets, to
// LocalDir; so every tail of the path is tried, from long to short. An
// os.Root keeps the search inside LocalDir.
func (s *Source) findLocalFile(reference string) (io.ReadCloser, error) {
	if s.LocalDir == "" {
		return nil, errNoLocalFile
	}
	root, err := os.OpenRoot(s.LocalDir)
	if err != nil {
		return nil, errNoLocalFile
	}
	defer root.Close()
	parts := strings.Split(path.Clean(strings.ReplaceAll(reference, `\`, "/")), "/")
	for i := range parts {
		if file, err := root.Open(path.Join(parts[i:]...)); err == nil {
			return file, nil
		}
	}
	return nil, errNoLocalFile
}

// hasLocalFile reports whether open would find a local file.
func (s *Source) hasLocalFile(reference string) bool {
	file, err := s.findLocalFile(reference)
	if err != nil {
		return false
	}
	_ = file.Close()
	return true
}

// AttachmentCounts tells where the attachments of an import are.
type AttachmentCounts struct {
	InDatabase int // imported from the Memos database itself
	Local      int // kept by Memos as files on disk
	LocalFound int // of those, found in LocalDir
	External   int // links or S3 objects, not imported
}

func (s *Source) countAttachments(list []Attachment) AttachmentCounts {
	var c AttachmentCounts
	for _, a := range list {
		switch a.Storage {
		case inDatabase:
			c.InDatabase++
		case localFile:
			c.Local++
			c.LocalFound += boolToInt(s.hasLocalFile(a.Reference))
		default:
			c.External++
		}
	}
	return c
}
