package store

import (
	"context"
	"testing"
)

func TestMigrationAddsTodayToASavedLayout(t *testing.T) {
	for old, want := range map[string]string{"topics,recent;tasks": "today;topics,recent;tasks", "": "today"} {
		s, ctx := newTestStore(t), context.Background()
		if err := s.SaveSettings(ctx, map[string]string{"home_layout": old, "text_size": "large"}); err != nil {
			t.Fatal(err)
		}
		runMigrationFile(t, s, "0017_home_today.sql")
		if got, err := s.Settings(ctx); err != nil || got["home_layout"] != want || got["text_size"] != "large" {
			t.Errorf("%q became %v, %v", old, got, err)
		}
	}
}
