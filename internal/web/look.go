package web

import (
	"maps"
	"slices"
	"strings"
)

// noteLookClasses are the look settings a single note can override. A
// note that sets its own text width also gets the full page width, so
// the note alone decides how wide it is.
func noteLookClasses() []string {
	return []string{"leading", "size", "note", "images"}
}

// lookSetting is a choice about how every page looks, such as the line
// spacing. The chosen value becomes a class on <html>, named Class-value,
// and the stylesheet decides what that class does. That keeps all styling
// in the CSS and the templates free of inline styles.
type lookSetting struct {
	Key     string // name in the settings table
	Class   string // also the name of the form field
	Name    string
	About   string
	Default string
	Options []lookOption
}

// lookOption is one value a look setting can have.
type lookOption struct {
	Value, Label string
}

// lookSettings lists the look settings in the order the settings page shows them.
func lookSettings() []lookSetting {
	return []lookSetting{
		styleSetting(),
		{"line_height", "leading", "Regelafstand", "de ruimte tussen de regels van alle tekst", "normal", []lookOption{
			{"compact", "Compact"}, {"normal", "Normaal"}, {"loose", "Ruim"}, {"looser", "Extra ruim"},
		}},
		{"text_size", "size", "Tekstgrootte", "de grootte van de tekst van notities", "normal", []lookOption{
			{"small", "Klein"}, {"normal", "Normaal"}, {"large", "Groot"}, {"larger", "Extra groot"},
		}},
		{"page_width", "page", "Breedte van de pagina", "hoe breed de pagina naast het menu wordt", "full", []lookOption{
			{"full", "Volle breedte"}, {"wide", "Breed"}, {"narrow", "Smal"},
		}},
		{"note_width", "note", "Breedte van de tekst", "hoe breed de tekst van een notitie wordt", "auto", []lookOption{
			{"auto", "Past bij de stijl"}, {"full", "Volle breedte"}, {"wide", "Breed"}, {"reading", "Leesbreedte"},
		}},
		{"image_size", "images", "Grootte van foto's", "hoe groot foto's en afbeeldingen in een notitie worden", "normal", []lookOption{
			{"small", "Klein"}, {"normal", "Normaal"}, {"large", "Groot"}, {"full", "Volle breedte"},
		}},
	}
}

// has reports whether value is one of the options.
func (l lookSetting) has(value string) bool {
	return slices.ContainsFunc(l.Options, func(o lookOption) bool { return o.Value == value })
}

// look holds the chosen value of each look setting, by its Class.
type look map[string]string

// defaultLook returns the default of every look setting.
func defaultLook() look {
	chosen := look{}
	for _, setting := range lookSettings() {
		chosen[setting.Class] = setting.Default
	}
	return chosen
}

// lookFrom picks the values from saved settings or form fields, using the
// default for a value that is missing or not allowed. name gives the name
// a setting is read under.
func lookFrom(values func(name string) string, name func(lookSetting) string) look {
	chosen := look{}
	for _, setting := range lookSettings() {
		chosen[setting.Class] = setting.Default
		if value := values(name(setting)); setting.has(value) {
			chosen[setting.Class] = value
		}
	}
	return chosen
}

// classes returns the classes for <html>, such as "leading-normal page-full".
func (l look) classes() string {
	var classes []string
	for _, setting := range lookSettings() {
		if setting.Class == styleClass {
			classes = append(classes, styleClasses(l[styleClass])...)
			continue
		}
		classes = append(classes, setting.Class+"-"+l[setting.Class])
	}
	return strings.Join(classes, " ")
}

// saved returns the values to store, by their key in the settings table.
func (l look) saved() map[string]string {
	values := map[string]string{}
	for _, setting := range lookSettings() {
		values[setting.Key] = l[setting.Class]
	}
	return values
}

// label returns the label of the chosen value of a setting.
func (l look) label(setting lookSetting) string {
	for _, option := range setting.Options {
		if option.Value == l[setting.Class] {
			return option.Label
		}
	}
	return ""
}

// parseNoteLook reads the overrides of a note, such as "leading=loose
// size=large". Unknown settings and values are left out.
func parseNoteLook(text string) look {
	overrides := look{}
	for _, pair := range strings.Fields(text) {
		class, value, _ := strings.Cut(pair, "=")
		if setting, ok := noteLookSetting(class); ok && setting.has(value) {
			overrides[class] = value
		}
	}
	return overrides
}

// noteLookSetting returns the look setting with this class, if a note may
// override it.
func noteLookSetting(class string) (lookSetting, bool) {
	if !slices.Contains(noteLookClasses(), class) {
		return lookSetting{}, false
	}
	settings := lookSettings()
	i := slices.IndexFunc(settings, func(l lookSetting) bool { return l.Class == class })
	if i < 0 {
		return lookSetting{}, false
	}
	return settings[i], true
}

// noteString writes overrides in the form parseNoteLook reads, always in
// the same order, so equal overrides give equal text.
func (l look) noteString() string {
	var pairs []string
	for _, class := range noteLookClasses() {
		if value := l[class]; value != "" {
			pairs = append(pairs, class+"="+value)
		}
	}
	return strings.Join(pairs, " ")
}

// with returns the look with a note's overrides applied.
func (l look) with(overrides look) look {
	combined := maps.Clone(l)
	if combined == nil {
		combined = look{}
	}
	maps.Copy(combined, overrides)
	if overrides["note"] != "" {
		combined["page"] = "full"
	}
	return combined
}
