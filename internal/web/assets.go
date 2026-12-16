package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"net/http"
)

const (
	versionedCache   = "public, max-age=31536000, immutable"
	unversionedCache = "public, max-age=3600"
)

// assetVersion is a short fingerprint of all static files. It goes into
// their URLs, so a browser fetches them again after every update instead
// of combining a cached stylesheet with new pages.
func assetVersion(static fs.FS) (string, error) {
	hash := sha256.New()
	err := fs.WalkDir(static, ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		content, err := fs.ReadFile(static, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(hash, "%s\x00%d\x00", path, len(content))
		_, err = hash.Write(content)
		return err
	})
	if err != nil {
		return "", fmt.Errorf("fingerprint static files: %w", err)
	}
	return hex.EncodeToString(hash.Sum(nil))[:12], nil
}

// assetURL returns the versioned URL of a static file, such as
// "/static/css/app.css?v=3f2a…".
func (s *Server) assetURL(path string) string {
	return "/static/" + path + "?v=" + s.assetVersion
}

// staticHandler serves CSS, JavaScript and fonts. Versioned URLs never
// change content, so browsers may keep them; other requests, such as the
// fonts the stylesheet loads, are cached for an hour.
func staticHandler(static fs.FS) http.Handler {
	fileServer := http.StripPrefix("/static/", http.FileServerFS(static))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cache := unversionedCache
		if r.URL.Query().Has("v") {
			cache = versionedCache
		}
		w.Header().Set("Cache-Control", cache)
		fileServer.ServeHTTP(w, r)
	})
}
