package web

import (
	"slices"
	"strings"
)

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
		{"line_height", "leading", "Regelafstand", "de ruimte tussen de regels van alle tekst", "normal", []lookOption{
			{"compact", "Compact"}, {"normal", "Normaal"}, {"loose", "Ruim"}, {"looser", "Extra ruim"},
		}},
		{"page_width", "page", "Breedte van de pagina", "hoe breed de pagina naast het menu wordt", "full", []lookOption{
			{"full", "Volle breedte"}, {"wide", "Breed"}, {"narrow", "Smal"},
		}},
		{"note_width", "note", "Breedte van de tekst", "hoe breed de tekst van een notitie wordt", "full", []lookOption{
			{"full", "Volle breedte"}, {"wide", "Breed"}, {"reading", "Leesbreedte"},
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
