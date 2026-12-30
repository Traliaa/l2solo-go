package interlude

import (
	"testing"
	"time"
)

func aidRank(id int32) skillDefinition {
	return skillDefinition{ID: id, DisplayLevel: 1, Attack: &attackSkill{id: id, rank: 1, heal: 40, cost: 8, initial: 2, hit: 900, reach: 600, escape: 900, reuse: 1800}}
}

func aidPair(t *testing.T) (*huntingParty, *play, *play) {
	t.Helper()
	h, guest := shieldPair(t, aidRank(1011), 32)
	h.worldBot, h.actor.mapBot = true, true
	r := &partyRoster{members: []*participant{h.actor, guest.actor}}
	h.actor.party.Store(r)
	guest.actor.party.Store(r)
	t.Cleanup(func() { h.actor.party.Store(nil); guest.actor.party.Store(nil) })
	return &huntingParty{members: []*play{h}}, h, guest
}

func TestBartzAidGuest(t *testing.T) {
	for _, tc := range []struct {
		flag string
		hp   float64
		want int32
	}{
		{"0", 75, 0}, {"1", 81, 0}, {"1", 80, 1011}, {"1", 52, 1011}, {"1", 51, 1218}, {"1", 12, 1218},
	} {
		t.Setenv("L2SOLO_BARTZ_AID", tc.flag)
		p, h, g := aidPair(t)
		h.learned = append(h.learned, aidRank(1015), aidRank(1218))
		g.health = tc.hp
		g.publishPeer()
		if err := p.aid(time.Now()); err != nil {
			t.Fatal(err)
		}
		if tc.want == 0 {
			if len(h.pending) > 0 {
				t.Fatal("unexpected cast", tc)
			}
			continue
		}
		if len(h.pending) != 1 || h.pending[0].spell.id != tc.want || h.pending[0].recipient.actor != g.actor {
			t.Fatal("wrong heal", tc, h.pending)
		}
	}
}

func TestBartzAidDuplicate(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_AID", "1")
	p, h, g := aidPair(t)
	g.health = 20
	g.publishPeer()
	h.learned = append(h.learned, aidRank(1015))
	now := time.Now()
	if err := p.aid(now); err != nil || len(h.pending) != 1 {
		t.Fatal("missing heal", err)
	}
	if err := p.aid(now); err != nil || len(h.pending) != 1 {
		t.Fatal("in-flight duplicate", err)
	}
	tickShield(t, h, h.ready)
	if !g.actor.awaitingHeal() || g.health != 20 {
		t.Fatal("remote session modified before delivery")
	}
	later := now.Add(10 * time.Second)
	if err := p.aid(later); err != nil || len(h.pending) != 0 {
		t.Fatal("inbox duplicate", err)
	}
	tickShield(t, g, later)
	if g.actor.awaitingHeal() || g.health <= 20 {
		t.Fatal("missing guest delivery")
	}
}

func TestBartzAidEligibility(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_AID", "1")
	for _, mode := range []string{"left", "stale", "mana", "reuse", "disabled", "unlearned", "range", "rank"} {
		t.Run(mode, func(t *testing.T) {
			p, h, g := aidPair(t)
			g.health = 26
			now := time.Now()
			switch mode {
			case "left":
				g.actor.party.Store(nil)
			case "mana":
				h.mp = 9
			case "reuse":
				h.startReuse(1011, 1, now, 2000)
			case "disabled":
				h.learned[0].disabled = true
			case "unlearned":
				h.learned = nil
			case "range":
				g.selected.PosX += 600
			case "rank":
				h.learned[0].DisplayLevel = 2
			}
			g.publishPeer()
			if mode == "stale" {
				v := *g.actor.view.Load()
				v.generation++
				g.actor.publishView(&v)
			}
			if err := p.aid(now); err != nil || len(h.pending) != 0 {
				t.Fatal("invalid aid", err)
			}
		})
	}
}

func TestBartzAidDanger(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_AID", "1")
	for _, hp := range []float64{33, 36} {
		p, h, g := aidPair(t)
		h.health, g.health = hp, 45
		h.publishPeer()
		g.publishPeer()
		n := &npc{id: 29, hp: 100, data: &npcData{Type: "Monster"}}
		n.provoke(g.actor)
		h.visible = map[int32]*npc{n.id: n}
		want := g.actor
		if hp < 34 {
			want = h.actor
		}
		if err := p.aid(time.Now()); err != nil || len(h.pending) != 1 || h.target != want.id {
			t.Fatal("triage", hp, h.target, err)
		}
	}
}

func TestBartzAssistBounds(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_AID", "1")
	p, h, g := aidPair(t)
	n := &npc{id: 30, hp: 100, data: &npcData{Type: "Monster", Level: 5}, point: position(h.selected)}
	n.x += 1150
	g.visible = map[int32]*npc{n.id: n}
	g.auto = n
	g.publishPeer()
	if p.playerPull() != n {
		t.Fatal("in-range assist")
	}
	n.x++
	if p.playerPull() != nil {
		t.Fatal("distant monster")
	}
	n.x--
	n.data.Level++
	if p.playerPull() != nil {
		t.Fatal("over-level monster")
	}
	n.data.Level--
	g.selected.PosX = h.selected.PosX + 1801
	g.publishPeer()
	if p.playerPull() != nil {
		t.Fatal("distant guest")
	}
	t.Setenv("L2SOLO_BARTZ_AID", "0")
	if p.playerPull() != n {
		t.Fatal("default changed")
	}
}
