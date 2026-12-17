package web

import (
	"net/http"
	"net/url"
	"strings"
	"time"
)

// The theme is kept in a cookie instead of the settings table, so each
// device keeps its own choice: a phone in dark mode, a laptop in light.
// Without the cookie the page follows the setting of the device.
const (
	themeCookie = "notities_theme"
	themeLight  = "light"
	themeDark   = "dark"
	themeMaxAge = 400 * 24 * time.Hour // the longest browsers keep a cookie
)

// themeChoices lists the themes the settings page offers; "" follows the device.
func themeChoices() []lookOption {
	return []lookOption{{"", "Zoals het apparaat"}, {themeLight, "Licht"}, {themeDark, "Donker"}}
}

func isTheme(value string) bool {
	return value == themeLight || value == themeDark
}

// themeFrom returns the theme chosen on this device, or "".
func themeFrom(r *http.Request) string {
	cookie, err := r.Cookie(themeCookie)
	if err != nil || !isTheme(cookie.Value) {
		return ""
	}
	return cookie.Value
}

// setTheme remembers the theme on this device. Anything else than light
// or dark removes the choice, so the device decides again.
func (s *Server) setTheme(w http.ResponseWriter, theme string) {
	cookie := &http.Cookie{
		Name: themeCookie, Value: theme, Path: "/", MaxAge: int(themeMaxAge.Seconds()),
		HttpOnly: true, Secure: s.cfg.SecureCookie, SameSite: http.SameSiteLaxMode,
	}
	if !isTheme(theme) {
		cookie.Value, cookie.MaxAge = "", -1
	}
	http.SetCookie(w, cookie)
}

// switchTheme handles the light/dark button in the top bar and goes back
// to the page it was pressed on.
func (s *Server) switchTheme(w http.ResponseWriter, r *http.Request) {
	s.setTheme(w, r.FormValue("theme"))
	redirect(w, r, backTo(r))
}

// backTo returns the path of the page the form was sent from. Only the
// path and query of the Referer are used, so it never leaves the app.
func backTo(r *http.Request) string {
	referer, err := url.Parse(r.Referer())
	// "//host" and "/\host" would lead to another site.
	if err != nil || !strings.HasPrefix(referer.Path, "/") || strings.HasPrefix(referer.Path, "//") ||
		strings.HasPrefix(referer.Path, "/\\") {
		return "/"
	}
	back := url.URL{Path: referer.Path, RawQuery: referer.RawQuery}
	return back.String()
}
