package web

import (
	"context"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"

	"github.com/zmeel/notities/internal/store"
)

// Settings that remember which password the sessions were made with. The
// fingerprint is a slow, salted hash, so a copy of the database does not
// make the password easy to guess.
const (
	passwordSaltKey        = "password_salt"
	passwordFingerprintKey = "password_fingerprint"
	fingerprintRounds      = 600_000
)

// LogOutAfterPasswordChange ends all sessions when the password differs
// from the one of the previous start, so a stolen session cookie stops
// working once the password is changed. The first start that knows no
// password yet ends them too: it cannot tell whether the password changed.
func LogOutAfterPasswordChange(ctx context.Context, st *store.Store, password string) error {
	settings, err := st.Settings(ctx)
	if err != nil {
		return err
	}
	salt := settings[passwordSaltKey]
	if salt == "" {
		salt = rand.Text()
	}
	fingerprint, err := passwordFingerprint(password, salt)
	if err != nil || fingerprint == settings[passwordFingerprintKey] {
		return err
	}
	if err := endSessions(ctx, st, settings[passwordFingerprintKey] != ""); err != nil {
		return err
	}
	return st.SaveSettings(ctx, map[string]string{passwordSaltKey: salt, passwordFingerprintKey: fingerprint})
}

// endSessions logs out every device. It only says so in the log when there
// was a previous password, not on the first start.
func endSessions(ctx context.Context, st *store.Store, changed bool) error {
	if err := st.DeleteAllSessions(ctx); err != nil {
		return err
	}
	if changed {
		slog.Info("password changed: all sessions ended")
	}
	return nil
}

func passwordFingerprint(password, salt string) (string, error) {
	key, err := pbkdf2.Key(sha256.New, password, []byte(salt), fingerprintRounds, 32)
	return hex.EncodeToString(key), err
}
