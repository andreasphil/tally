package main

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	sessionCookie       = "session"
	sessionLifetime     = 30 * 24 * time.Hour
	sessionRenewalAfter = 24 * time.Hour
)

type auth struct {
	store         *store
	username      string
	passwordHash  []byte
	secureCookies bool
	mu            sync.Mutex
}

func newAuth(store *store, username, passwordHash string, secureCookies bool) (*auth, error) {
	hash := []byte(passwordHash)
	if _, err := bcrypt.Cost(hash); err != nil {
		return nil, fmt.Errorf("invalid password hash: %w", err)
	}

	return &auth{
		store:         store,
		username:      username,
		passwordHash:  hash,
		secureCookies: secureCookies,
	}, nil
}

func (a *auth) verify(username, password string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()

	passwordOK := bcrypt.CompareHashAndPassword(a.passwordHash, []byte(password)) == nil
	usernameOK := subtle.ConstantTimeCompare([]byte(username), []byte(a.username)) == 1
	return passwordOK && usernameOK
}

func (a *auth) login(w http.ResponseWriter, r *http.Request) error {
	token := rand.Text()
	expiresAt := time.Now().Add(sessionLifetime)

	if err := a.store.SaveSession(r.Context(), a.hashToken(token), expiresAt); err != nil {
		return err
	}

	a.setCookie(w, token, sessionLifetime)
	return nil
}

func (a *auth) logout(w http.ResponseWriter, r *http.Request) error {
	if cookie, err := r.Cookie(sessionCookie); err == nil {
		if err := a.store.DeleteSession(r.Context(), a.hashToken(cookie.Value)); err != nil {
			return err
		}
	}

	a.setCookie(w, "", -1)
	return nil
}

func (a *auth) authenticate(w http.ResponseWriter, r *http.Request) (bool, error) {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil {
		return false, nil
	}

	tokenHash := a.hashToken(cookie.Value)
	expiresAt, err := a.store.GetSessionExpiry(r.Context(), tokenHash)
	if errors.Is(err, errNotFound) {
		return false, nil
	}
	if err != nil {
		return false, err
	}

	remaining := time.Until(expiresAt)
	if remaining <= 0 {
		return false, nil
	}

	if remaining < sessionLifetime-sessionRenewalAfter {
		if err := a.store.SaveSession(r.Context(), tokenHash, time.Now().Add(sessionLifetime)); err != nil {
			return false, err
		}
		a.setCookie(w, cookie.Value, sessionLifetime)
	}

	return true, nil
}

func (a *auth) require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok, err := a.authenticate(w, r)
		if err != nil {
			serverError(w, r, err)
			return
		}

		if !ok {
			if r.Method == http.MethodDelete {
				http.Error(w, http.StatusText(http.StatusUnauthorized), http.StatusUnauthorized)
				return
			}
			http.Redirect(w, r, "/login", http.StatusSeeOther)
			return
		}

		w.Header().Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

func (a *auth) setCookie(w http.ResponseWriter, value string, lifetime time.Duration) {
	maxAge := int(lifetime.Seconds())
	if lifetime < 0 {
		maxAge = -1
	}

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   a.secureCookies,
		SameSite: http.SameSiteLaxMode,
	})
}

// hashToken keys the hash with the password hash, so changing the password ends all sessions.
func (a *auth) hashToken(token string) string {
	mac := hmac.New(sha256.New, a.passwordHash)
	mac.Write([]byte(token))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *store) GetSessionExpiry(ctx context.Context, tokenHash string) (time.Time, error) {
	var expiresAt int64
	err := s.db.QueryRowContext(ctx,
		"SELECT expires_at FROM sessions WHERE token_hash = ?", tokenHash).Scan(&expiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, errNotFound
	}
	return time.Unix(expiresAt, 0), err
}

func (s *store) SaveSession(ctx context.Context, tokenHash string, expiresAt time.Time) error {
	if _, err := s.db.ExecContext(ctx,
		"DELETE FROM sessions WHERE expires_at <= ?", time.Now().Unix()); err != nil {
		return err
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sessions (token_hash, expires_at) VALUES (?, ?)
		ON CONFLICT (token_hash) DO UPDATE SET expires_at = excluded.expires_at`,
		tokenHash, expiresAt.Unix())
	return err
}

func (s *store) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token_hash = ?", tokenHash)
	return err
}
