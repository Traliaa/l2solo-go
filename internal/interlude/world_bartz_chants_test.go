package interlude

import (
	"testing"
	"time"
)

func bartzChantSkill(id int32) skillDefinition {
	group := map[int32]string{363: "SONG_OF_MEDITATION", 349: "SONG_OF_RENEWAL", 365: "DANCE_OF_SIREN", 1363: "MULTI_BUFF"}[id]
	w := &attackSkill{id: id, rank: 1, hit: 1800, reuse: 4000, cost: 60, area: 1000, aura: true,
		modifier: &attackModifier{duration: 120 * time.Second, priority: 1, group: group, factor: 1}}
	kind := "3"
	if id == 1363 {
		kind = "1"
		w.consumeID, w.consumeCount = 3031, 40
	}
	return skillDefinition{ID: id, DisplayLevel: 1, MagicKind: kind, Attack: w}
}

func chantPair(t *testing.T, class int32, ids ...int32) (*huntingParty, *play, *play) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHANTS", "1")
	p, s, g := aidPair(t)
	base := s.game.classes[0]
	base.class, base.mp = class, 500
	s.game.classes[class] = base
	s.selected.ClassID, s.mp = class, 500
	g.game.classes[94] = g.game.classes[0]
	g.selected.ClassID = 94
	s.learned = nil
	for _, id := range ids {
		s.learned = append(s.learned, bartzChantSkill(id))
	}
	syncPlayers(t, g, s)
	return p, s, g
}

func TestBartzChantDelivery(t *testing.T) {
	p, s, g := chantPair(t, 100, 349, 363)
	now := time.Now()
	if err := p.aid(now); err != nil || len(s.pending) != 1 || s.pending[0].spell.id != 363 {
		t.Fatal("expected Meditation before Renewal", err)
	}
	if err := p.aid(now); err != nil || len(s.pending) != 1 {
		t.Fatal("duplicate launch", err)
	}
	tickShield(t, s, s.ready)
	if s.mp != 440 || s.boosts[363].id != 363 || len(g.boosts) != 0 {
		t.Fatal("expected normal payment and inbox delivery", s.mp, s.boosts, g.boosts)
	}
	tickShield(t, g, s.ready)
	if g.boosts[363].id != 363 {
		t.Fatal("missing party effect")
	}
	later := now.Add(10 * time.Second)
	s.mp = 89
	if used, err := p.bartzChant(later); used || err != nil {
		t.Fatal("did not account for existing song", err)
	}
	s.mp = 100
	if used, err := p.bartzChant(later); !used || err != nil || s.pending[0].spell.id != 349 || s.pending[0].spell.cost != 90 {
		t.Fatal("expected Renewal with increased cost", err)
	}
}

func TestBartzChantDance(t *testing.T) {
	p, s, g := chantPair(t, 107, 365)
	now := time.Now()
	if used, err := p.bartzChant(now); used || err != nil {
		t.Fatal("dance without duals", err)
	}
	equipTestWeapon(s, itemDef{weaponType: "DUAL", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
	if used, err := p.bartzChant(now); !used || err != nil || s.pending[0].spell.id != 365 {
		t.Fatal("dance did not start", err)
	}
	tickShield(t, s, s.ready.Add(-400*time.Millisecond))
	g.actor.party.Store(nil)
	tickShield(t, s, s.ready)
	tickShield(t, g, s.ready)
	if len(g.boosts) != 0 || s.boosts[365].id != 365 {
		t.Fatal("cast followed a former member")
	}
}

func TestBartzChantLimits(t *testing.T) {
	for _, mode := range []string{"off", "low MP", "reuse", "disabled", "unlearned", "wrong class", "physical", "out of range", "inbox", "urgent", "fight"} {
		t.Run(mode, func(t *testing.T) {
			p, s, g := chantPair(t, 100, 363)
			now := time.Now()
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_CHANTS", "")
			case "low MP":
				s.mp = 99
			case "reuse":
				s.skillReuse = map[int32]time.Time{363: now.Add(time.Second)}
			case "disabled":
				s.learned[0].disabled = true
			case "unlearned":
				s.learned = nil
			case "wrong class":
				s.selected.ClassID = 0
			case "physical":
				g.selected.ClassID = 0
				g.publishPeer()
			case "out of range":
				g.selected.PosX += 1200
				g.publishPeer()
			case "inbox":
				s.actor.shields.pending = []shieldDelivery{{herbEffect: s.learned[0].Attack.buff(now)}}
			case "urgent":
				g.health = 25
				g.publishPeer()
			case "fight":
				p.focus = &npc{}
			}
			if used, err := p.bartzChant(now); used || err != nil || len(s.pending) != 0 {
				t.Fatal("unexpected cast", err)
			}
		})
	}
}

func TestBartzChantReagent(t *testing.T) {
	p, s, _ := chantPair(t, 116, 1363)
	var ore held
	ore.ItemID, ore.EquippedSlot, ore.Quantity = 3031, -1, 39
	s.bags = map[int32]bag{s.selected.ObjectID: {ore}}
	now := time.Now()
	if used, err := p.bartzChant(now); used || err != nil || s.count(3031) != 39 {
		t.Fatal("accepted insufficient ore", err)
	}
	s.bag()[0].Quantity++
	stats, _, _ := s.attributes()
	if !s.bartzChantReady(s.learned[0], stats, now) || s.count(3031) != 40 {
		t.Fatal("preflight must check but not spend ore")
	}
}
