// Package export writes all notes as Markdown files in a zip archive, with
// a folder per topic, so they stay readable without this app.
package export

import (
	"archive/zip"
	"fmt"
	"io"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

const (
	unsortedFolder  = "Ongesorteerd"
	untitledNote    = "Naamloze notitie"
	topicFileName   = "_onderwerp"
	maxNameLength   = 80
	markdownSuffix  = ".md"
	frontMatterLine = "---\n"
)

// Write writes every note, and the description of every topic that has
// one, to w as a zip archive.
func Write(w io.Writer, tree *store.Tree, notes []store.Note) error {
	archive := zip.NewWriter(w)
	names := make(fileNames)
	for _, node := range tree.Flat() {
		if strings.TrimSpace(node.Description) == "" {
			continue
		}
		name := names.unique(folder(tree, node.ID), topicFileName)
		if err := addFile(archive, name, node.Description, node.UpdatedAt); err != nil {
			return err
		}
	}
	for _, note := range notes {
		name := names.unique(folder(tree, note.TopicID), fileName(note))
		if err := addFile(archive, name, document(note), note.UpdatedAt); err != nil {
			return err
		}
	}
	return archive.Close()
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

func (f fileNames) unique(dir, base string) string {
	for n := 1; ; n++ {
		name := base
		if n > 1 {
			name += " (" + strconv.Itoa(n) + ")"
		}
		full := path.Join(dir, name+markdownSuffix)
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
