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
	b.WriteString(r.overview())
	for _, app := range r.Apps {
		r.writeApp(&b, app)
	}
	if len(r.Problems) > 0 {
		b.WriteString("\n## Kon niet worden gecontroleerd\n\n")
		for _, problem := range r.Problems {
			b.WriteString("- " + problem + "\n")
		}
	}
	b.WriteString(r.adviceText())
	b.WriteString(notChecked)
	return b.String()
}

// notChecked names what the check cannot see, so the gap shows in the note
// itself: the runtimes and the images the apps run on.
const notChecked = "\n## Wat niet gecontroleerd wordt\n\n" +
	"De Docker-images van de apps: hun Python- of Node-versie en de Linux-pakketten in de " +
	"images. Die blijven bij door de apps elke week opnieuw te bouwen " +
	"met `--pull` (zie \"Elke week opnieuw bouwen\" in de README van Notities).\n"

// overview is the top of the note. When there is something to do it has a
// heading, which gives the note its label on the home page.
func (r Report) overview() string {
	text := r.summary()
	if n := len(r.Problems); n > 0 {
		text += fmt.Sprintf("\n**%s niet worden gecontroleerd.** Waarom staat onderaan.\n", countWord(n, "app kon", "apps konden"))
	}
	if len(r.Findings)+len(r.Problems) == 0 {
		return text
	}
	return "## Opvallend\n\n" + text
}

// summary counts the findings and lists, per package, what to update to.
func (r Report) summary() string {
	if len(r.Findings) == 0 {
		return "**Geen bekende kwetsbaarheden gevonden.**\n"
	}
	text := fmt.Sprintf("**%s gevonden.** Bijwerken lost ze op:\n\n", countFindings(len(r.Findings)))
	for _, app := range r.Apps {
		for _, group := range groupByPackage(r.findingsOf(app.App)) {
			text += fmt.Sprintf("- %s: %s (%s)\n", app.App, group.upgrade(), countFindings(len(group.Findings)))
		}
	}
	return text
}

func (r Report) writeApp(b *strings.Builder, app AppPackages) {
	fmt.Fprintf(b, "\n## %s\n\n%s %s gecontroleerd.\n", app.App, app.Note, countWord(len(app.Packages), "pakket", "pakketten"))
	groups := groupByPackage(r.findingsOf(app.App))
	if len(groups) == 0 {
		b.WriteString("\nNiets gevonden.\n")
	}
	for _, group := range groups {
		fmt.Fprintf(b, "\n### %s\n\n", group.title())
		for _, f := range group.Findings {
			b.WriteString(findingLine(f))
		}
	}
	if len(app.Unchecked) > 0 {
		fmt.Fprintf(b, "\nZonder versie, dus niet gecontroleerd: %s.\n", strings.Join(app.Unchecked, ", "))
	}
}

func countFindings(n int) string {
	return countWord(n, "bekende kwetsbaarheid", "bekende kwetsbaarheden")
}

func countWord(n int, one, more string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, more)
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
		return severityRank(a.Severity) - severityRank(b.Severity)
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

// findingLine is one item in the list: how bad, a link to the full
// description, the version that fixes it, and a summary below it.
func findingLine(f Finding) string {
	parts := []string{}
	if rank := severityRank(f.Severity); rank < len(severityLabels) {
		parts = append(parts, "**"+severityLabels[rank].Label+"**")
	}
	link := fmt.Sprintf("[%s](https://osv.dev/vulnerability/%s)", f.ID, f.ID)
	if cve := cveOf(f); cve != "" {
		link += " (" + cve + ")"
	}
	parts = append(parts, link)
	if len(f.Fixed) > 0 {
		parts = append(parts, "opgelost in "+strings.Join(f.Fixed, " of "))
	}
	line := "- " + strings.Join(parts, " · ") + "\n"
	if f.Summary != "" {
		line += "  " + f.Summary + "\n"
	}
	return line
}

func cveOf(f Finding) string {
	for _, alias := range f.Aliases {
		if strings.HasPrefix(alias, "CVE-") {
			return alias
		}
	}
	return ""
}

// advice says what to do about a finding, per ecosystem.
var advice = []struct{ Ecosystem, Text string }{
	{EcosystemGo, "- **Go**: bouw opnieuw met de nieuwste Go-versie: `sudo docker compose build --pull && sudo docker compose up -d`. Gaat het om een pakket, werk dan ook go.mod bij.\n"},
	{EcosystemPyPI, "- **Python**: werk de lockfile bij (bij Move: `sudo scripts/lock_requirements.sh`), bouw de app opnieuw en commit `requirements.lock`. Zonder lockfile: verhoog de minimumversie in pyproject.toml.\n"},
	{EcosystemNPM, "- **npm**: `npm update <pakket>` of `npm audit fix` (een nieuwe hoofdversie, zoals 2 → 3, vraagt `npm install <pakket>@latest` en vaak aanpassingen in de code), de nieuwe package-lock.json committen en de app opnieuw bouwen.\n"},
}

// adviceText is the advice for the kinds of packages with findings.
func (r Report) adviceText() string {
	text := ""
	for _, a := range advice {
		if slices.ContainsFunc(r.Findings, func(f Finding) bool { return f.Package.Ecosystem == a.Ecosystem }) {
			text += a.Text
		}
	}
	if text == "" {
		return ""
	}
	return "\n## Wat te doen\n\n" + text
}

// dutchMonths are the month names for the time of the check.
var dutchMonths = [...]string{"januari", "februari", "maart", "april", "mei", "juni", "juli",
	"augustus", "september", "oktober", "november", "december"}

// CheckedLine is the first paragraph of the note: when it was last checked.
func CheckedLine(t time.Time) string {
	return fmt.Sprintf("Laatst gecontroleerd op %d %s %d om %s. Deze notitie wordt elke dag "+
		"bijgewerkt; eigen aantekeningen gaan daarbij verloren.",
		t.Day(), dutchMonths[t.Month()-1], t.Year(), t.Format("15:04"))
}
