package fail2ban

import (
	"fmt"
	"strings"
	"time"
)

// dateTime is how the note writes a moment: day-month-year and time.
const dateTime = "02-01-2006 om 15:04"

// Markdown is the text of the note.
func (s Summary) Markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "Bijgewerkt op %s, over de bans sinds %s. Deze notitie wordt elke dag "+
		"opnieuw geschreven; eerdere dagen staan in de geschiedenis.\n", s.To.Format(dateTime), s.From.Format(dateTime))
	if len(s.Alerts) > 0 {
		b.WriteString("\n## Opvallend\n\n")
		for _, alert := range s.Alerts {
			b.WriteString("- " + alert + "\n")
		}
	}
	s.writeJails(&b)
	s.writeAddresses(&b)
	s.writeTrend(&b)
	return b.String()
}

func (s Summary) writeJails(b *strings.Builder) {
	b.WriteString("\n## Per jail\n\n| Jail | Nieuwe bans | Nu geblokkeerd |\n|---|--:|--:|\n")
	bans, banned := 0, 0
	for _, j := range s.Jails {
		fmt.Fprintf(b, "| %s | %d | %d |\n", j.Jail, j.Bans, j.Banned)
		bans, banned = bans+j.Bans, banned+j.Banned
	}
	fmt.Fprintf(b, "| **Totaal** | **%d** | **%d** |\n", bans, banned)
}

func (s Summary) writeAddresses(b *strings.Builder) {
	b.WriteString("\n## Meest actieve adressen\n\n")
	if len(s.Addresses) == 0 {
		b.WriteString("Geen nieuwe bans.\n")
		return
	}
	b.WriteString("| Adres | Jail | Bans | Totaal geband | Laatst |\n|---|---|--:|--:|---|\n")
	for _, a := range s.Addresses {
		fmt.Fprintf(b, "| %s | %s | %d | %d | %s |\n", a.IP, a.Jail, a.Bans, a.Total, s.moment(a.Last))
	}
	if s.Others > 0 {
		fmt.Fprintf(b, "\nEn nog %d andere adressen.\n", s.Others)
	}
	b.WriteString("\n*Totaal geband* is hoe vaak Fail2Ban het adres al geband heeft, volgens zijn eigen telling.\n")
}

// moment writes a time of today without its date.
func (s Summary) moment(t time.Time) string {
	if t.Format(time.DateOnly) == s.To.Format(time.DateOnly) {
		return t.Format("15:04")
	}
	return t.Format("02-01 15:04")
}

func (s Summary) writeTrend(b *strings.Builder) {
	b.WriteString("\n## Bans per dag\n\n")
	var days, counts strings.Builder
	for _, d := range s.Days {
		day, _ := time.Parse(time.DateOnly, d.Day)
		days.WriteString(" " + day.Format("02-01") + " |")
		fmt.Fprintf(&counts, " %d |", d.Bans)
	}
	fmt.Fprintf(b, "|%s\n|%s\n|%s\n", days.String(), strings.Repeat("--:|", len(s.Days)), counts.String())
}
