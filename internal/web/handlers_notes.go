package web

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/markdown"
	"github.com/zmeel/notities/internal/store"
)

func (s *Server) noteRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /notes/new", s.newNote)
	mux.HandleFunc("GET /notes/titles", s.noteTitles)
	mux.HandleFunc("POST /notes/preview", s.notePreview)
	mux.HandleFunc("POST /notes", s.createNote)
	mux.HandleFunc("POST /notes/move", s.moveNotes)
	mux.HandleFunc("GET /notes/{id}", s.showNote)
	mux.HandleFunc("GET /notes/{id}/edit", s.editNote)
	mux.HandleFunc("GET /notes/{id}/beside", s.chooseBeside)
	mux.HandleFunc("GET /notes/{id}/beside/{other}", s.showBeside)
	mux.HandleFunc("POST /notes/{id}", s.updateNote)
	mux.HandleFunc("GET /notes/{id}/delete", s.confirmDeleteNote)
	mux.HandleFunc("POST /notes/{id}/delete", s.deleteNote)
	mux.HandleFunc("POST /notes/{id}/pin", s.pinNote)
	mux.HandleFunc("POST /notes/{id}/archive", s.archiveNote)
	mux.HandleFunc("POST /notes/{id}/task", s.toggleTask)
	mux.HandleFunc("POST /notes/{id}/look", s.setNoteLook)
}

type noteData struct {
	Note        store.Note
	Title       string
	HTML        template.HTML      // the text below the title
	Backlinks   []store.Note       // notes that link to this one
	Attachments []store.Attachment // the files below the note
	Routes      []routeCard        // the files that are a route, with their map
	InText      []store.Attachment // pictures the text already shows, folded away
	Links       *linkView          // only for a link note
	Look        *noteLookForm      // not for a link note
	Contact     *contactView       // only for a contact
	Month       *monthView         // only for a month of the calendar
	Event       *eventCard         // only for the note of an appointment
}

func (s *Server) showNote(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok {
		return
	}
	data, err := s.noteView(r.Context(), note)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.renderWithLook(w, r, "note", data.Title, note.TopicID, data, parseNoteLook(note.Look))
}

// noteView gathers everything the note page shows.
func (s *Server) noteView(ctx context.Context, note store.Note) (noteData, error) {
	title, body := markdown.TitleAndBody(note.Title, note.Content)
	if title == "" {
		title = noteTitle(note)
	}
	html, err := s.renderLinked(ctx, body, note.TopicID)
	backlinks, backlinksErr := s.store.Backlinks(ctx, note.ID)
	attachments, attachmentsErr := s.store.Attachments(ctx, note.ID)
	data := noteData{Note: note, Title: title, HTML: html, Backlinks: backlinks}
	data.Attachments, data.InText = splitInText(note.Content, attachments)
	data.Routes, data.Attachments = s.splitRoutes(data.Attachments)
	var eventErr error
	data.Event, eventErr = s.eventCardOf(ctx, note.ID)
	return data, errors.Join(err, backlinksErr, attachmentsErr, eventErr, s.addKindView(ctx, &data))
}

// addKindView adds what only notes of this kind show.
func (s *Server) addKindView(ctx context.Context, data *noteData) (err error) {
	if data.Note.Kind == store.KindLinks {
		data.Links, err = s.linkView(ctx, data.Note)
		return err
	}
	switch data.Note.Kind {
	case store.KindContact:
		data.Contact, err = s.contactView(ctx, data.Note.ID)
	case store.KindMonth:
		data.Month, err = s.monthOfNote(ctx, data.Note)
	}
	if err != nil {
		return err
	}
	data.Look, err = s.noteLookForm(ctx, data.Note)
	return err
}

// splitInText separates the pictures that the text shows from the other
// attachments, so a picture is not shown a second time below the note.
// Other files stay below it: there they show their size and type.
func splitInText(content string, all []store.Attachment) (apart, inText []store.Attachment) {
	for _, a := range all {
		if isImage(a) && strings.Contains(content, fmt.Sprintf("](/files/%d/", a.ID)) {
			inText = append(inText, a)
		} else {
			apart = append(apart, a)
		}
	}
	return apart, inText
}

// loadNote reads the note from the {id} in the URL. When that fails it has
// already answered the request and returns false.
func (s *Server) loadNote(w http.ResponseWriter, r *http.Request) (store.Note, bool) {
	id, err := pathID(r)
	if err == nil {
		var note store.Note
		if note, err = s.store.Note(r.Context(), id); err == nil {
			return note, true
		}
	}
	s.fail(w, r, err)
	return store.Note{}, false
}

func (s *Server) newNote(w http.ResponseWriter, r *http.Request) {
	if r.FormValue("uid") != "" {
		s.newEventNote(w, r)
		return
	}
	// A red wiki link sends the title along, so the new note gets it.
	note := store.Note{TopicID: formID(r, "topic"), Title: strings.TrimSpace(r.FormValue("title"))}
	s.renderNoteForm(w, r, "Nieuwe notitie", note)
}

// Action is where the form is sent.
func (f noteForm) Action() string {
	switch {
	case f.Note.ID != 0:
		return noteURL(f.Note.ID)
	case f.Month != "":
		return "/calendar/" + f.Month
	case f.Event != nil:
		return "/notes?" + eventQuery(f.Event.entry)
	}
	return "/notes"
}

// Back is where the link to cancel goes.
func (f noteForm) Back() string {
	switch {
	case f.Return != "":
		return f.Return
	case f.Note.ID != 0 || f.Month != "":
		return f.Action()
	case f.Event != nil:
		return f.Event.URL
	case f.Note.TopicID != 0:
		return topicURL(f.Note.TopicID)
	}
	return "/"
}

// noteForm is the data of the editor. PreviewDelay is in milliseconds; 0
// means no automatic preview.
type noteForm struct {
	Note         store.Note
	Month        string     // for a new note of a month, such as "2026-12"
	Event        *eventCard // for a new note of an appointment
	Return       string     // where to go afterwards, when not to the note itself
	PreviewDelay int
}

func (s *Server) renderNoteForm(w http.ResponseWriter, r *http.Request, title string, note store.Note) {
	s.showNoteForm(w, r, title, noteForm{Note: note})
}

func (s *Server) showNoteForm(w http.ResponseWriter, r *http.Request, title string, form noteForm) {
	settings, err := s.loadSettings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	form.PreviewDelay = settings.PreviewSeconds * 1000
	s.renderInTopic(w, r, "note_form", title, form.Note.TopicID, form)
}

func (s *Server) createNote(w http.ResponseWriter, r *http.Request) {
	if err := s.parseNoteForm(w, r); err != nil {
		s.failUpload(w, r, err)
		return
	}
	defer removeUploadedFiles(r)
	id, err := s.storeNewNote(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "Notitie opgeslagen.")
	redirect(w, r, noteURL(id))
}

// storeNewNote creates the note from the form with its files.
func (s *Server) storeNewNote(r *http.Request) (int64, error) {
	in := noteInput(r)
	id, err := s.store.CreateNote(r.Context(), in)
	if err != nil {
		return 0, err
	}
	if err := s.linkToEvent(r, id); err != nil {
		return 0, err
	}
	return id, s.attachUploads(r, id, in)
}

// attachUploads stores the files sent with a new note and links them in
// its text; the note needs an id before files can belong to it.
func (s *Server) attachUploads(r *http.Request, id int64, in store.NoteInput) error {
	content, err := s.saveUploads(r.Context(), r, id, in.Content)
	if err != nil || content == in.Content {
		return err
	}
	in.Content = content
	return s.store.UpdateNote(r.Context(), id, in)
}

// noteInput reads the note form. Tags come from the text, like in Memos.
// Browsers send line breaks as CRLF; notes keep plain LF, so versions of
// the same text compare as equal. The day of a task, such as "@morgen",
// becomes a fixed one.
func noteInput(r *http.Request) store.NoteInput {
	content := markdown.FixDueDays(r.FormValue("content"), time.Now())
	return store.NoteInput{
		TopicID: formID(r, "topic"),
		Title:   r.FormValue("title"),
		Content: content,
		Tags:    markdown.Tags(content),
	}
}

func (s *Server) editNote(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok {
		return
	}
	s.renderNoteForm(w, r, "Notitie bewerken", note)
}

// updateNote saves the text and new files and, when a different topic was
// chosen, moves the note.
func (s *Server) updateNote(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok {
		return
	}
	if err := s.parseNoteForm(w, r); err != nil {
		s.failUpload(w, r, err)
		return
	}
	defer removeUploadedFiles(r)
	in := noteInput(r)
	err := s.saveNote(r, note, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "Opgeslagen.")
	redirect(w, r, localPath(r.FormValue("back"), noteURL(note.ID)))
}

func (s *Server) saveNote(r *http.Request, note store.Note, in store.NoteInput) error {
	content, err := s.saveUploads(r.Context(), r, note.ID, in.Content)
	if err != nil {
		return err
	}
	in.Content = content
	if err := s.store.UpdateNote(r.Context(), note.ID, in); err != nil {
		return err
	}
	if in.TopicID != note.TopicID {
		_, err = s.store.MoveNotes(r.Context(), []int64{note.ID}, in.TopicID)
	}
	return err
}

func (s *Server) deleteNote(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok || s.deleteContact(w, r, note) {
		return
	}
	if err := s.store.DeleteNote(r.Context(), note.ID); err != nil {
		s.fail(w, r, err)
		return
	}
	s.setFlash(w, "Notitie “"+noteTitle(note)+"” is verwijderd.")
	redirect(w, r, topicURL(note.TopicID))
}

func (s *Server) pinNote(w http.ResponseWriter, r *http.Request) {
	s.setFlag(w, r, s.store.SetPinned, pinnedFlash)
}

func (s *Server) archiveNote(w http.ResponseWriter, r *http.Request) {
	s.setFlag(w, r, s.store.SetArchived, archivedFlash)
}

// setFlag handles the pin and archive buttons; the form sends value=1 or 0.
func (s *Server) setFlag(w http.ResponseWriter, r *http.Request,
	set func(ctx context.Context, id int64, on bool) error, describe func(id int64, on bool) flash) {
	id, err := pathID(r)
	on := r.FormValue("value") == "1"
	if err == nil {
		err = set(r.Context(), id, on)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.writeFlash(w, describe(id, on))
	redirect(w, r, noteURL(id))
}

func pinnedFlash(_ int64, on bool) flash {
	if on {
		return flash{Text: "Vastgemaakt: de notitie staat nu op de hoofdpagina."}
	}
	return flash{Text: "Losgemaakt."}
}

// archivedFlash offers to undo archiving, which happens without asking.
func archivedFlash(id int64, on bool) flash {
	if !on {
		return flash{Text: "De notitie is uit het archief gehaald."}
	}
	undo := &undoAction{URL: noteURL(id) + "/archive", Value: "0", Label: "Ongedaan maken"}
	return flash{Text: "Gearchiveerd.", Undo: undo}
}

// toggleTask ticks a checkbox in the note. JavaScript calls it with
// fetch and gets 204 No Content back.
func (s *Server) toggleTask(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok {
		return
	}
	index, err := strconv.Atoi(r.FormValue("index"))
	if err != nil {
		http.Error(w, "index ontbreekt", http.StatusBadRequest)
		return
	}
	content, err := markdown.ToggleTask(note.Content, index)
	if err == nil {
		err = s.store.UpdateNote(r.Context(), note.ID, store.NoteInput{Title: note.Title, Content: content, Tags: note.Tags})
	}
	s.answerTaskToggle(w, r, err)
}

func (s *Server) answerTaskToggle(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, markdown.ErrNoSuchTask):
		http.Error(w, "Dit vinkje bestaat niet meer. Laad de pagina opnieuw.", http.StatusConflict)
	case err != nil:
		s.fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
