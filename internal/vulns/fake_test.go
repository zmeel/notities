package vulns

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeServices plays GitHub and OSV.dev in one test server.
type fakeServices struct {
	mu      sync.Mutex
	files   map[string]string // "/repos/owner/name/contents/path" (+ "@ref") -> contents
	token   string            // the token GitHub accepts; empty: no token, as for public repositories
	vulns   map[string][]string
	records map[string]string // id -> OSV record as JSON
	fail    bool              // OSV.dev is down
}

func newFakeServices(t *testing.T) (*fakeServices, *httptest.Server) {
	f := &fakeServices{files: map[string]string{}, vulns: map[string][]string{}, records: map[string]string{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/", f.github)
	mux.HandleFunc("POST /v1/querybatch", f.queryBatch)
	mux.HandleFunc("GET /v1/vulns/{id}", f.record)
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return f, server
}

func (f *fakeServices) github(w http.ResponseWriter, r *http.Request) {
	if !f.authorized(r) {
		http.Error(w, "bad credentials", http.StatusUnauthorized)
		return
	}
	key := r.URL.Path
	if ref := r.URL.Query().Get("ref"); ref != "" {
		key += "@" + ref
	}
	content, ok := f.files[key]
	if !ok || r.Header.Get("Accept") != "application/vnd.github.raw+json" {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(content))
}

// authorized accepts the right token, or no token at all when none is set.
func (f *fakeServices) authorized(r *http.Request) bool {
	got := r.Header.Get("Authorization")
	if f.token == "" {
		return got == ""
	}
	return got == "Bearer "+f.token
}

// queryBatch answers with the ids set for "name@version".
func (f *fakeServices) queryBatch(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var body struct{ Queries []osvQuery }
	if f.fail || json.NewDecoder(r.Body).Decode(&body) != nil {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
		return
	}
	results := make([]map[string][]map[string]string, len(body.Queries))
	for i, q := range body.Queries {
		results[i] = map[string][]map[string]string{}
		for _, id := range f.vulns[q.Package.Ecosystem+":"+q.Package.Name+"@"+q.Version] {
			results[i]["vulns"] = append(results[i]["vulns"], map[string]string{"id": id})
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"results": results})
}

func (f *fakeServices) record(w http.ResponseWriter, r *http.Request) {
	record, ok := f.records[r.PathValue("id")]
	if !ok {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte(record))
}

// addVuln makes a package vulnerable, fixed in the given version.
func (f *fakeServices) addVuln(ecosystem, name, version, id, alias, severity, fixed string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := ecosystem + ":" + name + "@" + version
	f.vulns[key] = append(f.vulns[key], id)
	record := map[string]any{
		"id": id, "summary": "Probleem in " + name, "aliases": []string{alias},
		"database_specific": map[string]string{"severity": severity},
		"affected": []any{map[string]any{
			"package": map[string]string{"name": name, "ecosystem": ecosystem},
			"ranges":  []any{map[string]any{"events": []any{map[string]string{"introduced": "0"}, map[string]string{"fixed": fixed}}}},
		}},
	}
	data, _ := json.Marshal(record)
	f.records[id] = string(data)
}

func (f *fakeServices) clear() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.vulns = map[string][]string{}
}

func contains(t *testing.T, text string, want ...string) {
	t.Helper()
	for _, w := range want {
		if !strings.Contains(text, w) {
			t.Errorf("text does not contain %q:\n%s", w, text)
		}
	}
}
