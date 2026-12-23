package markdown

import "testing"

func TestWithoutTagLines(t *testing.T) {
	cases := []struct{ name, content, want string }{
		{"one tag", "Tekst\n#sam\nMeer", "Tekst\nMeer"},
		{"several tags", "#sam #huis/tuin, #auto \nTekst", "Tekst"},
		{"windows line ends", "Tekst\r\n#sam\r\nMeer", "Tekst\nMeer"},
		{"tag in a sentence", "Vraag #sam ernaar", "Vraag #sam ernaar"},
		{"tag in a list", "- #sam\n- [ ] #auto", "- #sam\n- [ ] #auto"},
		{"heading", "# Kop\n## Kop", "# Kop\n## Kop"},
		{"code", "```sh\n#geen-tag\n```\n    #ook-niet", "```sh\n#geen-tag\n```\n    #ook-niet"},
	}
	for _, c := range cases {
		if got := WithoutTagLines(c.content); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}
