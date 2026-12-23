package markdown

import (
	"slices"
	"testing"
)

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

func TestReadTags(t *testing.T) {
	tags, bad := ReadTags(" #lekker, snel  Lekker #eten/oven ")
	if bad != "" || !slices.Equal(tags, []string{"lekker", "snel", "eten/oven"}) {
		t.Errorf("ReadTags = %v, %q", tags, bad)
	}
	for _, word := range []string{"mac&cheese", "#", "a#b"} {
		if _, bad := ReadTags("goed " + word); bad != word {
			t.Errorf("ReadTags(%q): bad = %q", word, bad)
		}
	}
}
