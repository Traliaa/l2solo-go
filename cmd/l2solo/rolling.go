package main

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Only the opaque session ID leaves the server. Serialize refresh token
// rotation per login, never across users.
type rollingSession struct {
	mu                    sync.Mutex
	subject, refresh      string
	deadline, idle, check time.Time
	config                *oauth2.Config
	verifier              *oidc.IDTokenVerifier
}

func startRolling(cfg *oauth2.Config, v *oidc.IDTokenVerifier, id *oidc.IDToken, token *oauth2.Token) *rollingSession {
	if token.RefreshToken == "" {
		return nil
	}
	now := time.Now()
	var claims struct {
		AuthTime int64 `json:"auth_time"`
	}
	start := now
	if id.Claims(&claims) == nil && claims.AuthTime > 0 && time.Unix(claims.AuthTime, 0).Before(now) {
		start = time.Unix(claims.AuthTime, 0)
	}
	return &rollingSession{subject: id.Subject, refresh: token.RefreshToken, deadline: start.Add(7 * 24 * time.Hour), idle: now.Add(24 * time.Hour), check: nextCheck(now, id, token), config: cfg, verifier: v}
}
func nextCheck(now time.Time, id *oidc.IDToken, t *oauth2.Token) time.Time {
	end := now.Add(5 * time.Minute)
	if id.Expiry.Before(end) {
		end = id.Expiry
	}
	if !t.Expiry.IsZero() && t.Expiry.Before(end) {
		end = t.Expiry
	}
	return end
}

var refreshHTTP = &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func (s *rollingSession) valid(parent context.Context) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if parent.Err() != nil || s.refresh == "" || !now.Before(s.idle) || !now.Before(s.deadline) {
		return false
	}
	if !now.Before(s.check) {
		ctx, cancel := context.WithTimeout(oidc.ClientContext(parent, refreshHTTP), 6*time.Second)
		defer cancel()
		t, err := s.config.TokenSource(ctx, &oauth2.Token{RefreshToken: s.refresh}).Token()
		if err != nil {
			if e, ok := err.(*oauth2.RetrieveError); ok && e.ErrorCode == "invalid_grant" {
				s.refresh = ""
			}
			return false
		}
		if t.RefreshToken != "" {
			s.refresh = t.RefreshToken
		}
		raw, _ := t.Extra("id_token").(string)
		id, err := s.verifier.Verify(ctx, raw)
		if err != nil || id.Subject != s.subject {
			s.refresh = ""
			return false
		}
		now = time.Now()
		s.check = nextCheck(now, id, t)
		if !now.Before(s.check) || !now.Before(s.deadline) || !now.Before(s.idle) {
			return false
		}
		slog.Info("oidc_session_refreshed")
	}

	s.idle = now.Add(24 * time.Hour)
	return true
}
