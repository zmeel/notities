package web

import (
	"net/http"
	"strings"
	"time"
)

// How long a request may take to arrive, and how large a login may be.
const (
	readTimeout   = time.Minute      // any request, uploads by a logged-in user aside
	uploadTimeout = 30 * time.Minute // a large file over a slow connection
	maxLoginBody  = 4 << 10
)

// limitReadTime gives every request a minute to arrive, so a connection
// that sends its body very slowly cannot stay open for long.
func limitReadTime(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Fails only where the connection has no deadlines, as in some tests.
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(readTimeout))
		next.ServeHTTP(w, r)
	})
}

// allowSlowUpload gives a logged-in user more time to send a file. Only
// after the login check, so strangers cannot hold a connection open.
func allowSlowUpload(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
		_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(uploadTimeout))
	}
}
