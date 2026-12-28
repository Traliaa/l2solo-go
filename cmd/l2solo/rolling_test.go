package main

import (
	"crypto"
	"crypto/ed25519"
	"encoding/base64"
	"fmt"
	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestRollingLimits(t *testing.T) {
	now := time.Now()
	s := startRolling(nil, nil, &oidc.IDToken{Expiry: now.Add(time.Hour)}, &oauth2.Token{RefreshToken: "fixture"})
	if s.deadline.Sub(now) < 7*24*time.Hour || s.deadline.Sub(now) > 7*24*time.Hour+time.Second || s.check.Sub(now) > 5*time.Minute+time.Second {
		t.Fatal("limits")
	}
	s.idle = now.Add(time.Minute)
	if !s.valid(t.Context()) || s.idle.Before(now.Add(24*time.Hour)) {
		t.Fatal("idle renewal")
	}
	s.idle = now
	if s.valid(t.Context()) {
		t.Fatal("idle")
	}
	s.idle = now.Add(time.Hour)
	s.deadline = now
	if s.valid(t.Context()) {
		t.Fatal("absolute")
	}
}
func TestRollingExchange(t *testing.T) {
	pub, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString
	msg := enc([]byte(`{"alg":"EdDSA"}`)) + "." + enc(fmt.Appendf(nil, `{"iss":"https://id.example","aud":"test","sub":"one","exp":%d}`, time.Now().Unix()+300))
	jwt := msg + "." + enc(ed25519.Sign(key, []byte(msg)))
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.Header().Set("Content-Type", "application/json")
		if r.FormValue("grant_type") != "refresh_token" {
			t.Error("wrong grant")
		}
		if r.FormValue("refresh_token") == "rotated" {
			w.WriteHeader(400)
			_, _ = fmt.Fprint(w, `{"error":"invalid_grant"}`)
			return
		}
		_, _ = fmt.Fprintf(w, `{"access_token":"fake","id_token":%q,"refresh_token":"rotated"}`, jwt)
	}))
	defer server.Close()
	cfg := &oauth2.Config{ClientID: "test", Endpoint: oauth2.Endpoint{TokenURL: server.URL, AuthStyle: oauth2.AuthStyleInParams}}
	v := oidc.NewVerifier("https://id.example", &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{pub}}, &oidc.Config{ClientID: "test", SupportedSigningAlgs: []string{"EdDSA"}})
	s := startRolling(cfg, v, &oidc.IDToken{Subject: "one"}, &oauth2.Token{RefreshToken: "old"})
	var wg sync.WaitGroup
	for range 12 {
		wg.Go(func() {
			if !s.valid(t.Context()) {
				t.Error("refresh failed")
			}
		})
	}
	wg.Wait()
	if calls.Load() != 1 || s.refresh != "rotated" {
		t.Fatal("rotation")
	}
	s.check = time.Now()
	if s.valid(t.Context()) {
		t.Fatal("revoked session accepted")
	}
	if s.valid(t.Context()) || calls.Load() != 2 {
		t.Fatal("revocation")
	}
	other := startRolling(cfg, v, &oidc.IDToken{Subject: "two"}, &oauth2.Token{RefreshToken: "old"})
	if other.valid(t.Context()) {
		t.Fatal("identity changed")
	}
}
