// Package export writes all notes as Markdown files in a zip archive, with
// a folder per topic, so they stay readable without this app.
package export

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/photos"
	"github.com/zmeel/notities/internal/store"
)

const (
	unsortedFolder   = "Ongesorteerd"
	untitledNote     = "Naamloze notitie"
	topicFileName    = "_onderwerp"
	attachmentFolder = "bijlagen"
	maxNameLength    = 80
	markdownSuffix   = ".md"
	frontMatterLine  = "---\n"
)

// Archive is everything that goes into an export.
type Archive struct {
	Tree        *store.Tree
	Notes       []store.Note
	Attachments []store.Attachment
	Open        func(hash string) (io.ReadCloser, error) // the content of an attachment
	// OpenPhoto opens a photo of the Synology Photos library that notes
	// link to, with its time. Nil when the app has no library.
	OpenPhoto func(p string) (io.ReadCloser, time.Time, error)
}

// writer keeps track of the archive while it is written.
type writer struct {
	zip    *zip.Writer
	names  fileNames
	tree   *store.Tree
	open   func(hash string) (io.ReadCloser, error)
	byNote map[int64][]store.Attachment
	photo  func(p string) (io.ReadCloser, time.Time, error)
	copied map[string]string // the export address of each photo copied into a folder
}

// Write writes every note with its attachments, and the description of
// every topic that has one, to w as a zip archive.
func Write(w io.Writer, a Archive) error {
	z := &writer{zip: zip.NewWriter(w), names: make(fileNames), tree: a.Tree, open: a.Open,
		byNote: make(map[int64][]store.Attachment), photo: a.OpenPhoto, copied: make(map[string]string)}
	for _, attachment := range a.Attachments {
		z.byNote[attachment.NoteID] = append(z.byNote[attachment.NoteID], attachment)
	}
	if err := z.writeTopics(); err != nil {
		return err
	}
	for _, note := range a.Notes {
		if err := z.writeNote(note); err != nil {
			return err
		}
	}
	return z.zip.Close()
}

func (z *writer) writeTopics() error {
	for _, node := range z.tree.Flat() {
		if strings.TrimSpace(node.Description) == "" {
			continue
		}
		name := z.names.unique(folder(z.tree, node.ID), topicFileName+markdownSuffix)
		if err := addFile(z.zip, name, node.Description, node.UpdatedAt); err != nil {
			return err
		}
	}
	return nil
}

func (z *writer) writeNote(note store.Note) error {
	dir := folder(z.tree, note.TopicID)
	content, err := z.writeAttachments(dir, note)
	if err != nil {
		return err
	}
	if note.Content, err = z.writePhotos(dir, content); err != nil {
		return err
	}
	name := z.names.unique(dir, fileName(note)+markdownSuffix)
	return addFile(z.zip, name, document(note), note.UpdatedAt)
}

// writeAttachments adds the files of a note to the "bijlagen" folder next
// to it, and returns the text with links to those files instead of to the
// app. Files the text does not mention get a list at the end.
func (z *writer) writeAttachments(dir string, note store.Note) (string, error) {
	content, unlinked := note.Content, []string(nil)
	for _, a := range z.byNote[note.ID] {
		var listLine string
		var err error
		if content, listLine, err = z.addAttachment(dir, content, a); err != nil {
			return "", err
		}
		if listLine != "" {
			unlinked = append(unlinked, listLine)
		}
	}
	if len(unlinked) > 0 {
		content = strings.TrimRight(content, "\n") + "\n\n## Bijlagen\n\n" + strings.Join(unlinked, "\n")
	}
	return content, nil
}

// addAttachment copies one file and relinks it in the content. It returns
// a list line for a file the content does not link to. A lost file is left
// out and keeps its link to the app.
func (z *writer) addAttachment(dir, content string, a store.Attachment) (string, string, error) {
	name := z.names.unique(path.Join(dir, attachmentFolder), safeName(a.Filename, "bijlage"))
	copied, err := z.copyAttachment(name, a)
	if err != nil || !copied {
		return content, "", err
	}
	target := attachmentFolder + "/" + url.PathEscape(path.Base(name))
	content, linked := relink(content, a.ID, target)
	if linked {
		return content, "", nil
	}
	return content, "- [" + path.Base(name) + "](" + target + ")", nil
}

// relink points the links to an attachment at its file in the export.
func relink(content string, id int64, target string) (string, bool) {
	link := regexp.MustCompile(fmt.Sprintf(`\(/files/%d/[^)\s]*\)`, id))
	return link.ReplaceAllLiteralString(content, "("+target+")"), link.MatchString(content)
}

// copyAttachment adds the file of an attachment. A file that has gone
// missing is left out rather than stopping the export.
func (z *writer) copyAttachment(name string, a store.Attachment) (bool, error) {
	content, err := z.open(a.SHA256)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("open attachment %s: %w", a.Filename, err)
	}
	defer content.Close()
	return true, z.copyFile(name, content, a.CreatedAt)
}

// copyFile adds a file as it is: images and PDFs are compressed already.
func (z *writer) copyFile(name string, content io.Reader, modified time.Time) error {
	header := &zip.FileHeader{Name: name, Method: zip.Store, Modified: modified}
	file, err := z.zip.CreateHeader(header)
	if err == nil {
		_, err = io.Copy(file, content)
	}
	if err != nil {
		return fmt.Errorf("add %s to export: %w", name, err)
	}
	return nil
}

// writePhotos copies the photos a text links to into the "bijlagen" folder
// next to the note, and points the links there, so the export does not
// depend on the photo library. A photo that is gone keeps its link.
func (z *writer) writePhotos(dir, content string) (string, error) {
	if z.photo == nil {
		return content, nil
	}
	var failed error
	content = photos.ReplaceLinks(content, func(p string) string {
		target, err := z.addPhoto(dir, p)
		failed = errors.Join(failed, err)
		return target
	})
	return content, failed
}

// addPhoto copies one photo, once per folder, and returns its address in
// the export, or "" when it could not be found.
func (z *writer) addPhoto(dir, p string) (string, error) {
	key := dir + "\n" + p
	if target, ok := z.copied[key]; ok {
		return target, nil
	}
	content, modified, err := z.photo(p)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("open photo %s: %w", p, err)
	}
	defer content.Close()
	name := z.names.unique(path.Join(dir, attachmentFolder), safeName(path.Base(p), "foto"))
	z.copied[key] = attachmentFolder + "/" + url.PathEscape(path.Base(name))
	return z.copied[key], z.copyFile(name, content, modified)
}

func addFile(archive *zip.Writer, name, content string, modified time.Time) error {
	header := &zip.FileHeader{Name: name, Method: zip.Deflate, Modified: modified}
	file, err := archive.CreateHeader(header)
	if err != nil {
		return fmt.Errorf("add %s to export: %w", name, err)
	}
	if _, err := io.WriteString(file, content); err != nil {
		return fmt.Errorf("write %s to export: %w", name, err)
	}
	return nil
}

// folder is the path of a topic, such as "Huis/Tuin".
func folder(tree *store.Tree, topicID int64) string {
	nodes := tree.Path(topicID)
	if len(nodes) == 0 {
		return unsortedFolder
	}
	parts := make([]string, 0, len(nodes))
	for _, node := range nodes {
		parts = append(parts, safeName(node.Name, "Onderwerp"))
	}
	return path.Join(parts...)
}

func fileName(note store.Note) string {
	return safeName(markdown.DisplayTitle(note.Title, note.Content), untitledNote)
}

// safeName makes a title usable as a file or folder name on every system.
func safeName(name, fallback string) string {
	name = strings.Map(func(r rune) rune {
		if r < ' ' || strings.ContainsRune(`/\:*?"<>|`, r) {
			return '-'
		}
		return r
	}, name)
	if runes := []rune(name); len(runes) > maxNameLength {
		name = string(runes[:maxNameLength])
	}
	if name = strings.Trim(name, " ."); name == "" {
		return fallback
	}
	return name
}

// fileNames hands out file names, adding " (2)" and so on when two notes
// in a folder have the same title. Names are compared without case,
// because Windows and macOS do too.
type fileNames map[string]bool

func (f fileNames) unique(dir, name string) string {
	extension := path.Ext(name)
	base := strings.TrimSuffix(name, extension)
	for n := 1; ; n++ {
		candidate := base
		if n > 1 {
			candidate += " (" + strconv.Itoa(n) + ")"
		}
		full := path.Join(dir, candidate+extension)
		if !f[strings.ToLower(full)] {
			f[strings.ToLower(full)] = true
			return full
		}
	}
}

// document is the file content of a note: front matter with the details
// Markdown has no place for, then the text. A title from the title field
// becomes a heading, so it is not lost.
func document(note store.Note) string {
	var b strings.Builder
	b.WriteString(frontMatterLine)
	fmt.Fprintf(&b, "created: %s\nupdated: %s\n", note.CreatedAt.Format(time.RFC3339), note.UpdatedAt.Format(time.RFC3339))
	if len(note.Tags) > 0 {
		fmt.Fprintf(&b, "tags: [%s]\n", quotedList(note.Tags))
	}
	writeFlag(&b, "pinned", note.Pinned)
	writeFlag(&b, "archived", note.Archived)
	b.WriteString(frontMatterLine + "\n")
	if title := strings.TrimSpace(note.Title); title != "" && !strings.HasPrefix(note.Content, "# "+title) {
		b.WriteString("# " + title + "\n\n")
	}
	b.WriteString(note.Content)
	return b.String()
}

func writeFlag(b *strings.Builder, name string, on bool) {
	if on {
		b.WriteString(name + ": true\n")
	}
}

func quotedList(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = strconv.Quote(value)
	}
	return strings.Join(quoted, ", ")
}
