package store

import (
	"context"
	"testing"
)

func TestSettingsAreSavedAndReplaced(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	if got, err := st.Settings(ctx); err != nil || len(got) != 0 {
		t.Fatalf("settings of a new store = %v, %v", got, err)
	}
	_ = st.SaveSettings(ctx, map[string]string{"a": "1", "b": "2"})
	if err := st.SaveSettings(ctx, map[string]string{"a": "3"}); err != nil {
		t.Fatal(err)
	}
	got, _ := st.Settings(ctx)
	if got["a"] != "3" || got["b"] != "2" {
		t.Errorf("settings = %v, want a=3 and b=2", got)
	}
}
