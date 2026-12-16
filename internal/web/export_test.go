package web

import (
	"net/http"
	"strings"
	"testing"
)

func TestExportSendsZip(t *testing.T) {
	app := loggedIn(t)
	app.note(0, "Iets")
	resp, err := app.client.Get(app.url + "/export")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	disposition := resp.Header.Get("Content-Disposition")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "application/zip" ||
		!strings.Contains(disposition, `filename="notities-`) {
		t.Errorf("status %d, headers %v", resp.StatusCode, resp.Header)
	}
}
