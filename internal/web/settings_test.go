package web

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestParseHomeLayoutSkipsUnknownAndRepeated(t *testing.T) {
	layout := parseHomeLayout("topics,nope,topics;;recent")
	if got := layout.String(); got != "topics;recent" {
		t.Errorf("layout = %q, want %q", got, "topics;recent")
	}
	if row, place := layout.position("recent"); row != 2 || place != 1 {
		t.Errorf("position of recent = %d, %d; want 2, 1", row, place)
	}
	if layout.Has("image") {
		t.Error("a panel that is not in the layout is shown")
	}
}

func TestSettingsChangeHomePage(t *testing.T) {
	app := loggedIn(t)
	id := app.note(0, "# Uitgelicht\nIets om uit te lichten, **lang** genoeg.")
	_ = app.store.SetPinned(t.Context(), id, true)
	form := url.Values{"preview": {"5"},
		"row-featured": {"1"}, "place-featured": {"2"},
		"row-about": {"1"}, "place-about": {"1"},
		"row-tasks": {"3"}}
	status, body := app.post("/settings", form)
	expectPage(t, status, body, http.StatusOK, "De instellingen zijn opgeslagen.", `value="5"`)
	_, body = app.get("/")
	expectInOrder(t, body, "<h2>Over je notities", "<h2>Uitgelicht", `class="markdown note-preview"`, "<strong>lang</strong>")
	if strings.Contains(body, "<h2>Onderwerpen") {
		t.Error("a hidden panel is shown")
	}
	_, body = app.get("/notes/new")
	expectPage(t, http.StatusOK, body, http.StatusOK, `data-preview-delay="5000"`)
}

func TestSettingsRefuseWrongPreviewTime(t *testing.T) {
	app := loggedIn(t)
	status, body := app.post("/settings", url.Values{"preview": {"120"}, "row-about": {"2"}})
	expectPage(t, status, body, http.StatusOK, `class="error"`, "van 0 tot en met 60")
	if saved, _ := app.store.Settings(t.Context()); len(saved) != 0 {
		t.Errorf("settings were saved after an error: %v", saved)
	}
}

func TestResetSettings(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Iets")
	app.post("/settings", url.Values{"preview": {"0"}})
	status, body := app.post("/settings/reset", nil)
	expectPage(t, status, body, http.StatusOK, "standaardinstellingen zijn teruggezet", `value="3"`)
	_, body = app.get("/")
	expectPage(t, http.StatusOK, body, http.StatusOK, "<h2>Over je notities")
}

func TestLookSettingsBecomeClassesOnEveryPage(t *testing.T) {
	app := loggedIn(t)
	_, body := app.get("/settings")
	expectPage(t, http.StatusOK, body, http.StatusOK, `class="style-standard leading-normal size-normal page-full note-auto images-normal"`)
	form := url.Values{"preview": {"3"}, "leading": {"loose"}, "page": {"narrow"}, "note": {"bogus"}}
	status, body := app.post("/settings", form)
	expectPage(t, status, body, http.StatusOK, `class="style-standard leading-loose size-normal page-narrow note-auto images-normal"`,
		`value="loose" checked`)
	_, body = app.get("/notes/new")
	expectPage(t, http.StatusOK, body, http.StatusOK, `class="style-standard leading-loose size-normal page-narrow note-auto images-normal"`)
}

func TestLookFromUsesDefaultForMissingValues(t *testing.T) {
	values := map[string]string{"line_height": "compact", "page_width": "huge"}
	got := lookFrom(func(key string) string { return values[key] }, func(l lookSetting) string { return l.Key })
	if classes := got.classes(); classes != "style-standard leading-compact size-normal page-full note-auto images-normal" {
		t.Errorf("classes = %q", classes)
	}
}

func TestParseNoteLookKeepsOnlyKnownOverrides(t *testing.T) {
	got := parseNoteLook("note=wide size=huge page=narrow leading=loose junk")
	if text := got.noteString(); text != "leading=loose note=wide" {
		t.Errorf("overrides = %q", text)
	}
	combined := defaultLook().with(got)
	if classes := combined.classes(); classes != "style-standard leading-loose size-normal page-full note-wide images-normal" {
		t.Errorf("classes = %q", classes)
	}
}
