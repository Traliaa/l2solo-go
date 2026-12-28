package main

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/time/rate"
)

const sessionName = "solo_session"
const flowName = "solo_login"

type ticket struct {
	rolling                         *rollingSession
	expires                         time.Time
	subject, state, nonce, verifier string
	admin, world, localWorld        bool
}
type auth struct {
	files                  *sessionFiles
	issuer, client, origin string
	roles                  map[string]bool
	mu                     sync.Mutex
	provider               *oidc.Provider
	sessions, flows        map[string]ticket
}

func newAuth() (*auth, error) {
	a := &auth{issuer: os.Getenv("OIDC_ISSUER"), client: os.Getenv("OIDC_CLIENT_ID"), origin: os.Getenv("PANEL_ORIGIN"), roles: map[string]bool{}, sessions: map[string]ticket{}, flows: map[string]ticket{}}
	if a.client == "" {
		a.client = "l2solo-go"
	}
	if a.origin == "" {
		a.origin = "http://127.0.0.1:18088"
	}
	u, err := url.Parse(a.issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("set HTTPS OIDC_ISSUER")
	}
	u, err = url.Parse(a.origin)
	if err != nil || u.Host == "" || a.origin != u.Scheme+"://"+u.Host || u.Scheme != "https" && (u.Scheme != "http" || u.Hostname() != "127.0.0.1") {
		return nil, errors.New("invalid PANEL_ORIGIN")
	}
	for _, key := range []string{"OIDC_ADMIN_SUBJECTS", "OIDC_OBSERVER_SUBJECTS"} {
		for _, s := range strings.Split(os.Getenv(key), ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if _, ok := a.roles[s]; ok {
				return nil, errors.New("duplicate OIDC subject")
			}
			a.roles[s] = key == "OIDC_ADMIN_SUBJECTS"
		}
		if len(a.roles) == 0 {
			return nil, errors.New("set OIDC_ADMIN_SUBJECTS")
		}
	}
	a.files = newFiles(os.Getenv("STATE_DIRECTORY"), a.issuer+"|"+a.client)
	return a, nil
}

// Discover only on login. A Keycloak outage must not prevent service startup.
func (a *auth) config(ctx context.Context) (*oauth2.Config, *oidc.Provider, error) {
	a.mu.Lock()
	p := a.provider
	a.mu.Unlock()
	if p == nil {
		var err error
		p, err = oidc.NewProvider(ctx, a.issuer)
		if err != nil {
			return nil, nil, err
		}
		a.mu.Lock()
		a.provider = p
		a.mu.Unlock()
	}
	ep := p.Endpoint()
	ep.AuthStyle = oauth2.AuthStyleInParams
	return &oauth2.Config{ClientID: a.client, Endpoint: ep, RedirectURL: a.origin + "/auth/callback", Scopes: []string{oidc.ScopeOpenID}}, p, nil
}

func (a *auth) cookie(w http.ResponseWriter, name, value string, ttl int) {
	path := "/"
	if name == flowName {
		path = "/auth"
	}
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: path, MaxAge: ttl, SameSite: http.SameSiteLaxMode, HttpOnly: true, Secure: strings.HasPrefix(a.origin, "https://")})
}
func (a *auth) issue(w http.ResponseWriter, name string, entry ticket) bool {
	if a.files != nil && name == sessionName && entry.rolling != nil {
		id := "v3." + oauth2.GenerateVerifier()
		ttl := int(time.Until(entry.expires).Seconds())
		if ttl < 1 || a.files.create(id, entry.rolling) != nil {
			return false
		}
		a.cookie(w, name, id, ttl)
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	entries := a.sessions
	if name == flowName {
		entries = a.flows
	}
	now := time.Now()
	for id, t := range entries {
		if !now.Before(t.expires) {
			delete(entries, id)
		}
	}
	seconds := int(entry.expires.Sub(now).Seconds())
	if len(entries) >= 512 || seconds < 1 {
		return false
	}
	id := rand.Text()
	entries[id] = entry
	a.cookie(w, name, id, seconds)
	return true
}
func (a *auth) lookup(r *http.Request, name string, consume bool) (ticket, bool) {
	c, err := r.Cookie(name)
	if err != nil {
		return ticket{}, false
	}
	if name == sessionName && a.files != nil && strings.HasPrefix(c.Value, "v3.") {
		if consume {
			return ticket{}, a.files.revoke(c.Value) == nil
		}
		sub, ok := a.files.resume(r.Context(), c.Value, func(ctx context.Context) (*oauth2.Config, *oidc.IDTokenVerifier, error) {
			cfg, p, err := a.config(ctx)
			if err != nil {
				return nil, nil, err
			}
			return cfg, p.Verifier(&oidc.Config{ClientID: a.client}), nil
		}, func(sub string) bool { _, found := a.roles[sub]; return found })
		if !ok {
			return ticket{}, false
		}
		return ticket{subject: sub, admin: a.roles[sub]}, true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	entries := a.sessions
	if name == flowName {
		entries = a.flows
	}
	t, ok := entries[c.Value]
	if !ok || !time.Now().Before(t.expires) {
		delete(entries, c.Value)
		return ticket{}, false
	}
	if consume {
		delete(entries, c.Value)
	} else if t.rolling != nil {
		a.mu.Unlock()
		valid := t.rolling.valid(r.Context())
		a.mu.Lock()
		if !valid || entries[c.Value].rolling != t.rolling {
			return ticket{}, false
		}
	}
	return t, true
}

func (a *auth) forget(r *http.Request) bool {
	if c, e := r.Cookie(sessionName); e == nil && strings.HasPrefix(c.Value, "v3.") && a.files != nil {
		return a.files.revoke(c.Value) == nil
	}
	a.lookup(r, sessionName, true)
	return true
}
func (a *auth) routes(mux *http.ServeMux) {
	limit := rate.NewLimiter(2, 10)
	mux.HandleFunc("GET /auth/login", func(w http.ResponseWriter, r *http.Request) {
		if !limit.Allow() {
			w.WriteHeader(429)
			return
		}
		if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			w.WriteHeader(403)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		cfg, _, err := a.config(ctx)
		if err != nil {
			http.Redirect(w, r, "/?login=offline", http.StatusSeeOther)
			return
		}
		a.lookup(r, flowName, true)
		dest := r.URL.Query().Get("next")
		f := ticket{world: dest == "world", localWorld: dest == "world-local", expires: time.Now().Add(5 * time.Minute), state: rand.Text(), nonce: rand.Text(), verifier: oauth2.GenerateVerifier()}
		if !a.issue(w, flowName, f) {
			w.WriteHeader(429)
			return
		}
		http.Redirect(w, r, cfg.AuthCodeURL(f.state, oidc.Nonce(f.nonce), oauth2.S256ChallengeOption(f.verifier)), http.StatusSeeOther)
	})
	mux.HandleFunc("GET /auth/callback", a.callback)
	mux.HandleFunc("POST /api/logout", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Origin") != a.origin {
			w.WriteHeader(403)
			return
		}
		if !a.forget(r) {
			w.WriteHeader(503)
			return
		}
		a.lookup(r, flowName, true)
		a.cookie(w, sessionName, "", -1)
		a.cookie(w, flowName, "", -1)
		w.WriteHeader(204)
	})
}
func (a *auth) callback(w http.ResponseWriter, r *http.Request) {
	fail := func() { http.Redirect(w, r, "/?login=failed", http.StatusSeeOther) }
	q := r.URL.Query()
	f, ok := a.lookup(r, flowName, true)
	a.cookie(w, flowName, "", -1)
	if !ok || q.Get("state") != f.state || q.Get("code") == "" || q.Has("error") || q.Has("iss") && q.Get("iss") != a.issuer {
		fail()
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 9*time.Second)
	defer cancel()
	cfg, p, err := a.config(ctx)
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
	id, err := p.VerifierContext(ctx, &oidc.Config{ClientID: a.client}).Verify(ctx, raw)
	if err != nil || id.Nonce != f.nonce || id.Subject == "" {
		fail()
		return
	}
	admin, allowed := a.roles[id.Subject]
	if !allowed {
		http.Redirect(w, r, "/?login=denied", http.StatusSeeOther)
		return
	}
	expiry := time.Now().Add(15 * time.Minute)
	if id.Expiry.Before(expiry) {
		expiry = id.Expiry
	}
	rolling := startRolling(cfg, p.Verifier(&oidc.Config{ClientID: a.client}), id, token)
	if rolling != nil {
		expiry = rolling.deadline
	}
	if !a.forget(r) {
		fail()
		return
	}
	if !a.issue(w, sessionName, ticket{rolling: rolling, subject: id.Subject, admin: admin, expires: expiry}) {
		fail()
		return
	}
	if f.world || f.localWorld {
		target := "/world/"
		if f.world && a.origin == panelOrigin {
			target = worldOrigin + "/"
		}
		http.Redirect(w, r, target, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
