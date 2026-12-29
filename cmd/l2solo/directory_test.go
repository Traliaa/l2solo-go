package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"l2solo/internal/login"
	"l2solo/internal/storage"
)

func testDirectory(t *testing.T, db *sql.DB) {
	ctx := t.Context()
	s, err := login.New(db)
	if err != nil {
		t.Fatal(err)
	}
	a := &console{accounts: s, q: storage.New(db)}
	auth := testAuth()
	for _, role := range []string{"owner", "observer"} {
		auth.sessions[role] = ticket{subject: role, admin: role == "owner", expires: time.Now().Add(time.Hour)}
	}
	h := a.handler(auth)
	call := func(role, path, body string, want int) string {
		t.Helper()
		method := "POST"
		if body == "" {
			method = "GET"
		} else if path == "/block" || path == "/gm" {
			method = "PUT"
		}
		r := httptest.NewRequest(method, "/api/directory"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if role != "foreign" {
			r.Header.Set("Origin", auth.origin)
		} else {
			role = "owner"
		}
		r.AddCookie(&http.Cookie{Name: sessionName, Value: role})
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d", method, path, w.Code, want)
		}
		return w.Body.String()
	}
	const newUser = `{"username":"Tester","password":"testing-only"}`
	call("unknown", "", "", 401)
	call("observer", "/players", newUser, 403)
	call("foreign", "/players", newUser, 403)
	call("owner", "/players", newUser, 204)
	call("owner", "/players", newUser, 409)
	call("owner", "/players", `{"username":"abc","password":"bad"}`, 400)
	for _, bad := range []string{
		`{"username":"abcdefghijklmno","password":"testing-only"}`,
		`{"username":"abc","password":"12345678901234567"}`,
		`{"username":"abc","password":"1234 678"}`,
		`{"username":"abc","password":"пароль123"}`,
	} {
		call("owner", "/players", bad, 400)
	}
	const server = `{"id":11,"name":"Third","endpoint":"192.0.2.11:7779"}`
	call("owner", "/servers", strings.Replace(server, ":7779", ":7782", 1), 400)
	call("owner", "/servers", strings.Replace(server, ":7779", ":7777", 1), 409)
	call("owner", "/servers", server, 204)
	call("owner", "/servers", server, 409)
	call("owner", "/servers", strings.Replace(server, "192.0.2.11", "0.0.0.0", 1), 400)
	if _, e := db.ExecContext(ctx, "UPDATE game_servers SET online=true WHERE id=11"); e != nil {
		t.Fatal(e)
	}
	session, err := s.Authenticate(ctx, "tester", []byte("testing-only"))
	if err != nil {
		t.Fatal(err)
	}
	ticketKey, err := s.Select(ctx, session.Key, 11)
	if err != nil {
		t.Fatal(err)
	}
	const block = `{"username":"tester","revision":1,"disabled":true}`
	call("owner", "/block", block, 204)
	call("owner", "/block", block, 409)
	call("owner", "/block", `{"username":"tester","revision":2,"disabled":false}`, 204)
	if _, err := s.Redeem(ctx, ticketKey, 11); !errors.Is(err, login.ErrSession) {
		t.Fatalf("ticket after unblock: %v", err)
	}
	got := call("observer", "", "", 200)
	if !strings.Contains(got, "tester") || !strings.Contains(got, "Third") || strings.Contains(got, "password") || strings.Contains(got, "testing-only") {
		t.Fatal("unexpected response")
	}
	for _, path := range []string{"?q=%00", "?q=%25", "?q=%zz", "?status=other", "?q=a&q=b", "?after=" + strings.Repeat("x", 33)} {
		call("observer", path, "", 400)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO player_accounts(username,password_hash,disabled)
 SELECT 'find_' || lpad(i::text,3,'0'), 'fixture', i=52 FROM generate_series(1,52) i
 UNION ALL SELECT 'findx001','fixture',false`); err != nil {
		t.Fatal(err)
	}
	checkPage := func(path string, count int, first, next string) {
		t.Helper()
		var page struct {
			Players []storage.DirectoryPlayersRow
			Next    string
		}
		if err := json.Unmarshal([]byte(call("observer", path, "", 200)), &page); err != nil {
			t.Fatal(err)
		}
		if len(page.Players) != count || page.Next != next || (count > 0 && page.Players[0].Username != first) {
			t.Fatalf("%s: unexpected page %+v", path, page)
		}
	}
	checkPage("?q=FiNd_&status=active", 50, "find_001", "find_050")
	checkPage("?q=find_&status=active&after=find_050", 1, "find_051", "")
	checkPage("?q=ND_&status=blocked", 1, "find_052", "")
	checkPage("?q=_001", 1, "find_001", "")
	checkPage("?q=_052&status=active", 0, "", "")
	var n int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM directory_events WHERE actor='owner'").Scan(&n); err != nil || n != 4 {
		t.Fatal(n, err)
	}

	const hf = `{"id":12,"name":"Fifth","endpoint":"192.0.2.12:7782","chronicle":"hf5"}`
	call("observer", "/servers", hf, 403)
	call("owner", "/servers", strings.Replace(hf, "hf5", "invalid", 1), 400)
	call("owner", "/servers", strings.Replace(hf, "12,", "256,", 1), 400)
	call("owner", "/servers", strings.Replace(hf, ":7782", ":7781", 1), 400)
	call("owner", "/servers", strings.Replace(hf, ":7782", ":7787", 1), 400)
	call("owner", "/servers", hf, 204)
	call("owner", "/servers", hf, 409)
	if !strings.Contains(call("observer", "", "", 200), `"chronicle":"hf5"`) {
		t.Fatal("missing HF5 server")
	}

	const start = `{"id":11,"running":true,"revision":0}`
	call("observer", "/control", start, 403)
	call("foreign", "/control", start, 403)
	call("owner", "/control", `{"id":11,"revision":0}`, 400)
	call("owner", "/control", `{"id":12,"running":true,"revision":0}`, 409)
	call("owner", "/control", start, 204)
	call("owner", "/control", start, 409)
	call("owner", "/control", `{"id":11,"running":false,"revision":1}`, 204)
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM directory_events WHERE actor='owner' AND action IN ('start','stop')").Scan(&n); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	// Exercise GM routes with a separate HTTP rate budget from world management.
	h = a.handler(auth)
	var id int32
	if e := db.QueryRowContext(ctx, "INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face) VALUES ('tester',0,'TestGm',0,0,0,0,0) RETURNING object_id").Scan(&id); e != nil {
		t.Fatal(e)
	}
	defer func() {
		_, _ = db.ExecContext(ctx, "DELETE FROM interlude_gm_events WHERE character_id=$1", id)
		_, _ = db.ExecContext(ctx, "DELETE FROM interlude_characters WHERE object_id=$1", id)
	}()
	grant := fmt.Sprintf(`{"owner_name":"tester","object_id":%d,"revision":0,"enabled":true}`, id)
	call("unknown", "/gm", "", 401)
	call("observer", "/gm", "", 403)
	call("observer", "/gm", grant, 403)
	call("foreign", "/gm", grant, 403)
	call("owner", "/gm", "{}", 400)
	call("owner", "/gm", strings.Replace(grant, `"revision":0`, `"revision":2147483647`, 1), 400)
	call("owner", "/gm", strings.Replace(grant, "tester", "other", 1), 409)
	call("owner", "/gm", grant, 204)
	if strings.Contains(call("owner", "/gm?account=test", "", 200), `"name":"TestGm"`) {
		t.Fatal("partial account match")
	}
	call("owner", "/gm?after=-1", "", 400)
	call("owner", "/gm?gm=2", "", 400)
	call("owner", "/gm", grant, 409)
	for _, key := range []string{"testgm", "tester", fmt.Sprint(id)} {
		response := call("owner", "/gm?gm=1&q="+key, "", 200)
		if !strings.Contains(response, `"name":"TestGm"`) || !strings.Contains(response, `"actor":"owner"`) {
			t.Fatal(response)
		}
	}
	call("owner", "/block", `{"username":"tester","revision":3,"disabled":true}`, 204)
	revoke := fmt.Sprintf(`{"owner_name":"tester","object_id":%d,"revision":1,"enabled":false}`, id)
	call("owner", "/gm", revoke, 204)
	call("owner", "/gm", strings.Replace(grant, `"revision":0`, `"revision":2`, 1), 409)
	if e := db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_gm_events WHERE character_id=$1", id).Scan(&n); e != nil || n != 2 {
		t.Fatal(e, n)
	}

}
