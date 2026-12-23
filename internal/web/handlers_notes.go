package web

import (
	"context"
	"errors"
	"fmt"
	"html/template"
	"net/http"
	"strconv"
	"strings"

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
	mux.HandleFunc("POST /notes/{id}", s.updateNote)
	mux.HandleFunc("GET /notes/{id}/delete", s.confirmDeleteNote)
	mux.HandleFunc("POST /notes/{id}/delete", s.deleteNote)
	mux.HandleFunc("POST /notes/{id}/pin", s.pinNote)
	mux.HandleFunc("POST /notes/{id}/archive", s.archiveNote)
	mux.HandleFunc("POST /notes/{id}/task", s.toggleTask)
}

type noteData struct {
	Note        store.Note
	Title       string
	HTML        template.HTML      // the text below the title
	Backlinks   []store.Note       // notes that link to this one
	Attachments []store.Attachment // the files below the note
	InText      []store.Attachment // pictures the text already shows, folded away
	Links       *linkView          // only for a link note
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
	var linksErr error
	if note.Kind == store.KindLinks {
		data.Links, linksErr = s.linkView(ctx, note)
	}
	return data, errors.Join(err, backlinksErr, attachmentsErr, linksErr)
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
	// A red wiki link sends the title along, so the new note gets it.
	note := store.Note{TopicID: formID(r, "topic"), Title: strings.TrimSpace(r.FormValue("title"))}
	s.renderNoteForm(w, r, "Nieuwe notitie", note)
}

// noteForm is the data of the editor. PreviewDelay is in milliseconds; 0
// means no automatic preview.
type noteForm struct {
	Note          store.Note
	PreviewDelay  int
	ColumnChoices []int
	Looks         []noteLookChoice
	OwnLook       bool // the note overrides at least one look setting
}

// noteLookChoice is a look setting in the editor. Chosen is the note's own
// value, or "" to follow the settings page, whose choice is Global.
type noteLookChoice struct {
	lookSetting
	Chosen, Global string
}

func noteLookChoices(global look, note store.Note) []noteLookChoice {
	overrides := parseNoteLook(note.Look)
	var choices []noteLookChoice
	for _, class := range noteLookClasses() {
		setting, _ := noteLookSetting(class)
		choices = append(choices, noteLookChoice{setting, overrides[class], global.label(setting)})
	}
	return choices
}

func (s *Server) renderNoteForm(w http.ResponseWriter, r *http.Request, title string, note store.Note) {
	settings, err := s.loadSettings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	form := noteForm{Note: note, PreviewDelay: settings.PreviewSeconds * 1000, ColumnChoices: columnChoices(),
		Looks: noteLookChoices(settings.Look, note), OwnLook: note.Look != ""}
	s.renderInTopic(w, r, "note_form", title, note.TopicID, form)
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

// storeNewNote creates the note from the form with its files and columns.
func (s *Server) storeNewNote(r *http.Request) (int64, error) {
	in := noteInput(r)
	id, err := s.store.CreateNote(r.Context(), in)
	if err != nil {
		return 0, err
	}
	if err := s.attachUploads(r, id, in); err != nil {
		return 0, err
	}
	return id, s.saveNoteLook(r, id, store.Note{Columns: 1})
}

// saveNoteLook stores the columns and the look chosen in the editor, when
// they differ from what the note had.
func (s *Server) saveNoteLook(r *http.Request, id int64, before store.Note) error {
	if columns := formColumns(r); columns != before.Columns {
		if err := s.store.SetColumns(r.Context(), id, columns); err != nil {
			return err
		}
	}
	if own := noteLookFromForm(r).noteString(); own != before.Look {
		return s.store.SetLook(r.Context(), id, own)
	}
	return nil
}

// noteLookFromForm reads the look-<class> fields of the editor; an empty
// or unknown value follows the settings page.
func noteLookFromForm(r *http.Request) look {
	var pairs []string
	for _, class := range noteLookClasses() {
		pairs = append(pairs, class+"="+r.FormValue("look-"+class))
	}
	return parseNoteLook(strings.Join(pairs, " "))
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
// the same text compare as equal.
func noteInput(r *http.Request) store.NoteInput {
	content := strings.ReplaceAll(r.FormValue("content"), "\r\n", "\n")
	return store.NoteInput{
		TopicID: formID(r, "topic"),
		Title:   r.FormValue("title"),
		Content: content,
		Tags:    markdown.Tags(content),
	}
}

// formColumns reads the number of columns from the note form. Anything
// that is not a valid number means one column.
func formColumns(r *http.Request) int {
	columns, err := strconv.Atoi(r.FormValue("columns"))
	if err != nil || columns < 1 || columns > store.MaxColumns {
		return 1
	}
	return columns
}

// columnChoices lists the numbers of columns the editor offers.
func columnChoices() []int {
	choices := make([]int, store.MaxColumns)
	for i := range choices {
		choices[i] = i + 1
	}
	return choices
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
	redirect(w, r, noteURL(note.ID))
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
	if err := s.saveNoteLook(r, note.ID, note); err != nil {
		return err
	}
	if in.TopicID != note.TopicID {
		_, err = s.store.MoveNotes(r.Context(), []int64{note.ID}, in.TopicID)
	}
	return err
}

func (s *Server) deleteNote(w http.ResponseWriter, r *http.Request) {
	note, ok := s.loadNote(w, r)
	if !ok {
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
