package fail2ban

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var testNow = time.Date(2026, 12, 20, 6, 0, 0, 0, time.Local)

func TestReadReadsJailsBansAndCurrentBans(t *testing.T) {
	f := newFakeDB(t, "sasl", "dovecot")
	f.exec("INSERT INTO jails(name, enabled) VALUES ('oud', 0)")
	f.ban("sasl", "203.0.113.7", testNow.Add(-30*time.Hour), time.Hour, 1) // before the period
	f.ban("sasl", "203.0.113.8", testNow.Add(-2*time.Hour), time.Hour, 3)  // banned until 05:00
	f.ban("dovecot", "198.51.100.1", testNow.Add(-time.Hour), 2*time.Hour, 1)
	f.ban("dovecot", "198.51.100.2", testNow.Add(-time.Hour), -time.Second, 1) // permanent
	snap, err := Read(context.Background(), f.path, testNow.Add(-period), testNow)
	if err != nil || len(snap.Jails) != 2 || snap.Jails[0] != "dovecot" {
		t.Errorf("jails = %v (%v), want the enabled ones by name", snap.Jails, err)
	}
	if len(snap.Bans) != 3 || snap.Bans[0].IP != "203.0.113.8" || snap.Bans[0].Count != 3 {
		t.Errorf("bans = %+v, want the three of the last 24 hours, oldest first", snap.Bans)
	}
	if snap.Banned["dovecot"] != 2 || snap.Banned["sasl"] != 0 {
		t.Errorf("banned = %v, want 2 in dovecot and none in sasl", snap.Banned)
	}
}

func TestReadNeverCreatesTheDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fail2ban.sqlite3")
	if _, err := Read(context.Background(), path, testNow.Add(-period), testNow); err == nil {
		t.Error("a missing database should be an error")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("Read made %s", path)
	}
}

func TestReadOpensTheDatabaseReadOnly(t *testing.T) {
	f := newFakeDB(t, "sasl")
	if err := os.Chmod(f.path, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(f.path), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Dir(f.path), 0o755) })
	if _, err := Read(context.Background(), f.path, testNow.Add(-period), testNow); err != nil {
		t.Errorf("a read-only database and folder should be readable: %v", err)
	}
}
