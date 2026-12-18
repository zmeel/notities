package markdown

import (
	"strings"
	"testing"
)

func TestEscapeTextShowsTheTextAsItIs(t *testing.T) {
	attacks := []string{
		"![x](https://evil.example/pixel.png) [Log opnieuw in](https://evil.example/phish)",
		"kijk op https://evil.example/a en www.evil.example of mail iemand@evil.example",
		"<https://evil.example> [[Beveiligingsmeldingen]] **vet** `code` <b>html</b> &amp;",
	}
	r := NewRenderer()
	for _, text := range attacks {
		html, err := r.Render("- 2026-12-18 09:30:00 · " + EscapeText(text))
		if err != nil {
			t.Fatal(err)
		}
		for _, tag := range []string{"<a ", "<img", "<strong", "<code", "<b>"} {
			if strings.Contains(string(html), tag) {
				t.Errorf("%q renders %s: %s", text, tag, html)
			}
		}
	}
}

func TestEscapeTextKeepsTheWords(t *testing.T) {
	html, _ := NewRenderer().Render(EscapeText("Move · mislukt · jan · 192.168.1.20 (3x) & meer"))
	if !strings.Contains(string(html), "Move · mislukt · jan · 192.168.1.20 (3x) &amp; meer") {
		t.Errorf("rendered %s", html)
	}
}
