package interlude

import (
	"encoding/json"
	"encoding/xml"
	"os"
	"testing"
	"time"
)

// Only in a disposable test DB. No experience, class or skill grants in the AI.
func mixedTemplates(g *Game, f template) {
	g.teachers = map[int32][]int32{}
	for _, id := range []int32{11, 15} {
		c := f
		c.class = id
		c.magic = 30
		c.mp = 250
		add := func(d skillDefinition) {
			c.training = append(c.training, skillLearn{ID: d.ID, Level: d.DisplayLevel, Required: 1, Def: d})
		}
		if id == 11 {
			add(skillDefinition{ID: 1177, DisplayLevel: 1, Attack: &attackSkill{id: 1177, rank: 1, magicLevel: 1, power: 4, hit: 900, reach: 600, cost: 8, initial: 2, reuse: 1800}})
		} else {
			add(shieldSkill(1040))
			add(skillDefinition{ID: 1012, DisplayLevel: 1, Attack: &attackSkill{id: 1012, rank: 1, cure: 3, cost: 8, initial: 2, hit: 900, reach: 600, escape: 900, reuse: 1800}})
			add(skillDefinition{ID: 1219, DisplayID: 1219, DisplayLevel: 1, Attack: &attackSkill{id: 1219, rank: 1, area: 1000, hit: 7000, reuse: 25000, initial: 23, cost: 92, heal: 249, hot: 7}})
			add(skillDefinition{ID: 1011, DisplayLevel: 1, Attack: &attackSkill{id: 1011, rank: 1, heal: 40, cost: 8, initial: 2, hit: 900, reach: 600, escape: 900, reuse: 1800}})
			add(skillDefinition{ID: 1016, DisplayLevel: 1, Cost: 59, Hit: 1200, Delay: 120000, RawRange: "400"})
		}
		g.classes[id] = c
		g.kits[id] = json.RawMessage("[]")
	}
}

func testMixedParty(t *testing.T, base *Game) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string) { t.Helper(); _, err := base.db.ExecContext(ctx, sql); must(err) }
	var count int
	must(base.db.QueryRowContext(ctx, "SELECT count(*) FROM world_one_trio_ready r JOIN interlude_characters c ON r.actor=c.object_id WHERE c.class_id=10").Scan(&count))
	if count != 2 {
		t.Fatal("expected two new mystics", count)
	}
	exec(`UPDATE interlude_characters SET class_id=11 WHERE name='CorinVale'`)
	must(base.db.QueryRowContext(ctx, "SELECT count(*) FROM world_one_trio_ready").Scan(&count))
	if count != 2 {
		t.Fatal("wrong profession accepted")
	}
	exec(`UPDATE interlude_characters SET class_id=15 WHERE name='CorinVale';
 UPDATE interlude_characters SET class_id=11 WHERE name='BrinaVale';
 INSERT INTO interlude_bags(character_id) SELECT actor FROM world_one_trio_ready;
 INSERT INTO interlude_training(character_id,skill_id,skill_level)
 SELECT actor,id,1 FROM world_one_trio_ready CROSS JOIN unnest(ARRAY[1011,1016,1040,1177]) AS id
 WHERE slot=2 AND id=1177 OR slot=3 AND id<>1177;
 UPDATE bot_profile SET revision=revision+1,settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"3"}' WHERE server_id=1`)
	cleanse := os.Getenv("L2SOLO_BARTZ_CLEANSE") == "1"
	if cleanse {
		exec(`INSERT INTO interlude_training(character_id,skill_id,skill_level)
 SELECT actor,1012,1 FROM world_one_trio_ready WHERE slot=3`)
	}
	g := &Game{db: base.db, q: base.q, reference: base.reference, active: map[string]bool{}, pending: map[string]pass{}}
	g.server.ID = 1
	g.geo, g.mods, g.classes = base.geo, base.mods, fixtureRoster()
	g.classes[0] = base.classes[0]
	g.kits = map[int32]json.RawMessage{0: json.RawMessage("[]")}
	mixedTemplates(g, g.classes[0])
	conn, err := g.db.Conn(ctx)
	must(err)
	defer func() { _ = conn.Close() }()
	w := worldTrio{g: g, conn: conn}
	must(w.refresh(ctx))
	defer func() { must(w.close()) }()
	if len(w.parties) != 1 || len(w.members) != 3 {
		t.Fatal("split party", len(w.parties), len(w.members))
	}
	lead, h := w.members[0], w.members[2]
	wantSkills := 3
	if cleanse {
		wantSkills++
	}
	if len(h.learned) != wantSkills {
		t.Fatal("missing training", len(h.learned))
	}
	now := time.Now().Add(-10 * time.Second)
	pulse := func() { t.Helper(); now = now.Add(200 * time.Millisecond); must(w.parties[0].pulse(now)) }
	lead.health = 20
	if cleanse {
		mage := w.members[1]
		mage.applyModifier(now, herbEffect{id: 4035, group: "POISON", priority: 2, cleansable: true, duration: time.Minute, until: now.Add(time.Minute)})
		mage.publishPeer()
	}
	for i := range 9 {
		pulse()
		if cleanse && i == 0 && (len(h.pending) != 1 || h.pending[0].spell == nil || h.pending[0].spell.id != 1011) {
			t.Fatal("cure or buff displaced emergency heal")
		}
	}
	if lead.health < 60 || h.mp >= 250 {
		t.Fatal("heal", lead.health, h.mp)
	}
	t.Log("healed", lead.health, h.mp)
	for range 18 {
		pulse()
	}
	if lead.boosts[1040].id != 1040 {
		t.Fatal("missing shield")
	}
	if cleanse {
		if w.members[1].boosts[4035].id != 0 || h.skillReuse[1012].IsZero() {
			t.Fatal("poison was not cured by the healer")
		}
		t.Log("Cure Poison removed 4035 after emergency healing")
	}
	t.Log("shield active")
	lead.health = 0
	lead.actor.here.Store(nil)
	lead.publishPeer()

	// Isolate the spell cost from a possible mana regeneration tick.
	h.regen = now.Add(time.Minute)
	before := h.mp
	for range 8 {
		pulse()
	}
	if lead.health < 70 || lead.actor.here.Load() == nil || h.mp > before-59 || !h.skillReuse[1016].After(now) {
		t.Fatal("resurrection", lead.health, h.mp, before, h.skillReuse[1016])
	}
	t.Log("revived", lead.health, h.mp)
	must(w.close())
	groupHeal := os.Getenv("L2SOLO_BARTZ_GROUP_HEAL") == "1"
	if groupHeal {
		exec(`INSERT INTO interlude_training(character_id,skill_id,skill_level)
 SELECT actor,1219,1 FROM world_one_trio_ready WHERE slot=3`)
	}
	must(w.refresh(ctx))
	if len(w.members) != 3 || !w.members[2].skillReuse[1016].After(time.Now()) || w.members[0].boosts[1040].id != 1040 {
		t.Fatal("lost reuse or buff on reconnect")
	}
	t.Log("Shield and resurrection reuse restored")
	if groupHeal {
		// Finish the simulated cast before wall-clock logout so the
		// remaining HoT cannot exceed its original duration on reload.
		now = time.Now().Add(-10 * time.Second)
		h = w.members[2]
		h.mp = 250
		for _, s := range w.members {
			s.health = s.base().hp / 2
			s.regen = now.Add(time.Minute)
			s.publishPeer()
		}
		pulse()
		if len(h.pending) != 1 || h.mp != 250-23 {
			t.Fatal("group heal launch", len(h.pending), h.mp)
		}
		// Resolve this cast before the AI can start another spell.
		now = h.ready
		must(h.tick(now))
		for _, s := range w.members {
			must(s.updateLife(now))
			if s.boosts[1219].id != 1219 || s.health <= s.base().hp/2 {
				t.Fatal("missing party heal", s.actor.name, s.health, h.mp)
			}
		}
		if !h.skillReuse[1219].After(now) || h.mp != 250-115 {
			t.Fatal("group heal reuse or cost", h.skillReuse[1219], h.mp)
		}
		t.Log("Greater Group Heal restored three members for 115 MP")
	}
}

func TestBartzSupportPriority(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_AID", "1")
	t.Setenv("L2SOLO_BARTZ_BUFFS", "1")
	t.Setenv("L2SOLO_BARTZ_RECHARGE", "1")
	for _, tc := range []struct {
		name     string
		hp       float64
		mp, want int32
		fighting bool
	}{
		{"health before mana", 20, 1, 1011, false},
		{"mana before buffs", 100, 1, 1013, false},
		{"combat mana", 100, 1, 1013, true},
		{"wait to buff", 100, 80, 0, true},
		{"buff at rest", 100, 80, 1040, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			party, h, guest := aidPair(t)
			h.game.server.ID = 1
			elder := h.game.classes[0]
			elder.class = 30
			h.game.classes[30] = elder
			h.selected.ClassID = 30
			recharge := &attackSkill{id: 1013, rank: 1, magicLevel: 28, initial: 10, cost: 39, heal: 49, reach: 400, escape: 900, hit: 6000, reuse: 12000}
			h.learned = []skillDefinition{shieldSkill(1040), {ID: 1013, DisplayID: 1013, DisplayLevel: 1, Attack: recharge}, aidRank(1011)}
			h.publishPeer()
			guest.health, guest.mp = tc.hp, tc.mp
			guest.publishPeer()
			if tc.fighting {
				party.focus = &npc{id: 77}
			}
			now := time.Now()
			h.regen = now.Add(time.Minute)
			for range 2 {
				if err := party.aid(now); err != nil {
					t.Fatal(err)
				}
			}
			if tc.want == 0 && len(h.pending) == 0 {
				return
			}
			if len(h.pending) != 1 || h.pending[0].spell == nil || h.pending[0].spell.id != tc.want {
				t.Fatal("wrong support action", h.pending)
			}
			if tc.want == 1013 {
				tickShield(t, h, h.ready)
				if h.mp != 31 || guest.mp != 1 {
					t.Fatal("mana cost or direct guest write", h.mp, guest.mp)
				}
				if err := guest.updateLife(h.ready); err != nil || guest.mp != 50 || guest.health != 100 {
					t.Fatal("guest delivery", guest.mp, guest.health, err)
				}
			}
		})
	}
}

func TestBartzSupportDuringSong(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_AID", "1")
	t.Setenv("L2SOLO_BARTZ_BUFFS", "1")
	p, singer, healer := chantPair(t, 100, 363)
	healer.worldBot, healer.actor.mapBot = true, true
	healer.learned = []skillDefinition{aidRank(1011), shieldSkill(1040)}
	p.members = append(p.members, healer)
	now := time.Now()
	if err := p.aid(now); err != nil || len(singer.pending) != 1 {
		t.Fatal("song not started", err)
	}
	if err := p.aid(now); err != nil || len(healer.pending) != 0 {
		t.Fatal("routine buff overlapped song", err)
	}
	singer.health = 20
	singer.publishPeer()
	if err := p.aid(now); err != nil || len(healer.pending) != 1 || healer.pending[0].spell.id != 1011 || healer.target != singer.actor.id {
		t.Fatal("song blocked emergency support", err)
	}
}

// The guest is not a member of the bot loop. Only the guest tick applies HP.
func TestWorldPartyGuestHeal(t *testing.T) {
	for _, mode := range []string{"heal", "left", "oom", "cooldown", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			d := skillDefinition{ID: 1011, DisplayLevel: 1, Attack: &attackSkill{id: 1011, rank: 1, heal: 40, cost: 8, initial: 2, hit: 900, reach: 600, escape: 900, reuse: 1800}}
			healer, guest := shieldPair(t, d, 32)
			healer.worldBot = true
			healer.actor.mapBot = true
			group := &partyRoster{members: []*participant{healer.actor, guest.actor}}
			healer.actor.party.Store(group)
			guest.actor.party.Store(group)
			defer func() { healer.actor.party.Store(nil); guest.actor.party.Store(nil) }()
			guest.health = 25
			guest.publishPeer()
			now := time.Now()
			switch mode {
			case "oom":
				healer.mp = 9
			case "cooldown":
				healer.startReuse(1011, 1, now, 1000)
			case "disabled":
				healer.learned[0].disabled = true
			}
			p := huntingParty{members: []*play{healer}}
			if err := p.aid(now); err != nil {
				t.Fatal(err)
			}
			if mode != "heal" && mode != "left" {
				if len(healer.pending) != 0 {
					t.Fatal("invalid cast")
				}
				return
			}
			if len(healer.pending) != 1 || healer.target != guest.actor.id {
				t.Fatal("wrong recipient")
			}
			if mode == "left" {
				guest.actor.party.Store(nil)
			}
			tickShield(t, healer, healer.ready)
			if guest.health != 25 {
				t.Fatal("changed remote session")
			}
			tickShield(t, guest, healer.ready)
			if (guest.health > 25) != (mode == "heal") {
				t.Fatal("guest HP", guest.health)
			}
		})
	}
}
func TestWorldPartyRevivalRank(t *testing.T) {
	var d skillDefinition
	err := xml.Unmarshal([]byte(`<skill id="1016" levels="2"><operateType>A1</operateType><targetType>CORPSE_PLAYER</targetType><table name="#cost">59 70</table><mpConsume>#cost</mpConsume><mpInitialConsume>4</mpInitialConsume><castRange>400</castRange><hitTime>6000</hitTime><reuseDelay>120000</reuseDelay><effects><effect name="Resurrection"><power>20</power></effect></effects></skill>`), &d)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := d.revivalRank(2); !ok || got.Cost != 70 || got.Initial != 4 || got.Bonus != 20 || got.DisplayLevel != 2 {
		t.Fatal("unresolved rank")
	}
	if _, ok := d.revivalRank(3); ok {
		t.Fatal("invented rank")
	}
	d.Reagent = "123"
	if _, ok := d.revivalRank(1); ok {
		t.Fatal("unpaid reagent")
	}
}
