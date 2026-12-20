package markdown

import "testing"

func TestHasHeading(t *testing.T) {
	for _, tc := range []struct {
		content string
		want    bool
	}{
		{"Bijgewerkt.\n\n## Opvallend\n\n- 1 ban", true},
		{"# Opvallend", true},
		{"### Opvallend ###\n", true},
		{"  ## Opvallend  \r", true},
		{"## Opvallend nieuws", false},
		{"##Opvallend", false},
		{"Opvallend", false},
		{"####### Opvallend", false},
		{"", false},
	} {
		if got := HasHeading(tc.content, "Opvallend"); got != tc.want {
			t.Errorf("HasHeading(%q) = %v, want %v", tc.content, got, tc.want)
		}
	}
}
