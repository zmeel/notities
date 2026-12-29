package vulns

import (
	"strings"
	"testing"

	"github.com/zmeel/notities/internal/markdown"
)

func TestAdviceOnlyForEcosystemsWithFindings(t *testing.T) {
	npm := Finding{Package: Package{Ecosystem: EcosystemNPM, Name: "cookie", Version: "0.6.0"}}
	text := Report{Findings: []Finding{npm}}.adviceText()
	contains(t, text, "## Wat te doen", "**npm**")
	if strings.Contains(text, "**Python**") || strings.Contains(text, "**Go**") {
		t.Errorf("advice for ecosystems without findings: %q", text)
	}
	if got := (Report{}).adviceText(); got != "" {
		t.Errorf("advice without findings = %q, want none", got)
	}
}

func TestNoteNamesWhatStandsOut(t *testing.T) {
	finding := Finding{Package: Package{App: "Move", Ecosystem: EcosystemPyPI, Name: "x", Version: "1"}}
	for want, report := range map[string]Report{
		"":                                      {Apps: []AppPackages{{App: "Move"}}},
		"**1 bekende kwetsbaarheid gevonden.**": {Findings: []Finding{finding}},
		"**1 app kon niet worden gecontroleerd.**":     {Problems: []string{"een"}},
		"**2 apps konden niet worden gecontroleerd.**": {Problems: []string{"een", "twee"}},
	} {
		text := report.Markdown()
		if markdown.HasHeading(text, "Opvallend") != (want != "") || !strings.Contains(text, want) {
			t.Errorf("want %q under Opvallend, or no such heading:\n%s", want, text)
		}
	}
}

func TestNoteSaysWhatIsNotChecked(t *testing.T) {
	text := Report{}.Markdown()
	contains(t, text, "**Geen bekende kwetsbaarheden gevonden.**", "## Wat niet gecontroleerd wordt", "--pull")
	if !strings.HasSuffix(text, notChecked) {
		t.Errorf("the note does not end with what is not checked: %q", text)
	}
}
