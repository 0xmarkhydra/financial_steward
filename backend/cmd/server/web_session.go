package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
)

const webCookieName = "__Host-steward_session"
const webAuthHeader = "X-Steward-Web"

// Namespace hashes so a browser cookie cannot authenticate legacy bearer or MCP routes.
func webTokenHash(raw string) string {
	h := sha256.Sum256([]byte("web:" + raw))
	return hex.EncodeToString(h[:])
}

// Credentialed web requests require an explicit header and exact HTTPS first-party
// origin, including reads. Forms and untrusted sibling origins cannot use cookies.
func (a *server) webAuthMode(w http.ResponseWriter, r *http.Request) (bool, bool) {
	if r.Header.Get(webAuthHeader) == "" {
		return false, true
	}
	origin := r.Header.Get("Origin")
	if r.Header.Get(webAuthHeader) != "1" || !strings.HasPrefix(origin, "https://") || !a.origins[origin] || !strings.HasPrefix(r.URL.Path, "/api/v1/") || r.Header.Get("Authorization") != "" {
		fail(w, http.StatusForbidden, "Nguồn truy cập phiên web không hợp lệ.")
		return false, false
	}
	return true, true
}

func sessionCredential(r *http.Request, web bool) (hash, raw string, ok bool) {
	if web {
		cookie, err := r.Cookie(webCookieName)
		if err != nil || len(cookie.Value) != 43 {
			return "", "", false
		}
		return webTokenHash(cookie.Value), cookie.Value, true
	}
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "Bearer ") || len(auth) > 150 {
		return "", "", false
	}
	raw = strings.TrimPrefix(auth, "Bearer ")
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:]), raw, true
}

func setWebCookie(w http.ResponseWriter, raw string, expiry time.Time) {
	seconds := int(time.Until(expiry).Seconds())
	if seconds < 1 {
		seconds = 1
	}
	http.SetCookie(w, &http.Cookie{Name: webCookieName, Value: raw, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, Expires: expiry.UTC(), MaxAge: seconds})
}
func clearWebCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: webCookieName, Path: "/", HttpOnly: true, Secure: true, SameSite: http.SameSiteStrictMode, Expires: time.Unix(1, 0).UTC(), MaxAge: -1})
}
func (a *server) authReply(w http.ResponseWriter, status int, auth authResponse, web bool) {
	if web {
		setWebCookie(w, auth.Token, time.Now().Add(30*24*time.Hour))
		response(w, status, map[string]any{"user": auth.User})
		return
	}
	response(w, status, auth)
}
