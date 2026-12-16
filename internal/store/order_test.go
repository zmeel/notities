package store

import (
	"context"
	"reflect"
	"testing"
)

func TestMoveTopicSwitchesToManualOrder(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	ids := createTopics(t, st, "Auto", "Fiets", "Huis")
	if err := st.MoveTopic(ctx, ids["Huis"], -1); err != nil {
		t.Fatal(err)
	}
	expectRootOrder(t, st, "Auto", "Huis", "Fiets")
	createTopics(t, st, "Boot")
	expectRootOrder(t, st, "Auto", "Huis", "Fiets", "Boot")
	if err := st.MoveTopic(ctx, ids["Auto"], -1); err != nil {
		t.Fatal(err)
	}
	expectRootOrder(t, st, "Auto", "Huis", "Fiets", "Boot")
	if err := st.SortTopicsByName(ctx, 0); err != nil {
		t.Fatal(err)
	}
	expectRootOrder(t, st, "Auto", "Boot", "Fiets", "Huis")
}

func TestMovedTopicJoinsEndOfOrderedLevel(t *testing.T) {
	ctx := context.Background()
	st := newTestStore(t)
	ids := createTopics(t, st, "Bad", "Zolder", "Keuken")
	if err := st.MoveTopic(ctx, ids["Bad"], 1); err != nil {
		t.Fatal(err)
	}
	expectRootOrder(t, st, "Keuken", "Bad", "Zolder")
	if err := st.UpdateTopic(ctx, ids["Keuken"], ids["Bad"], "Keuken", ""); err != nil {
		t.Fatal(err)
	}
	if err := st.UpdateTopic(ctx, ids["Keuken"], 0, "Keuken", ""); err != nil {
		t.Fatal(err)
	}
	expectRootOrder(t, st, "Bad", "Zolder", "Keuken")
}

func createTopics(t *testing.T, st *Store, names ...string) map[string]int64 {
	t.Helper()
	ids := map[string]int64{}
	for _, name := range names {
		id, err := st.CreateTopic(context.Background(), 0, name, "")
		if err != nil {
			t.Fatal(err)
		}
		ids[name] = id
	}
	return ids
}

func expectRootOrder(t *testing.T, st *Store, want ...string) {
	t.Helper()
	tree, err := st.Tree(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, node := range tree.Roots {
		got = append(got, node.Name)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("order = %v, want %v", got, want)
	}
}
