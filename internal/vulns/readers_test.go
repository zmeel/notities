package vulns

import (
	"runtime/debug"
	"slices"
	"testing"
)

const testPyproject = `[project]
name = "move"
dependencies = [
    "alembic>=1.13",
    "apscheduler>=3.10,<4",
    "psycopg[binary]>=3.2",
    "Typing_Extensions==4.12.0",
    "unpinned",  # no version: cannot be checked
]

[project.optional-dependencies]
dev = ["pytest>=8", "ruff~=0.6"]

[tool.ruff]
dependencies = ["not-a-dependency>=1"]
`

func TestPyprojectPackages(t *testing.T) {
	app := PyprojectPackages("move", []byte(testPyproject))
	var got []string
	for _, p := range app.Packages {
		got = append(got, p.Name+"@"+p.Version)
	}
	want := []string{"alembic@1.13", "apscheduler@3.10", "psycopg@3.2", "typing-extensions@4.12.0", "pytest@8", "ruff@0.6"}
	if !slices.Equal(got, want) {
		t.Errorf("packages = %v, want %v", got, want)
	}
	if !slices.Equal(app.Unchecked, []string{"unpinned"}) {
		t.Errorf("unchecked = %v, want [unpinned]", app.Unchecked)
	}
}

const testPackageLock = `{"lockfileVersion": 3, "packages": {
	"": {"name": "stap", "version": "1.0.0"},
	"node_modules/cookie": {"version": "0.6.0"},
	"node_modules/@sveltejs/kit": {"version": "2.5.0", "dev": true},
	"node_modules/a/node_modules/cookie": {"version": "0.5.0"},
	"node_modules/b/node_modules/cookie": {"version": "0.5.0"},
	"node_modules/local": {"link": true}
}}`

func TestRequirementsPackages(t *testing.T) {
	lock := "# Exact versions\nAPScheduler==3.11.3\nJinja2==3.1.6 \\\n    --hash=sha256:abc\ntzdata==2025.1 ; sys_platform == 'win32'\n-e .\nloose>=1\n"
	app := RequirementsPackages("move", "requirements.lock", []byte(lock))
	if want := []string{"apscheduler@3.11.3", "jinja2@3.1.6", "tzdata@2025.1"}; !slices.Equal(packageNames(app.Packages), want) {
		t.Errorf("packages = %v, want %v", packageNames(app.Packages), want)
	}
	if !slices.Equal(app.Unchecked, []string{"loose>=1"}) || app.Note != "Exacte versies uit requirements.lock." {
		t.Errorf("unchecked = %v, note = %q", app.Unchecked, app.Note)
	}
	source := Source{Repo: "zmeel/move", Path: "requirements.lock"}
	if got, err := ReadPackages(source, []byte(lock)); err != nil || len(got.Packages) != 3 {
		t.Errorf("ReadPackages(requirements.lock) = %v, %v", got, err)
	}
}

func TestPackageLockPackages(t *testing.T) {
	app, err := PackageLockPackages("stap", []byte(testPackageLock))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range app.Packages {
		got = append(got, p.Name+"@"+p.Version)
	}
	if want := []string{"@sveltejs/kit@2.5.0", "cookie@0.5.0", "cookie@0.6.0"}; !slices.Equal(got, want) {
		t.Errorf("packages = %v, want %v", got, want)
	}
	if !app.Packages[0].Dev || app.Packages[1].Dev {
		t.Errorf("only @sveltejs/kit is a development package: %+v", app.Packages)
	}
	if _, err := PackageLockPackages("old", []byte(`{"lockfileVersion": 1, "dependencies": {}}`)); err == nil {
		t.Error("a version 1 lock file should be an error")
	}
}

func TestGoPackages(t *testing.T) {
	info := &debug.BuildInfo{GoVersion: "go1.26.1", Deps: []*debug.Module{
		{Path: "github.com/yuin/goldmark", Version: "v1.7.8"},
		{Path: "old/module", Version: "v1.0.0", Replace: &debug.Module{Path: "new/module", Version: "v1.1.0"}},
	}}
	got := packageNames(SelfPackages(info).Packages)
	if want := []string{"stdlib@1.26.1", "github.com/yuin/goldmark@1.7.8", "new/module@1.1.0"}; !slices.Equal(got, want) {
		t.Errorf("self = %v, want %v", got, want)
	}
	mod := "module x\n\ngo 1.26\n\nrequire (\n\tgolang.org/x/net v0.30.0 // indirect\n\tmodernc.org/sqlite v1.34.0\n)\n\nrequire example.com/one v0.1.0\n"
	got = packageNames(GoModPackages("x", []byte(mod)).Packages)
	if want := []string{"golang.org/x/net@0.30.0", "modernc.org/sqlite@1.34.0", "example.com/one@0.1.0"}; !slices.Equal(got, want) {
		t.Errorf("go.mod = %v, want %v", got, want)
	}
}

func packageNames(packages []Package) []string {
	var names []string
	for _, p := range packages {
		names = append(names, p.Name+"@"+p.Version)
	}
	return names
}

func TestParseSources(t *testing.T) {
	sources, err := ParseSources(" zmeel/move/requirements.lock@main, zmeel/stap/app/package-lock.json ,x/y/go.mod@claude/abc")
	if err != nil {
		t.Fatal(err)
	}
	want := []Source{{Repo: "zmeel/move", Path: "requirements.lock", Ref: "main"},
		{Repo: "zmeel/stap", Path: "app/package-lock.json"}, {Repo: "x/y", Path: "go.mod", Ref: "claude/abc"}}
	if !slices.Equal(sources, want) || sources[1].App() != "stap" {
		t.Errorf("sources = %v, want %v", sources, want)
	}
	for _, bad := range []string{"zmeel/move", "zmeel/move/go.mod@"} {
		if _, err := ParseSources(bad); err == nil {
			t.Errorf("%q should be an error", bad)
		}
	}
}
