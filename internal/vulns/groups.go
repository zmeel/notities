package vulns

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// packageGroup is the findings of one package: fixing them is one update.
type packageGroup struct {
	Package  Package
	Findings []Finding // the worst first
}

// groupByPackage keeps the order of the findings, so the package with the
// worst finding comes first.
func groupByPackage(findings []Finding) []packageGroup {
	var groups []packageGroup
	index := map[Package]int{}
	for _, f := range findings {
		i, ok := index[f.Package]
		if !ok {
			i = len(groups)
			index[f.Package] = i
			groups = append(groups, packageGroup{Package: f.Package})
		}
		groups[i].Findings = append(groups[i].Findings, f)
	}
	return groups
}

// title names the package and its version, as a heading.
func (g packageGroup) title() string {
	title := fmt.Sprintf("`%s` %s", g.Package.Name, g.Package.Version)
	if g.Package.Dev {
		title += " (ontwikkelpakket)"
	}
	return title
}

// upgrade says what to update the package to.
func (g packageGroup) upgrade() string {
	if target := g.target(); target != "" {
		return fmt.Sprintf("%s → %s of nieuwer", g.title(), target)
	}
	return g.title() + " → nieuwste versie"
}

// target is the lowest version that fixes every finding: for each one the
// first fix after the version in use, and of those the highest. Test
// releases ("1.27.0-rc.3") are skipped. Empty when not every finding has
// such a fix.
func (g packageGroup) target() string {
	target := ""
	for _, f := range g.Findings {
		fix := firstFixAfter(g.Package.Version, f.Fixed)
		if fix == "" {
			return ""
		}
		if target == "" || versionLess(target, fix) {
			target = fix
		}
	}
	return target
}

func firstFixAfter(version string, fixed []string) string {
	first := ""
	for _, fix := range fixed {
		if isRelease(fix) && versionLess(version, fix) && (first == "" || versionLess(fix, first)) {
			first = fix
		}
	}
	return first
}

// isRelease tells a release such as "1.26.6" from a test release.
func isRelease(version string) bool {
	return !strings.ContainsFunc(version, unicode.IsLetter)
}

// versionLess compares release versions number by number, so 1.26.10 comes
// after 1.26.9 and 42 before 42.0.4.
func versionLess(a, b string) bool {
	as, bs := versionNumbers(a), versionNumbers(b)
	for i := range max(len(as), len(bs)) {
		x, y := numberAt(as, i), numberAt(bs, i)
		if x != y {
			return x < y
		}
	}
	return false
}

func versionNumbers(version string) []int {
	var numbers []int
	for _, part := range strings.FieldsFunc(version, func(r rune) bool { return !unicode.IsDigit(r) }) {
		n, _ := strconv.Atoi(part)
		numbers = append(numbers, n)
	}
	return numbers
}

func numberAt(numbers []int, i int) int {
	if i < len(numbers) {
		return numbers[i]
	}
	return 0
}
