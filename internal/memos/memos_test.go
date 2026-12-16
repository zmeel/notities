package memos

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/store"
)

// fixture fills a Memos database: two users, a comment from the second user,
// a reference, an archived memo, attachments (an external one, one in the
// database and a local file on the comment) and a broken payload.
const fixture = `
INSERT INTO user (id, username, role, password_hash) VALUES (1, 'eigenaar', 'ADMIN', 'x'), (2, 'gast', 'USER', 'x');
INSERT INTO memo (id, uid, creator_id, created_ts, updated_ts, row_status, content, pinned, payload) VALUES
 (1, 'm1', 1, 1700000000, 1700000100, 'NORMAL', '# Tomatensoep
Met basilicum #recepten', 0, '{"tags":["recepten"],"property":{"title":"Tomatensoep"}}'),
 (2, 'm2', 1, 1700000200, 1700000200, 'NORMAL', 'Dakgoot schoonmaken #huis/klussen', 1, '{}'),
 (3, 'm3', 1, 1700000300, 1700000300, 'ARCHIVED', 'Oude notitie zonder tag', 0, '{}'),
 (4, 'm4', 2, 1700000400, 1700000400, 'NORMAL', 'Reactie: lekker!', 0, '{}'),
 (5, 'm5', 2, 1700000500, 1700000500, 'NORMAL', 'Notitie van de gast', 0, '{}'),
 (6, 'm6', 1, 1700000600, 1700000600, 'NORMAL', 'Zie de soep #recepten', 0, 'geen json');
INSERT INTO memo_relation (memo_id, related_memo_id, type) VALUES (4, 1, 'COMMENT'), (6, 1, 'REFERENCE');
INSERT INTO attachment (uid, creator_id, filename, memo_id) VALUES ('a1', 1, 'foto.jpg', 2);
INSERT INTO attachment (uid, creator_id, filename, type, memo_id, blob) VALUES ('a2', 1, 'soep.png', 'image/png', 1, X'89504E47');
INSERT INTO attachment (uid, creator_id, filename, type, memo_id, storage_type, reference)
 VALUES ('a3', 2, 'bon.pdf', 'application/pdf', 4, 'LOCAL', 'assets/1700000400_bon.pdf');
`

// newMemosFile builds a Memos v0.31.0 database file with the fixture.
func newMemosFile(t *testing.T) string {
	t.Helper()
	schema, err := os.ReadFile(filepath.Join("testdata", "memos-v0.31.0.sql"))
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "memos_prod.db")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(string(schema) + fixture); err != nil {
		t.Fatalf("build memos database: %v", err)
	}
	return path
}

func openSource(t *testing.T) *Source {
	t.Helper()
	src, err := Open(context.Background(), newMemosFile(t))
	if err != nil {
		t.Fatalf("open memos database: %v", err)
	}
	t.Cleanup(func() { _ = src.Close() })
	return src
}

func TestOpenRejectsOtherFiles(t *testing.T) {
	dir := t.TempDir()
	text := filepath.Join(dir, "notes.txt")
	_ = os.WriteFile(text, []byte("dit is geen database"), 0o600)
	empty := filepath.Join(dir, "empty.db")
	db, _ := sql.Open("sqlite", empty)
	_, _ = db.Exec(`CREATE TABLE memo (id INTEGER)`)
	_ = db.Close()
	for _, path := range []string{text, empty} {
		if _, err := Open(context.Background(), path); !errors.Is(err, ErrNotMemos) {
			t.Errorf("Open(%s) = %v, want ErrNotMemos", filepath.Base(path), err)
		}
	}
}

func TestPreview(t *testing.T) {
	preview, err := openSource(t).Preview(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := Preview{
		Creators:  []Creator{{1, "eigenaar", 4}, {2, "gast", 1}},
		CreatorID: 1, Memos: 4, Archived: 1, Comments: 1, WithAttachments: 2, Untagged: 1,
		Attachments: AttachmentCounts{InDatabase: 1, Local: 1, External: 1},
		Tags:        []store.TagCount{{Tag: "recepten", Count: 2}, {Tag: "huis/klussen", Count: 1}},
	}
	if !slices.Equal(preview.Creators, want.Creators) || !slices.Equal(preview.Tags, want.Tags) {
		t.Fatalf("got %+v, want %+v", preview, want)
	}
	preview.Creators, preview.Tags, want.Creators, want.Tags = nil, nil, nil, nil
	if !equalPreview(preview, want) {
		t.Fatalf("got %+v, want %+v", preview, want)
	}
}

func equalPreview(a, b Preview) bool {
	return a.CreatorID == b.CreatorID && a.Memos == b.Memos && a.Archived == b.Archived &&
		a.Comments == b.Comments && a.WithAttachments == b.WithAttachments && a.Untagged == b.Untagged &&
		a.Attachments == b.Attachments
}

func TestMemosMergesCommentsAndReferences(t *testing.T) {
	memos, err := openSource(t).Memos(context.Background(), 1)
	if err != nil || len(memos) != 4 {
		t.Fatalf("got %d memos, err %v", len(memos), err)
	}
	soup, reference := memos[0], memos[3]
	if !strings.Contains(soup.Content, "## Reacties") || !strings.Contains(soup.Content, "Reactie: lekker!") {
		t.Errorf("comment missing from memo: %q", soup.Content)
	}
	if !strings.HasSuffix(reference.Content, "Zie ook: [[Tomatensoep]]") {
		t.Errorf("reference missing from memo: %q", reference.Content)
	}
	if !slices.Equal(reference.Tags, []string{"recepten"}) {
		t.Errorf("tags from text with broken payload: %v", reference.Tags)
	}
}

func TestSuggestedPath(t *testing.T) {
	if got := SuggestedPath("huis/ëten/"); !slices.Equal(got, []string{"Huis", "Ëten"}) {
		t.Fatalf("got %v", got)
	}
}
