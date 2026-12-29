package web

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
)

// jsFlagScript is the one inline script, in layout.html. It marks the page
// as having JavaScript before the stylesheet applies, so nothing jumps.
const jsFlagScript = `document.documentElement.classList.add("js")`

// contentSecurityPolicy is a second line of defence should a note ever get
// a script in: the browser only runs the app's own scripts, and other sites
// cannot frame the app or receive its forms. Images may come from any
// https site, as notes imported from Memos link to them.
func contentSecurityPolicy() string {
	sum := sha256.Sum256([]byte(jsFlagScript))
	return strings.Join([]string{
		"default-src 'self'",
		"script-src 'self' 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'",
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob: https:",
		"media-src 'self' blob:",
		"object-src 'none'",
		"base-uri 'none'",
		"frame-ancestors 'none'",
		"form-action 'self'",
	}, "; ")
}

// securityHeaders adds the policy and the other protective headers to
// every answer. Handlers may replace them, as attachments do.
func securityHeaders(next http.Handler) http.Handler {
	policy := contentSecurityPolicy()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Cross-Origin-Opener-Policy", "same-origin") // a site that opens Notities cannot steer its window
		next.ServeHTTP(w, r)
	})
}
