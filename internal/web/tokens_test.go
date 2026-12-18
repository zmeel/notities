package web

import (
	"strings"
	"testing"
)

func TestCheckAPIToken(t *testing.T) {
	good := []string{"3f9c1a7e5b2d4c6e8f0a1b3c5d7e9f2a4b6c8d0e1f3a5b7c", testAPIToken, testLogToken}
	bad := []string{"", "kort", strings.Repeat("a", 48), strings.Repeat("abc123", 8), "een-lang-genoeg-test-token"}
	for _, token := range good {
		if err := CheckAPIToken(token); err != nil {
			t.Errorf("%q refused: %v", token, err)
		}
	}
	for _, token := range bad {
		if err := CheckAPIToken(token); err == nil {
			t.Errorf("%q accepted", token)
		}
	}
}
