// Package fail2ban reads the bans from the database of Fail2Ban and keeps a
// daily summary of them in a note.
package fail2ban

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite" // registers the "sqlite" database/sql driver
)

// Ban is one row of the bans table of Fail2Ban.
type Ban struct {
	Jail  string
	IP    string
	At    time.Time
	Count int // bancount: how often Fail2Ban has banned this address, this time included
}

// Snapshot is what the database of Fail2Ban holds at one moment.
type Snapshot struct {
	Jails  []string       // the enabled jails
	Bans   []Ban          // the bans since the start of the period, oldest first
	Banned map[string]int // the number of addresses banned right now, per jail
}

// Read reads the bans since the given time from the database at path. The
// database is opened read-only and only queried: Fail2Ban keeps its journal
// in memory (journal_mode MEMORY), so there is no journal file to roll back,
// and a read-only mount is enough.
func Read(ctx context.Context, path string, since, now time.Time) (Snapshot, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(5000)&_pragma=query_only(1)")
	if err != nil {
		return Snapshot{}, fmt.Errorf("open %s: %w", path, err)
	}
	defer db.Close()
	jails, err := readJails(ctx, db)
	if err != nil {
		return Snapshot{}, err
	}
	bans, err := readBans(ctx, db, since)
	if err != nil {
		return Snapshot{}, err
	}
	banned, err := readBanned(ctx, db, now)
	return Snapshot{Jails: jails, Bans: bans, Banned: banned}, err
}

func readJails(ctx context.Context, db *sql.DB) ([]string, error) {
	rows, err := db.QueryContext(ctx, "SELECT name FROM jails WHERE enabled = 1 ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("read jails: %w", err)
	}
	defer rows.Close()
	var jails []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("read jails: %w", err)
		}
		jails = append(jails, name)
	}
	return jails, rows.Err()
}

func readBans(ctx context.Context, db *sql.DB, since time.Time) ([]Ban, error) {
	rows, err := db.QueryContext(ctx, "SELECT jail, COALESCE(ip, ''), timeofban, bancount FROM bans "+
		"WHERE timeofban >= ? ORDER BY timeofban", since.Unix())
	if err != nil {
		return nil, fmt.Errorf("read bans: %w", err)
	}
	defer rows.Close()
	var bans []Ban
	for rows.Next() {
		var b Ban
		var at int64
		if err := rows.Scan(&b.Jail, &b.IP, &at, &b.Count); err != nil {
			return nil, fmt.Errorf("read bans: %w", err)
		}
		b.At = time.Unix(at, 0)
		bans = append(bans, b)
	}
	return bans, rows.Err()
}

// readBanned counts the addresses that are banned at the given time. A
// bantime below zero is a permanent ban.
func readBanned(ctx context.Context, db *sql.DB, now time.Time) (map[string]int, error) {
	rows, err := db.QueryContext(ctx, "SELECT jail, COUNT(*) FROM bips "+
		"WHERE bantime < 0 OR timeofban + bantime > ? GROUP BY jail", now.Unix())
	if err != nil {
		return nil, fmt.Errorf("read current bans: %w", err)
	}
	defer rows.Close()
	banned := map[string]int{}
	for rows.Next() {
		var jail string
		var n int
		if err := rows.Scan(&jail, &n); err != nil {
			return nil, fmt.Errorf("read current bans: %w", err)
		}
		banned[jail] = n
	}
	return banned, rows.Err()
}
