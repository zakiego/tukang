package dashboard

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Sessions are stateless: the cookie holds its own expiry and an HMAC of it,
// keyed from TUKANG_PASSWORD. Tukang keeps no session store, and changing the
// password signs everyone out.
const (
	cookieName     = "tukang_session"
	sessionTTL     = 12 * time.Hour
	rememberTTL    = 30 * 24 * time.Hour
	failureWindow  = 10 * time.Minute
	maxFailures    = 20
	failureLatency = time.Second
)

type sessions struct {
	key []byte
	now func() time.Time
}

func newSessions(password string) *sessions {
	sum := sha256.Sum256([]byte("tukang-session-v1:" + password))
	return &sessions{key: sum[:], now: time.Now}
}

func (s *sessions) sign(expires time.Time) string {
	payload := strconv.FormatInt(expires.Unix(), 10)
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(payload))
	return payload + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s *sessions) valid(value string) bool {
	payload, sig, ok := strings.Cut(value, ".")
	if !ok {
		return false
	}
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, s.key)
	mac.Write([]byte(payload))
	if !hmac.Equal(got, mac.Sum(nil)) {
		return false
	}
	unix, err := strconv.ParseInt(payload, 10, 64)
	return err == nil && s.now().Before(time.Unix(unix, 0))
}

// cookie returns the session cookie for a login. remember picks a 30-day
// cookie that survives a browser restart; otherwise it lasts 12 hours.
func (s *sessions) cookie(r *http.Request, remember bool) *http.Cookie {
	ttl := sessionTTL
	if remember {
		ttl = rememberTTL
	}
	expires := s.now().Add(ttl)
	c := &http.Cookie{
		Name:     cookieName,
		Value:    s.sign(expires),
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	}
	if remember {
		c.Expires = expires
		c.MaxAge = int(ttl.Seconds())
	}
	return c
}

func clearCookie(r *http.Request) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode}
}

// isHTTPS reports whether the browser reached Tukang over HTTPS, directly or
// through a proxy or tunnel that sets X-Forwarded-Proto.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

// limiter counts failed logins across all clients. Behind a proxy or tunnel
// every request has the same remote address, and a client-sent header can be
// forged, so a per-client count would protect nothing. Past maxFailures in
// failureWindow, logins answer 429 until the oldest failure ages out.
type limiter struct {
	mu       sync.Mutex
	failures []time.Time
	now      func() time.Time
}

func (l *limiter) prune() {
	cutoff := l.now().Add(-failureWindow)
	i := 0
	for i < len(l.failures) && l.failures[i].Before(cutoff) {
		i++
	}
	l.failures = l.failures[i:]
}

// blocked returns how long until a login may be tried again, or 0.
func (l *limiter) blocked() time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune()
	if len(l.failures) < maxFailures {
		return 0
	}
	return l.failures[0].Add(failureWindow).Sub(l.now())
}

func (l *limiter) fail() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.prune()
	l.failures = append(l.failures, l.now())
}
