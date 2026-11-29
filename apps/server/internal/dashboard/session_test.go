package dashboard

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func login(h http.Handler, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", "/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func sessionCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == cookieName {
			return c
		}
	}
	t.Fatalf("no %s cookie in %v", cookieName, rec.Header()["Set-Cookie"])
	return nil
}

func withCookie(c *http.Cookie) func(*http.Request) {
	return func(r *http.Request) { r.AddCookie(c) }
}

func TestLoginSetsASessionThatOpensTheDashboard(t *testing.T) {
	h := Handler(&fakeSource{}, Options{Version: "1.2.3", Password: "pw"})

	page := do(h, "GET", "/login?next=%2F", "", nil)
	if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `name="password"`) {
		t.Fatalf("login page: %d", page.Code)
	}

	rec := login(h, url.Values{"password": {"pw"}, "next": {"/"}, "remember": {"1"}})
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("login: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	c := sessionCookie(t, rec)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.MaxAge != int(rememberTTL.Seconds()) {
		t.Fatalf("cookie flags: %+v", c)
	}

	if rec := do(h, "GET", "/", "", withCookie(c)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `data-auth="1"`) {
		t.Fatalf("/ with the cookie: %d", rec.Code)
	}
	if rec := do(h, "GET", "/api/state", "", withCookie(c)); rec.Code != http.StatusOK {
		t.Fatalf("/api/state with the cookie: %d", rec.Code)
	}
	if rec := do(h, "GET", "/login", "", withCookie(c)); rec.Code != http.StatusSeeOther {
		t.Fatalf("login page while signed in: %d, want a redirect", rec.Code)
	}
}

func TestWithoutRememberTheCookieEndsWithTheBrowser(t *testing.T) {
	h := Handler(&fakeSource{}, Options{Password: "pw"})
	c := sessionCookie(t, login(h, url.Values{"password": {"pw"}}))
	if c.MaxAge != 0 || !c.Expires.IsZero() {
		t.Fatalf("cookie should be a session cookie: %+v", c)
	}
}

func TestWrongPasswordShowsTheFormAgain(t *testing.T) {
	h := Handler(&fakeSource{}, Options{Password: "pw"})
	rec := login(h, url.Values{"password": {"nope"}, "next": {"/"}})
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Wrong password.") {
		t.Fatalf("wrong password: %d %s", rec.Code, rec.Body)
	}
	if len(rec.Result().Cookies()) != 0 {
		t.Fatal("a wrong password must not set a cookie")
	}
}

func TestUnauthenticatedAPIAnswers401(t *testing.T) {
	h := Handler(&fakeSource{}, Options{Password: "pw"})
	if rec := do(h, "GET", "/api/state", "", nil); rec.Code != http.StatusUnauthorized {
		t.Fatalf("/api/state signed out: %d", rec.Code)
	}
	bad := &http.Cookie{Name: cookieName, Value: "9999999999.forged"}
	if rec := do(h, "GET", "/api/state", "", withCookie(bad)); rec.Code != http.StatusUnauthorized {
		t.Fatalf("/api/state with a forged cookie: %d", rec.Code)
	}
}

func TestLogoutClearsTheCookie(t *testing.T) {
	h := Handler(&fakeSource{}, Options{Password: "pw"})
	rec := do(h, "POST", "/logout", "", nil)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("logout: %d to %q", rec.Code, rec.Header().Get("Location"))
	}
	if c := sessionCookie(t, rec); c.MaxAge >= 0 {
		t.Fatalf("logout cookie should expire it: %+v", c)
	}
}

func TestSessionsExpireAndDieWithThePassword(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	s := newSessions("pw")
	s.now = func() time.Time { return now }
	value := s.sign(now.Add(time.Hour))
	if !s.valid(value) {
		t.Fatal("fresh session should be valid")
	}
	now = now.Add(2 * time.Hour)
	if s.valid(value) {
		t.Fatal("expired session should be invalid")
	}
	other := newSessions("new password")
	other.now = func() time.Time { return now.Add(-2 * time.Hour) }
	if other.valid(value) {
		t.Fatal("a session signed with the old password should be invalid")
	}
	for _, bad := range []string{"", "nodot", "123.@@@", "abc." + strings.Split(value, ".")[1]} {
		if s.valid(bad) {
			t.Fatalf("%q should be invalid", bad)
		}
	}
}

func TestLimiterBlocksAfterTooManyFailures(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	l := &limiter{now: func() time.Time { return now }}
	for range maxFailures {
		if l.blocked() != 0 {
			t.Fatal("blocked too early")
		}
		l.fail()
	}
	if wait := l.blocked(); wait != failureWindow {
		t.Fatalf("blocked for %s, want %s", wait, failureWindow)
	}
	now = now.Add(failureWindow + time.Second)
	if l.blocked() != 0 {
		t.Fatal("still blocked after the window")
	}
}

func TestBlockedLoginAnswers429(t *testing.T) {
	a := newAuth("pw")
	a.pause = 0
	for range maxFailures {
		a.limiter.fail()
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/login", strings.NewReader("password=pw"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	a.login(rec, req)
	if rec.Code != http.StatusTooManyRequests || rec.Header().Get("Retry-After") == "" {
		t.Fatalf("blocked login: %d", rec.Code)
	}
}

func TestSafeNextStaysOnTheSite(t *testing.T) {
	for in, want := range map[string]string{
		"/":                 "/",
		"/?tab=jobs":        "/?tab=jobs",
		"":                  "/",
		"https://evil.test": "/",
		"//evil.test":       "/",
		"/\\evil.test":      "/",
		"/login":            "/",
	} {
		if got := safeNext(in); got != want {
			t.Errorf("safeNext(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNoPasswordMeansNoLogin(t *testing.T) {
	h := Handler(&fakeSource{}, Options{})
	if rec := do(h, "GET", "/", "", nil); rec.Code != http.StatusOK || strings.Contains(rec.Body.String(), `data-auth="1"`) {
		t.Fatalf("/ without a password set: %d", rec.Code)
	}
	if rec := do(h, "GET", "/login", "", nil); rec.Code != http.StatusSeeOther {
		t.Fatalf("/login without a password set: %d, want a redirect home", rec.Code)
	}
}
