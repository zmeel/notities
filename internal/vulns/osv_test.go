package vulns

import (
	"context"
	"net/http"
	"slices"
	"testing"
)

func TestOSVFindDropsAliases(t *testing.T) {
	fake, server := newFakeServices(t)
	fake.addVuln(EcosystemPyPI, "jinja2", "3.1", "GHSA-aaaa", "CVE-2026-1", "HIGH", "3.1.6")
	fake.addVuln(EcosystemPyPI, "jinja2", "3.1", "PYSEC-2026-1", "GHSA-aaaa", "", "3.1.6")
	osv := OSV{HTTP: http.DefaultClient, BaseURL: server.URL}
	packages := []Package{{App: "move", Ecosystem: EcosystemPyPI, Name: "jinja2", Version: "3.1"}, {App: "move", Ecosystem: EcosystemPyPI, Name: "httpx", Version: "0.27"}}
	findings, err := osv.Find(context.Background(), packages)
	if err != nil {
		t.Fatal(err)
	}
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want one", findings)
	}
	f := findings[0]
	if f.ID != "GHSA-aaaa" || f.Severity != "HIGH" || !slices.Equal(f.Fixed, []string{"3.1.6"}) || f.Summary != "Probleem in jinja2" {
		t.Errorf("finding = %+v", f)
	}
}

func TestOSVFindFails(t *testing.T) {
	fake, server := newFakeServices(t)
	fake.fail = true
	osv := OSV{HTTP: http.DefaultClient, BaseURL: server.URL}
	if _, err := osv.Find(context.Background(), []Package{{Ecosystem: EcosystemGo, Name: "stdlib", Version: "1.26.0"}}); err == nil {
		t.Error("an unavailable OSV.dev should be an error")
	}
}

func TestGitHubFetch(t *testing.T) {
	fake, server := newFakeServices(t)
	fake.token = "geheim"
	fake.files["/repos/zmeel/move/contents/pyproject.toml"] = "inhoud"
	gh := GitHub{HTTP: http.DefaultClient, BaseURL: server.URL, Token: "geheim"}
	data, err := gh.Fetch(context.Background(), Source{Repo: "zmeel/move", Path: "pyproject.toml"})
	if err != nil || string(data) != "inhoud" {
		t.Errorf("fetch = %q, %v", data, err)
	}
	if _, err := gh.Fetch(context.Background(), Source{Repo: "zmeel/other", Path: "go.mod"}); err == nil {
		t.Error("a missing file should be an error")
	}
	gh.Token = "verlopen"
	_, err = gh.Fetch(context.Background(), Source{Repo: "zmeel/move", Path: "pyproject.toml"})
	if err == nil {
		t.Fatal("a wrong token should be an error")
	}
	contains(t, err.Error(), "ongeldig of verlopen")
}

func TestGitHubFetchReadsTheGivenBranch(t *testing.T) {
	fake, server := newFakeServices(t)
	fake.token = "geheim"
	fake.files["/repos/zmeel/move/contents/requirements.lock@claude/x"] = "op de branch"
	gh := GitHub{HTTP: http.DefaultClient, BaseURL: server.URL, Token: "geheim"}
	onBranch := Source{Repo: "zmeel/move", Path: "requirements.lock", Ref: "claude/x"}
	data, err := gh.Fetch(context.Background(), onBranch)
	if err != nil || string(data) != "op de branch" {
		t.Errorf("fetch = %q, %v", data, err)
	}
	_, err = gh.Fetch(context.Background(), Source{Repo: "zmeel/move", Path: "requirements.lock"})
	if err == nil {
		t.Fatal("the default branch has no lockfile, so this should be an error")
	}
	contains(t, err.Error(), "staat het bestand op die branch")
}

func TestGitHubFetchWithoutToken(t *testing.T) {
	fake, server := newFakeServices(t)
	fake.files["/repos/zmeel/kasboek/contents/requirements.txt"] = "openbaar"
	gh := GitHub{HTTP: http.DefaultClient, BaseURL: server.URL}
	data, err := gh.Fetch(context.Background(), Source{Repo: "zmeel/kasboek", Path: "requirements.txt"})
	if err != nil || string(data) != "openbaar" {
		t.Errorf("fetch = %q, %v", data, err)
	}
	_, err = gh.Fetch(context.Background(), Source{Repo: "zmeel/kasboek", Path: "go.mod"})
	if err == nil {
		t.Fatal("a missing file should be an error")
	}
	contains(t, err.Error(), "is de repository openbaar")
}

func TestGitHubErrorSaysWhetherATokenWasUsed(t *testing.T) {
	tests := []struct {
		status    int
		withToken bool
		want      string
	}{
		{http.StatusNotFound, true, "mag het GitHub-token"},
		{http.StatusNotFound, false, "is de repository openbaar"},
		{http.StatusForbidden, true, "geen rechten of te veel verzoeken"},
		{http.StatusForbidden, false, "60 per uur"}, {http.StatusTooManyRequests, false, "60 per uur"},
		{http.StatusInternalServerError, false, "antwoordde 500"},
	}
	for _, tt := range tests {
		if err := githubError(tt.status, tt.withToken); err != nil {
			contains(t, err.Error(), tt.want)
		} else {
			t.Errorf("status %d gave no error", tt.status)
		}
	}
}

func TestGitHubErrorAcceptsOK(t *testing.T) {
	if err := githubError(http.StatusOK, false); err != nil {
		t.Errorf("200 = %v, want no error", err)
	}
}
