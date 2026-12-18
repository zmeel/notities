package web

import "fmt"

// Rules for API tokens. The API is reachable from the internet and wrong
// tokens are not limited (see SPEC.md), so a token must be impossible to
// guess. "openssl rand -hex 24" gives 48 characters of 16 kinds.
const (
	MinAPITokenSize    = 32
	minDistinctInToken = 10
)

// CheckAPIToken refuses a token that is short or made of few different
// characters, such as "aaaa…" or "abcabc…". The error never shows the token.
func CheckAPIToken(token string) error {
	if len(token) < MinAPITokenSize {
		return fmt.Errorf("is shorter than %d characters", MinAPITokenSize)
	}
	distinct := make(map[rune]bool)
	for _, r := range token {
		distinct[r] = true
	}
	if len(distinct) < minDistinctInToken {
		return fmt.Errorf("uses fewer than %d different characters", minDistinctInToken)
	}
	return nil
}
