package web

import (
	"archive/zip"
	"bytes"
	"net/http"
	"slices"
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

func TestExportCopiesLinkedPhotos(t *testing.T) {
	app := photoApp(t)
	app.note(0, "# Reis\n![IMG_1](/photos/Reis%202023/IMG_1.HEIC)")
	body, _ := app.photoResponse("/export")
	archive, err := zip.NewReader(bytes.NewReader([]byte(body)), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, 0, len(archive.File))
	for _, file := range archive.File {
		names = append(names, file.Name)
	}
	if !slices.Contains(names, "Ongesorteerd/bijlagen/IMG_1.HEIC") {
		t.Errorf("the export holds %v, without the original photo", names)
	}
}
