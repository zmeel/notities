package diff

import (
	"reflect"
	"testing"
)

func TestLines(t *testing.T) {
	got := Lines("a\nb\nc\nd", "a\nB\nc\nd\ne")
	want := []Line{{Kind: Same, Text: "a"}, {Kind: Removed, Text: "b"}, {Kind: Added, Text: "B"},
		{Kind: Same, Text: "c"}, {Kind: Same, Text: "d"}, {Kind: Added, Text: "e"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Lines = %+v\nwant %+v", got, want)
	}
	if added, removed := Count(got); added != 2 || removed != 1 {
		t.Errorf("Count = +%d -%d", added, removed)
	}
}

func TestLinesOfEmptyTexts(t *testing.T) {
	if got := Lines("", ""); len(got) != 0 {
		t.Errorf("Lines of empty texts = %+v", got)
	}
	if got := Lines("", "nieuw"); len(got) != 1 || got[0].Kind != Added {
		t.Errorf("Lines from nothing = %+v", got)
	}
}

func TestCompactSkipsLongUnchangedRuns(t *testing.T) {
	lines := Lines("1\n2\n3\n4\n5\n6\n7\n8", "1\n2\n3\n4\nvijf\n6\n7\n8")
	got := Compact(lines, 1)
	want := []Line{{Kind: Skipped, Count: 3}, {Kind: Same, Text: "4"}, {Kind: Removed, Text: "5"},
		{Kind: Added, Text: "vijf"}, {Kind: Same, Text: "6"}, {Kind: Skipped, Count: 2}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Compact = %+v\nwant %+v", got, want)
	}
}

func TestLineEndingsDoNotCount(t *testing.T) {
	if added, removed := Count(Lines("a\r\nb\r\n", "a\nb")); added+removed != 0 {
		t.Errorf("CRLF counted as change: +%d -%d", added, removed)
	}
}
