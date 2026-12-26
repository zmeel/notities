package contacts

import (
	"strings"
	"testing"
	"time"
)

const sanne = "BEGIN:VCARD\r\nVERSION:3.0\r\nUID:1\r\nN:Voorbeeld;Sanne;;;\r\nFN:Sanne Voorbeeld\r\n" +
	"ORG:Wielerhuis\\, Voorbeeld;Werkplaats\r\nTITLE:Fietsenmaker\r\n" +
	"TEL;TYPE=WORK,VOICE:010 000 00 00\r\nTEL;type=CELL;type=VOICE;type=pref:06-00 00 00 01\r\n" +
	"EMAIL;TYPE=HOME:sanne@example.nl\r\nitem1.EMAIL:balie@example.nl\r\nitem1.X-ABLabel:Balie\r\n" +
	"ADR;TYPE=WORK:;;Dorpsstraat 1;Voorbeelddorp;;1234 AB;Nederland\r\n" +
	"BDAY:1986-03-14\r\nURL:example.nl\r\nNOTE:Maandag\\n dicht\\; vrijdag \r\n laat open\r\n" +
	"PHOTO;ENCODING=b;TYPE=JPEG:AAAA\r\n BBBB\r\nX-EIGEN:iets\r\nEND:VCARD\r\n"

func testNow() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) }

func mustRead(t *testing.T, card string) Details {
	t.Helper()
	d, err := Read(card, testNow())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestReadDetails(t *testing.T) {
	d := mustRead(t, sanne)
	want := `- Werk: Fietsenmaker, Wielerhuis, Voorbeeld, Werkplaats
- Werk: 010 000 00 00
- Mobiel: 06-00 00 00 01
- E-mail privé: sanne@example.nl
- E-mail (Balie): balie@example.nl
- Adres werk: Dorpsstraat 1, 1234 AB Voorbeelddorp, Nederland
- Verjaardag: 14 maart 1986 (40 jaar)
- Website: example.nl
- In Synology: Maandag,  dicht; vrijdag laat open
`
	if got := d.Markdown(); got != want {
		t.Errorf("details:\n%s\nwant:\n%s", got, want)
	}
	if d.Name != "Sanne Voorbeeld" || d.MainPhone() != "06-00 00 00 01" {
		t.Errorf("name %q, phone %q", d.Name, d.MainPhone())
	}
}

func TestNameWithoutFullName(t *testing.T) {
	tests := map[string]string{
		"N:Berg;Tom;van den;Dr.;":  "Dr. Tom van den Berg",
		"ORG:Loodgieter Fictief":   "Loodgieter Fictief",
		"TEL:010 000 00 03":        "010 000 00 03",
		"X-NIKS:1":                 unnamed,
		"FN:Regel\\nTwee\r\nN:a;b": "Regel Twee",
	}
	for line, want := range tests {
		if got := mustRead(t, "BEGIN:VCARD\r\n"+line+"\r\nEND:VCARD").Name; got != want {
			t.Errorf("%q: name %q, want %q", line, got, want)
		}
	}
}

func TestBirthday(t *testing.T) {
	tests := map[string]string{
		"1986-12-27": "27 december 1986 (39 jaar)", "19861226": "26 december 1986 (40 jaar)",
		"--03-14": "14 maart", "--0229": "29 februari", "1604-03-14": "14 maart",
		"1986-03-14T00:00:00Z": "14 maart 1986 (40 jaar)", "ergens in mei": "ergens in mei",
	}
	for value, want := range tests {
		if got := birthday(value, testNow()); got != want {
			t.Errorf("birthday(%q) = %q, want %q", value, got, want)
		}
	}
}

func TestLabels(t *testing.T) {
	d := mustRead(t, "BEGIN:VCARD\nitem1.TEL:1\nitem1.X-ABLabel:_$!<Work>!$_\nTEL;HOME:2\nTEL;TYPE=\"home,fax\":3\nTEL:4\nEND:VCARD")
	var labels []string
	for _, f := range d.Fields {
		labels = append(labels, f.Label)
	}
	if got := strings.Join(labels, " "); got != "Werk Thuis Fax Telefoon" {
		t.Errorf("labels = %s", got)
	}
}

func TestNumbersForSearching(t *testing.T) {
	d := mustRead(t, "BEGIN:VCARD\nTEL:06-1234 5678\nTEL:+31 (0)10 1234567\nTEL:0049 30 123\nEND:VCARD")
	want := "31612345678 0612345678 310101234567 0101234567 4930123"
	if got := d.numbers(); got != want {
		t.Errorf("numbers = %q, want %q", got, want)
	}
}

func TestWithoutFilesKeepsTheRest(t *testing.T) {
	got := withoutFiles(sanne)
	if strings.Contains(got, "PHOTO") || strings.Contains(got, "BBBB") {
		t.Error("the photo is still there")
	}
	if want := strings.Replace(sanne, "PHOTO;ENCODING=b;TYPE=JPEG:AAAA\r\n BBBB\r\n", "", 1); got != want {
		t.Errorf("other lines changed:\n%s", got)
	}
}

func TestReadRefusesOtherText(t *testing.T) {
	if _, err := Read("<html>", testNow()); err == nil {
		t.Error("no error for something that is not a vCard")
	}
}
