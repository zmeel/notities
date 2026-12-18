package store

import (
	"context"
	"fmt"
	"time"
)

// CreateSession stores a login session. Only a hash of the token is stored,
// so a copy of the database cannot be used to log in.
func (s *Store) CreateSession(ctx context.Context, tokenHash string, expires time.Time) error {
	const insert = `INSERT INTO sessions (token_hash, expires_at) VALUES (?, ?)`
	if _, err := s.db.ExecContext(ctx, insert, tokenHash, expires.Unix()); err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// SessionValid reports whether a session exists and has not expired.
func (s *Store) SessionValid(ctx context.Context, tokenHash string) (bool, error) {
	var count int
	const query = `SELECT COUNT(*) FROM sessions WHERE token_hash = ? AND expires_at > ?`
	if err := s.db.QueryRowContext(ctx, query, tokenHash, now()).Scan(&count); err != nil {
		return false, fmt.Errorf("check session: %w", err)
	}
	return count > 0, nil
}

// DeleteSession logs a session out.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// DeleteExpiredSessions removes sessions that can no longer be used.
func (s *Store) DeleteExpiredSessions(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?`, now()); err != nil {
		return fmt.Errorf("delete expired sessions: %w", err)
	}
	return nil
}

// DeleteAllSessions logs out every device.
func (s *Store) DeleteAllSessions(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions`); err != nil {
		return fmt.Errorf("delete all sessions: %w", err)
	}
	return nil
}
