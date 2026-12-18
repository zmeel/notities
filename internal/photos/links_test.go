package photos

import (
	"slices"
	"testing"
)

func TestURLAndMarkdown(t *testing.T) {
	p := "Kungsleden 2023/Weekend (oud).png"
	if got := URL(p); got != "/photos/Kungsleden%202023/Weekend%20%28oud%29.png" {
		t.Errorf("URL = %q", got)
	}
	if got := Markdown(p); got != "![Weekend (oud)](/photos/Kungsleden%202023/Weekend%20%28oud%29.png)" {
		t.Errorf("Markdown = %q", got)
	}
	if got, ok := PathOf(URL(p) + "?size=M"); !ok || got != p {
		t.Errorf("PathOf = %q, %v", got, ok)
	}
}

func TestLinks(t *testing.T) {
	content := "![a](/photos/Reis/a.jpg)\n[b](/photos/Reis/b.HEIC) ![a](/photos/Reis/a.jpg)\n" +
		"![x](/photos/../etc/passwd) ![y](/photos/Reis/c.txt) ![z](/files/1/z.jpg)"
	if got := Links(content); !slices.Equal(got, []string{"Reis/a.jpg", "Reis/b.HEIC"}) {
		t.Errorf("Links = %q", got)
	}
	replaced := ReplaceLinks(content, func(p string) string {
		if p == "Reis/a.jpg" {
			return "bijlagen/a.jpg"
		}
		return ""
	})
	want := "![a](bijlagen/a.jpg)\n[b](/photos/Reis/b.HEIC) ![a](bijlagen/a.jpg)\n" +
		"![x](/photos/../etc/passwd) ![y](/photos/Reis/c.txt) ![z](/files/1/z.jpg)"
	if replaced != want {
		t.Errorf("ReplaceLinks = %q", replaced)
	}
}
