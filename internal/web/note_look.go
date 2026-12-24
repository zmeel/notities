package web

import (
	"context"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/zmeel/notities/internal/store"
)

// noteLookForm is the row "Weergave" in the properties of a note.
type noteLookForm struct {
	ColumnChoices []int
	Looks         []noteLookChoice
}

func (s *Server) noteLookForm(ctx context.Context, note store.Note) (*noteLookForm, error) {
	settings, err := s.loadSettings(ctx)
	return &noteLookForm{ColumnChoices: columnChoices(), Looks: noteLookChoices(settings.Look, note)}, err
}

// noteLookChoice is a look setting in that row. Chosen is the note's own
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

// setNoteLook changes how one note looks. JavaScript sends live=1 and gets
// the new classes for <html> back, so the page follows without reloading.
func (s *Server) setNoteLook(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	own := noteLookFromForm(r)
	if err == nil {
		err = s.saveNoteLook(r, id, own)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if r.FormValue("live") != "1" {
		redirect(w, r, noteURL(id))
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, s.savedLook(r.Context()).with(own).classes())
}

// saveNoteLook stores the columns and the look chosen in the form. It is no
// change of the text: the note keeps its date and gets no version.
func (s *Server) saveNoteLook(r *http.Request, id int64, own look) error {
	if err := s.store.SetColumns(r.Context(), id, formColumns(r)); err != nil {
		return err
	}
	return s.store.SetLook(r.Context(), id, own.noteString())
}

// noteLookFromForm reads the look-<class> fields of the form; an empty
// or unknown value follows the settings page.
func noteLookFromForm(r *http.Request) look {
	var pairs []string
	for _, class := range noteLookClasses() {
		pairs = append(pairs, class+"="+r.FormValue("look-"+class))
	}
	return parseNoteLook(strings.Join(pairs, " "))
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
