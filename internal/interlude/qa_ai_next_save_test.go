package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Run against the disposable schema left by TestWorldOneTrio. Use two
// provisioned service identities, with no writes to their starting state.
func TestBotInterruptedLootPostgres(t *testing.T) {
	raw := os.Getenv("TEST_BOT_REJOIN_DB")
	if raw == "" {
		t.Skip("requires disposable PostgreSQL after TestWorldOneTrio")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() != "127.0.0.1" || u.Port() == "" || u.Port() == "5432" || u.RawQuery != "sslmode=disable" || u.Path != "/postgres" {
		t.Fatal("requires isolated local DB")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	geo, err := parseRegion(flatMap(-3104))
	must(err)
	open := func(t *testing.T) *Game {
		t.Helper()
		db, err := sql.Open("pgx", raw)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := db.Close(); err != nil {
				t.Error(err)
			}
		})
		g := &Game{db: db, q: storage.New(db), active: map[string]bool{}, autoLoot: true, reference: midnight(time.Now())}
		g.server.ID = 1
		g.geo = geo
		g.mods = &statMods{}
		g.classes = fixtureRoster()
		f := g.classes[0]
		f.hp, f.mp, f.pAtk, f.pDef, f.pSpeed, f.reach, f.mods = 100, 100, 50, 50, 450, 60, g.mods
		g.classes[0] = f
		g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
		g.defs = itemDefs{57: {slot: -1, stackable: true}, 6101: {slot: 6, kind: 1, category: 1, stats: map[string]int32{"pDef": 30}}}
		if err := g.restoreVisible(ctx); err != nil {
			t.Fatal(err)
		}
		return g
	}
	for slot, mode := range []string{"restart", "timeout"} {
		t.Run(mode, func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			g := open(t)
			var id trioID
			must(g.db.QueryRowContext(ctx, "SELECT username,actor,name,profession FROM world_one_trio_ready WHERE slot=$1", slot+1).Scan(&id.user, &id.id, &id.name, &id.class))
			login := func() (*worldTrio, *play, *huntingParty) {
				t.Helper()
				w := &worldTrio{g: g}
				must(w.open(ctx, []trioID{id}))
				s := w.members[0]
				p := &huntingParty{members: w.members, home: position(s.selected), origin: position(s.selected)}
				return w, s, p
			}
			w, s, p := login()
			if err := (&worldTrio{g: g}).open(ctx, []trioID{id}); err == nil {
				t.Fatal("duplicate account admitted")
			}
			if s.itemObject(6101) != 0 || s.qaPilot || !s.worldBot {
				t.Fatal("expected ordinary starter without loot")
			}
			xp, sp := s.selected.Xp, s.selected.Sp
			now := time.Now()
			site := position(s.selected)
			site.x += 20
			mob := &npc{id: 810000, point: site, hp: 10, maxHP: 10, respawn: time.Minute, data: &npcData{Type: "Monster", Level: 1}}
			mob.data.Stats.Defence.Physical = 50
			mob.data.Stats.Defence.Magic = 50
			mob.data.Reward.XP, mob.data.Reward.SP = 50, 5
			mob.data.Groups = []dropGroup{{Chance: 100, Items: []dropEntry{{ID: 6101, Min: 1, Max: 1, Chance: 100}}}}
			g.npcs = cells{cellID(site): {mob}}
			g.mobiles = []*npc{mob}
			s.combatRoll = func(n int32) int32 { return n / 4 }
			must(p.pulse(now))
			if len(s.pending) == 0 {
				t.Fatal("no attack", p.focus != nil, s.visible[mob.id] != nil, s.health)
			}
			// Disconnect immediately after impact settlement and before syncLoot.
			at := s.pending[0].at
			err := s.tickWithNPCs(at, func(*play, time.Time) error { return context.Canceled })
			if err != context.Canceled || mob.hp != 0 || len(g.ground.pending) != 1 || s.itemObject(6101) != 0 {
				t.Fatal("kill boundary", err, mob.hp, len(g.ground.pending))
			}
			token := g.ground.pending[0].drop.token
			must(w.close())
			if mode == "restart" {
				g = open(t)
				// Rebuild the NPC index used by syncNPCs to establish the sight cell.
				g.npcs = cells{cellID(site): {mob}}
			} else {
				g.ground.takePending(0, time.Now().Add(4*time.Second))
			}
			w, s, p = login()
			if s.selected.Xp != xp+50 || s.selected.Sp != sp+5 || s.itemObject(6101) != 0 {
				t.Fatal("wrong progress after reconnect", s.selected.Xp, s.selected.Sp)
			}
			// findItem intentionally excludes equipped objects. Check all rows.
			worn := func() int32 {
				var object int32
				for _, h := range s.bag() {
					if h.ItemID != 6101 {
						continue
					}
					if h.Quantity != 1 || object != 0 {
						t.Fatal("duplicate helmet")
					}
					if h.EquippedSlot == 6 {
						object = h.ObjectID
					}
				}
				return object
			}
			for i := 0; i < 80; i++ {
				must(p.pulse(at.Add(time.Second + time.Duration(i)*200*time.Millisecond)))
				if worn() != 0 {
					break
				}
			}
			obj := worn()
			if obj == 0 {
				t.Fatalf("missed owned loot after %s: seen=%d bag=%d", mode, len(s.seen), s.count(6101))
			}
			must(w.close())
			g = open(t)
			for _, v := range g.ground.items {
				if v.token == token {
					t.Fatal("consumed drop republished")
				}
			}
			w, s, _ = login()
			defer func() { must(w.close()) }()
			row, err := g.deliverSolo(ctx, id.user, token)
			must(err)
			must(s.loadBags(ctx))
			if row.ObjectID != obj || worn() != obj || s.count(6101) != 0 || s.selected.Xp != xp+50 || s.selected.Sp != sp+5 {
				t.Fatal("reward or worn object changed")
			}
		})
	}
}

func TestBotOwnedHuntDrop(t *testing.T) {
	g := &Game{autoLoot: true}
	g.server.ID = 1
	s := &play{game: g, worldBot: true}
	s.actor = &participant{id: 11}
	d := &pile{owner: 11, token: newDropToken(), recovered: true}
	if !s.ownedHuntDrop(d) {
		t.Fatal("owner denied")
	}
	for _, v := range []pile{
		{owner: 12, token: d.token, recovered: true},
		{owner: 0, token: d.token, recovered: true},
		{owner: 11, token: d.token},
		{owner: 11, recovered: true},
		{owner: 11, token: d.token, recovered: true, raidDrop: true},
	} {
		if s.ownedHuntDrop(&v) {
			t.Fatal("ineligible pickup", v)
		}
	}
	s.qaPilot = true
	if s.ownedHuntDrop(d) {
		t.Fatal("QA policy changed")
	}
	s.qaPilot = false
	g.server.ID = 2
	if s.ownedHuntDrop(d) {
		t.Fatal("second world")
	}
	g.server.ID = 1
	s.worldBot = false
	if s.ownedHuntDrop(d) {
		t.Fatal("human policy changed")
	}
	g.autoLoot = false
	if !s.ownedHuntDrop(&pile{owner: 11}) {
		t.Fatal("manual policy changed")
	}
}
