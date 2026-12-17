// Package vulns checks the dependencies of Notities and of other apps
// against the OSV.dev database of known vulnerabilities, and keeps the
// result in one note that is brought up to date every day.
package vulns

// Ecosystems as OSV.dev names them.
const (
	EcosystemGo   = "Go"
	EcosystemPyPI = "PyPI"
	EcosystemNPM  = "npm"
)

// Package is one dependency of an app, at the version the app uses.
type Package struct {
	App       string // the app it belongs to, such as "Notities" or "move"
	Ecosystem string
	Name      string
	Version   string
	Dev       bool // only needed to build the app; with SvelteKit part of it ends up in the app
}

// Finding is a known vulnerability in one package.
type Finding struct {
	Package  Package
	ID       string   // such as "GHSA-xxxx-xxxx-xxxx" or "GO-2026-1234"
	Aliases  []string // other ids of the same problem, such as a CVE number
	Summary  string
	Severity string   // "CRITICAL", "HIGH", "MODERATE", "LOW" or ""
	Fixed    []string // versions in which it is fixed
}

// AppPackages are the packages of one app, and the requirements that could
// not be checked because they name no version.
type AppPackages struct {
	App       string
	Note      string // how the versions were found, shown in the report
	Packages  []Package
	Unchecked []string
}
