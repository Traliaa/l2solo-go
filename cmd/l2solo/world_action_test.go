package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestWorldConfirmationScope(t *testing.T) {
	var c worldConfirmations
	v := confirmation{id: 1, actor: "alice", name: "Мир", action: "wipe", fingerprint: "one"}
	f := worldActionForm{ID: 1, Name: "Мир", Action: "wipe"}
	for _, change := range []string{"actor", "world", "name", "action", "expired", "replaced", "valid"} {
		body := f
		body.Token = c.issue(v)
		actor := v.actor
		switch change {
		case "actor":
			actor = "bob"
		case "world":
			body.ID = 2
		case "name":
			body.Name += " "
		case "action":
			body.Action = "logout"
		case "expired":
			c.items[body.Token] = v
		case "replaced":
			c.issue(v)
		}
		got, ok := c.consume(body, actor)
		if ok != (change == "valid") || ok && got.fingerprint != "one" {
			t.Fatal(change)
		}
		if _, ok = c.consume(worldActionForm{ID: 1, Action: "wipe", Name: "Мир", Token: body.Token}, v.actor); ok {
			t.Fatal("replay", change)
		}
	}
}

func TestWorldActionGate(t *testing.T) {
	s := storage.ListServersRow{ID: 1, Chronicle: "interlude", State: "offline"}
	if !canWorldAction(s, "wipe") || canWorldAction(s, "logout") {
		t.Fatal("offline")
	}
	s.Wanted = true
	if canWorldAction(s, "wipe") || canWorldAction(s, "resume") {
		t.Fatal("starting")
	}
	s.State = "online"
	s.Online = true
	if canWorldAction(s, "wipe") || !canWorldAction(s, "logout") || !canWorldAction(s, "resume") {
		t.Fatal("online")
	}
	s.Chronicle = "hf5"
	if canWorldAction(s, "logout") {
		t.Fatal("unsupported")
	}
}

func TestWorldActionRoute(t *testing.T) {
	a := testAuth()
	a.sessions["owner"] = ticket{admin: true, subject: "owner", expires: time.Now().Add(time.Minute)}
	a.sessions["reader"] = ticket{subject: "reader", expires: time.Now().Add(time.Minute)}
	h := new(console).handler(a)
	for _, tc := range []struct {
		user, origin, body string
		code               int
	}{
		{"reader", a.origin, "{}", 403}, {"owner", "https://invalid.example", "{}", 403},
		{"owner", a.origin, `{"id":1,"action":"wipe","step":"execute","token":"invalid"}`, 409},
		{"owner", a.origin, `{"id":1,"action":"logout","step":"preview","extra":1}`, 400},
	} {
		r := httptest.NewRequest(http.MethodPost, a.origin+"/api/directory/world-action", strings.NewReader(tc.body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", tc.origin)
		r.AddCookie(&http.Cookie{Name: sessionName, Value: tc.user})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.code {
			t.Fatal(tc, w.Code)
		}
	}
}

type refusingWorldWipe struct{ calls int }

func (*refusingWorldWipe) previewWorldWipe(context.Context, int32, string) (int64, string, error) {
	panic("unexpected second preview")
}

func (b *refusingWorldWipe) executeWorldWipe(_ context.Context, id int32, actor, expected string) error {
	if id != 1 || actor != "owner" || expected != "original" {
		panic("changed preview")
	}
	b.calls++
	return errors.New("stale world")
}

func TestWipeRefusalAndExpiry(t *testing.T) {
	var c worldConfirmations
	b := new(refusingWorldWipe)
	form := worldActionForm{ID: 1, Name: "One", Action: "wipe", Step: "execute"}
	for _, expired := range []bool{true, false} {
		form.Token = c.issue(confirmation{id: 1, name: "One", actor: "owner", action: "wipe", fingerprint: "original"})
		v, ok := c.consume(form, "owner")
		if !ok {
			t.Fatal("missing confirmation")
		}
		if expired {
			v.expires = time.Now().Add(-time.Second)
		}
		if v.applyWipe(t.Context(), b) {
			t.Fatal("unexpected success")
		}
		if expired && b.calls != 0 {
			t.Fatal("expired preview reached backend")
		}
		if _, ok = c.consume(form, "owner"); ok {
			t.Fatal("replay after refusal")
		}
	}
	if b.calls != 1 {
		t.Fatal("expected one refused request", b.calls)
	}
}

func TestSessionActionRefusals(t *testing.T) {
	for _, tc := range []struct {
		state          worldStatus
		action, reason string
	}{
		{worldStatus{Paused: true}, "resume", "profile_disabled"},
		{worldStatus{ProfileEnabled: true}, "resume", "not_paused"},
		{worldStatus{Paused: true, ProfileEnabled: true, Status: "blocked"}, "resume", ""},
		{worldStatus{Paused: true, ProfileEnabled: true, Status: "unknown"}, "resume", "pending"},
		{worldStatus{Status: "saving"}, "logout", "pending"},
		{worldStatus{Status: "queued"}, "logout", "pending"},
		{worldStatus{Status: "expired"}, "logout", ""},
		{worldStatus{Status: "expired"}, "wipe", "stop_unconfirmed"},
		{worldStatus{WipeReady: true}, "wipe", ""},
		{worldStatus{Status: "unknown", WipeReady: true}, "wipe", ""},
		{worldStatus{Status: "unknown"}, "wipe", "stop_unconfirmed"},
		{worldStatus{Paused: true}, "logout", ""},
	} {
		if reason := tc.state.refusal(tc.action); reason != tc.reason {
			t.Errorf("%+v: %q", tc, reason)
		}
	}
}
