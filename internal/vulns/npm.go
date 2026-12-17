package vulns

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// packageLock is the part of package-lock.json (version 2 and 3) we read.
type packageLock struct {
	Packages map[string]struct {
		Version string `json:"version"`
		Dev     bool   `json:"dev"`
		Link    bool   `json:"link"`
	} `json:"packages"`
}

// PackageLockPackages reads the installed packages from package-lock.json.
// Packages only needed to build the app ("dev") count too, marked as such:
// a SvelteKit app bundles part of them into what runs on the server.
func PackageLockPackages(app string, data []byte) (AppPackages, error) {
	var lock packageLock
	if err := json.Unmarshal(data, &lock); err != nil {
		return AppPackages{}, fmt.Errorf("package-lock.json lezen: %w", err)
	}
	if len(lock.Packages) == 0 {
		return AppPackages{}, errors.New("package-lock.json heeft geen pakketten; versie 1 wordt niet ondersteund")
	}
	note := "Versies uit package-lock.json, ook van ontwikkelpakketten: bij SvelteKit komt een deel daarvan in de gebouwde app."
	return AppPackages{App: app, Note: note, Packages: lockPackages(app, lock)}, nil
}

// lockPackages lists each name and version once, by name. A package that
// is also needed at run time does not count as a development package.
func lockPackages(app string, lock packageLock) []Package {
	devOnly := map[Package]bool{}
	for path, entry := range lock.Packages {
		p := Package{App: app, Ecosystem: EcosystemNPM, Name: npmName(path), Version: entry.Version}
		if p.Name == "" || entry.Link || p.Version == "" {
			continue
		}
		dev, seen := devOnly[p]
		devOnly[p] = entry.Dev && (dev || !seen)
	}
	packages := make([]Package, 0, len(devOnly))
	for p, dev := range devOnly {
		p.Dev = dev
		packages = append(packages, p)
	}
	sort.Slice(packages, func(i, j int) bool {
		return packages[i].Name+packages[i].Version < packages[j].Name+packages[j].Version
	})
	return packages
}

// npmName is the package name in a path such as "node_modules/a/node_modules/@b/c".
func npmName(path string) string {
	i := strings.LastIndex(path, "node_modules/")
	if i < 0 {
		return ""
	}
	return path[i+len("node_modules/"):]
}
