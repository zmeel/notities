package linkpreview

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"
)

func TestIsPublic(t *testing.T) {
	cases := map[string]bool{
		"93.184.215.14": true, "2606:4700::1111": true,
		"127.0.0.1": false, "::1": false, "::ffff:127.0.0.1": false, "10.0.0.8": false,
		"172.17.0.1": false, "192.168.1.10": false, "169.254.169.254": false, "100.100.1.2": false,
		"0.0.0.0": false, "::": false, "fd12::1": false, "fe80::1": false, "224.0.0.1": false,
	}
	for address, want := range cases {
		if got := IsPublic(netip.MustParseAddr(address)); got != want {
			t.Errorf("IsPublic(%s) = %v, want %v", address, got, want)
		}
	}
}

func TestClientRefusesTheHomeNetwork(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("<title>NAS-beheer</title>"))
	}))
	defer server.Close()
	fetcher := Fetcher{Client: NewClient(time.Second)}
	_, err := fetcher.Page(t.Context(), server.URL)
	if !errors.Is(err, ErrNotPublic) {
		t.Errorf("fetching %s gave %v, want ErrNotPublic", server.URL, err)
	}
}

func TestClientStopsAfterAFewRedirects(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, r.URL.Path+"x", http.StatusFound)
	}))
	defer server.Close()
	client := server.Client()
	client.CheckRedirect = limitRedirects
	if _, err := (Fetcher{Client: client}).Page(t.Context(), server.URL+"/"); err == nil {
		t.Error("an endless redirect should be an error")
	}
}
