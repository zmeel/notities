package linkpreview

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

const testPage = `<!doctype html><html><head>
<title>Fallback &amp; title</title>
<meta property="og:title" content="Zo maak je focaccia">
<meta name='description' content='Luchtig  brood
 met rozemarijn &eacute;n zout.'>
<meta content="/img/focaccia.jpg" property="og:image">
</head><body>...</body></html>`

func TestParseReadsOpenGraphTags(t *testing.T) {
	base, _ := url.Parse("https://www.example.com/recepten/focaccia")
	got := Parse([]byte(testPage), base)
	want := Preview{Title: "Zo maak je focaccia", Description: "Luchtig brood met rozemarijn én zout.",
		Site: "example.com", ImageURL: "https://www.example.com/img/focaccia.jpg"}
	if got != want {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestParseFallsBackToTitleTagAndReadsLatin1(t *testing.T) {
	base, _ := url.Parse("https://oud.example.org/")
	page := []byte("<title>Caf\xe9 de Paris</title><meta property=\"og:image\" content=\"javascript:alert(1)\">")
	got := Parse(page, base)
	if got.Title != "Café de Paris" || got.ImageURL != "" || got.Site != "oud.example.org" {
		t.Errorf("got %+v", got)
	}
}

func TestFetcher(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n" + "rest of the image")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/page":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(testPage))
		case "/img/focaccia.jpg":
			_, _ = w.Write(png)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	fetcher := Fetcher{Client: server.Client()}
	expectFetches(t, fetcher, server.URL)
}

func expectFetches(t *testing.T, fetcher Fetcher, base string) {
	t.Helper()
	preview, err := fetcher.Page(t.Context(), base+"/page")
	if err != nil || preview.ImageURL != base+"/img/focaccia.jpg" {
		t.Fatalf("Page = %+v, %v", preview, err)
	}
	if data, mimeType, err := fetcher.Image(t.Context(), preview.ImageURL); err != nil || mimeType != "image/png" || len(data) == 0 {
		t.Errorf("Image = %d bytes, %q, %v", len(data), mimeType, err)
	}
	if _, _, err := fetcher.Image(t.Context(), base+"/page"); !errors.Is(err, ErrNoImage) {
		t.Errorf("a page counts as an image: %v", err)
	}
	if _, err := fetcher.Page(t.Context(), base+"/missing"); err == nil {
		t.Error("a missing page gives no error")
	}
}
