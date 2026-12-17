package vulns

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Report is the outcome of one check.
type Report struct {
	Apps     []AppPackages
	Findings []Finding
	Problems []string // apps that could not be checked, and why
}

// severityLabels are the severities in Dutch, from worst to mildest.
var severityLabels = []struct{ Severity, Label string }{
	{"CRITICAL", "Kritiek"}, {"HIGH", "Hoog"}, {"MODERATE", "Middel"}, {"MEDIUM", "Middel"}, {"LOW", "Laag"},
}

// Markdown is the text of the note, apart from the line with the time of
// the check: it only changes when the findings change.
func (r Report) Markdown() string {
	var b strings.Builder
	b.WriteString(r.summary() + "\n")
	for _, app := range r.Apps {
		r.writeApp(&b, app)
	}
	if len(r.Problems) > 0 {
		b.WriteString("\n## Kon niet worden gecontroleerd\n\n")
		for _, problem := range r.Problems {
			b.WriteString("- " + problem + "\n")
		}
	}
	b.WriteString(adviceText)
	return b.String()
}

func (r Report) summary() string {
	switch len(r.Findings) {
	case 0:
		return "**Geen bekende kwetsbaarheden gevonden.**"
	case 1:
		return "**1 bekende kwetsbaarheid gevonden.**"
	}
	return fmt.Sprintf("**%d bekende kwetsbaarheden gevonden.**", len(r.Findings))
}

func (r Report) writeApp(b *strings.Builder, app AppPackages) {
	fmt.Fprintf(b, "\n## %s\n\n%s %s gecontroleerd.\n\n", app.App, app.Note, countPackages(len(app.Packages)))
	findings := r.findingsOf(app.App)
	if len(findings) == 0 {
		b.WriteString("Niets gevonden.\n")
	}
	for _, f := range findings {
		b.WriteString(findingLine(f))
	}
	if len(app.Unchecked) > 0 {
		fmt.Fprintf(b, "\nZonder versie, dus niet gecontroleerd: %s.\n", strings.Join(app.Unchecked, ", "))
	}
}

func countPackages(n int) string {
	if n == 1 {
		return "1 pakket"
	}
	return fmt.Sprintf("%d pakketten", n)
}

// findingsOf returns the findings of one app, the worst first.
func (r Report) findingsOf(app string) []Finding {
	var found []Finding
	for _, f := range r.Findings {
		if f.Package.App == app {
			found = append(found, f)
		}
	}
	slices.SortStableFunc(found, func(a, b Finding) int {
		if rank := severityRank(a.Severity) - severityRank(b.Severity); rank != 0 {
			return rank
		}
		return strings.Compare(a.Package.Name, b.Package.Name)
	})
	return found
}

func severityRank(severity string) int {
	for i, s := range severityLabels {
		if s.Severity == severity {
			return i
		}
	}
	return len(severityLabels)
}

// findingLine is one item in the list: how bad, which package, the fix and
// a link to the full description, with the summary below it.
func findingLine(f Finding) string {
	line := "- " + strings.Join(findingParts(f), " · ") + "\n"
	if f.Summary != "" {
		line += "  " + f.Summary + "\n"
	}
	return line
}

func findingParts(f Finding) []string {
	parts := []string{}
	if rank := severityRank(f.Severity); rank < len(severityLabels) {
		parts = append(parts, "**"+severityLabels[rank].Label+"**")
	}
	parts = append(parts, fmt.Sprintf("`%s` %s", f.Package.Name, f.Package.Version))
	if f.Package.Dev {
		parts = append(parts, "ontwikkelpakket")
	}
	if len(f.Fixed) > 0 {
		parts = append(parts, "opgelost in "+strings.Join(f.Fixed, " of "))
	}
	link := fmt.Sprintf("[%s](https://osv.dev/vulnerability/%s)", f.ID, f.ID)
	if cve := cveOf(f); cve != "" {
		link += " (" + cve + ")"
	}
	return append(parts, link)
}

func cveOf(f Finding) string {
	for _, alias := range f.Aliases {
		if strings.HasPrefix(alias, "CVE-") {
			return alias
		}
	}
	return ""
}

// adviceText says what to do about a finding, per kind of app.
const adviceText = `
## Wat te doen

- **Go (Notities)**: bouw opnieuw met de nieuwste Go-versie: ` + "`sudo docker compose build --pull && sudo docker compose up -d`" + `. Gaat het om een pakket, werk dan ook go.mod bij.
- **Python (pyproject.toml)**: verhoog de minimumversie van het pakket naar de versie waarin het is opgelost, en bouw de app opnieuw. Draait er al een nieuwere versie, dan verdwijnt de melding zodra de minimumversie is verhoogd.
- **npm (package-lock.json)**: ` + "`npm update <pakket>`" + ` of ` + "`npm audit fix`" + `, de nieuwe package-lock.json committen en de app opnieuw bouwen.
`

// dutchMonths are the month names for the time of the check.
var dutchMonths = [...]string{"januari", "februari", "maart", "april", "mei", "juni", "juli",
	"augustus", "september", "oktober", "november", "december"}

// CheckedLine is the first paragraph of the note: when it was last checked.
func CheckedLine(t time.Time) string {
	return fmt.Sprintf("Laatst gecontroleerd op %d %s %d om %s. Deze notitie wordt elke dag "+
		"bijgewerkt; eigen aantekeningen gaan daarbij verloren.",
		t.Day(), dutchMonths[t.Month()-1], t.Year(), t.Format("15:04"))
}
