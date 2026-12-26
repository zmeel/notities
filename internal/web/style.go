package web

import "context"

// The styles of the whole app. The stylesheet does the work, through the
// class style-… on <html>; the server only has to know what the browser
// needs before the stylesheet is there: the fonts and the window colour.
const (
	styleClass    = "style"
	styleStandard = "standard"
	styleVeldgids = "veldgids"
	styleVeldglas = "veldglas"
	styleLiquid   = "liquid"

	// glassClass goes with the styles that share the layout of panes of glass.
	glassClass = "glass"
)

// styleSetting is the look setting that chooses the style.
func styleSetting() lookSetting {
	return lookSetting{"style", styleClass, "Stijl", "de lettertypen, kleuren en vormen van de hele app", styleStandard,
		[]lookOption{{styleStandard, "Standaard"}, {styleVeldgids, "Veldgids"}, {styleVeldglas, "Veldglas"}, {styleLiquid, "Liquid Glass"}}}
}

// styleLook is what the browser needs to know about a style early.
type styleLook struct {
	Fonts       []string // the files with the text every page shows
	Light, Dark string   // the colour around the page, as in app.css
}

// styleLookOf returns it for a style: the colour is --color-bg, but behind
// the glass --map in Veldglas and --surface in Liquid Glass.
func styleLookOf(style string) styleLook {
	standard := []string{"instrument-sans.woff2"}
	field := []string{"bricolage-grotesque.woff2", "newsreader.woff2"}
	switch style {
	case styleVeldgids:
		return styleLook{field, "#f4f1e7", "#0d0d0b"}
	case styleVeldglas:
		return styleLook{field, "#fcf9f1", "#11120e"}
	case styleLiquid:
		return styleLook{standard, "#e4eef6", "#0b1220"}
	}
	return styleLook{standard, windowColor, "#111418"}
}

// styleClasses returns the classes for a style. Veldglas comes on top of
// Veldgids, so it needs both.
func styleClasses(style string) []string {
	switch style {
	case styleVeldglas:
		return []string{styleClass + "-" + styleVeldgids, glassClass, styleClass + "-" + styleVeldglas}
	case styleLiquid:
		return []string{glassClass, styleClass + "-" + styleLiquid}
	}
	return []string{styleClass + "-" + style}
}

// Fonts returns the font files to load early.
func (p *page) Fonts() []string { return styleLookOf(p.Look[styleClass]).Fonts }

// LightColor is the colour around the page in the light theme.
func (p *page) LightColor() string { return styleLookOf(p.Look[styleClass]).Light }

// DarkColor is the colour around the page in the dark theme.
func (p *page) DarkColor() string { return styleLookOf(p.Look[styleClass]).Dark }

// savedLook returns the look for pages that show without the settings,
// such as the login page. When it cannot be read they get the default.
func (s *Server) savedLook(ctx context.Context) look {
	settings, err := s.loadSettings(ctx)
	if err != nil {
		return defaultLook()
	}
	return settings.Look
}
