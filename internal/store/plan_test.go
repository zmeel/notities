package store

import (
	"context"
	"strings"
	"testing"
)

// TestListsUseTheirIndex guards the indexes that only work when a query has
// the same condition, letter for letter.
func TestListsUseTheirIndex(t *testing.T) {
	s := newTestStore(t)
	const active = `SELECT ` + noteColumns + ` FROM notes WHERE archived = 0 AND `
	const newest = ` ORDER BY updated_at DESC, id DESC`
	for index, query := range map[string]string{
		"notes_recent":      active + written + newest + ` LIMIT 6`,
		"notes_pinned":      active + `pinned = 1` + newest,
		"notes_open_tasks":  active + `instr(content, '[ ]') > 0` + newest,
		"notes_with_photos": active + `instr(content, '](/photos/') > 0` + newest,
		"notes_source":      `SELECT id FROM notes WHERE source = 'a' AND source_id = 'b' AND source <> ''`,
	} {
		if plan := queryPlan(t, s, query); !strings.Contains(plan, index+" ") {
			t.Errorf("%s is not used:\n%s", index, plan)
		}
	}
}

func queryPlan(t *testing.T, s *Store, query string) string {
	t.Helper()
	rows, err := s.db.QueryContext(context.Background(), `EXPLAIN QUERY PLAN `+query)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		plan.WriteString(detail + " \n")
	}
	return plan.String()
}

func TestSearchPutsTitlesFirst(t *testing.T) {
	s := newTestStore(t)
	mustNote(t, s, 0, "Een\n"+strings.Repeat("andere woorden ", 30)+"kraan")
	title := mustNote(t, s, 0, "Kraan\n"+strings.Repeat("andere woorden ", 30))
	mustNote(t, s, 0, "Twee\n"+strings.Repeat("andere woorden ", 30)+"kraan")
	results, err := s.Search(t.Context(), "kr", 0)
	if err != nil || len(results) != 3 || results[0].ID != title {
		t.Errorf("results %+v, %v; want note %d first of three", results, err, title)
	}
}
