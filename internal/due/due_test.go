package due

import (
	"testing"
	"time"
)

// today is a Saturday.
var today = time.Date(2026, time.December, 26, 17, 30, 0, 0, time.Local)

func checkFix(t *testing.T, tests map[string]string) {
	t.Helper()
	for text, want := range tests {
		if got := Fix(text, today); got != want {
			t.Errorf("Fix(%q) = %q, want %q", text, got, want)
		}
	}
}

func TestFixWords(t *testing.T) {
	checkFix(t, map[string]string{
		"Zaden bestellen @15 maart": "Zaden bestellen @15-03-2027",
		"@Morgen bellen":            "@27-12-2026 bellen",
		"Bellen @vandaag.":          "Bellen @26-12-2026.",
		"Bellen (@overmorgen)":      "Bellen (@28-12-2026)",
		"Bellen @zaterdag":          "Bellen @02-01-2027",
		"Bellen @zo":                "Bellen @27-12-2026",
		"Bellen @26 dec":            "Bellen @26-12-2026",
		"Bellen @24 december":       "Bellen @24-12-2027",
		"Bellen @1 mrt 2028":        "Bellen @01-03-2028",
		"Bellen @29 februari":       "Bellen @29-02-2028",
	})
}

func TestFixNumbers(t *testing.T) {
	checkFix(t, map[string]string{
		"Bellen @15-3":       "Bellen @15-03-2027",
		"Bellen @15/3/27":    "Bellen @15-03-2027",
		"Bellen @2027-03-15": "Bellen @15-03-2027",
		"Bellen @1-1-2020":   "Bellen @01-01-2020",
	})
}

func TestFixOnlyTheFirstDay(t *testing.T) {
	checkFix(t, map[string]string{
		"Mail @piet over de reis @morgen":   "Mail @piet over de reis @27-12-2026",
		"Bellen @15-03-2027 en niet @do":    "Bellen @15-03-2027 en niet @do",
		"Twee keer: @morgen of @overmorgen": "Twee keer: @27-12-2026 of @overmorgen",
	})
}

func TestFixLeavesOtherText(t *testing.T) {
	for _, text := range []string{"", "@", "Geen datum", "Mail piet@morgen.nl", "Kijk op @morgen.nl", "@15 euro", "@31 februari",
		"@31-2-2027", "@15-13", "@15-3-2", "@0-0", "@99999-1", "@15 maartse buien", "Typ `@morgen` in de tekst", "Typ `x @morgen`", "@morgen_vroeg"} {
		if got := Fix(text, today); got != text {
			t.Errorf("Fix(%q) = %q", text, got)
		}
	}
}

func TestCut(t *testing.T) {
	text, day := Cut("Zaden @15-03-2027 bestellen")
	if text != "Zaden  bestellen" || day.Format(time.DateOnly) != "2027-03-15" {
		t.Errorf("Cut: %q, %v", text, day)
	}
	for _, text := range []string{"Zaden @15 maart", "Zaden @31-02-2027", "Zaden 15-03-2027"} {
		if rest, day := Cut(text); rest != text || !day.IsZero() {
			t.Errorf("Cut(%q): %q, %v", text, rest, day)
		}
	}
}

func TestLabel(t *testing.T) {
	for day, want := range map[string]string{
		"2026-12-26": "vandaag", "2026-12-27": "morgen", "2026-12-30": "wo 30 december", "2027-01-02": "za 2 januari",
		"2027-01-03": "3 januari", "2027-03-15": "15 maart", "2027-12-24": "24 december 2027", "2026-12-25": "gisteren",
		"2026-12-24": "24 december", "2025-03-01": "1 maart 2025",
	} {
		date, err := time.ParseInLocation(time.DateOnly, day, time.Local)
		if got := Label(date, today); err != nil || got != want {
			t.Errorf("Label(%s) = %q, want %q", day, got, want)
		}
	}
}
