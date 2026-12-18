package markdown

import (
	"strings"
	"testing"
)

func TestPreviewSource(t *testing.T) {
	long := strings.Repeat("woord ", 500)
	tests := []struct {
		name, title, content, want string
	}{
		{"skips the derived title", "", "Boodschappen\n\n- melk\n- brood", "- melk\n- brood"},
		{"keeps all with a title field", "Lijst", "- melk", "- melk"},
		{"wiki links become text", "X", "Zie [[Recepten|de recepten]].", "Zie de recepten."},
		{"cuts after whole lines", "X", strings.Repeat("regel\n", 40), strings.TrimSuffix(strings.Repeat("regel\n", previewLines), "\n")},
		{"cuts one very long line", "X", long, shorten(long, previewBytes)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := PreviewSource(tt.title, tt.content); got != tt.want {
				t.Errorf("PreviewSource = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRenderPreview(t *testing.T) {
	tests := []struct {
		name, source, want, notWant string
	}{
		{"tables stay tables", "|a|b|\n|-|-|\n|1|2|", "<td>1</td>", ""},
		{"links are text", "[site](https://example.nl)", `<span class="link">site</span>`, "<a "},
		{"bare addresses are text", "zie https://example.nl", `<span class="link">https://example.nl</span>`, "<a "},
		{"no images", "![foto](/files/abc)", "<p></p>", "<img"},
		{"headings are bold lines", "## Kop", `<p class="heading">Kop</p>`, "<h2"},
		{"tasks show their box", "- [x] klaar", `checked="" disabled=""`, ""},
		{"raw HTML is dropped", "[<b>x</b>](https://x.nl)", "x", "<b>"},
		{"link text is escaped", "https://x.nl/?a=1&b=2", "a=1&amp;b=2", ""},
	}
	r := NewRenderer()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) { expectPreview(t, r, tt.source, tt.want, tt.notWant) })
	}
}

func expectPreview(t *testing.T, r *Renderer, source, want, notWant string) {
	t.Helper()
	html, err := r.RenderPreview(source)
	got := string(html)
	if err != nil || !strings.Contains(got, want) || (notWant != "" && strings.Contains(got, notWant)) {
		t.Errorf("RenderPreview = %q, %v; want %q without %q", got, err, want, notWant)
	}
}
