package web

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net"
	"net/http"
	"slices"
	"sync"
	"time"
)

const (
	sessionCookie   = "notities_session"
	sessionDuration = 30 * 24 * time.Hour
	maxFailures     = 5 // login attempts per IP address per minute; a right password is not counted
)

// requireLogin lets requests with a valid session through and sends
// everyone else to the login page.
func (s *Server) requireLogin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(s.cookieName(sessionCookie))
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
		redirect(w, r, loginURL(r))
	})
}

// loginData feeds the login page: what went wrong, and where to go next.
type loginData struct{ Error, Back string }

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	s.showLogin(w, r, "", http.StatusOK)
}

func (s *Server) showLogin(w http.ResponseWriter, r *http.Request, problem string, status int) {
	data := loginData{Error: problem, Back: pageAfterLogin(r)}
	s.execute(w, r, "login", "layout.html", &page{Title: "Inloggen", Data: data}, status)
}

// login checks the password and starts a session. The form is read before
// the limiter counts the attempt, so a slow body cannot hold a free attempt
// while others are checked.
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	password := loginPassword(w, r)
	ip := clientIP(r)
	attempt, ok := s.limiter.reserve(ip)
	if !ok {
		s.showLogin(w, r, "Te veel pogingen. Wacht een minuut en probeer het opnieuw.", http.StatusTooManyRequests)
		return
	}
	if !s.passwordMatches(password) {
		s.showLogin(w, r, "Dat wachtwoord klopt niet.", http.StatusUnauthorized)
		return
	}
	s.limiter.forgive(ip, attempt)
	if err := s.startSession(w, r); err != nil {
		s.fail(w, r, err)
		return
	}
	redirect(w, r, cmp.Or(pageAfterLogin(r), "/"))
}

// loginPassword reads the password from the form. A login is a few bytes;
// a larger body is not read at all.
func loginPassword(w http.ResponseWriter, r *http.Request) string {
	r.Body = http.MaxBytesReader(w, r.Body, maxLoginBody)
	return r.PostFormValue("password")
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
	http.SetCookie(w, s.cookie(sessionCookie, token, expires))
	return s.store.DeleteExpiredSessions(r.Context())
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(s.cookieName(sessionCookie)); err == nil {
		if err := s.store.DeleteSession(r.Context(), hashToken(cookie.Value)); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	http.SetCookie(w, s.cookie(sessionCookie, "", time.Unix(0, 0)))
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

// loginLimiter remembers recent login attempts per IP address: wrong ones,
// and ones still being checked.
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string][]time.Time)}
}

// reserve counts an attempt for ip before its password is checked, in one
// step with the check against the limit, so parallel requests cannot all get
// through before the first failure is counted. It reports false when ip has
// had too many attempts in the last minute.
func (l *loginLimiter) reserve(ip string) (time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	recent := l.recent(ip, now)
	if len(recent) >= maxFailures {
		return now, false
	}
	l.attempts[ip] = append(recent, now)
	return now, true
}

// recent forgets the attempts of ip older than a minute and returns the rest.
// The caller holds the lock.
func (l *loginLimiter) recent(ip string, now time.Time) []time.Time {
	cutoff := now.Add(-time.Minute)
	recent := slices.DeleteFunc(l.attempts[ip], func(at time.Time) bool { return !at.After(cutoff) })
	if len(recent) == 0 {
		delete(l.attempts, ip)
		return nil
	}
	l.attempts[ip] = recent
	return recent
}

// forgive takes back a reserved attempt whose password was right.
func (l *loginLimiter) forgive(ip string, attempt time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	// Only this one: another attempt may have started at the same instant.
	if i := slices.IndexFunc(l.attempts[ip], attempt.Equal); i >= 0 {
		l.attempts[ip] = slices.Delete(l.attempts[ip], i, i+1)
	}
	if len(l.attempts[ip]) == 0 {
		delete(l.attempts, ip)
	}
}
