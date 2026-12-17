package vulns

import (
	"regexp"
	"strings"
)

// lowerBound finds the lowest version a requirement allows, such as 3.2 in
// "psycopg[binary]>=3.2,<4".
var lowerBound = regexp.MustCompile(`(?:>=|==|~=)\s*([0-9][0-9A-Za-z.+!-]*)`)

// requirementName is the package name at the start of a requirement.
var requirementName = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)`)

// nameSeparators are the characters PyPI treats as the same (PEP 503).
var nameSeparators = regexp.MustCompile(`[-_.]+`)

// quoted finds the strings in a line of TOML.
var quoted = regexp.MustCompile(`"([^"]*)"|'([^']*)'`)

// PyprojectPackages reads the dependencies of pyproject.toml, including the
// optional ones, at the lowest version each one allows. The app may run a
// newer version, so a finding can already be fixed there.
func PyprojectPackages(app string, data []byte) AppPackages {
	result := AppPackages{App: app, Note: "Gecontroleerd op de laagste versie die pyproject.toml toestaat: " +
		"een melding kan in de versie die echt draait al opgelost zijn."}
	for _, requirement := range pyprojectRequirements(string(data)) {
		name, version := parseRequirement(requirement)
		switch {
		case name == "":
		case version == "":
			result.Unchecked = append(result.Unchecked, name)
		default:
			result.Packages = append(result.Packages, Package{App: app, Ecosystem: EcosystemPyPI, Name: name, Version: version})
		}
	}
	return result
}

// pyprojectRequirements returns the strings in the dependency lists of
// [project] and [project.optional-dependencies]. It reads just enough TOML
// for these lists, which is all it needs.
func pyprojectRequirements(text string) []string {
	var requirements []string
	section, inList := "", false
	for _, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, " #")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") && !inList {
			section = strings.Trim(trimmed, "[] ")
			continue
		}
		if !inList && startsDependencyList(section, trimmed) {
			inList, line = true, line[strings.Index(line, "=")+1:]
		}
		if inList {
			requirements = append(requirements, quotedStrings(line)...)
			inList = !strings.Contains(quoted.ReplaceAllString(line, ""), "]")
		}
	}
	return requirements
}

// startsDependencyList tells whether a line opens a list of requirements.
func startsDependencyList(section, line string) bool {
	key, value, found := strings.Cut(line, "=")
	if !found || !strings.HasPrefix(strings.TrimSpace(value), "[") {
		return false
	}
	key = strings.TrimSpace(key)
	return (section == "project" && key == "dependencies") || section == "project.optional-dependencies"
}

func quotedStrings(line string) []string {
	var found []string
	for _, match := range quoted.FindAllStringSubmatch(line, -1) {
		found = append(found, match[1]+match[2])
	}
	return found
}

// parseRequirement returns the normalized name and the lowest version of a
// requirement such as "psycopg[binary]>=3.2; python_version >= '3.10'".
func parseRequirement(requirement string) (name, version string) {
	requirement, _, _ = strings.Cut(requirement, ";")
	match := requirementName.FindStringSubmatch(requirement)
	if match == nil {
		return "", ""
	}
	if bound := lowerBound.FindStringSubmatch(requirement); bound != nil {
		version = bound[1]
	}
	return normalizePyPIName(match[1]), version
}

// normalizePyPIName writes a name the way PyPI compares them (PEP 503).
func normalizePyPIName(name string) string {
	return strings.ToLower(nameSeparators.ReplaceAllString(name, "-"))
}

// RequirementsPackages reads a pip lock file such as requirements.lock or the
// output of pip freeze: one "name==version" per line, exactly what runs.
func RequirementsPackages(app, file string, data []byte) AppPackages {
	result := AppPackages{App: app, Note: "Exacte versies uit " + file + "."}
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, ";")
		line, _, _ = strings.Cut(strings.TrimSpace(line), " ")
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "-") {
			continue
		}
		name, version, pinned := strings.Cut(line, "==")
		if !pinned {
			result.Unchecked = append(result.Unchecked, line)
			continue
		}
		result.Packages = append(result.Packages, Package{App: app, Ecosystem: EcosystemPyPI, Name: normalizePyPIName(name), Version: version})
	}
	return result
}
