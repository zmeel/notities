package web

import (
	"fmt"
	"net/http"
	"net/url"
	"testing"
)

func TestMoveTopicUpAndBack(t *testing.T) {
	app := loggedIn(t)
	app.topic(0, "Auto")
	fiets := app.topic(0, "Fiets")
	status, body := app.post(fmt.Sprintf("/topics/%d/order", fiets), url.Values{"direction": {"up"}})
	expectPage(t, status, body, http.StatusOK, "Volgorde van de onderwerpen", "Op alfabet zetten")
	expectOrder(t, app, "Fiets", "Auto")
	status, body = app.post("/topics/order", url.Values{"parent": {"0"}})
	expectPage(t, status, body, http.StatusOK, "weer op alfabet")
	expectOrder(t, app, "Auto", "Fiets")
}

func TestOrderPageOfUnknownTopic(t *testing.T) {
	app := loggedIn(t)
	status, _ := app.get("/topics/order?parent=999")
	if status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", status)
	}
}

func expectOrder(t *testing.T, app *testApp, want ...string) {
	t.Helper()
	tree, err := app.store.Tree(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range want {
		if i >= len(tree.Roots) || tree.Roots[i].Name != name {
			t.Fatalf("topic %d is not %s", i, name)
		}
	}
}
