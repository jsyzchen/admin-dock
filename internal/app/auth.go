package app

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookieName = "admin_dock_session"
	defaultSessionTTL = 168 * time.Hour
	minSessionTTL     = 5 * time.Minute
	rateLimitWindow   = 5 * time.Minute
	rateLimitMaxFails = 10
)

type AuthConfig struct {
	Username     string
	Password     string
	Secret       string
	SessionTTL   time.Duration
	CookieSecure string // "", "auto", "true", "false"
}

func AuthConfigFromEnv() (AuthConfig, error) {
	cfg := AuthConfig{
		Username:     strings.TrimSpace(os.Getenv("AUTH_USERNAME")),
		Password:     os.Getenv("AUTH_PASSWORD"),
		Secret:       strings.TrimSpace(os.Getenv("AUTH_SECRET")),
		SessionTTL:   defaultSessionTTL,
		CookieSecure: strings.ToLower(strings.TrimSpace(os.Getenv("AUTH_COOKIE_SECURE"))),
	}

	if cfg.Username == "" {
		cfg.Username = "admin"
	}

	if rawTTL := strings.TrimSpace(os.Getenv("AUTH_SESSION_TTL")); rawTTL != "" {
		parsed, err := time.ParseDuration(rawTTL)
		if err != nil {
			return AuthConfig{}, fmt.Errorf("invalid AUTH_SESSION_TTL %q: %w", rawTTL, err)
		}
		if parsed < minSessionTTL {
			return AuthConfig{}, fmt.Errorf("AUTH_SESSION_TTL must be at least %s", minSessionTTL)
		}
		cfg.SessionTTL = parsed
	}

	if cfg.CookieSecure == "" {
		cfg.CookieSecure = "auto"
	}
	if cfg.CookieSecure != "auto" && cfg.CookieSecure != "true" && cfg.CookieSecure != "false" {
		return AuthConfig{}, fmt.Errorf("invalid AUTH_COOKIE_SECURE %q: must be auto, true, or false", cfg.CookieSecure)
	}

	return cfg, nil
}

type AuthManager struct {
	enabled      bool
	username     string
	userHash     [32]byte
	passHash     [32]byte
	signingKey   []byte
	sessionTTL   time.Duration
	cookieSecure string
	now          func() time.Time

	mu       sync.Mutex
	failures map[string][]time.Time
}

func NewAuthManager(cfg AuthConfig, store *Store) (*AuthManager, error) {
	if cfg.Password == "" {
		return &AuthManager{
			enabled: false,
			now:     time.Now,
		}, nil
	}

	username := strings.TrimSpace(cfg.Username)
	if username == "" {
		username = "admin"
	}
	ttl := cfg.SessionTTL
	if ttl == 0 {
		ttl = defaultSessionTTL
	}
	if ttl < minSessionTTL {
		return nil, fmt.Errorf("session TTL must be at least %s", minSessionTTL)
	}
	cookieSecure := strings.ToLower(strings.TrimSpace(cfg.CookieSecure))
	if cookieSecure == "" {
		cookieSecure = "auto"
	}
	if cookieSecure != "auto" && cookieSecure != "true" && cookieSecure != "false" {
		return nil, fmt.Errorf("invalid cookieSecure mode %q", cookieSecure)
	}

	secret := strings.TrimSpace(cfg.Secret)
	if secret == "" {
		var err error
		if store != nil {
			secret, err = store.GetOrCreateMeta("auth_secret", generateRandomHex32)
		} else {
			secret, err = generateRandomHex32()
		}
		if err != nil {
			return nil, fmt.Errorf("initialize auth secret: %w", err)
		}
	}

	// Derive signing key from secret + credentials so changing AUTH_USERNAME or
	// AUTH_PASSWORD automatically invalidates previously issued cookies.
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(username))
	mac.Write([]byte{0})
	mac.Write([]byte(cfg.Password))

	return &AuthManager{
		enabled:      true,
		username:     username,
		userHash:     sha256.Sum256([]byte(username)),
		passHash:     sha256.Sum256([]byte(cfg.Password)),
		signingKey:   mac.Sum(nil),
		sessionTTL:   ttl,
		cookieSecure: cookieSecure,
		now:          time.Now,
		failures:     make(map[string][]time.Time),
	}, nil
}

func (a *AuthManager) Enabled() bool {
	return a != nil && a.enabled
}

func (a *AuthManager) VerifyCredentials(username, password string) bool {
	if !a.Enabled() {
		return true
	}
	uHash := sha256.Sum256([]byte(strings.TrimSpace(username)))
	pHash := sha256.Sum256([]byte(password))
	uOK := subtle.ConstantTimeCompare(uHash[:], a.userHash[:]) == 1
	pOK := subtle.ConstantTimeCompare(pHash[:], a.passHash[:]) == 1
	return uOK && pOK
}

func (a *AuthManager) AuthenticateRequest(r *http.Request) (string, bool) {
	if !a.Enabled() {
		return "", true
	}
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil || cookie.Value == "" {
		return "", false
	}
	return a.verifyToken(cookie.Value)
}

func (a *AuthManager) IssueSessionCookie(w http.ResponseWriter, r *http.Request) {
	if !a.Enabled() {
		return
	}
	token := a.signToken(a.username, a.now().Add(a.sessionTTL))
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   a.isSecureRequest(r),
		MaxAge:   int(a.sessionTTL.Seconds()),
	})
}

func (a *AuthManager) ClearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   a.isSecureRequest(r),
		MaxAge:   -1,
		Expires:  time.Unix(0, 0),
	})
}

func (a *AuthManager) IsRateLimited(r *http.Request) bool {
	if !a.Enabled() {
		return false
	}
	ip := clientIP(r)
	now := a.now()
	cutoff := now.Add(-rateLimitWindow)

	a.mu.Lock()
	defer a.mu.Unlock()
	kept := pruneTimestamps(a.failures[ip], cutoff)
	if len(kept) == 0 {
		delete(a.failures, ip)
		return false
	}
	a.failures[ip] = kept
	return len(kept) >= rateLimitMaxFails
}

func (a *AuthManager) RecordFailure(r *http.Request) {
	if !a.Enabled() {
		return
	}
	ip := clientIP(r)
	now := a.now()
	cutoff := now.Add(-rateLimitWindow)

	a.mu.Lock()
	defer a.mu.Unlock()

	// Periodic lazy cleanup if map grows large.
	if len(a.failures) > 256 {
		for k, times := range a.failures {
			pruned := pruneTimestamps(times, cutoff)
			if len(pruned) == 0 {
				delete(a.failures, k)
			} else {
				a.failures[k] = pruned
			}
		}
	}

	kept := pruneTimestamps(a.failures[ip], cutoff)
	a.failures[ip] = append(kept, now)
}

func (a *AuthManager) ClearFailures(r *http.Request) {
	if !a.Enabled() {
		return
	}
	ip := clientIP(r)
	a.mu.Lock()
	delete(a.failures, ip)
	a.mu.Unlock()
}

func (a *AuthManager) signToken(username string, expiresAt time.Time) string {
	payload := username + "|" + strconv.FormatInt(expiresAt.Unix(), 10)
	encodedPayload := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, a.signingKey)
	mac.Write([]byte(encodedPayload))
	encodedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encodedPayload + "." + encodedSig
}

func (a *AuthManager) verifyToken(token string) (string, bool) {
	dot := strings.IndexByte(token, '.')
	if dot <= 0 || dot >= len(token)-1 {
		return "", false
	}
	encodedPayload := token[:dot]
	encodedSig := token[dot+1:]
	if strings.ContainsRune(encodedSig, '.') {
		return "", false
	}

	sig, err := base64.RawURLEncoding.DecodeString(encodedSig)
	if err != nil {
		return "", false
	}
	mac := hmac.New(sha256.New, a.signingKey)
	mac.Write([]byte(encodedPayload))
	expected := mac.Sum(nil)
	if !hmac.Equal(sig, expected) {
		return "", false
	}

	rawPayload, err := base64.RawURLEncoding.DecodeString(encodedPayload)
	if err != nil {
		return "", false
	}
	payload := string(rawPayload)
	sep := strings.LastIndexByte(payload, '|')
	if sep <= 0 || sep >= len(payload)-1 {
		return "", false
	}
	username := payload[:sep]
	expUnix, err := strconv.ParseInt(payload[sep+1:], 10, 64)
	if err != nil {
		return "", false
	}
	if a.now().Unix() >= expUnix {
		return "", false
	}
	uHash := sha256.Sum256([]byte(username))
	if subtle.ConstantTimeCompare(uHash[:], a.userHash[:]) != 1 {
		return "", false
	}
	return username, true
}

func (a *AuthManager) isSecureRequest(r *http.Request) bool {
	if a == nil {
		return false
	}
	switch a.cookieSecure {
	case "true":
		return true
	case "false":
		return false
	default:
		if r.TLS != nil {
			return true
		}
		proto := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Forwarded-Proto")))
		if comma := strings.IndexByte(proto, ','); comma >= 0 {
			proto = strings.TrimSpace(proto[:comma])
		}
		return proto == "https"
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err == nil && host != "" {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func pruneTimestamps(items []time.Time, cutoff time.Time) []time.Time {
	if len(items) == 0 {
		return nil
	}
	kept := items[:0]
	for _, ts := range items {
		if ts.After(cutoff) {
			kept = append(kept, ts)
		}
	}
	return kept
}

func generateRandomHex32() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", errors.New("generate random bytes failed")
	}
	return hex.EncodeToString(buf), nil
}
