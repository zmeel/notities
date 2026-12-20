package fail2ban

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"
)

// schema is the part of the database of Fail2Ban (version 4) that Read uses,
// as fail2ban/server/database.py creates it.
const schema = `
CREATE TABLE fail2banDb(version INTEGER);
CREATE TABLE jails(name TEXT NOT NULL UNIQUE, enabled INTEGER NOT NULL DEFAULT 1);
CREATE TABLE bans(jail TEXT NOT NULL, ip TEXT, timeofban INTEGER NOT NULL, bantime INTEGER NOT NULL,
	bancount INTEGER NOT NULL default 1, data JSON, FOREIGN KEY(jail) REFERENCES jails(name));
CREATE TABLE bips(ip TEXT NOT NULL, jail TEXT NOT NULL, timeofban INTEGER NOT NULL, bantime INTEGER NOT NULL,
	bancount INTEGER NOT NULL default 1, data JSON, PRIMARY KEY(ip, jail), FOREIGN KEY(jail) REFERENCES jails(name));
INSERT INTO fail2banDb VALUES (4);`

// fakeDB is a database of Fail2Ban for tests.
type fakeDB struct {
	t    *testing.T
	db   *sql.DB
	path string
}

func newFakeDB(t *testing.T, jails ...string) *fakeDB {
	path := filepath.Join(t.TempDir(), "fail2ban.sqlite3")
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	f := &fakeDB{t: t, db: db, path: path}
	f.exec(schema)
	for _, jail := range jails {
		f.exec("INSERT INTO jails(name) VALUES (?)", jail)
	}
	return f
}

func (f *fakeDB) exec(query string, args ...any) {
	if _, err := f.db.Exec(query, args...); err != nil {
		f.t.Fatal(err)
	}
}

// ban adds a ban as Fail2Ban does: a row in bans, and the address in bips.
func (f *fakeDB) ban(jail, ip string, at time.Time, bantime time.Duration, count int) {
	f.exec("INSERT INTO bans(jail, ip, timeofban, bantime, bancount) VALUES (?, ?, ?, ?, ?)",
		jail, ip, at.Unix(), int64(bantime.Seconds()), count)
	f.exec("INSERT OR REPLACE INTO bips(ip, jail, timeofban, bantime, bancount) VALUES (?, ?, ?, ?, ?)",
		ip, jail, at.Unix(), int64(bantime.Seconds()), count)
}
