package web

import (
	"cmp"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/zmeel/notities/internal/calendar"
	"github.com/zmeel/notities/internal/dav"
	"github.com/zmeel/notities/internal/ical"
	"github.com/zmeel/notities/internal/store"
)

// settingLastCalendar is the calendar the last new appointment went to: the
// next one probably belongs there too.
const settingLastCalendar = "calendar_last"

func (s *Server) eventRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /events/new", s.withCalendar(s.newEvent))
	mux.HandleFunc("POST /events", s.withCalendar(s.createEvent))
	mux.HandleFunc("GET /events/{id}", s.withCalendar(s.editEvent))
	mux.HandleFunc("POST /events/{id}", s.withCalendar(s.updateEvent))
	mux.HandleFunc("POST /events/{id}/delete", s.withCalendar(s.deleteEvent))
	mux.HandleFunc("GET /events/changes", s.withCalendar(s.calendarChanges))
	mux.HandleFunc("POST /events/changes/{id}/restore", s.withCalendar(s.restoreEvent))
}

// withCalendar answers "not found" when there is no server with calendars.
func (s *Server) withCalendar(handler http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.Calendar == nil {
			s.fail(w, r, store.ErrNotFound)
			return
		}
		handler(w, r)
	}
}

// eventForm is the page to change an appointment, or to make one: then it
// has no id.
type eventForm struct {
	ID          int64
	Fingerprint string // of the appointment the form was made from
	Form        ical.Form
	UID         string           // of a new appointment, so sending the form twice makes one
	Calendars   []store.Calendar // to choose from, for a new appointment
	Calendar    store.Calendar
	Problem     string
	First       string       // the address of the appointment this form made before
	Typed       []eventField // what was filled in when someone else was first

	path trail
}

func (f eventForm) crumbs() trail { return f.path }

// Action is where the form is sent.
func (f eventForm) Action() string {
	if f.ID == 0 {
		return "/events"
	}
	return eventURL(f.ID)
}

// Back is the day of the appointment in its month.
func (f eventForm) Back() string { return dayURL(f.Form) }

func eventURL(id int64) string { return fmt.Sprintf("/events/%d", id) }

func dayURL(form ical.Form) string {
	day, ok := form.Start(time.Local)
	if !ok {
		return "/calendar"
	}
	return monthURL(calendar.MonthOf(day)) + "#" + dayID(day)
}

// readEventForm reads what was filled in.
func readEventForm(r *http.Request) ical.Form {
	return ical.Form{Title: r.FormValue("title"), Place: r.FormValue("place"), Description: r.FormValue("description"),
		AllDay: r.FormValue("allday") != "", StartDay: r.FormValue("start-day"), StartTime: r.FormValue("start-time"),
		EndDay: r.FormValue("end-day"), EndTime: r.FormValue("end-time")}
}

// newEvent shows an empty form for the day in the URL, or for today.
func (s *Server) newEvent(w http.ResponseWriter, r *http.Request) {
	const day, clock = "2006-01-02", "15:04"
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), now.Hour()+1, 0, 0, 0, time.Local)
	if chosen, err := time.ParseInLocation(day, r.FormValue("day"), time.Local); err == nil && !chosen.Equal(startOfDay(now)) {
		start = time.Date(chosen.Year(), chosen.Month(), chosen.Day(), 10, 0, 0, 0, time.Local)
	}
	settings, err := s.store.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	end := start.Add(time.Hour)
	form := ical.Form{StartDay: start.Format(day), StartTime: start.Format(clock), EndDay: end.Format(day), EndTime: end.Format(clock)}
	s.showEventForm(w, r, eventForm{UID: dav.NewUID(), Form: form, Calendar: store.Calendar{Href: settings[settingLastCalendar]}})
}

// showEventForm shows the form, with the calendars for a new appointment.
func (s *Server) showEventForm(w http.ResponseWriter, r *http.Request, form eventForm) {
	tree, err := s.store.Tree(r.Context())
	title, topicID := "Afspraak bewerken", s.cfg.Calendar.Status().TopicID
	if err == nil && form.ID == 0 {
		title = "Nieuwe afspraak"
		form.Calendars, err = s.store.Calendars(r.Context())
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	form.path = topicCrumbs(tree, topicID)
	if day, ok := form.Form.Start(time.Local); ok {
		month := calendar.MonthOf(day)
		form.path = form.path.then(upLink{monthURL(month), month.Title()})
	}
	s.renderInTopic(w, r, "event_form", title, topicID, form)
}

func (s *Server) createEvent(w http.ResponseWriter, r *http.Request) {
	page := eventForm{UID: r.FormValue("uid"), Form: readEventForm(r), Calendar: store.Calendar{Href: r.FormValue("calendar")}}
	id, err := s.cfg.Calendar.Create(r.Context(), page.Calendar.Href, page.UID, page.Form)
	if errors.Is(err, calendar.ErrExists) {
		// Probably one more, made by going back to the form. A new uid makes
		// that possible, after asking.
		page.UID, page.First = dav.NewUID(), eventURL(id)
	}
	if err != nil {
		page.Problem = eventProblem(err)
		s.showEventForm(w, r, page)
		return
	}
	if err := s.store.SaveSettings(r.Context(), map[string]string{settingLastCalendar: page.Calendar.Href}); err != nil {
		slog.Warn("remember the last calendar", "error", err)
	}
	s.setFlash(w, "De afspraak staat nu ook in Synology.")
	redirect(w, r, dayURL(page.Form))
}

// loadEventForm reads the appointment with this id into a form. When that
// fails it has already answered the request and returns false.
func (s *Server) loadEventForm(w http.ResponseWriter, r *http.Request, id int64) (eventForm, bool) {
	event, err := s.store.Event(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return eventForm{}, false
	}
	form, err := ical.NewReader(time.Local).FormOf(event.ICS)
	if err != nil {
		s.setError(w, eventProblem(err))
		redirect(w, r, monthURL(calendar.MonthOf(event.First)))
		return eventForm{}, false
	}
	return eventForm{ID: id, Fingerprint: calendar.Fingerprint(event.ICS), Form: form, Calendar: event.Calendar}, true
}

func (s *Server) editEvent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if page, ok := s.loadEventForm(w, r, id); ok {
		s.showEventForm(w, r, page)
	}
}

func (s *Server) updateEvent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, ok := s.loadEventForm(w, r, id)
	if !ok {
		return
	}
	page.Form, page.Fingerprint = readEventForm(r), r.FormValue("fingerprint")
	s.saveEvent(w, r, page)
}

func (s *Server) saveEvent(w http.ResponseWriter, r *http.Request, page eventForm) {
	err := s.cfg.Calendar.Save(r.Context(), page.ID, page.Fingerprint, page.Form)
	switch {
	case errors.Is(err, dav.ErrChanged):
		s.showNewerEvent(w, r, page.ID, page.Form, err)
	case err != nil:
		page.Problem = eventProblem(err)
		s.showEventForm(w, r, page)
	default:
		s.setFlash(w, "Opgeslagen in Synology.")
		redirect(w, r, dayURL(page.Form))
	}
}

// showNewerEvent shows the form with the details that were saved first, next
// to what was filled in now, and why that was not saved.
func (s *Server) showNewerEvent(w http.ResponseWriter, r *http.Request, id int64, typed ical.Form, reason error) {
	page, ok := s.loadEventForm(w, r, id)
	if !ok {
		return
	}
	page.Problem, page.Typed = eventProblem(reason), eventFields(typed)
	s.showEventForm(w, r, page)
}

func (s *Server) deleteEvent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	event, err := s.store.Event(r.Context(), id)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.flashDeleted(w, s.cfg.Calendar.Delete(r.Context(), id, r.FormValue("fingerprint")))
	redirect(w, r, monthURL(calendar.MonthOf(event.First)))
}

// flashDeleted says on the next page whether an appointment was deleted.
func (s *Server) flashDeleted(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, dav.ErrChanged):
		s.setError(w, "Er is niets verwijderd: deze afspraak is intussen ergens anders gewijzigd. Hieronder staat de nieuwste versie.")
	case err != nil:
		s.setError(w, eventProblem(err))
	default:
		s.setFlash(w, "De afspraak is verwijderd uit Synology. Terugzetten kan bij Eerdere wijzigingen.")
	}
}

// eventField is one line of an appointment, to show and not to change.
type eventField struct{ Label, Value string }

func eventFields(form ical.Form) []eventField {
	all := []eventField{{"Naam", form.Title}, {"Wanneer", formMoment(form)}, {"Plaats", form.Place}, {"Omschrijving", form.Description}}
	var filled []eventField
	for _, field := range all {
		if strings.TrimSpace(field.Value) != "" {
			filled = append(filled, field)
		}
	}
	return filled
}

// formMoment says when an appointment is, such as "ma 28 december 2026,
// 10:00 – 10:30".
func formMoment(form ical.Form) string {
	start, startTime := longDay(form.StartDay), form.StartTime
	end, endTime := longDay(cmp.Or(form.EndDay, form.StartDay)), form.EndTime
	if form.AllDay {
		startTime, endTime = "hele dag", ""
	}
	if start != end {
		endTime = strings.TrimSuffix(end+", "+endTime, ", ")
	}
	if endTime == "" || endTime == startTime {
		return start + ", " + startTime
	}
	return start + ", " + startTime + " – " + endTime
}

func longDay(typed string) string {
	day, ok := ical.Form{StartDay: typed}.Start(time.Local)
	if !ok {
		return typed
	}
	return fmt.Sprintf("%s %s %d", dayName(day), longMonths[day.Month()-1], day.Year())
}

// changesPage is the page with how appointments were before Notities
// changed or deleted them.
type changesPage struct {
	Changes []eventChange

	path trail
}

func (p changesPage) crumbs() trail { return p.path }

type eventChange struct {
	store.EventVersion
	Fields []eventField
}

func (s *Server) calendarChanges(w http.ResponseWriter, r *http.Request) {
	versions, err := s.store.EventVersions(r.Context())
	tree, treeErr := s.store.Tree(r.Context())
	if err = errors.Join(err, treeErr); err != nil {
		s.fail(w, r, err)
		return
	}
	topicID, reader := s.cfg.Calendar.Status().TopicID, ical.NewReader(time.Local)
	page := changesPage{path: topicCrumbs(tree, topicID)}
	for _, version := range versions {
		form, err := reader.FormOf(version.ICS)
		if err != nil {
			slog.Warn("read an earlier version of an appointment", "id", version.ID, "error", err)
		}
		page.Changes = append(page.Changes, eventChange{version, eventFields(form)})
	}
	s.renderInTopic(w, r, "calendar_changes", "Eerdere wijzigingen", topicID, page)
}

func (s *Server) restoreEvent(w http.ResponseWriter, r *http.Request) {
	versionID, err := pathID(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	id, err := s.cfg.Calendar.Restore(r.Context(), versionID)
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, err)
		return
	}
	if err != nil {
		s.setError(w, eventProblem(err))
		redirect(w, r, "/events/changes")
		return
	}
	s.setFlash(w, "De afspraak is teruggezet in Synology.")
	redirect(w, r, eventURL(id))
}

// eventProblem explains why a change did not reach the server, and logs what
// is not just a form to correct.
func eventProblem(err error) string {
	switch {
	case errors.Is(err, ical.ErrNoTitle):
		return "Vul een naam in."
	case errors.Is(err, ical.ErrTime):
		return "Vul bij het begin en het einde een datum en een tijd in."
	case errors.Is(err, ical.ErrOrder):
		return "Het einde is eerder dan het begin."
	case errors.Is(err, ical.ErrRepeats):
		return "Een herhalende afspraak wijzig je in Synology Calendar of op je telefoon."
	case errors.Is(err, ical.ErrGuests):
		return "Een afspraak met genodigden wijzig je in Synology Calendar of op je telefoon."
	}
	slog.Warn("change an appointment on the server", "error", err)
	return calendarServerProblem(err)
}

func calendarServerProblem(err error) string {
	switch {
	case errors.Is(err, calendar.ErrExists):
		return "Met dit formulier heb je al een afspraak gemaakt. Wil je er nog een maken, klik dan nog een keer op Opslaan."
	case errors.Is(err, calendar.ErrNotCopied):
		return "De wijziging staat in Synology, maar Notities kon die niet overnemen. Klik bij Kalender op Nu bijwerken."
	case errors.Is(err, dav.ErrChanged):
		return "Er is niets opgeslagen: deze afspraak is intussen ergens anders gewijzigd. Hieronder staan de nieuwste gegevens."
	case errors.Is(err, dav.ErrGone):
		return "Deze afspraak staat niet meer in Synology."
	case errors.Is(err, dav.ErrReadOnly):
		return "Synology laat deze gebruiker de kalender alleen lezen. Er is niets gewijzigd."
	}
	return "Opslaan is niet gelukt. " + syncProblem(err, "NOTITIES_CALENDAR")
}
