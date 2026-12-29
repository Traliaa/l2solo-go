package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/time/rate"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

const playerCookie = "solo_player"

func (p *publicPortal) authRoutes(mux *http.ServeMux) {
	a := p.auth
	limit := rate.NewLimiter(3, 12)
	mux.HandleFunc("GET /auth/login", func(w http.ResponseWriter, r *http.Request) {
		if !limit.Allow() {
			w.WriteHeader(429)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			w.WriteHeader(403)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
		defer cancel()
		cfg, _, err := a.config(ctx)
		if err != nil {
			http.Redirect(w, r, "/?login=offline", http.StatusSeeOther)
			return
		}
		cfg.Scopes = []string{"openid", "email"}
		a.lookup(r, flowName, true)
		f := ticket{expires: time.Now().Add(15 * time.Minute), state: rand.Text(), nonce: rand.Text(), verifier: oauth2.GenerateVerifier()}
		if !a.issue(w, flowName, f) {
			w.WriteHeader(429)
			return
		}
		opts := []oauth2.AuthCodeOption{oidc.Nonce(f.nonce), oauth2.S256ChallengeOption(f.verifier)}
		if r.URL.Query().Get("register") == "1" {
			opts = append(opts, oauth2.SetAuthURLParam("prompt", "create"))
		} else {
			opts = append(opts, oauth2.SetAuthURLParam("prompt", "login"))
		}
		http.Redirect(w, r, cfg.AuthCodeURL(f.state, opts...), http.StatusSeeOther)
	})
	mux.HandleFunc("GET /auth/callback", p.callback)
	mux.HandleFunc("GET /api/me", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		f, ok := a.lookup(r, playerCookie, false)
		if !ok {
			_, _ = w.Write([]byte("{}"))
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		name, err := storage.New(p.db).PortalPlayer(ctx, f.subject)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			w.WriteHeader(503)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"signedIn": true, "username": name})
	})
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != a.origin {
			w.WriteHeader(403)
			return
		}
		a.lookup(r, playerCookie, true)
		a.lookup(r, flowName, true)
		a.cookie(w, playerCookie, "", -1)
		a.cookie(w, flowName, "", -1)
		w.WriteHeader(204)
	})
}

func (p *publicPortal) callback(w http.ResponseWriter, r *http.Request) {
	a := p.auth
	fail := func() { http.Redirect(w, r, "/?login=failed", http.StatusSeeOther) }
	f, ok := a.lookup(r, flowName, true)
	a.cookie(w, flowName, "", -1)
	q := r.URL.Query()
	if !ok || q.Get("state") != f.state || q.Get("code") == "" || q.Has("error") || q.Has("iss") && q.Get("iss") != a.issuer {
		fail()
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	cfg, provider, err := a.config(ctx)
	if err != nil {
		fail()
		return
	}
	token, err := cfg.Exchange(ctx, q.Get("code"), oauth2.VerifierOption(f.verifier))
	if err != nil {
		fail()
		return
	}
	raw, _ := token.Extra("id_token").(string)
	id, err := provider.VerifierContext(ctx, &oidc.Config{ClientID: a.client}).Verify(ctx, raw)
	if err != nil || id.Nonce != f.nonce || id.Subject == "" || len(id.Subject) > 255 {
		fail()
		return
	}
	var claims struct {
		Verified bool `json:"email_verified"`
	}
	if id.Claims(&claims) != nil || !claims.Verified {
		http.Redirect(w, r, "/?login=verify", http.StatusSeeOther)
		return
	}
	a.lookup(r, playerCookie, true)
	if !a.issue(w, playerCookie, ticket{subject: id.Subject, expires: time.Now().Add(15 * time.Minute)}) {
		w.WriteHeader(429)
		return
	}
	http.Redirect(w, r, "/#account", http.StatusSeeOther)
}

// Link only newly created accounts. A failed or duplicate link rolls back the
// login and its audit event together. Existing characters cannot be claimed.
func (p *publicPortal) link(ctx context.Context, subject, name string, password []byte) error {
	tx, err := p.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	err = p.accounts.RegisterIn(ctx, tx, name, password, "portal")
	if err != nil {
		return err
	}
	n, err := storage.New(tx).LinkPortalPlayer(ctx, storage.LinkPortalPlayerParams{Subject: subject, Username: strings.ToLower(name)})
	if err != nil {
		return err
	}
	if n != 1 {
		return login.ErrDuplicate
	}
	return tx.Commit()
}
