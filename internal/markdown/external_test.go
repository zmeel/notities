package markdown

import (
	"strings"
	"testing"
)

func TestExternalLinksOpenInNewTab(t *testing.T) {
	tests := []struct {
		name, source string
		external     bool
	}{
		{"link", "[site](https://example.nl)", true},
		{"bare address", "zie https://example.nl/pagina", true},
		{"www address", "zie www.example.nl", true},
		{"address in brackets", "<http://example.nl>", true},
		{"note in the app", "[notitie](/notes/3)", false},
		{"e-mail address", "mail info@example.nl", false},
	}
	r := NewRenderer()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { expectNewTab(t, r, tt.source, tt.external) })
	}
}

func expectNewTab(t *testing.T, r *Renderer, source string, external bool) {
	t.Helper()
	html, err := r.Render(source)
	if err != nil || strings.Contains(string(html), `target="_blank" rel="noopener noreferrer"`) != external {
		t.Errorf("Render(%q) = %q, %v; new tab: %v", source, html, err, external)
	}
}
