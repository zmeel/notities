package web

import (
	"cmp"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/zmeel/notities/internal/contacts"
)

// unplaced is the place given to a panel whose place was left empty, so it
// comes after the panels with a place in the same row.
const unplaced = 99

// settingsPage is the data of the settings page.
type settingsPage struct {
	Blocks         []blockChoice // in the order of the home page, hidden ones last
	Rows           []int         // the row numbers to choose from
	Sketch         [][]homeBlock // the home page as it is now
	PreviewSeconds int
	MaxPreview     int
	Looks          []lookChoice
	Theme          string // chosen on this device; "" follows the device
	Themes         []lookOption
	Books          []contacts.Book // to show or hide; empty when there is nothing to choose
	Error          string
}

// lookChoice is a look setting with the value chosen now.
type lookChoice struct {
	lookSetting
	Chosen string
}

// blockChoice is a panel with its row and place; Row 0 means hidden.
type blockChoice struct {
	homeBlock
	Row, Place int
}

func (s *Server) settingsRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /settings", s.showSettings)
	mux.HandleFunc("POST /settings", s.updateSettings)
	mux.HandleFunc("POST /settings/reset", s.resetSettings)
}

func (s *Server) showSettings(w http.ResponseWriter, r *http.Request) {
	settings, err := s.loadSettings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.showSettingsPage(w, r, newSettingsPage(settings, themeFrom(r)))
}

func (s *Server) showSettingsPage(w http.ResponseWriter, r *http.Request, page settingsPage) {
	if books := s.contactStatus().Books; len(books) > 1 {
		page.Books = books
	}
	s.render(w, r, "settings", "Instellingen", page)
}

func newSettingsPage(settings appSettings, theme string) settingsPage {
	page := settingsPage{Sketch: settings.Home.blocks(), PreviewSeconds: settings.PreviewSeconds,
		MaxPreview: maxPreviewSeconds, Theme: theme, Themes: themeChoices()}
	for row := 1; row <= homeRowCount; row++ {
		page.Rows = append(page.Rows, row)
	}
	for _, setting := range lookSettings() {
		page.Looks = append(page.Looks, lookChoice{setting, settings.Look[setting.Class]})
	}
	for _, block := range homeBlocks() {
		row, place := settings.Home.position(block.ID)
		page.Blocks = append(page.Blocks, blockChoice{block, row, place})
	}
	slices.SortStableFunc(page.Blocks, func(a, b blockChoice) int {
		return cmp.Or(cmp.Compare(listedRow(a.Row), listedRow(b.Row)), cmp.Compare(a.Place, b.Place))
	})
	return page
}

// listedRow puts hidden panels (row 0) after the last row.
func listedRow(row int) int {
	if row == 0 {
		return homeRowCount + 1
	}
	return row
}

func (s *Server) updateSettings(w http.ResponseWriter, r *http.Request) {
	settings, problem := settingsFromForm(r)
	if problem != "" {
		page := newSettingsPage(settings, r.FormValue("theme"))
		page.Error = problem
		s.showSettingsPage(w, r, page)
		return
	}
	s.setTheme(w, r.FormValue("theme"))
	books := func() error { return nil }
	if s.cfg.Contacts != nil && r.FormValue("choose-books") != "" {
		books = func() error { return s.cfg.Contacts.ShowBooks(r.Context(), r.Form["book"]) }
	}
	s.storeSettings(w, r, settings, books, "De instellingen zijn opgeslagen.")
}

func (s *Server) resetSettings(w http.ResponseWriter, r *http.Request) {
	s.setTheme(w, "")
	books := func() error { return nil }
	if s.cfg.Contacts != nil {
		books = func() error { return s.cfg.Contacts.ResetBooks(r.Context()) }
	}
	s.storeSettings(w, r, defaultSettings(), books, "De standaardinstellingen zijn teruggezet.")
}

// storeSettings saves the settings, and then the choice of address books: that
// asks the server for its contacts, which can fail.
func (s *Server) storeSettings(w http.ResponseWriter, r *http.Request, settings appSettings, books func() error, message string) {
	if err := s.saveSettings(r.Context(), settings); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := books(); err != nil {
		slog.Error("change the address books", "error", err)
		s.setError(w, message+" Alleen het bijwerken van de contacten is niet gelukt. "+syncProblem(err, "NOTITIES_CONTACTS"))
	} else {
		s.setFlash(w, message)
	}
	redirect(w, r, "/settings")
}

// settingsFromForm reads the settings form. It returns a message for the
// user when a value is not allowed; the settings then hold what was sent,
// so the form can show it again.
func settingsFromForm(r *http.Request) (appSettings, string) {
	settings := appSettings{Home: layoutFromForm(r)}
	settings.Look = lookFrom(r.FormValue, func(l lookSetting) string { return l.Class })
	seconds, err := strconv.Atoi(strings.TrimSpace(r.FormValue("preview")))
	settings.PreviewSeconds = seconds
	if err != nil || seconds < 0 || seconds > maxPreviewSeconds {
		return settings, fmt.Sprintf("Kies voor het voorbeeld een aantal seconden van 0 tot en met %d.", maxPreviewSeconds)
	}
	return settings, ""
}

// layoutFromForm builds the home page from the row and place chosen for
// each panel. Panels with the same place keep the order of homeBlocks.
func layoutFromForm(r *http.Request) homeLayout {
	choices := blockChoicesFromForm(r)
	slices.SortStableFunc(choices, func(a, b blockChoice) int {
		return cmp.Or(cmp.Compare(a.Row, b.Row), cmp.Compare(a.Place, b.Place))
	})
	rows := make(homeLayout, homeRowCount)
	for _, choice := range choices {
		rows[choice.Row-1] = append(rows[choice.Row-1], choice.ID)
	}
	return parseHomeLayout(rows.String()) // drops the empty rows
}

// blockChoicesFromForm returns the panels that were given a row.
func blockChoicesFromForm(r *http.Request) []blockChoice {
	var choices []blockChoice
	for _, block := range homeBlocks() {
		row, _ := strconv.Atoi(r.FormValue("row-" + block.ID))
		if row < 1 || row > homeRowCount {
			continue
		}
		place, err := strconv.Atoi(strings.TrimSpace(r.FormValue("place-" + block.ID)))
		if err != nil || place < 1 {
			place = unplaced
		}
		choices = append(choices, blockChoice{block, row, place})
	}
	return choices
}
