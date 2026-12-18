package web

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	sessionCookie   = "notities_session"
	sessionDuration = 30 * 24 * time.Hour
	maxFailures     = 5 // wrong passwords per IP address per minute
)

// requireLogin lets requests with a valid session through and sends
// everyone else to the login page.
func (s *Server) requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(sessionCookie)
		if err == nil {
			valid, err := s.store.SessionValid(r.Context(), hashToken(cookie.Value))
			if err != nil {
				s.fail(w, r, err)
				return
			}
			if valid {
				allowSlowUpload(w, r)
				next.ServeHTTP(w, r)
				return
			}
		}
		redirect(w, r, "/login")
	})
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.execute(w, r, "login", "layout.html", &page{Title: "Inloggen"}, http.StatusOK)
}

// login checks the password and starts a session.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !s.limiter.allow(ip) {
		s.loginError(w, r, "Te veel pogingen. Wacht een minuut en probeer het opnieuw.", http.StatusTooManyRequests)
		return
	}
	// A login is a few bytes; a larger body is not read at all.
	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
	if !s.passwordMatches(r.PostFormValue("password")) {
		s.limiter.recordFailure(ip)
		s.loginError(w, r, "Dat wachtwoord klopt niet.", http.StatusUnauthorized)
		return
	}
	if err := s.startSession(w, r); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, "/")
}

func (s *Server) loginError(w http.ResponseWriter, r *http.Request, message string, status int) {
	s.execute(w, r, "login", "layout.html", &page{Title: "Inloggen", Data: message}, status)
}

// passwordMatches compares hashes in constant time, so the time an answer
// takes reveals nothing about the password.
func (s *Server) passwordMatches(password string) bool {
	given, want := sha256.Sum256([]byte(password)), sha256.Sum256([]byte(s.cfg.Password))
	return s.cfg.Password != "" && subtle.ConstantTimeCompare(given[:], want[:]) == 1
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request) error {
	token, err := newToken()
	if err != nil {
		return err
	}
	expires := time.Now().Add(sessionDuration)
	if err := s.store.CreateSession(r.Context(), hashToken(token), expires); err != nil {
		return err
	}
	http.SetCookie(w, s.sessionCookie(token, expires))
	return s.store.DeleteExpiredSessions(r.Context())
}

func (s *Server) sessionCookie(value string, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	}
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := s.store.DeleteSession(r.Context(), hashToken(cookie.Value)); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	http.SetCookie(w, s.sessionCookie("", time.Unix(0, 0)))
	redirect(w, r, "/login")
}

// newToken returns 32 random bytes as hex.
func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// clientIP is the address of the direct peer. Behind a reverse proxy all
// requests share one address, which still limits password guessing.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// loginLimiter remembers recent wrong passwords per IP address.
type loginLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{failures: make(map[string][]time.Time)}
}

// allow reports whether ip may try again, and forgets old failures.
func (l *loginLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-time.Minute)
	recent := l.failures[ip][:0]
	for _, at := range l.failures[ip] {
		if at.After(cutoff) {
			recent = append(recent, at)
		}
	}
	l.failures[ip] = recent
	return len(recent) < maxFailures
}

func (l *loginLimiter) recordFailure(ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures[ip] = append(l.failures[ip], time.Now())
}
