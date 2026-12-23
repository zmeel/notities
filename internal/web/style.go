package web

import "context"

// The styles of the whole app. The stylesheet does the work, through the
// class style-… on <html>; the server only has to know what the browser
// needs before the stylesheet is there: the fonts and the window colour.
const (
	styleClass    = "style"
	styleStandard = "standard"
	styleVeldgids = "veldgids"
)

// styleSetting is the look setting that chooses the style.
func styleSetting() lookSetting {
	return lookSetting{"style", styleClass, "Stijl", "de lettertypen, kleuren en vormen van de hele app", styleStandard,
		[]lookOption{{styleStandard, "Standaard"}, {styleVeldgids, "Veldgids"}}}
}

// Fonts returns the font files to load early: those of the text every page shows.
func (p *page) Fonts() []string {
	if p.Look[styleClass] == styleVeldgids {
		return []string{"bricolage-grotesque.woff2", "newsreader.woff2"}
	}
	return []string{"instrument-sans.woff2"}
}

// LightColor is the colour around the page in the light theme: --color-bg in app.css.
func (p *page) LightColor() string {
	if p.Look[styleClass] == styleVeldgids {
		return "#f4f1e7"
	}
	return windowColor
}

// DarkColor is the colour around the page in the dark theme: --color-bg in app.css.
func (p *page) DarkColor() string {
	if p.Look[styleClass] == styleVeldgids {
		return "#0d0d0b"
	}
	return "#111418"
}

// savedLook returns the look for pages that show without the settings,
// such as the login page. When it cannot be read they get the default.
func (s *Server) savedLook(ctx context.Context) look {
	settings, err := s.loadSettings(ctx)
	if err != nil {
		return defaultLook()
	}
	return settings.Look
}
