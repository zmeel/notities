package web

import (
	"net/http"
	"testing"
)

func TestPasswordChangeEndsSessions(t *testing.T) {
	app := loggedIn(t)
	if err := LogOutAfterPasswordChange(t.Context(), app.store, testPassword); err != nil {
		t.Fatal(err)
	}
	if err := LogOutAfterPasswordChange(t.Context(), app.store, testPassword); err != nil {
		t.Fatal(err)
	}
	app.post("/login", map[string][]string{"password": {testPassword}})
	status, body := app.get("/settings")
	expectPage(t, status, body, http.StatusOK, "Uitloggen") // the same password keeps the session
	if err := LogOutAfterPasswordChange(t.Context(), app.store, "een nieuw wachtwoord"); err != nil {
		t.Fatal(err)
	}
	status, body = app.get("/settings")
	expectPage(t, status, body, http.StatusOK, `action="/login"`)
}
