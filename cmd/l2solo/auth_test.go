package main

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"golang.org/x/oauth2"
)

func testAuth() *auth {
	return &auth{client: "solo", origin: "http://example.com", roles: map[string]bool{"owner": true, "reader": false}, sessions: map[string]ticket{}, flows: map[string]ticket{}}
}
func TestOIDC(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []string{"owner", "reader", "local-reader", "outsider", "bad-state", "bad-nonce", "bad-audience", "expired"} {
		t.Run(test, func(t *testing.T) {
			a := testAuth()
			mux := http.NewServeMux()
			provider := httptest.NewServer(mux)
			defer provider.Close()
			a.issuer = provider.URL
			a.files = newFiles(t.TempDir(), a.issuer+"|"+a.client)
			mux.HandleFunc("/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if err := json.NewEncoder(w).Encode(map[string]string{"issuer": provider.URL, "authorization_endpoint": provider.URL + "/authorize", "token_endpoint": provider.URL + "/token", "jwks_uri": provider.URL + "/keys"}); err != nil {
					t.Error(err)
				}
			})
			mux.HandleFunc("/keys", func(w http.ResponseWriter, _ *http.Request) {
				if err := json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &key.PublicKey}}}); err != nil {
					t.Error(err)
				}
			})
			exchange := make(chan url.Values, 1)
			mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
				q := <-exchange
				if test == "bad-state" || r.FormValue("code") != "abc" || r.FormValue("client_id") != "solo" || oauth2.S256ChallengeFromVerifier(r.FormValue("code_verifier")) != q.Get("code_challenge") {
					t.Error("incorrect exchange")
				}
				subject, nonce, aud, expiry := "owner", q.Get("nonce"), "solo", time.Now().Add(time.Hour)
				switch test {
				case "reader", "outsider":
					subject = test
				case "local-reader":
					subject = "reader"
				case "bad-nonce":
					nonce = "wrong"
				case "bad-audience":
					aud = "wrong"
				case "expired":
					expiry = time.Now().Add(-time.Minute)
				}
				claims, err := json.Marshal(map[string]any{"iss": provider.URL, "sub": subject, "aud": aud, "exp": expiry.Unix(), "iat": time.Now().Unix(), "nonce": nonce})
				if err != nil {
					t.Error(err)
					return
				}
				signed, err := signer.Sign(claims)
				if err != nil {
					t.Error(err)
					return
				}
				raw, err := signed.CompactSerialize()
				if err != nil {
					t.Error(err)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				reply := map[string]string{"id_token": raw, "access_token": "test"}
				if test == "owner" {
					reply["refresh_token"] = "fixture"
				}
				if err := json.NewEncoder(w).Encode(reply); err != nil {
					t.Error(err)
				}
			})
			h := new(console).handler(a)
			call := func(method, path, origin string, cookie *http.Cookie) *httptest.ResponseRecorder {
				r := httptest.NewRequest(method, path, nil)
				if cookie != nil {
					r.AddCookie(cookie)
				}
				r.Header.Set("Origin", origin)
				r.Header.Set("Authorization", "Bearer admin")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				return w
			}
			loginPath := "/auth/login"
			switch test {
			case "reader":
				loginPath += "?next=world"
			case "local-reader":
				loginPath += "?next=world-local"
			}
			w := call("GET", loginPath, "", nil)
			location, err := url.Parse(w.Header().Get("Location"))
			if err != nil {
				t.Fatal(err)
			}
			q := location.Query()
			if q.Get("code_challenge_method") != "S256" || q.Get("nonce") == "" || q.Get("state") == "" || q.Get("redirect_uri") != a.origin+"/auth/callback" {
				t.Fatal(location)
			}
			exchange <- q
			state := q.Get("state")
			if test == "bad-state" {
				state = "other"
			}
			flow := w.Result().Cookies()[0]
			path := "/auth/callback?code=abc&state=" + state
			w = call("GET", path, "", flow)
			want := "/?login=failed"
			switch test {
			case "owner":
				want = "/"
			case "reader", "local-reader":
				want = "/world/"
			case "outsider":
				want = "/?login=denied"
			}
			if w.Code != 303 || w.Header().Get("Location") != want {
				t.Fatal(w.Code, w.Header())
			}
			if call("GET", path, "", flow).Header().Get("Location") != "/?login=failed" {
				t.Fatal("replayed callback")
			}
			if want != "/" && want != "/world/" {
				if len(a.sessions) != 0 {
					t.Fatal("unexpected session")
				}
				return
			}
			cookies := w.Result().Cookies()
			c := cookies[len(cookies)-1]
			probe := httptest.NewRequest("GET", "/api/status", nil)
			probe.AddCookie(c)
			entry, ok := a.lookup(probe, sessionName, false)
			if !ok || c.Name != sessionName || !c.HttpOnly || (test == "owner" && c.MaxAge < 604790) || (test != "owner" && c.MaxAge > 900) || c.MaxAge <= 0 || entry.admin != (test == "owner") {
				t.Fatal("session")
			}
			if call("PUT", "/api/settings", "https://other.invalid", c).Code != 403 || call("POST", "/api/logout", "", c).Code != 403 {
				t.Fatal("cross-origin write")
			}
			if call("GET", "/metrics", "", c).Code != 200 {
				t.Fatal("no session")
			}
			if call("POST", "/api/logout", a.origin, c).Code != 204 || call("GET", "/metrics", "", c).Code != 401 || call("GET", "/metrics", "", nil).Code != 401 {
				t.Fatal("logout or bearer fallback")
			}
		})
	}
}
func TestAuthConfig(t *testing.T) {
	t.Setenv("OIDC_ISSUER", "https://id.example/realms/apps")
	t.Setenv("PANEL_ORIGIN", "")
	t.Setenv("OIDC_ADMIN_SUBJECTS", "")
	t.Setenv("OIDC_OBSERVER_SUBJECTS", "reader")
	if _, err := newAuth(); err == nil {
		t.Fatal("missing owner")
	}
	t.Setenv("OIDC_ADMIN_SUBJECTS", "reader")
	if _, err := newAuth(); err == nil {
		t.Fatal("ambiguous roles")
	}
	t.Setenv("OIDC_ADMIN_SUBJECTS", "owner")
	a, err := newAuth()
	if err != nil {
		t.Fatal(err)
	}
	a.sessions["stale"] = ticket{expires: time.Now().Add(-time.Second)}
	r := httptest.NewRequest("GET", "/metrics", nil)
	r.AddCookie(&http.Cookie{Name: sessionName, Value: "stale"})
	if _, ok := a.lookup(r, sessionName, false); ok {
		t.Fatal("expired session")
	}
	t.Setenv("PANEL_ORIGIN", "http://external.example")
	if _, err := newAuth(); err == nil {
		t.Fatal("insecure origin")
	}
}
