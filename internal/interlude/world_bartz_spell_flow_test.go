package interlude

import (
	"encoding/json"
	"testing"
	"time"
)

func spellFlowSettings(t *testing.T) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_COMBAT", "1")
	t.Setenv("L2SOLO_BARTZ_SPELL_FLOW", "1")
}

func flowCaster(t *testing.T) (*play, *npc) {
	t.Helper()
	spellFlowSettings(t)
	s, n := combatHunter(t, 12, 350, combatRank(1177, 600))
	s.game.server.ID = 1
	s.actor.mapBot = true
	s.target = n.id
	n.data.Stats.Defence.Magic = 30
	n.hp, n.maxHP = 50000, 50000
	s.game.npcs = cells{cellID(n.point): {n}}
	return s, n
}

func TestBartzSpellFlowWindow(t *testing.T) {
	s, n := flowCaster(t)
	now := time.Now()
	for _, ms := range []int{-10, 0, 1, 100, 160, 161, 500} {
		end := now.Add(time.Duration(ms) * time.Millisecond)
		s.skillReuse = map[int32]time.Time{1177: end}
		if s.bartzSpellFlow(now, n) != (ms > 0 && ms <= 160) || s.skillReuse[1177] != end {
			t.Fatal(ms)
		}
	}
	s.skillReuse[1177] = now.Add(100 * time.Millisecond)
	s.health = 48
	s.mp = 21 // 10 MP cost followed by an 11% reserve.
	if !s.bartzSpellFlow(now, n) {
		t.Fatal("inclusive health and reserve")
	}
	s.mp--
	if s.bartzSpellFlow(now, n) {
		t.Fatal("reserve")
	}
	s.learned[0].Attack.cost = 1
	s.mp = 15
	if !s.bartzSpellFlow(now, n) {
		t.Fatal("inclusive 15% MP")
	}
	s.mp--
	if s.bartzSpellFlow(now, n) {
		t.Fatal("low mana")
	}
}

func TestBartzSpellFlowRefuses(t *testing.T) {
	for _, mode := range []string{"off", "combat", "world", "qa", "local", "human", "first", "healer", "tank", "bow", "ownership", "hidden", "different", "raid", "guard", "dead", "private", "foreign", "aggro", "motion", "pending", "auto", "trade", "weak", "range", "melee", "geo", "unlearned", "area", "disabled", "reagent"} {
		t.Run(mode, func(t *testing.T) {
			s, n := flowCaster(t)
			now := time.Now()
			s.skillReuse = map[int32]time.Time{1177: now.Add(100 * time.Millisecond)}
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_SPELL_FLOW", "")
			case "combat":
				t.Setenv("L2SOLO_BARTZ_COMBAT", "")
			case "world":
				s.game.server.ID = 2
			case "qa":
				s.qaPilot = true
			case "local":
				s.localMapBot = true
			case "human":
				s.worldBot = false
			case "first":
				s.selected.ClassID = 11
			case "healer":
				s.selected.ClassID = 16
			case "tank":
				s.selected.ClassID = 5
			case "bow":
				equipTestWeapon(s, bartzTestWeapon("BOW", 50))
			case "ownership":
				equipTestWeapon(s, bartzTestWeapon("SWORD", 50))
				s.bag()[0].CharacterID = 123
			case "hidden":
				delete(s.visible, n.id)
			case "different":
				s.target++
			case "raid":
				n.raid = &raidParty{}
			case "guard":
				n.castleGuard = true
			case "dead":
				n.hp = 0
			case "private":
				n.fieldOwner = 1
			case "foreign":
				n.damage = map[*participant]int64{{id: 2}: 10}
			case "aggro":
				n.victim = &participant{id: 2}
			case "motion":
				s.move.path = []point{n.point}
			case "pending":
				s.pending = []impact{{target: n}}
			case "auto":
				s.auto = n
			case "trade":
				s.actor.deal = &tradeEnd{}
				defer func() { s.actor.deal = nil }()
			case "weak":
				s.health = 47.99
			case "range":
				n.x += 500
			case "melee":
				n.x = spawnX + 25
			case "geo":
				s.game.geo = &region{tiles: map[[2]int32]*region{}}
			case "unlearned":
				s.learned = nil
			case "area":
				s.learned[0].Attack.area = 20
			case "disabled":
				s.learned[0].disabled = true
			case "reagent":
				s.learned[0].Attack.consumeID, s.learned[0].Attack.consumeCount = 1864, 1
			}
			if s.bartzSpellFlow(now, n) {
				t.Fatal("unexpected wait")
			}
		})
	}
}

func TestBartzSpellFlowFallback(t *testing.T) {
	for _, mode := range []string{"alternative", "long", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			s, n := flowCaster(t)
			now := time.Now()
			s.skillReuse = map[int32]time.Time{1177: now.Add(100 * time.Millisecond)}
			switch mode {
			case "alternative":
				s.learned = append(s.learned, combatRank(1230, 600))
			case "long":
				s.skillReuse[1177] = now.Add(161 * time.Millisecond)
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_SPELL_FLOW", "")
			}
			if err := s.engageMob(n, now); err != nil {
				t.Fatal(err)
			}
			if mode == "alternative" {
				if len(s.pending) != 1 || s.pending[0].spell == nil || s.pending[0].spell.id != 1230 {
					t.Fatal("delayed ready alternative")
				}
			} else if s.closingOn != n || len(s.move.path) == 0 {
				t.Fatal("expected ordinary pursuit")
			}
		})
	}
}

func TestBartzSpellFlowRecast(t *testing.T) {
	s, n := flowCaster(t)
	checkSpellFlowRecast(t, s, n)
}

func checkSpellFlowRecast(t *testing.T, s *play, n *npc) {
	t.Helper()
	start := position(s.selected)
	cast := func(at time.Time) {
		t.Helper()
		if err := s.engageMob(n, at); err != nil {
			t.Fatal(err)
		}
		if len(s.pending) != 1 || s.pending[0].spell == nil || s.pending[0].spell.id != 1177 || s.pending[0].target != n {
			t.Fatal("expected direct cast", s.target, s.mp, len(s.learned), len(s.pending))
		}
		hp := n.hp
		for i := 0; i < 2 && len(s.pending) > 0; i++ {
			if err := s.tick(s.pending[0].at); err != nil {
				t.Fatal(err)
			}
		}
		if n.hp >= hp || len(s.pending) != 0 {
			t.Fatal("cast did not resolve", n.hp, hp)
		}
	}
	cast(time.Now())
	due := s.skillReuse[1177]
	check := due.Add(-100 * time.Millisecond)
	mp := s.mp
	if !s.partyReady(check) || !s.bartzSpellFlow(check, n) {
		t.Fatal("not eligible after actual first hit", s.ready, check, s.mp)
	}
	if err := s.engageMob(n, check); err != nil {
		t.Fatal(err)
	}
	if s.skillReuse[1177] != due || s.mp != mp || len(s.pending) != 0 || s.auto != nil || s.closingOn != nil || len(s.move.path) != 0 {
		t.Fatal("premature cast or pursuit")
	}
	cast(due)
	if !s.skillReuse[1177].After(due) || s.mp >= mp || position(s.selected) != start {
		t.Fatal("recast did not consume mana or moved caster")
	}
}

func testBartzSpellFlowStorage(t *testing.T, g *Game) {
	t.Helper()
	spellFlowSettings(t)
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	c := g.classes[0]
	c.class, c.magic, c.mAtk, c.mSpeed, c.spread = 12, 30, 30, 333, 0
	c.training = []skillLearn{{ID: 1177, Level: 1, Required: 1, Def: combatRank(1177, 600)}}
	g.classes[12] = c
	g.kits = map[int32]json.RawMessage{12: json.RawMessage("[]")}
	g.teachers = map[int32][]int32{}
	g.npcs = cells{}
	const user = "w1_starter_4"
	_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ($1,'ordinary')", user)
	must(err)
	var id int32
	must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ($1,0,'Flowcaster',12,0,0,0,0,-71354,258267,-3104) RETURNING object_id`, user).Scan(&id))
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	must(err)
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,1177,1)", id)
	must(err)
	s := &play{ctx: ctx, game: g, user: user, worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(s.list(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	defer s.leave()
	s.publishPeer()
	from := position(s.selected)
	n := &npc{id: 980011, point: point{from.x + 350, from.y, from.z}, data: &npcData{Type: "Monster", Level: 1, ID: 20001}, hp: 50000, maxHP: 50000}
	n.data.Reward.XP = 10
	n.data.Stats.Defence.Magic = 30
	g.npcs[cellID(n.point)] = []*npc{n}
	g.mobiles = append(g.mobiles, n)
	must(s.syncNPCs())
	checkSpellFlowRecast(t, s, n)
	var at point
	must(g.db.QueryRowContext(ctx, `SELECT c.pos_x,c.pos_y,c.pos_z FROM interlude_characters c JOIN interlude_training t ON t.character_id=c.object_id
 WHERE c.object_id=$1 AND c.class_id=12 AND t.skill_id=1177 AND t.skill_level=1`, id).Scan(&at.x, &at.y, &at.z))
	if at != from {
		t.Fatal("caster moved")
	}
	t.Log("two trained spells, no melee in the final 100ms of CT0 reuse")
}
