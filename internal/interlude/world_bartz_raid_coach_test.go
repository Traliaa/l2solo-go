package interlude

import (
	"testing"
	"time"
)

func raidCoachAggression() skillDefinition {
	return skillDefinition{ID: 28, DisplayID: 28, DisplayLevel: 12, Mode: "A2", Attack: &attackSkill{
		id: 28, rank: 12, reach: 400, escape: 900, cost: 31, hit: 1000, reuse: 3000, hate: 3403, activation: 60,
	}}
}

func coachedTrio(t *testing.T, groups int) (*worldTrio, *raidParty) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_RAID_COACH", "1")
	w, b := raidTravelWorld(t, groups, 50)
	old := b.guards[0]
	n := &npc{id: old.id + 1, point: old.point, hp: old.hp, maxHP: old.maxHP, data: old.data, raid: b}
	b.guards = append(b.guards, n)
	k := cellID(n.point)
	w.g.npcs[k] = append(w.g.npcs[k], n)
	w.g.mobiles = append(w.g.mobiles, n)
	for _, s := range w.members {
		s.visible[n.id] = n
		if s.selected.ClassID == 4 {
			s.learned = []skillDefinition{raidCoachAggression()}
		}
	}
	return w, b
}

func TestBartzRaidCoachPulse(t *testing.T) {
	for _, groups := range []int{1, 2} {
		w, b := coachedTrio(t, groups)
		now := time.Now()
		p := w.parties[0]
		if err := w.partyTick(now); err != nil || p.raid.target != b.guards[0] {
			t.Fatal("normal pull", err)
		}
		tank := p.raid.mainTank()
		n := b.guards[1]
		medic := w.parties[groups-1].raid.medic
		n.provoke(medic.actor)
		cast, covered := false, false
		for i := 1; i <= 70; i++ {
			now = now.Add(100 * time.Millisecond)
			if err := w.partyTick(now); err != nil {
				t.Fatal(err)
			}
			for _, q := range w.parties {
				if q.raid.target != n || q.focus != b.boss {
					t.Fatal("guard priority", groups, i)
				}
			}
			for _, h := range tank.pending {
				if h.target == n && h.spell != nil && h.spell.id == 28 {
					cast = true
				}
			}
			if botEnemy(n) == tank.actor && n.hate[tank.actor] >= 3403 {
				covered = true
				break
			}
		}
		if !cast || !covered || tank.mp > 69 || b.boss.rights.channel != nil {
			t.Fatal("Aggression", groups, cast, covered, tank.mp)
		}
		n.health(now, n.hp)
		if err := w.partyTick(now); err != nil || p.raid.target != b.guards[0] {
			t.Fatal("first guard", err)
		}
		b.guards[0].health(now, b.guards[0].hp)
		if err := w.partyTick(now); err != nil || p.raid.target != b.boss {
			t.Fatal("boss", err)
		}
	}
}

func TestBartzRaidCoachPriority(t *testing.T) {
	for _, mode := range []string{"off", "wrong world", "nonhealer", "neutral", "current danger", "range", "hidden", "height", "foreign", "channel", "claim", "guard down", "healer"} {
		t.Run(mode, func(t *testing.T) {
			w, b := coachedTrio(t, 1)
			p := w.parties[0]
			now := time.Now()
			if !p.startBartzRaid(now) {
				t.Fatal("start")
			}
			r := &p.raid
			n := b.guards[1]
			n.provoke(r.medic.actor)
			want := b.guards[0]
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_RAID_COACH", "")
			case "wrong world":
				w.g.server.ID = 2
			case "nonhealer":
				n.hate = map[*participant]int64{r.damage.actor: 1}
			case "neutral":
				n.hate = nil
			case "current danger":
				b.guards[0].provoke(r.medic.actor)
			case "range":
				n.x = spawnX + 541
			case "hidden":
				delete(r.damage.visible, n.id)
				want = nil
			case "height":
				n.z += 200
				want = nil
			case "foreign":
				n.damage[&participant{id: 100}] = 1
				want = nil
			case "channel":
				n.rights.channel = &commandChannel{}
				want = nil
			case "claim":
				p.claims = huntClaims{n: &huntingParty{}}
				want = nil
			case "guard down":
				n.health(now, n.hp)
			case "healer":
				want = n
			}
			if r.pick(p.claims, p) != want {
				t.Fatal("unexpected target")
			}
		})
	}
}

func TestBartzRaidCoachPreserveCast(t *testing.T) {
	w, b := coachedTrio(t, 1)
	p := w.parties[0]
	now := time.Now()
	if !p.startBartzRaid(now) {
		t.Fatal("start")
	}
	s := p.raid.damage
	old, n := b.guards[0], b.guards[1]
	spell := &attackSkill{id: 1177}
	s.pending = []impact{{target: old, spell: spell, at: now.Add(time.Second)}}
	s.auto = old
	n.provoke(p.raid.medic.actor)
	if busy, err := p.bartzRaidPulse(now); err != nil || !busy || p.raid.target != n || s.auto != nil || len(s.pending) != 1 || s.pending[0].spell != spell || s.pending[0].target != old {
		t.Fatal("lost in-flight cast", err)
	}
}

func TestBartzRaidCoachRefuseTaunt(t *testing.T) {
	for _, mode := range []string{"unknown", "mp", "reuse", "range", "aura", "busy", "foreign"} {
		t.Run(mode, func(t *testing.T) {
			w, b := coachedTrio(t, 1)
			p := w.parties[0]
			now := time.Now()
			if !p.startBartzRaid(now) {
				t.Fatal("start")
			}
			s, n := p.raid.tank, b.guards[1]
			n.provoke(p.raid.medic.actor)
			switch mode {
			case "unknown":
				s.learned = nil
			case "mp":
				s.mp = 30
			case "reuse":
				s.skillReuse = map[int32]time.Time{28: now.Add(time.Minute)}
			case "range":
				n.x = spawnX + 401
			case "aura":
				s.learned[0].Attack.aura = true
			case "busy":
				s.ready = now.Add(time.Second)
			case "foreign":
				n.damage[&participant{id: 98}] = 5
			}
			if _, err := p.raid.coverHealer(n, now); err != nil || len(s.pending) != 0 || s.target == n.id {
				t.Fatal("cast refused skill", err)
			}
		})
	}
}
