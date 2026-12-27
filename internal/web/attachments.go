package web

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"

	"github.com/zmeel/notities/internal/store"
)

func (s *Server) attachmentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /files/{id}/{name}", s.serveAttachment)
	mux.HandleFunc("POST /files/{id}/delete", s.deleteAttachment)
	mux.HandleFunc("GET /attachments", s.attachmentsPage)
	// Not under /files/{id}/: a file may be called "move".
	mux.HandleFunc("GET /attachments/{id}/move", s.attachmentMovePage)
	mux.HandleFunc("POST /attachments/{id}/move", s.moveAttachment)
	mux.HandleFunc("POST /notes/{id}/attachments", s.addAttachments)
	mux.HandleFunc("GET /tiles/{zoom}/{x}/{y}", s.mapTile)
}

// errTooLarge is shown when an upload is bigger than NOTITIES_MAX_UPLOAD_MB.
var errTooLarge = errors.New("upload too large")

// memoryForUploads is how much of a form is kept in memory; the rest of
// an upload waits in a temporary file.
const memoryForUploads = 8 << 20

// parseNoteForm reads a note form, with or without files. It must succeed
// before anything is saved: a form cut off halfway would otherwise save
// an empty note.
func (s *Server) parseNoteForm(w http.ResponseWriter, r *http.Request) error {
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
		return r.ParseForm()
	}
	r.Body = http.MaxBytesReader(w, r.Body, s.cfg.MaxUpload)
	err := r.ParseMultipartForm(memoryForUploads)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return errTooLarge
	}
	return err
}

// removeUploadedFiles deletes the temporary files of a multipart form.
func removeUploadedFiles(r *http.Request) {
	if r.MultipartForm != nil {
		_ = r.MultipartForm.RemoveAll()
	}
}

// uploads returns the files sent with the form field "files".
func uploads(r *http.Request) []*multipart.FileHeader {
	if r.MultipartForm == nil {
		return nil
	}
	var list []*multipart.FileHeader
	for _, header := range r.MultipartForm.File["files"] {
		if header.Size > 0 || header.Filename != "" {
			list = append(list, header)
		}
	}
	return list
}

// saveUploads stores the uploaded files as attachments of a note and puts
// links to them in the content: in place of a "bijlage:name" placeholder
// when there is one, otherwise at the end.
func (s *Server) saveUploads(ctx context.Context, r *http.Request, noteID int64, content string) (string, error) {
	for _, header := range uploads(r) {
		attachment, err := s.storeUpload(ctx, noteID, header)
		if err != nil {
			return content, err
		}
		content = placeLink(content, attachment)
	}
	return content, nil
}

func (s *Server) storeUpload(ctx context.Context, noteID int64, header *multipart.FileHeader) (store.Attachment, error) {
	file, err := header.Open()
	if err != nil {
		return store.Attachment{}, fmt.Errorf("open upload: %w", err)
	}
	defer file.Close()
	reader := bufio.NewReader(file)
	head, _ := reader.Peek(512) // a shorter file is fine
	name := cleanFilename(header.Filename)
	a := store.Attachment{NoteID: noteID, Filename: name, MimeType: detectType(name, head)}
	if a.SHA256, a.Size, err = s.files.Save(reader); err != nil {
		return store.Attachment{}, err
	}
	a.ID, err = s.store.AddAttachment(ctx, a)
	return a, err
}

// detectType trusts the file extension for well-known types and looks at
// the content otherwise. Serving is safe whatever the result, see
// serveAttachment.
func detectType(name string, head []byte) string {
	if byExtension := mime.TypeByExtension(strings.ToLower(filepath.Ext(name))); byExtension != "" {
		return byExtension
	}
	return http.DetectContentType(head)
}

// cleanFilename keeps the name a browser sent, without folders or control
// characters, and not longer than 120 characters.
func cleanFilename(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == '/' {
			return -1
		}
		return r
	}, name)
	if runes := []rune(strings.TrimSpace(name)); len(runes) > 120 {
		name = string(runes[len(runes)-120:])
	}
	if name = strings.TrimSpace(name); name == "" || name == "." {
		return "bestand"
	}
	return name
}

// attachmentURL is where an attachment is served. The name is only there
// to make links readable and downloads get the right name.
func attachmentURL(a store.Attachment) string {
	return fmt.Sprintf("/files/%d/%s", a.ID, url.PathEscape(a.Filename))
}

// attachmentLink is the Markdown for an attachment: an image for pictures,
// a link for other files.
func attachmentLink(a store.Attachment) string {
	link := "[" + escapeLinkText(a.Filename) + "](" + attachmentURL(a) + ")"
	if isImage(a) {
		return "!" + link
	}
	return link
}

func escapeLinkText(text string) string {
	return strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`).Replace(text)
}

func isImage(a store.Attachment) bool {
	return strings.HasPrefix(a.MimeType, "image/")
}

// placeholder finds "(bijlage:name)" link targets that the editor puts in
// for files that are not uploaded yet.
var placeholder = regexp.MustCompile(`\(bijlage:([^)\s]+)\)`)

// placeLink replaces the placeholder of an attachment by its link target,
// or adds a link at the end of the content.
func placeLink(content string, a store.Attachment) string {
	for _, match := range placeholder.FindAllStringSubmatchIndex(content, -1) {
		name, err := url.PathUnescape(content[match[2]:match[3]])
		if err == nil && cleanFilename(name) == a.Filename {
			return content[:match[0]] + "(" + attachmentURL(a) + ")" + content[match[1]:]
		}
	}
	return appendLine(content, attachmentLink(a))
}

// appendLine adds a paragraph at the end of the content.
func appendLine(content, line string) string {
	content = strings.TrimRight(content, "\n ")
	if content == "" {
		return line
	}
	return content + "\n\n" + line
}
