package vulns

import "testing"

func TestUpgradeTarget(t *testing.T) {
	stdlib := Package{Ecosystem: EcosystemGo, Name: "stdlib", Version: "1.26.0"}
	group := packageGroup{Package: stdlib, Findings: []Finding{
		{Fixed: []string{"1.25.13", "1.26.6", "1.27.0-rc.3"}},
		{Fixed: []string{"1.26.10", "1.27.3"}},
		{Fixed: []string{"1.26.9"}},
	}}
	if got := group.upgrade(); got != "`stdlib` 1.26.0 → 1.26.10 of nieuwer" {
		t.Errorf("upgrade = %q", got)
	}
	group.Findings = append(group.Findings, Finding{Fixed: nil})
	if got := group.upgrade(); got != "`stdlib` 1.26.0 → nieuwste versie" {
		t.Errorf("upgrade without a fix for everything = %q", got)
	}
}

func TestVersionLess(t *testing.T) {
	cases := []struct {
		a, b string
		less bool
	}{
		{"1.26.9", "1.26.10", true}, {"42", "42.0.4", true}, {"0.0.9", "0.0.18", true},
		{"3.1.6", "3.1.6", false}, {"49.0.0", "48.0.1", false},
	}
	for _, c := range cases {
		if got := versionLess(c.a, c.b); got != c.less {
			t.Errorf("versionLess(%s, %s) = %v, want %v", c.a, c.b, got, c.less)
		}
	}
}
