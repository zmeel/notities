package web

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

// windowColor is the colour of the title bar of the installed app:
// --color-bg of the light theme in app.css.
const windowColor = "#ffffff"

// splashColor is the background of the start screen of the installed app:
// the dark blue of the logo, which suits both the light and dark theme.
const splashColor = "#27407a"

// manifest describes the app to a browser that installs it.
type manifest struct {
	Name            string         `json:"name"`
	ShortName       string         `json:"short_name"`
	Lang            string         `json:"lang"`
	StartURL        string         `json:"start_url"`
	Scope           string         `json:"scope"`
	Display         string         `json:"display"`
	ThemeColor      string         `json:"theme_color"`
	BackgroundColor string         `json:"background_color"`
	Icons           []manifestIcon `json:"icons"`
}

type manifestIcon struct {
	Src     string `json:"src"`
	Sizes   string `json:"sizes"`
	Type    string `json:"type"`
	Purpose string `json:"purpose,omitempty"`
}

// webManifest serves /manifest.webmanifest. It is public, because browsers
// fetch it without the login cookie.
func (s *Server) webManifest(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/manifest+json")
	w.Header().Set("Cache-Control", unversionedCache)
	_ = json.NewEncoder(w).Encode(manifest{
		Name: "Notities", ShortName: "Notities", Lang: "nl",
		StartURL: "/", Scope: "/", Display: "standalone",
		ThemeColor: windowColor, BackgroundColor: splashColor,
		Icons: []manifestIcon{
			{Src: s.assetURL("icons/icon-192.png"), Sizes: "192x192", Type: "image/png"},
			{Src: s.assetURL("icons/icon-512.png"), Sizes: "512x512", Type: "image/png"},
			{Src: s.assetURL("icons/icon-maskable-512.png"), Sizes: "512x512", Type: "image/png", Purpose: "maskable"},
		},
	})
}

// serviceWorker serves /sw.js from the site root, because a service worker
// only controls pages below its own URL. The asset version goes into the
// script, so every update makes the browser install a new worker that
// refreshes its offline copy.
func (s *Server) serviceWorker(w http.ResponseWriter, _ *http.Request) {
	script, err := fs.ReadFile(s.static, "js/sw.js")
	if err != nil {
		http.Error(w, "service worker missing", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	version := fmt.Sprintf("%q", s.assetVersion)
	_, _ = w.Write([]byte(strings.Replace(string(script), `"dev"`, version, 1)))
}
