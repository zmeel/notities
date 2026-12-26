package markdown

import (
	"slices"
	"strings"
	"testing"
)

func TestRenderDropsRawHTMLAndDangerousLinks(t *testing.T) {
	html, err := NewRenderer().Render("Hallo <script>alert(1)</script> [klik](javascript:alert(1))")
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script", "javascript:"} {
		if strings.Contains(string(html), bad) {
			t.Errorf("output contains %q: %s", bad, html)
		}
	}
}

func TestRenderTasksTablesAndLineBreaks(t *testing.T) {
	source := "regel een\nregel twee\n\n- [x] klaar\n- [ ] nog doen\n\n| a | b |\n|---|---|\n| 1 | 2 |"
	html, _ := NewRenderer().Render(source)
	for _, want := range []string{"<br", `type="checkbox"`, "<table>"} {
		if !strings.Contains(string(html), want) {
			t.Errorf("output lacks %q: %s", want, html)
		}
	}
	if got := strings.Count(string(html), `type="checkbox"`); got != 2 {
		t.Errorf("got %d checkboxes, want 2", got)
	}
}

func TestDisplayTitle(t *testing.T) {
	tests := []struct{ title, content, want string }{
		{"Eigen titel", "# Kop", "Eigen titel"},
		{"", "# Verbouwing **badkamer**\nTekst", "Verbouwing badkamer"},
		{"", "\n\n#recepten Tomatensoep met [[Basilicum]]", "Tomatensoep met Basilicum"},
		{"", "- [ ] Paspoort\n- [ ] Tickets", "Paspoort"},
		{"", "```\ncode\n```\nNa de code", "Na de code"},
		{"", strings.Repeat("woord ", 30), strings.Repeat("woord ", 13) + "w…"}, // 80 characters
		{"", "  ", ""},
	}
	for _, tt := range tests {
		if got := DisplayTitle(tt.title, tt.content); got != tt.want {
			t.Errorf("DisplayTitle(%q, %q) = %q, want %q", tt.title, tt.content, got, tt.want)
		}
	}
}

func TestSummary(t *testing.T) {
	if got := Summary("", "# Titel\nEerste regel\n\n- item"); got != "Eerste regel · item" {
		t.Errorf("summary without title: %q", got)
	}
	if got := Summary("Titel", "Eerste regel"); got != "Eerste regel" {
		t.Errorf("summary with title: %q", got)
	}
}

func TestExcerptJoinsSentencesWithSpaces(t *testing.T) {
	got := Excerpt("Titel", "## Planning\nSlopen in week 9.\nTegelen daarna.\n- [ ] bellen", 100)
	if want := "Planning · Slopen in week 9. Tegelen daarna. bellen"; got != want {
		t.Errorf("excerpt = %q, want %q", got, want)
	}
	if got := Excerpt("Titel", "Een lange zin die ergens moet stoppen", 10); len([]rune(got)) > 10 {
		t.Errorf("excerpt %q is longer than 10 characters", got)
	}
}

func TestTags(t *testing.T) {
	content := "#recepten Soep #huis/tuin en #recepten\n# Kop\nzie pagina#anker `#code`\n```\n#ookcode\n```\n(#tussen) #eind/"
	want := []string{"recepten", "huis/tuin", "tussen", "eind"}
	if got := Tags(content); !slices.Equal(got, want) {
		t.Errorf("Tags() = %v, want %v", got, want)
	}
}

func TestToggleTask(t *testing.T) {
	content := "- [ ] een\n```\n- [ ] in code\n```\n> 1. [x] twee\n- [ ]geen taak"
	got, err := ToggleTask(content, 1)
	if err != nil || !strings.Contains(got, "> 1. [ ] twee") {
		t.Fatalf("toggle second task: %q, %v", got, err)
	}
	got, _ = ToggleTask(got, 0)
	if !strings.HasPrefix(got, "- [x] een") || !strings.Contains(got, "- [ ] in code") {
		t.Fatalf("toggle first task: %q", got)
	}
	if _, err := ToggleTask(content, 2); err != ErrNoSuchTask {
		t.Fatalf("got %v for a missing task", err)
	}
}

func TestTitleAndBody(t *testing.T) {
	long := strings.Repeat("woord ", 20)
	cases := []struct{ title, content, wantTitle, wantBody string }{
		{"Eigen titel", "# Kop\ntekst", "Eigen titel", "# Kop\ntekst"},
		{"", "# Dakgoot\nIn mei", "Dakgoot", "In mei"},
		{"", "\nBandenspanning #fiets\n4 bar", "Bandenspanning", "4 bar"},
		{"", "- [ ] melk\n- [ ] brood", "melk", "- [ ] melk\n- [ ] brood"},
		{"", "> citaat", "citaat", "> citaat"},
		{"", "Polis\nIn de map\n\n#sam #auto/polis", "Polis", "In de map\n"},
		{"Polis", "#sam\nVraag #sam ernaar", "Polis", "Vraag #sam ernaar"},
		{"", long, "woord woord woord woord woord woord woord woord woord woord woord woord woord w…", long},
		{"", "", "", ""},
	}
	for _, c := range cases {
		title, body := TitleAndBody(c.title, c.content)
		if title != c.wantTitle || body != c.wantBody {
			t.Errorf("TitleAndBody(%q, %q) = %q, %q", c.title, c.content, title, body)
		}
	}
}

func TestOpenTasks(t *testing.T) {
	content := "- [x] klaar\n- [ ] **melk** halen\n```\n- [ ] code\n```\n1. [ ] brood\n- [ ]geen taak"
	want := []Task{{Index: 1, Text: "melk halen"}, {Index: 2, Text: "brood"}}
	if got := OpenTasks(content); !slices.Equal(got, want) {
		t.Errorf("OpenTasks = %+v, want %+v", got, want)
	}
}

func TestWikiLinks(t *testing.T) {
	content := "Zie [[Tuin]] en [[ huis  Plan |het plan]].\n`[[code]]`\n```\n[[blok]]\n```"
	if got := LinkTargets(content); !slices.Equal(got, []string{"tuin", "huis plan"}) {
		t.Errorf("LinkTargets = %q", got)
	}
	got := ResolveWikiLinks(content, map[string]int64{"tuin": 7}, 3)
	want := "Zie [Tuin](/notes/7) en [het plan](/notes/new?title=huis+Plan&topic=3 \"Bestaat nog niet\").\n" +
		"`[[code]]`\n```\n[[blok]]\n```"
	if got != want {
		t.Errorf("ResolveWikiLinks =\n%q\nwant\n%q", got, want)
	}
}

func TestWikiLinkLabelIsEscaped(t *testing.T) {
	got := ResolveWikiLinks("[[a*b]]", map[string]int64{"a*b": 1}, 0)
	if got != `[a\*b](/notes/1)` {
		t.Errorf("got %q", got)
	}
}

func TestPlainTextOfTables(t *testing.T) {
	tests := []struct{ line, want string }{
		{"|Naam|Platform|", "Naam · Platform"},
		{"| **Ledger** | [Mac mini](https://example.nl) |", "Ledger · Mac mini"},
		{"|---|:---:|--:|", ""},
		{"---|---", ""},
		{"---", ""},
		{"| a \\| b | [[Recepten|soep]] |", "a | b · soep"},
		{"|leeg||cel|", "leeg · cel"},
		{"Tekst met een | streep", "Tekst met een | streep"},
	}
	for _, tt := range tests {
		if got := PlainText(tt.line); got != tt.want {
			t.Errorf("PlainText(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestSummaryOfTable(t *testing.T) {
	content := "Mining\n|Naam|Platform|\n|---|---|\n|Ledger|Mac mini|"
	if got := Summary("", content); got != "Naam · Platform · Ledger · Mac mini" {
		t.Errorf("Summary = %q", got)
	}
}
