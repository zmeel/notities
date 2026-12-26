package markdown

import (
	"strings"
	"testing"
	"time"
)

func TestFixDueDays(t *testing.T) {
	today := time.Date(2026, time.December, 26, 9, 0, 0, 0, time.Local)
	content := "Mail @morgen\n- [ ] bellen @morgen\n> 1. [x] klaar @15 maart\n```\n- [ ] code @morgen\n```\n- geen taak @morgen"
	want := "Mail @morgen\n- [ ] bellen @27-12-2026\n> 1. [x] klaar @15-03-2027\n```\n- [ ] code @morgen\n```\n- geen taak @morgen"
	if got := FixDueDays(content, today); got != want {
		t.Errorf("got:\n%s", got)
	}
}

func TestOpenTasksHaveDays(t *testing.T) {
	tasks := OpenTasks("- [ ] **Zaden** @15-03-2027 bestellen #tuin\n- [ ] zonder")
	if len(tasks) != 2 || tasks[0].Text != "Zaden bestellen" || tasks[0].Due.Format(time.DateOnly) != "2027-03-15" || !tasks[1].Due.IsZero() {
		t.Errorf("tasks: %+v", tasks)
	}
}

func TestRenderDueDays(t *testing.T) {
	for source, want := range map[string]string{
		"- [ ] bellen @01-03-2019":               `bellen <span class="due is-late">1 maart 2019</span>`,
		"- [x] bellen @01-03-2019":               `bellen <span class="due">1 maart 2019</span>`,
		"- [ ] bellen (@01-03-2099)":             `(<span class="due">1 maart 2099</span>)`,
		"- [ ] **bellen @01-03-2099**":           `<strong>bellen <span class="due">1 maart 2099</span></strong>`,
		"- [ ] @01-03-2099 of @02-03-2099":       `<span class="due">1 maart 2099</span> of @02-03-2099`,
		"- [ ] nooit @31-02-2099":                `nooit @31-02-2099`,
		"- [ ] typ `@01-03-2099`":                `<code>@01-03-2099</code>`,
		"- [ ] twee\n  regels @01-03-2099":       `regels @01-03-2099`,
		"- [ ] mail piet@01-03-2099":             `piet@01-03-2099`,
		"Geen taak @01-03-2099":                  `Geen taak @01-03-2099`,
		"- [ ] zaden\n  - [ ] kopen @01-03-2099": `kopen <span class="due">1 maart 2099</span>`,
	} {
		html, err := NewRenderer().Render(source)
		if err != nil || !strings.Contains(string(html), want) {
			t.Errorf("%s:\n%s\n%v", source, html, err)
		}
	}
}
