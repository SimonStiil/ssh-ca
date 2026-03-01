package handler

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/SimonStiil/ssh-ca/internal/auth"
	"github.com/SimonStiil/ssh-ca/internal/ca"
)

type Handler struct {
	oidc          *auth.Provider
	ca            *ca.CA
	sessionSecret []byte
}

func New(oidcProvider *auth.Provider, caInstance *ca.CA, sessionSecret string) *Handler {
	return &Handler{
		oidc:          oidcProvider,
		ca:            caInstance,
		sessionSecret: []byte(sessionSecret),
	}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/", h.handleIndex)
	mux.HandleFunc("/login", h.handleLogin)
	mux.HandleFunc("/callback", h.handleCallback)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	return mux
}

func (h *Handler) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprintf(w, `<!doctype html>
<html>
<head><title>SSH Certificate Authority</title></head>
<body>
<h1>SSH Certificate Authority</h1>
<p>Click below to authenticate and download your 48-hour SSH certificate.</p>
<a href="/login"><button>Login with SSO</button></a>
</body>
</html>`)
}

func (h *Handler) handleLogin(w http.ResponseWriter, r *http.Request) {
	state, err := auth.GenerateState()
	if err != nil {
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	// Store state in a signed cookie
	mac := h.signValue(state)
	cookie := &http.Cookie{
		Name:     "oauth_state",
		Value:    state + "." + mac,
		Path:     "/",
		MaxAge:   300,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	}
	http.SetCookie(w, cookie)
	http.Redirect(w, r, h.oidc.AuthCodeURL(state), http.StatusFound)
}

func (h *Handler) handleCallback(w http.ResponseWriter, r *http.Request) {
	// Validate state
	stateCookie, err := r.Cookie("oauth_state")
	if err != nil {
		http.Error(w, "missing state cookie", http.StatusBadRequest)
		return
	}

	parts := strings.SplitN(stateCookie.Value, ".", 2)
	if len(parts) != 2 || !hmac.Equal([]byte(parts[1]), []byte(h.signValue(parts[0]))) {
		http.Error(w, "invalid state", http.StatusBadRequest)
		return
	}

	if r.URL.Query().Get("state") != parts[0] {
		http.Error(w, "state mismatch", http.StatusBadRequest)
		return
	}

	// Clear state cookie
	http.SetCookie(w, &http.Cookie{Name: "oauth_state", MaxAge: -1, Path: "/"})

	code := r.URL.Query().Get("code")
	if code == "" {
		http.Error(w, "missing code", http.StatusBadRequest)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	user, err := h.oidc.Exchange(ctx, code)
	if err != nil {
		slog.Error("oidc exchange failed", "err", err)
		http.Error(w, "authentication failed", http.StatusUnauthorized)
		return
	}

	if !h.oidc.HasRequiredGroup(user) {
		slog.Warn("user not in required group", "username", user.Username, "groups", user.Groups)
		http.Error(w, "access denied: not in required group", http.StatusForbidden)
		return
	}

	slog.Info("issuing certificate", "username", user.Username)

	privKey, cert, err := h.ca.Issue(user.Username)
	if err != nil {
		slog.Error("certificate issuance failed", "err", err)
		http.Error(w, "certificate generation failed", http.StatusInternalServerError)
		return
	}

	// Bundle as zip for easy download
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addFile := func(name string, data []byte) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}

	readme := fmt.Sprintf(`SSH Certificate for %s
Generated: %s
Valid for: 48 hours

Usage:
  1. Place id_ecdsa and id_ecdsa-cert.pub in ~/.ssh/
  2. chmod 600 ~/.ssh/id_ecdsa
  3. ssh -i ~/.ssh/id_ecdsa <hostname>
`, user.Username, time.Now().UTC().Format(time.RFC3339))

	_ = addFile("id_ecdsa", privKey)
	_ = addFile("id_ecdsa-cert.pub", cert)
	_ = addFile("README.txt", []byte(readme))

	if err := zw.Close(); err != nil {
		http.Error(w, "failed to create bundle", http.StatusInternalServerError)
		return
	}

	filename := fmt.Sprintf("ssh-cert-%s.zip", user.Username)
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("Content-Length", fmt.Sprintf("%d", buf.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
}

func (h *Handler) signValue(v string) string {
	mac := hmac.New(sha256.New, h.sessionSecret)
	mac.Write([]byte(v))
	return hex.EncodeToString(mac.Sum(nil))
}
