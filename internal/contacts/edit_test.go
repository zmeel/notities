package contacts

import (
	"errors"
	"strings"
	"testing"
)

func formOf(t *testing.T, data string) Form {
	t.Helper()
	form, err := FormOf(data)
	if err != nil {
		t.Fatal(err)
	}
	return form
}

// edited changes the form of a card and returns the lines that differ, as
// "-old" and "+new".
func edited(t *testing.T, data string, change func(*Form)) string {
	t.Helper()
	form := formOf(t, data)
	change(&form)
	result, err := Edit(data, form)
	if err != nil {
		t.Fatal(err)
	}
	return difference(unfold(data), unfold(result))
}

func difference(before, after []string) string {
	var lines []string
	for _, line := range before {
		if !contains(after, line) {
			lines = append(lines, "-"+line)
		}
	}
	for _, line := range after {
		if !contains(before, line) {
			lines = append(lines, "+"+line)
		}
	}
	return strings.Join(lines, "\n")
}

func contains(lines []string, line string) bool {
	return strings.Contains("\n"+strings.Join(lines, "\n")+"\n", "\n"+line+"\n")
}

// apple is a card as an iPhone writes it, with things Notities does not know.
const apple = "BEGIN:VCARD\r\nVERSION:3.0\r\nPRODID:-//Apple Inc.//iOS//EN\r\nN:Berg;Tom;Jan,Piet;Dr.;\r\nFN:Dr. Tom Jan Piet Berg\r\n" +
	"ORG:Fictief\\; Zn;Afdeling 2\r\nitem1.TEL;type=pref:010 1\r\nitem1.X-ABLabel:Balie\r\nTEL;type=CELL;type=VOICE;type=pref:06 1\r\n" +
	"item2.ADR;type=HOME:Postbus 9;;Straat 1\\nBus 2;Dorp;Regio;1234 AB;Nederland\r\nitem2.X-ABADR:nl\r\n" +
	"X-SOCIALPROFILE;type=x:https://example.org/t\r\nPHOTO;ENCODING=b:AAAA\r\n BBBB\r\nEND:VCARD\r\n"

func TestEditWithoutChangesChangesNothing(t *testing.T) {
	for _, data := range []string{sanne, apple} {
		got, err := Edit(data, formOf(t, data))
		if err != nil || got != data {
			t.Errorf("changed without a reason, %v:\n%s", err, got)
		}
	}
	got, err := Edit(strings.ReplaceAll(apple, "\r\n", "\n"), formOf(t, apple))
	if err != nil || got != apple {
		t.Errorf("a card without \\r is not restored, %v", err)
	}
}

type editTest struct {
	change func(*Form)
	want   string
}

func TestEditChangesOnlyThatEntry(t *testing.T) {
	checkEdits(t, map[string]editTest{
		"number": {func(f *Form) { f.Phones[1].Value = "06 2" },
			"-TEL;type=CELL;type=VOICE;type=pref:06 1\n+TEL;type=CELL;type=VOICE;type=pref:06 2"},
		"label": {func(f *Form) { f.Phones[1].Label = LabelWork },
			"-TEL;type=CELL;type=VOICE;type=pref:06 1\n+TEL;type=VOICE;type=pref;TYPE=WORK:06 1"},
		"own label": {func(f *Form) { f.Phones[0].Label = LabelHome },
			"-item1.TEL;type=pref:010 1\n-item1.X-ABLabel:Balie\n+item1.TEL;type=pref;TYPE=HOME:010 1"},
		"remove": {func(f *Form) { f.Phones[0].Value = " " }, "-item1.TEL;type=pref:010 1\n-item1.X-ABLabel:Balie"},
	})
}

func TestEditChangesOnlyThatPart(t *testing.T) {
	checkEdits(t, map[string]editTest{
		"town": {func(f *Form) { f.Addresses[0].Town = "Stad" },
			"-item2.ADR;type=HOME:Postbus 9;;Straat 1\\nBus 2;Dorp;Regio;1234 AB;Nederland\n" +
				"+item2.ADR;type=HOME:Postbus 9;;Straat 1\\nBus 2;Stad;Regio;1234 AB;Nederland"},
		"family name": {func(f *Form) { f.Family = "Dal" },
			"-N:Berg;Tom;Jan,Piet;Dr.;\n-FN:Dr. Tom Jan Piet Berg\n+N:Dal;Tom;Jan,Piet;Dr.;\n+FN:Dr. Tom Jan Piet Dal"},
		"company": {func(f *Form) { f.Org = "Nieuw, BV" }, "-ORG:Fictief\\; Zn;Afdeling 2\n+ORG:Nieuw\\, BV;Afdeling 2"},
	})
}

func checkEdits(t *testing.T, tests map[string]editTest) {
	t.Helper()
	for name, test := range tests {
		if got := edited(t, apple, test.change); got != test.want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, test.want)
		}
	}
}

func TestEditAddsLines(t *testing.T) {
	got := edited(t, apple, func(f *Form) {
		f.JobTitle, f.Birthday, f.Note = "Bakker", "3-4-1990", "Een\r\nTwee"
		f.Emails = append(f.Emails, Entry{Place: NewEntry, Label: LabelWork, Value: "tom@example.nl"})
		f.Addresses = append(f.Addresses, Entry{Place: NewEntry, Label: LabelOther, Street: "Laan 3", Town: "Oord"})
		f.Websites = append(f.Websites, Entry{Place: NewEntry, Value: "https://example.nl/a,b"}, Entry{Place: NewEntry})
	})
	want := "+TITLE:Bakker\n+NOTE:Een\\nTwee\n+BDAY:1990-04-03\n+EMAIL;TYPE=WORK:tom@example.nl\n" +
		"+ADR:;;Laan 3;Oord;;;\n+URL:https://example.nl/a,b"
	if got != want {
		t.Errorf("added:\n%s\nwant:\n%s", got, want)
	}
}

func TestEditBirthdayWithoutYear(t *testing.T) {
	yearless := func(f *Form) { f.Birthday = "5-6" }
	if got := edited(t, apple, yearless); got != "+BDAY;X-APPLE-OMIT-YEAR=1604:1604-06-05" {
		t.Error(got)
	}
	short := strings.Replace(apple, "END:", "BDAY:--03-14\r\nEND:", 1)
	if got := edited(t, short, yearless); got != "-BDAY:--03-14\n+BDAY:--06-05" {
		t.Error(got)
	}
	form := formOf(t, apple)
	form.Birthday = "31-02-1990"
	if _, err := Edit(apple, form); !errors.Is(err, ErrBirthday) {
		t.Errorf("error = %v, want ErrBirthday", err)
	}
}

func TestEditNeedsAName(t *testing.T) {
	empty := newCard("1")
	if _, err := Edit(empty, Form{}); !errors.Is(err, ErrNoName) {
		t.Errorf("error = %v, want ErrNoName", err)
	}
	got, err := Edit(empty, Form{Org: "Fictief BV"})
	if err != nil || !strings.Contains(got, "\r\nFN:Fictief BV\r\n") {
		t.Errorf("card of a company, %v:\n%s", err, got)
	}
	company := edited(t, got, func(f *Form) { f.Org = "Anders BV" })
	if company != "-ORG:Fictief BV\n-FN:Fictief BV\n+ORG:Anders BV\n+FN:Anders BV" {
		t.Error(company)
	}
}

func TestLongLinesAreFolded(t *testing.T) {
	form := Form{Given: "Sanne", Note: strings.Repeat("é", 100)}
	got, err := Edit(newCard("1"), form)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(got, "\r\n") {
		if len(line) > maxLine {
			t.Errorf("line of %d bytes", len(line))
		}
	}
	if formOf(t, got).Note != form.Note {
		t.Error("the note does not come back the same")
	}
}

func TestTypedTextCannotAddLines(t *testing.T) {
	got := edited(t, apple, func(f *Form) { f.Nickname, f.Phones[1].Value = "a\r\nTEL:112", "06\nURL:x" })
	if strings.Contains(got, "+TEL:112") || strings.Contains(got, "+URL") {
		t.Errorf("a line break in a field became a line of the card:\n%s", got)
	}
}
