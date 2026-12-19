package vulns

import (
	"strings"
	"testing"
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

func TestNoteSaysWhatIsNotChecked(t *testing.T) {
	text := Report{}.Markdown()
	contains(t, text, "**Geen bekende kwetsbaarheden gevonden.**", "## Wat niet gecontroleerd wordt", "--pull")
	if !strings.HasSuffix(text, notChecked) {
		t.Errorf("the note does not end with what is not checked: %q", text)
	}
}
