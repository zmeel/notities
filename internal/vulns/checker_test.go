package vulns

import (
	"context"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zmeel/notities/internal/store"
)

// testChecker checks Notities (Go 1.26.0) and move, on a clock the test sets.
type testChecker struct {
	Checker
	t    *testing.T
	db   *store.Store
	fake *fakeServices
	now  time.Time
}

func newTestChecker(t *testing.T) *testChecker {
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	fake, server := newFakeServices(t)
	fake.token = "token"
	fake.files["/repos/zmeel/move/contents/pyproject.toml"] = testPyproject
	tc := &testChecker{t: t, db: db, fake: fake, now: time.Date(2026, 12, 18, 6, 0, 0, 0, time.Local)}
	tc.Checker = Checker{
		Store:   db,
		GitHub:  GitHub{HTTP: http.DefaultClient, BaseURL: server.URL, Token: "token"},
		OSV:     OSV{HTTP: http.DefaultClient, BaseURL: server.URL},
		Sources: []Source{{Repo: "zmeel/move", Path: "pyproject.toml"}, {Repo: "zmeel/gone", Path: "go.mod"}},
		Self:    AppPackages{App: SelfName, Packages: []Package{{App: SelfName, Ecosystem: EcosystemGo, Name: "stdlib", Version: "1.26.0"}}},
		Now:     func() time.Time { return tc.now },
	}
	return tc
}

// note returns the report note and how many old versions it has.
func (tc *testChecker) note() (store.Note, int) {
	tc.t.Helper()
	settings, _ := tc.db.Settings(context.Background())
	id, _ := strconv.ParseInt(settings[settingNote], 10, 64)
	note, err := tc.db.Note(context.Background(), id)
	if err != nil {
		tc.t.Fatal(err)
	}
	versions, _ := tc.db.Versions(context.Background(), id)
	return note, len(versions)
}

func (tc *testChecker) checkOn(day int) {
	tc.t.Helper()
	tc.now = time.Date(2026, 12, day, 6, 0, 0, 0, time.Local)
	if err := tc.CheckToday(context.Background()); err != nil {
		tc.t.Fatal(err)
	}
}

func TestCheckerWritesAndTagsTheNote(t *testing.T) {
	tc := newTestChecker(t)
	tc.fake.addVuln(EcosystemGo, "stdlib", "1.26.0", "GO-2026-0001", "CVE-2026-0001", "", "1.26.2")
	tc.fake.addVuln(EcosystemPyPI, "psycopg", "3.2", "GHSA-bbbb", "CVE-2026-0002", "CRITICAL", "3.2.4")
	tc.checkOn(18)
	note, _ := tc.note()
	if note.Title != NoteTitle || note.Pinned || !slices.Contains(note.Tags, store.SecurityTag) {
		t.Errorf("note %q pinned=%v tags=%v, want %q with the security tag, not pinned", note.Title, note.Pinned, note.Tags, NoteTitle)
	}
	contains(t, note.Content, "Laatst gecontroleerd op 18 december 2026 om 06:00",
		"**2 bekende kwetsbaarheden gevonden.** Bijwerken lost ze op:",
		"- Notities: `stdlib` 1.26.0 → 1.26.2 of nieuwer (1 bekende kwetsbaarheid)",
		"- move: `psycopg` 3.2 → 3.2.4 of nieuwer", "## Notities", "## move", "### `stdlib` 1.26.0",
		"- [GO-2026-0001](https://osv.dev/vulnerability/GO-2026-0001) (CVE-2026-0001) · opgelost in 1.26.2",
		"- **Kritiek** · [GHSA-bbbb]", "Probleem in psycopg",
		"Zonder versie, dus niet gecontroleerd: unpinned.", "## Kon niet worden gecontroleerd",
		"gone (zmeel/gone/go.mod): niet gevonden", "## Wat te doen", "\n#beveiliging\n")
}

func TestCheckerChecksOncePerDay(t *testing.T) {
	tc := newTestChecker(t)
	tc.fake.addVuln(EcosystemGo, "stdlib", "1.26.0", "GO-2026-0001", "CVE-2026-0001", "", "1.26.2")
	tc.checkOn(18)
	tc.fake.addVuln(EcosystemPyPI, "jinja2", "3.1", "GHSA-later", "CVE-2026-9", "LOW", "3.1.9")
	tc.checkOn(18) // same day: no new check
	note, versions := tc.note()
	if versions != 0 || strings.Contains(note.Content, "GHSA-later") {
		t.Errorf("after one check: %d versions\n%s", versions, note.Content)
	}
}

func TestCheckerChecksAgainWhenTheAppsChange(t *testing.T) {
	tc := newTestChecker(t)
	tc.checkOn(18)
	tc.fake.files["/repos/zmeel/nieuw/contents/pyproject.toml"] = testPyproject
	tc.Sources = append(tc.Sources, Source{Repo: "zmeel/nieuw", Path: "pyproject.toml"})
	tc.checkOn(18) // same day, one more app
	note, _ := tc.note()
	contains(t, note.Content, "## move", "## nieuw")
}

func TestCheckerOnlyChangesTheTimeOfAnUnchangedReport(t *testing.T) {
	tc := newTestChecker(t)
	tc.fake.addVuln(EcosystemGo, "stdlib", "1.26.0", "GO-2026-0001", "CVE-2026-0001", "", "1.26.2")
	tc.checkOn(18)
	tc.checkOn(19) // same findings: no version
	note, versions := tc.note()
	contains(t, note.Content, "19 december 2026")
	if versions != 0 || !note.UpdatedAt.Equal(note.CreatedAt) {
		t.Errorf("unchanged report: %d versions, changed at %v", versions, note.UpdatedAt)
	}
	tc.fake.clear()
	tc.checkOn(20) // all fixed
	note, _ = tc.note()
	contains(t, note.Content, "**Geen bekende kwetsbaarheden gevonden.**")
}

func TestCheckerKeepsTheNoteWhenOSVIsDown(t *testing.T) {
	tc := newTestChecker(t)
	tc.checkOn(18)
	tc.fake.fail = true
	tc.now = tc.now.AddDate(0, 0, 1)
	if err := tc.CheckToday(context.Background()); err == nil {
		t.Fatal("want an error when OSV.dev is down")
	}
	note, _ := tc.note()
	contains(t, note.Content, "18 december 2026")
	settings, _ := tc.db.Settings(context.Background())
	if settings[settingDay] != "2026-12-18" {
		t.Errorf("checked on %q; a failed check should be tried again", settings[settingDay])
	}
}

func TestCheckerMakesTheNoteAgainWhenDeleted(t *testing.T) {
	tc := newTestChecker(t)
	tc.checkOn(18)
	first, _ := tc.note()
	if err := tc.db.DeleteNote(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}
	tc.checkOn(19)
	second, _ := tc.note() // fails when there is no note
	contains(t, second.Content, "19 december 2026")
}
