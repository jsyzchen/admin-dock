package app

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"
)

func doRecordedJSON(t *testing.T, h http.Handler, method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	req.RemoteAddr = "127.0.0.1:12345"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAuthDisabledByDefault(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	auth, err := NewAuthManager(AuthConfig{}, store)
	if err != nil {
		t.Fatal(err)
	}
	if auth.Enabled() {
		t.Fatal("expected auth disabled when password is empty")
	}

	h := NewHandlerWithAuth(store, "", auth)

	rec := doRecordedJSON(t, h, http.MethodGet, "/api/auth/status", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	var status struct {
		Enabled       bool   `json:"enabled"`
		Authenticated bool   `json:"authenticated"`
		Username      string `json:"username"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Enabled || !status.Authenticated || status.Username != "" {
		t.Fatalf("unexpected auth status: %#v", status)
	}

	rec = doRecordedJSON(t, h, http.MethodGet, "/api/bookmarks", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("bookmarks status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Fatalf("Cache-Control = %q, want no-store", got)
	}
}

func TestAuthEnabledLifecycleAndProtection(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	auth, err := NewAuthManager(AuthConfig{
		Username:     "ops|admin",
		Password:     "s3cr3t#pass",
		SessionTTL:   time.Hour,
		CookieSecure: "auto",
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandlerWithAuth(store, "", auth)

	// Health stays public.
	if rec := doRecordedJSON(t, h, http.MethodGet, "/api/health", nil); rec.Code != http.StatusOK {
		t.Fatalf("health status = %d", rec.Code)
	}

	// Unauthenticated status reports enabled=true, authenticated=false.
	rec := doRecordedJSON(t, h, http.MethodGet, "/api/auth/status", nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"authenticated":false`) {
		t.Fatalf("unexpected unauth status: %d %s", rec.Code, rec.Body.String())
	}

	// Protected routes return 401 before ID parsing.
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/api/bookmarks"},
		{http.MethodPost, "/api/bookmarks"},
		{http.MethodPost, "/api/bookmarks/preview"},
		{http.MethodPut, "/api/bookmarks/not-a-number"},
		{http.MethodDelete, "/api/bookmarks/999"},
		{http.MethodGet, "/api/bookmarks/1/icon"},
	} {
		rec = doRecordedJSON(t, h, tc.method, tc.path, nil)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s status = %d, want 401", tc.method, tc.path, rec.Code)
		}
		if rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s missing no-store header", tc.method, tc.path)
		}
	}

	// Wrong password fails with 401.
	rec = doRecordedJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "ops|admin",
		"password": "wrong",
	})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong login status = %d, want 401", rec.Code)
	}

	// Correct login sets cookie and honors X-Forwarded-Proto for Secure flag.
	loginBody, _ := json.Marshal(map[string]string{
		"username": "ops|admin",
		"password": "s3cr3t#pass",
	})
	loginReq := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewReader(loginBody))
	loginReq.RemoteAddr = "127.0.0.1:12345"
	loginReq.Header.Set("Content-Type", "application/json")
	loginReq.Header.Set("X-Forwarded-Proto", "https")
	loginRec := httptest.NewRecorder()
	h.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login status = %d: %s", loginRec.Code, loginRec.Body.String())
	}

	cookies := loginRec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected 1 cookie, got %d", len(cookies))
	}
	sessionCookie := cookies[0]
	if sessionCookie.Name != sessionCookieName || !sessionCookie.HttpOnly || !sessionCookie.Secure || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", sessionCookie)
	}

	// Authenticated status returns username.
	rec = doRecordedJSON(t, h, http.MethodGet, "/api/auth/status", nil, sessionCookie)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"username":"ops|admin"`) {
		t.Fatalf("authenticated status = %d %s", rec.Code, rec.Body.String())
	}

	// Create bookmark with tags, credentials, notes, and custom icon.
	icon := base64.StdEncoding.EncodeToString([]byte("fake-png"))
	rec = doRecordedJSON(t, h, http.MethodPost, "/api/bookmarks", map[string]any{
		"url":         "grafana.example.com",
		"title":       "Grafana",
		"environment": "prod",
		"tags":        []string{"监控", "运维"},
		"username":    "admin",
		"password":    "pw123",
		"notes":       "仅内网",
		"iconData":    icon,
		"iconMime":    "image/png",
	}, sessionCookie)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d: %s", rec.Code, rec.Body.String())
	}
	var created Bookmark
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(created.Tags, []string{"监控", "运维"}) || created.Username != "admin" || created.Password != "pw123" || created.Notes != "仅内网" {
		t.Fatalf("unexpected created bookmark: %#v", created)
	}

	// Authenticated icon request must use private, no-cache and Vary: Cookie.
	rec = doRecordedJSON(t, h, http.MethodGet, "/api/bookmarks/"+idString(created.ID)+"/icon", nil, sessionCookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("icon status = %d", rec.Code)
	}
	if got := rec.Header().Get("Cache-Control"); got != "private, no-cache" {
		t.Fatalf("icon Cache-Control = %q, want private, no-cache", got)
	}
	if got := rec.Header().Get("Vary"); got != "Cookie" {
		t.Fatalf("icon Vary = %q, want Cookie", got)
	}

	// Changing password invalidates old session cookie automatically.
	rotatedAuth, err := NewAuthManager(AuthConfig{
		Username:   "ops|admin",
		Password:   "new-password",
		SessionTTL: time.Hour,
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	rotatedHandler := NewHandlerWithAuth(store, "", rotatedAuth)
	rec = doRecordedJSON(t, rotatedHandler, http.MethodGet, "/api/bookmarks", nil, sessionCookie)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected old cookie rejected after password change, got %d", rec.Code)
	}

	// Logout clears cookie.
	rec = doRecordedJSON(t, h, http.MethodPost, "/api/auth/logout", nil, sessionCookie)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("logout status = %d", rec.Code)
	}
	cleared := rec.Result().Cookies()
	if len(cleared) != 1 || cleared[0].MaxAge != -1 {
		t.Fatalf("expected cleared cookie, got %+v", cleared)
	}
}

func TestAuthLoginRateLimit(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	auth, err := NewAuthManager(AuthConfig{
		Username: "admin",
		Password: "secret",
	}, store)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandlerWithAuth(store, "", auth)

	for i := 0; i < rateLimitMaxFails; i++ {
		rec := doRecordedJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
			"username": "admin",
			"password": "bad",
		})
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d status = %d, want 401", i+1, rec.Code)
		}
	}

	rec := doRecordedJSON(t, h, http.MethodPost, "/api/auth/login", map[string]string{
		"username": "admin",
		"password": "secret",
	})
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate-limited status = %d, want 429", rec.Code)
	}
}

func TestAuthConfigFromEnvValidation(t *testing.T) {
	t.Setenv("AUTH_PASSWORD", "")
	t.Setenv("AUTH_USERNAME", "")
	t.Setenv("AUTH_SESSION_TTL", "")
	t.Setenv("AUTH_COOKIE_SECURE", "")

	cfg, err := AuthConfigFromEnv()
	if err != nil {
		t.Fatalf("empty env should succeed: %v", err)
	}
	if cfg.Username != "admin" || cfg.SessionTTL != defaultSessionTTL || cfg.CookieSecure != "auto" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}

	t.Setenv("AUTH_SESSION_TTL", "1m")
	if _, err := AuthConfigFromEnv(); err == nil {
		t.Fatal("expected error for TTL < 5m")
	}

	t.Setenv("AUTH_SESSION_TTL", "24h")
	t.Setenv("AUTH_COOKIE_SECURE", "invalid")
	if _, err := AuthConfigFromEnv(); err == nil {
		t.Fatal("expected error for invalid AUTH_COOKIE_SECURE")
	}
}
