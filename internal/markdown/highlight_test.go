package markdown

import (
	"strings"
	"testing"
	"time"
)

// span is the HTML Highlight writes for text with a class.
func span(class, text string) string {
	return `<span class="hl-` + class + `">` + text + "</span>"
}

// highlightCase is code in a language and the HTML Highlight should make.
type highlightCase struct{ language, code, want string }

func highlightCases() []highlightCase {
	return []highlightCase{
		{"go", "x := 42 // answer", "x := " + span("number", "42") + " " + span("comment", "// answer")},
		{"Go", `return "a\"b"`, span("keyword", "return") + " " + span("string", `&#34;a\&#34;b&#34;`)},
		{"golang", "/* a\nb */x", span("comment", "/* a\nb */") + "x"},
		{"python", `"""doc"""` + "\nNone", span("string", "&#34;&#34;&#34;doc&#34;&#34;&#34;") + "\n" + span("keyword", "None")},
		{"sh", "echo a#b # c", "echo a#b " + span("comment", "# c")},
		{"bash", "echo don't", "echo don&#39;t"},
		{"sh", `X="$1" docker-compose`, `X=` + span("string", "&#34;$1&#34;") + " docker-compose"},
		{"yaml", "- name: on\non: yes", "- " + span("key", "name") + ": " + span("keyword", "on") + "\n" + span("key", "on") + ": " + span("keyword", "yes")},
		{"yml", "image: lscr.io/fail2ban:1.2", span("key", "image") + ": lscr.io/fail2ban:" + span("number", "1.2")},
		{"json", `{"a": "b", "n": 1.5}`, "{" + span("key", "&#34;a&#34;") + ": " + span("string", "&#34;b&#34;") + ", " + span("key", "&#34;n&#34;") + ": " + span("number", "1.5") + "}"},
		{"sql", "SELECT 1 -- x", span("keyword", "SELECT") + " " + span("number", "1") + " " + span("comment", "-- x")},
		{"js", "a<b && x2", "a&lt;b &amp;&amp; x2"},
	}
}

func TestHighlight(t *testing.T) {
	for _, tc := range highlightCases() {
		got, ok := Highlight(tc.language, tc.code)
		if !ok || got != tc.want {
			t.Errorf("Highlight(%q, %q) =\n%s\nwant\n%s", tc.language, tc.code, got, tc.want)
		}
	}
}

func TestHighlightUnknownLanguage(t *testing.T) {
	if _, ok := Highlight("cobol", "MOVE A TO B"); ok {
		t.Error("an unknown language should not be highlighted")
	}
}

func TestHighlightKeepsEveryCharacter(t *testing.T) {
	code := "s := `raw\nstring` + \"open\n x := 'é' /* never closed"
	got, _ := Highlight("go", code)
	text := strings.NewReplacer(`<span class="hl-string">`, "", `<span class="hl-comment">`, "",
		`<span class="hl-keyword">`, "", "</span>", "", "&#34;", `"`, "&#39;", "'").Replace(got)
	if text != code {
		t.Errorf("text changed:\n%s\nwant\n%s", text, code)
	}
}

func TestRenderColoursCodeBlocks(t *testing.T) {
	got, err := NewRenderer().Render("```sh\nls # list\n```\n\n```\nplain # text\n```")
	if err != nil {
		t.Fatal(err)
	}
	coloured := `<pre><code class="language-sh">ls ` + span("comment", "# list") + "\n</code></pre>"
	if !strings.Contains(string(got), coloured) || !strings.Contains(string(got), "<pre><code>plain # text\n</code></pre>") {
		t.Errorf("code blocks = %s", got)
	}
}

// Every word used to look back to the start of its line, so a block of one
// long line took seconds.
func TestHighlightLongLineIsFast(t *testing.T) {
	for language, part := range map[string]string{"json": `{"name":true,"n":12},`, "yaml": "a: b - c: ", "sh": `echo "x" # `} {
		code := strings.Repeat(part, 500_000/len(part))
		start := time.Now()
		Highlight(language, code)
		if took := time.Since(start); took > time.Second {
			t.Errorf("%s: 500 kB on one line took %v", language, took)
		}
	}
}
