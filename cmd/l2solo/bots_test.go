package main

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	bc "l2solo/internal/botconfig"
	"l2solo/internal/storage"
)

func testBots(t *testing.T, db *sql.DB) {
	t.Setenv("SOLO_AI_MASTER_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	const key = "secret-value-for-test"
	const token = "test-service-token-00000000000000000"
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if r.Header.Get("Authorization") != "Bearer "+key || json.NewDecoder(r.Body).Decode(&body) != nil || body["model"] != "party-test" || body["response_format"] == nil || body["reasoning_effort"] != "none" {
			t.Error("wrong provider parameters")
			w.WriteHeader(400)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"{\"ok\":true}"},"finish_reason":"stop"}],"usage":{"total_tokens":19}}`))
	}))
	defer provider.Close()
	old := http.DefaultTransport
	http.DefaultTransport = provider.Client().Transport
	defer func() { http.DefaultTransport = old }()
	t.Setenv("SOLO_AI_ENDPOINTS", provider.URL)
	login := testAuth()
	for _, s := range []string{"owner", "observer"} {
		login.sessions[s] = ticket{subject: s, admin: s == "owner", expires: time.Now().Add(time.Hour)}
	}
	q := storage.New(db)
	handler := (&console{q: q}).handler(login)
	v := bc.Defaults()
	v["AI.apiUrl"] = provider.URL
	v["AI.enabled"] = "true"
	v["AI.partyRouterModel"] = "party-test"
	v["AI.reasoningEffort"] = "off"
	c := change{Values: v, Revision: 1, Key: key, Party: true}
	call := func(want int, method, path, who string) string {
		data, _ := json.Marshal(c)
		r := httptest.NewRequest(method, "/api/bots"+path, bytes.NewReader(data))
		r.AddCookie(&http.Cookie{Name: sessionName, Value: who})
		if who != "csrf" {
			r.Header.Set("Origin", login.origin)
		} else {
			r.Header.Set("Cookie", sessionName+"=owner")
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), key) {
			t.Fatalf("%s %s got %d want %d", method, path, w.Code, want)
		}
		return w.Body.String()
	}
	for _, tag := range []string{"lineage2-user:latest", "lineage2-user:fast", "lineage2-npc:latest"} {
		if !strings.Contains(call(200, "GET", "", "owner"), tag) {
			t.Fatal("missing local model", tag)
		}
	}
	call(401, "GET", "", "guest")
	call(403, "GET", "", "observer")
	call(403, "PUT", "", "csrf")
	c.NPC = true
	call(400, "POST", "/test", "owner")
	c.NPC = false
	call(200, "PUT", "", "owner")
	call(409, "PUT", "", "owner")
	row, err := q.BotSettings(t.Context())
	if err != nil || len(row.Credential) == 0 || bytes.Contains(row.Credential, []byte(key)) {
		t.Fatal("credential storage")
	}
	c.Key = ""
	c.Revision++
	if !strings.Contains(call(200, "GET", "", "owner"), `"hasKey":true`) {
		t.Fatal("key flag")
	}
	call(404, "GET", "/local.ini", "owner")
	raw := call(200, "GET", "", "owner")
	var profile struct {
		Postgres struct {
			Database, Version string
			CanUpdate         bool
		}
	}
	if json.Unmarshal([]byte(raw), &profile) != nil || profile.Postgres.Database == "" || profile.Postgres.Version == "" || !profile.Postgres.CanUpdate || strings.Contains(raw, "Database.path") {
		t.Fatal("missing PostgreSQL status or obsolete storage option")
	}
	tx, err := db.BeginTx(t.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		t.Fatal(err)
	}
	ro, readErr := q.WithTx(tx).BotSettings(t.Context())
	if err = tx.Rollback(); err != nil || readErr != nil || ro.CanUpdate {
		t.Fatal("read-only transaction status", err, readErr)
	}
	if !strings.Contains(call(200, "POST", "/test", "owner"), "19") {
		t.Fatal("test response")
	}
	bots := botHandler(q, token)
	send := func(auth string, want int) {
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"party","messages":[{"role":"user","content":"fixture"}],"response_format":{"type":"json_object"}}`))
		r.Header.Set("Authorization", "Bearer "+auth)
		w := httptest.NewRecorder()
		bots.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatal(w.Code, want)
		}
	}
	send("wrong", 401)
	send(token, 200)
	if root := os.Getenv("L2SOLO_JS_FIXTURE"); root != "" {
		server := httptest.NewServer(bots)
		defer server.Close()
		cmd := exec.CommandContext(t.Context(), "node", "-e", `
 global.options={default:{AI:{enabled:true}}}
 global.invoke=()=>({withObservation:(_name,_input,_meta,fn)=>fn(null)})
 const g=require(process.argv[1])
 g.request({config:{enabled:true,model:'party',apiUrl:process.argv[2]+'/v1/chat/completions',apiKey:process.argv[3],strictSchema:true},messages:[{role:'user',content:'fixture'}],responseSchema:{name:'check',schema:{type:'object',properties:{ok:{type:'boolean'}},required:['ok'],additionalProperties:false}}}).then(r=>{if(!r.ok||!r.data.ok)throw Error(r.reason)})
 `, filepath.Join(root, "src/GameServer/Bot/AI/OpenRouterGateway.js"), server.URL, token)
		cmd.Env = []string{"PATH=" + os.Getenv("PATH")}
		if out, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%v %s", e, out)
		}
	}
	v["AI.apiUrl"] = bc.Router
	call(400, "PUT", "", "owner")
	v["AI.apiUrl"] = bc.Local
	v["BotPopulation.enabled"] = "false"
	call(200, "PUT", "", "owner")
	send(token, 503)
	if !strings.Contains(call(200, "GET", "", "owner"), `"hasKey":false`) {
		t.Fatal("key not cleared")
	}
}
