package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"l2solo"
	"l2solo/internal/gamedata"
	"log/slog"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

const panelOrigin = "https://l2-admin.etk3.xyz"
const worldOrigin = "https://l2-world.etk3.xyz"

func worldSocket() string {
	if path := os.Getenv("CT0_OBSERVER_SOCKET"); path != "" {
		return path
	}
	return "/run/l2world/observer.sock"
}

var siteClient = &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
	MaxConnsPerHost: 8, IdleConnTimeout: 15 * time.Second,
	DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", worldSocket())
	},
}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

var mediaClient = &http.Client{Timeout: 28 * time.Second, Transport: siteClient.Transport, CheckRedirect: siteClient.CheckRedirect}

// Forward only catalog reads. Session cookies and forwarded headers stay at the OIDC boundary.
func siteProxy(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	switch path {
	case "/world/api/media", "/world/api/actors", "/world/api/meta", "/world/api/heroes", "/world/api/catalog", "/world/api/snapshot":
	default:
		w.WriteHeader(404)
		return
	}
	client := siteClient
	if path == "/world/api/media" {
		client = mediaClient
	}
	req, err := http.NewRequestWithContext(r.Context(), "GET", "http://observer"+path+"?"+r.URL.Query().Encode(), nil)
	if err != nil {
		w.WriteHeader(400)
		return
	}
	resp, err := client.Do(req)
	if err != nil {
		w.WriteHeader(503)
		return
	}
	defer func() { _ = resp.Body.Close() }()
	w.Header().Set("Content-Type", "application/json")
	if path == "/world/api/actors" {
		sendAtlas(w, r, resp)
		return
	}
	if path == "/world/api/media" {
		if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			w.WriteHeader(503)
			return
		}
	}
	if path == "/world/api/media" && resp.StatusCode == 200 && (resp.Header.Get("Content-Type") == "image/png" || resp.Header.Get("Content-Type") == "image/jpeg") {
		w.Header().Set("Content-Type", resp.Header.Get("Content-Type"))
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}

func siteIndex(w http.ResponseWriter, r *http.Request) {
	http.ServeFileFS(w, r, l2solo.Assets, "web/dist/world.html")
}

const metaSQL = `SELECT jsonb_object_agg(kind,n) FROM (SELECT kind,count(*) n FROM world_observer.catalog GROUP BY kind) t`
const heroesSQL = `WITH levels AS (SELECT code::int lvl,(props->>'tolevel')::bigint xp FROM world_observer.catalog WHERE kind='experience' AND code IN (SELECT generate_series(1,78)::text))
 SELECT coalesce(jsonb_agg(to_jsonb(t) ORDER BY t.xp DESC,t.name),'[]') FROM (
 SELECT h.name,h.xp,h.sp,h.skills,h.equipped,coalesce(c.name,h.class_id::text) as profession,
 coalesce((SELECT max(lvl) FROM levels WHERE xp<=h.xp),1) AS level
 FROM world_observer.heroes h LEFT JOIN world_observer.catalog c ON c.kind='classes' AND c.code=h.class_id::text
 WHERE strpos(lower(h.name),lower($1))>0 ORDER BY h.xp DESC,h.name LIMIT 100) t`

const itemClassSQL = `CASE
 WHEN tag='Weapon' THEN 'weapons'
 WHEN tag='Armor' AND props->>'bodypart' IN ('rfinger;lfinger','rear;lear','neck') THEN 'jewelry'
 WHEN tag='Armor' THEN 'armor'
 WHEN props->>'etcitem_type'='RECIPE' THEN 'recipes'
 WHEN props->>'is_questitem'='true' THEN 'quest'
 WHEN props->>'etcitem_type'='MATERIAL' THEN 'materials'
 WHEN props->>'etcitem_type' IN ('POTION','ELIXIR','SCROLL','ARROW','SCRL_ENCHANT_WP','SCRL_ENCHANT_AM',
 'BLESS_SCRL_ENCHANT_WP','BLESS_SCRL_ENCHANT_AM') OR props->>'handler' IN
 ('SoulShots','SpiritShot','BlessedSpiritShot','FishShots','BeastSoulShot','BeastSpiritShot','PetFood') THEN 'consumables'
 ELSE 'other' END`

// CT0 0.1.27 primary catalog role, not a check of runtime availability.
// PetSkillData, pet templates and triggered skills override the broad XML
// families. The 7000 series includes the GM trees, test and display records.
const skillClassSQL = `CASE
 WHEN skill_id BETWEEN 7000 AND 7099 OR skill_id IN
 (392,393,394,397,398,399,1377,1378,1379,2100,
  4468,4469,4471,4472,4474,4475,4477,4484,4485,4489,4490,4492,4493) THEN 'service'
 WHEN skill_id IN (4025,4068,4079,4121,4137,4138,4139,4140,4230,4233,4259,4260,4261,
  4289,4378,5038,5110,5111) OR skill_id BETWEEN 4699 AND 4718
  OR skill_id BETWEEN 5135 AND 5142 OR skill_id BETWEEN 5186 AND 5201 THEN 'pet'
 WHEN skill_id IN (5104,5105,5134,5145) OR skill_id BETWEEN 5123 AND 5129 THEN 'effect'
 WHEN skill_id IN (165,332,333,444,1373,1404) OR skill_id BETWEEN 1316 AND 1319
  OR skill_id BETWEEN 5130 AND 5133 THEN 'unconfirmed'
 WHEN skill_id IN (2099,5144) THEN 'player'
 WHEN skill_id BETWEEN 2000 AND 3999 OR skill_id BETWEEN 5146 AND 5177
  OR skill_id IN (10000,10001) THEN 'item'
 WHEN skill_id BETWEEN 4000 AND 5299 THEN 'npc'
 ELSE 'player' END`

// These two unnamed CT0 spells are identified by their scripted casts in
// Zaken.java and DevastatedCastle.java. Keep raw props intact.
const skillNameSQL = `coalesce(nullif(props->>'name',''), CASE code
 WHEN '4217' THEN 'Zaken’s Mass Teleport' WHEN '4235' THEN 'Gustav’s Recall' END)`

const catalogSQL = `WITH candidates AS (
 SELECT path,seq,code,CASE WHEN kind='skills' THEN ` + skillNameSQL + ` ELSE name END AS name,tag,
 CASE WHEN kind='skills' THEN ` + skillClassSQL + ` WHEN $5::text<>'' THEN ` + itemClassSQL + ` END AS category,
 coalesce(props->>'crystal_type','NG') AS grade FROM world_observer.catalog
 CROSS JOIN LATERAL (SELECT CASE WHEN kind='skills' AND code ~ '^[0-9]{1,6}$' THEN code::int END AS skill_id) ids
 WHERE kind=$1 AND ($4::text='' OR (path NOT LIKE 'stats/items/custom/%'
 AND code NOT IN (SELECT jsonb_array_elements_text(NULLIF($4,'')::jsonb))))
 AND ($2='' OR code=$2 OR strpos(lower(CASE WHEN kind='skills' THEN ` + skillNameSQL + ` ELSE name END),lower($2))>0 OR strpos(lower(tag),lower($2))>0)),
 hits AS MATERIALIZED (SELECT * FROM candidates
 WHERE (CASE WHEN $1='skills' AND $5='' THEN category NOT IN ('service','unconfirmed')
 ELSE $5 IN ('','groups','all') OR category=$5 END) AND ($6::text='' OR grade=$6)),
 page AS (SELECT * FROM hits WHERE $5<>'groups' ORDER BY (code=$2) DESC,name,code,path,seq LIMIT 30 OFFSET $3)
 SELECT jsonb_build_object('total',(SELECT count(*) FROM hits),
 'groups',CASE WHEN $5='groups' THEN (SELECT jsonb_object_agg(category,counts) FROM
 (SELECT category,jsonb_object_agg(grade,n) counts FROM
 (SELECT category,grade,count(*) n FROM hits GROUP BY category,grade) g GROUP BY category) totals) END,
 'items',coalesce(
 (SELECT jsonb_agg(jsonb_build_object('code',p.code,'name',coalesce(p.name,''),'tag',p.tag,'source',p.path,'seq',p.seq,'props',c.props)
 || CASE WHEN $1='skills' THEN jsonb_build_object('role',p.category) ELSE '{}'::jsonb END
 ORDER BY (p.code=$2) DESC,p.name,p.code,p.path,p.seq) FROM page p JOIN world_observer.catalog c USING(path,seq)),'[]'))`

// Pin the comparison to a complete L2Solo C4 snapshot. A partial list would
// incorrectly mark existing items as new.
func c4Index(path string) string {
	raw, err := os.ReadFile(path)
	sum := sha256.Sum256(raw)
	if err != nil || hex.EncodeToString(sum[:]) != "f7a0c5f42052f350791683e0187636b7bb5e4730fa38ea724097f98c5c51f377" {
		return ""
	}
	return string(raw)
}

func validCatalogFilter(kind, category, grade string) bool {
	if category == "" {
		return grade == ""
	}
	if kind == "skills" {
		return grade == "" && slices.Contains([]string{"player", "npc", "pet", "item", "effect", "unconfirmed", "service", "all"}, category)
	}
	if kind != "items" {
		return false
	}
	switch category {
	case "weapons", "armor", "jewelry":
		return slices.Contains([]string{"", "NG", "D", "C", "B", "A", "S"}, grade)
	case "groups", "recipes", "quest", "materials", "consumables", "other":
		return grade == ""
	}
	return false
}

func siteData(db *sql.DB, baseline string, items *gamedata.Catalog, loot lootIndex) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /world/api/actors", liveAtlas)
	mux.HandleFunc("GET /world/api/media", atlasMedia("/var/lib/l2world/media", items))
	mux.HandleFunc("GET /world/api/snapshot", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		serveWorldSnapshot(w, r, worldClient)
	})
	mux.HandleFunc("GET /world/api/{name}", func(w http.ResponseWriter, r *http.Request) {
		q := strings.TrimSpace(r.URL.Query().Get("q"))
		if len(q) > 256 || strings.ContainsRune(q, 0) {
			w.WriteHeader(400)
			return
		}
		var statement string
		var args []any
		switch r.PathValue("name") {
		case "meta":
			statement = metaSQL
		case "heroes":
			statement = heroesSQL
			args = []any{q}
		case "catalog":
			kind := r.URL.Query().Get("kind")
			page, e := strconv.ParseUint(r.URL.Query().Get("page"), 10, 16)
			if e != nil || page < 1 || kind == "" || len(kind) > 32 || strings.ContainsRune(kind, 0) {
				w.WriteHeader(400)
				return
			}
			statement = catalogSQL
			exclude := ""
			if compare := r.URL.Query().Get("compare"); compare != "" {
				if compare != "c4" || kind != "items" {
					w.WriteHeader(400)
					return
				}
				if baseline == "" {
					w.WriteHeader(503)
					return
				}
				exclude = baseline
			}
			category, grade := r.URL.Query().Get("category"), r.URL.Query().Get("grade")
			if !validCatalogFilter(kind, category, grade) {
				w.WriteHeader(400)
				return
			}
			args = []any{kind, q, (page - 1) * 30, exclude, category, grade}
		default:
			w.WriteHeader(404)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		var body json.RawMessage
		if e := db.QueryRowContext(ctx, statement, args...).Scan(&body); e != nil || len(body) == 0 {
			w.WriteHeader(503)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		if statement == catalogSQL {
			var err error
			switch r.URL.Query().Get("kind") {
			case "items":
				if items != nil {
					body, err = itemPage(body, items)
				}
			case "npcs", "raids":
				if len(loot) > 0 {
					body, err = loot.page(body)
				}
			}
			if err != nil {
				w.WriteHeader(503)
				return
			}
		}
		_, _ = w.Write(body)
	})
	return mux
}

func runWorldSite(ctx context.Context, db *sql.DB) error {
	if root := os.Getenv("CT0_DATAPACK"); root != "" || os.Getenv("CT0_REQUIRE_JSON") != "" {
		if root == "" {
			return errors.New("CT0_DATAPACK required")
		}
		if err := verifyWorldDefinitions(ctx, db, root); err != nil {
			return err
		}
	}
	var ready bool
	if err := db.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM world_observer.catalog WHERE kind='classes')").Scan(&ready); err != nil || !ready {
		return errors.New("observer catalog unavailable")
	}
	items, err := gamedata.Optional("/var/lib/l2gamedata/world/items.json")
	if err != nil {
		return err
	}
	if items != nil {
		probe, cancel := context.WithTimeout(ctx, 10*time.Second)
		err = verifyItemIndex(probe, db, items)
		cancel()
		if err != nil {
			return err
		}
		slog.Info("Observer JSON item index verified", "count", gamedata.Count)
	}
	loot, err := loadLoot(os.Getenv("CT0_DATAPACK"))
	if err != nil {
		return err
	}
	ln, err := net.Listen("unix", worldSocket())
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()
	if err = os.Chmod(worldSocket(), 0600); err != nil {
		return err
	}
	srv := http.Server{Handler: siteData(db, c4Index("/var/lib/l2world/c4-items.json"), items, loot), ReadTimeout: 4 * time.Second, WriteTimeout: 28 * time.Second, IdleTimeout: 15 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.Serve(ln) }()
	select {
	case err = <-done:
		return err
	case <-ctx.Done():
		stop, cancel := context.WithTimeout(context.Background(), 7*time.Second)
		defer cancel()
		return srv.Shutdown(stop)
	}
}
