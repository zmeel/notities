package vulns

import (
	"runtime/debug"
	"strings"
)

// SelfName is how Notities itself is named in the report.
const SelfName = "Notities"

// SelfPackages returns the Go version and modules this binary was built
// with: exactly what runs, so no guessing about versions.
func SelfPackages(info *debug.BuildInfo) AppPackages {
	app := AppPackages{App: SelfName, Note: "De Go-versie en pakketten waarmee deze app gebouwd is."}
	if info == nil {
		return app
	}
	if version := goVersion(info.GoVersion); version != "" {
		app.Packages = append(app.Packages, Package{App: SelfName, Ecosystem: EcosystemGo, Name: "stdlib", Version: version})
	}
	for _, dep := range info.Deps {
		if dep.Replace != nil {
			dep = dep.Replace
		}
		app.Packages = append(app.Packages, Package{App: SelfName, Ecosystem: EcosystemGo, Name: dep.Path, Version: osvVersion(dep.Version)})
	}
	return app
}

// goVersion turns "go1.26.1" into "1.26.1". Development builds have no
// version OSV.dev knows.
func goVersion(version string) string {
	version, _, _ = strings.Cut(version, " ")
	if !strings.HasPrefix(version, "go") || strings.Contains(version, "devel") {
		return ""
	}
	return strings.TrimPrefix(version, "go")
}

// osvVersion drops the "v" of a Go module version, as OSV.dev writes them.
func osvVersion(version string) string {
	return strings.TrimPrefix(version, "v")
}

// GoModPackages reads the required modules of a go.mod file.
func GoModPackages(app string, data []byte) AppPackages {
	result := AppPackages{App: app, Note: "Versies uit go.mod."}
	inBlock := false
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(strings.TrimSpace(line), "//")
		fields := strings.Fields(line)
		switch {
		case len(fields) == 2 && fields[0] == "require" && fields[1] == "(":
			inBlock = true
		case inBlock && len(fields) == 1 && fields[0] == ")":
			inBlock = false
		case inBlock && len(fields) == 2:
			result.Packages = append(result.Packages, Package{App: app, Ecosystem: EcosystemGo, Name: fields[0], Version: osvVersion(fields[1])})
		case len(fields) == 3 && fields[0] == "require":
			result.Packages = append(result.Packages, Package{App: app, Ecosystem: EcosystemGo, Name: fields[1], Version: osvVersion(fields[2])})
		}
	}
	return result
}
