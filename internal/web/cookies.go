package web

import (
	"net/http"
	"time"
)

// cookieName adds the "__Host-" prefix when cookies go over HTTPS only.
// Browsers then refuse such a cookie from anywhere but Notities itself:
// another site on the same domain (stap.example.nl next to
// notities.example.nl) cannot plant or replace it.
func (s *Server) cookieName(name string) string {
	if s.cfg.SecureCookie {
		return "__Host-" + name
	}
	return name
}

// cookie makes a cookie of Notities: for the whole site, out of reach of
// scripts and not sent along with requests from other sites. A zero
// expiry makes it last until the browser closes; a past one removes it.
func (s *Server) cookie(name, value string, expires time.Time) *http.Cookie {
	c := &http.Cookie{
		Name:     s.cookieName(name),
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	}
	if !expires.IsZero() && expires.Before(time.Now()) {
		c.MaxAge = -1
	}
	return c
}
