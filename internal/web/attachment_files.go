package web

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// inlineTypes may be shown in the browser. Everything else, such as HTML
// or SVG, is downloaded instead, so a file can never run as part of the app.
var inlineTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/avif",
	"image/heic", "video/", "audio/", "application/pdf", "text/plain"}

// serveAttachment sends an attachment. The headers make sure a browser
// never treats a file as a page of the app: no type guessing, a sandbox
// without scripts, and a download for anything that is not plainly media.
func (s *Server) serveAttachment(w http.ResponseWriter, r *http.Request) {
	a, err := s.attachmentFromPath(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	file, err := s.files.Open(a.SHA256)
	if err != nil {
		s.fail(w, r, fmt.Errorf("open attachment %d: %w", a.ID, err))
		return
	}
	defer file.Close()
	setAttachmentHeaders(w.Header(), a)
	http.ServeContent(w, r, "", time.Time{}, file)
}

func (s *Server) attachmentFromPath(r *http.Request) (store.Attachment, error) {
	id, err := pathID(r)
	if err != nil {
		return store.Attachment{}, err
	}
	return s.store.Attachment(r.Context(), id)
}

func setAttachmentHeaders(h http.Header, a store.Attachment) {
	h.Set("Content-Type", a.MimeType)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "private, max-age=31536000, immutable")
	h.Set("ETag", `"`+a.SHA256+`"`)
	// The browser's PDF viewer does not work in a sandbox or under the
	// policy of the pages.
	h.Del("Content-Security-Policy")
	if a.MimeType != "application/pdf" {
		h.Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self'; media-src 'self'; style-src 'unsafe-inline'")
	}
	disposition := "attachment"
	if showInline(a.MimeType) {
		disposition = "inline"
	}
	h.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": a.Filename}))
}

func showInline(mimeType string) bool {
	for _, allowed := range inlineTypes {
		if strings.HasPrefix(mimeType, allowed) {
			return true
		}
	}
	return false
}

// deleteAttachment removes an attachment and the links to it from the text
// of its note.
func (s *Server) deleteAttachment(w http.ResponseWriter, r *http.Request) {
	a, err := s.attachmentFromPath(r)
	var note store.Note
	if err == nil {
		note, err = s.store.Note(r.Context(), a.NoteID)
	}
	if err == nil {
		err = s.store.DeleteAttachment(r.Context(), a.ID)
	}
	if err == nil {
		err = s.saveContent(r, note, removeLinks(note.Content, a.ID))
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "Bijlage “"+a.Filename+"” is verwijderd.")
	redirect(w, r, noteURL(note.ID))
}

// removeLinks deletes Markdown links and images that point at an
// attachment, together with the empty lines they leave behind.
func removeLinks(content string, id int64) string {
	link := regexp.MustCompile(fmt.Sprintf(`!?\[(?:[^\]\\]|\\.)*\]\(/files/%d/[^)\s]*\)`, id))
	content = link.ReplaceAllString(content, "")
	return strings.TrimRight(regexp.MustCompile(`\n{3,}`).ReplaceAllString(content, "\n\n"), "\n ")
}

// saveContent stores new text for a note when it changed.
func (s *Server) saveContent(r *http.Request, note store.Note, content string) error {
	if content == note.Content {
		return nil
	}
	in := store.NoteInput{Title: note.Title, Content: content, Tags: note.Tags}
	return s.store.UpdateNote(r.Context(), note.ID, in)
}

// addAttachments handles the upload form on the note page: the files are
// added at the end of the note.
func (s *Server) addAttachments(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok {
		return
	}
	err := s.parseNoteForm(w, r)
	defer removeUploadedFiles(r)
	var content string
	if err == nil {
		content, err = s.saveUploads(r.Context(), r, note.ID, note.Content)
	}
	if err == nil {
		err = s.saveContent(r, note, content)
	}
	if err != nil {
		s.failUpload(w, r, err)
		return
	}
	redirect(w, r, noteURL(note.ID))
}

// failUpload explains a too large upload; other errors are shown as usual.
func (s *Server) failUpload(w http.ResponseWriter, r *http.Request, err error) {
	if !errors.Is(err, errTooLarge) {
		s.fail(w, r, err)
		return
	}
	message := fmt.Sprintf("Dit is te groot: samen maximaal %d MB. Er is niets opgeslagen.", s.cfg.MaxUpload>>20)
	s.showError(w, r, http.StatusRequestEntityTooLarge, message)
}
