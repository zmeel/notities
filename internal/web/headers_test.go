package web

import (
	"os"
	"strings"
	"testing"
)

func TestPagesSendSecurityHeaders(t *testing.T) {
	app := loggedIn(t)
	resp, err := app.client.Get(app.url + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	want := map[string]string{"X-Content-Type-Options": "nosniff", "Referrer-Policy": "same-origin"}
	for name, value := range want {
		if got := resp.Header.Get(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
	policy := resp.Header.Get("Content-Security-Policy")
	for _, part := range []string{"script-src 'self' 'sha256-", "frame-ancestors 'none'", "object-src 'none'"} {
		if !strings.Contains(policy, part) {
			t.Errorf("policy %q lacks %q", policy, part)
		}
	}
}

// The policy allows the inline script by its hash, so the script in the
// layout must be exactly jsFlagScript.
func TestLayoutScriptMatchesThePolicy(t *testing.T) {
	layout, err := os.ReadFile("templates/layout.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(layout), "<script>"+jsFlagScript+"</script>") {
		t.Error("layout.html has another inline script than jsFlagScript; update both")
	}
	if strings.Count(string(layout), "<script>") != 1 {
		t.Error("the policy allows only one inline script")
	}
}
