package interlude

import (
	"testing"
	"time"
)

func lifeChantFixture() *attackSkill {
	return &attackSkill{id: 1229, rank: 1, magicLevel: 20, aura: true, area: 1000, hit: 7000, cost: 47, initial: 12, reuse: 20000, modifier: &attackModifier{duration: 15 * time.Second, group: "LIFE_FORCE_ORC", priority: 1, factor: 12}}
}

func TestChantOfLifePartySummons(t *testing.T) {
	for _, mode := range []string{"party", "dead owner", "owner dies queued", "dead owner far pet", "dead owner replaced", "dead owner dead pet", "outsider", "enemy", "join late", "leave", "regroup", "replace", "die", "after hit", "replace queued", "owner far", "boundary", "far at start"} {
		t.Run(mode, func(t *testing.T) {
			w := lifeChantFixture()
			a, b := shieldPair(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, MagicKind: "1", Attack: w}, 32)
			now := time.Now()
			for _, s := range []*play{a, b} {
				s.pet = blessingPet()
				s.pet.id += s.actor.id
				s.pet.pos = position(s.selected)
				s.companion.hp = 30
				s.companion.expires = now.Add(time.Hour)
			}
			switch mode {
			case "dead owner", "dead owner far pet", "dead owner replaced", "dead owner dead pet":
				b.health = 0
				b.actor.here.Store(nil)
			}
			if mode == "dead owner far pet" {
				b.pet.pos.x = a.selected.PosX + 1100
			}
			if mode == "dead owner dead pet" {
				b.pet.dead = true
			}
			if mode == "owner far" {
				b.selected.PosX += 1200
			}
			if mode == "boundary" || mode == "far at start" {
				b.pet.pos.x = a.selected.PosX + 1000
				if mode == "far at start" {
					b.pet.pos.x++
				}
			}
			b.publishPeer()
			join := func() {
				party := &partyRoster{members: []*participant{a.actor, b.actor}}
				a.actor.party.Store(party)
				b.actor.party.Store(party)
			}
			if mode != "join late" && mode != "outsider" {
				join()
			}
			if mode == "enemy" {
				b.actor.match.Store(&matchSeat{opponent: a.actor})
				defer b.actor.match.Store(nil)
			}
			castShield(t, a, now)
			if len(a.pending) != 1 || a.pending[0].servitorID != a.pet.id || a.mp != 68 {
				t.Fatal("capture", a.mp)
			}
			if mode == "join late" {
				join()
			}
			if mode == "far at start" {
				b.pet.pos = position(b.selected)
				b.publishPeer()
			}
			advance := func() {
				if len(a.pending) != 1 {
					t.Fatal("missing phase")
				}
				h := a.pending[0]
				a.pending = nil
				if err := a.elementImpact(h, h.at, nil); err != nil {
					t.Fatal(err)
				}
			}
			advance()
			switch mode {
			case "leave":
				b.actor.party.Store(nil)
			case "regroup":
				join()
			case "replace", "dead owner replaced":
				b.pet.id++
				b.publishPeer()
			case "die":
				b.pet.dead = true
				b.publishPeer()
			}
			advance()
			if mode == "owner dies queued" {
				b.health = 0
				b.actor.here.Store(nil)
				b.publishPeer()
			}
			if mode == "after hit" {
				b.actor.party.Store(nil)
			}
			if mode == "replace queued" {
				b.pet.id++
			}
			if b.companion.boons[1229].id != 0 || a.companion.hp != 30 || a.mp != 21 {
				t.Fatal("delivery or cost")
			}
			if err := b.updateLife(a.ready); err != nil {
				t.Fatal(err)
			}
			if (mode == "owner dies queued" || mode == "dead owner") && (b.health != 0 || b.boosts[1229].id != 0 || b.liveServitor(b.pet.id, now)) {
				t.Fatal("owner revived, buffed or able to command summon")
			}
			want := mode == "dead owner" || mode == "owner dies queued" || mode == "party" || mode == "after hit" || mode == "owner far" || mode == "regroup"
			if mode == "owner far" && b.boosts[1229].id != 0 {
				t.Fatal("owner outside radius")
			}
			for _, s := range []*play{a, b} {
				h := s.companion.boons[1229]
				if (h.id == 1229) != (s == a || want) || s.companion.hp != 30 {
					t.Fatal("unexpected effect", s.actor.id, h)
				}
				if h.id == 0 {
					continue
				}
				if h.period != 666*time.Millisecond || !h.next.Equal(a.ready.Add(h.period)) {
					t.Fatal("timing", h)
				}
				s.expireServitor(h.next)
				s.expireServitor(h.next)
				if s.companion.hp != 37 {
					t.Fatal("duplicate or missing tick", s.companion.hp)
				}
			}
		})
	}
}

func TestLifeChantIndependentPetSlot(t *testing.T) {
	s := boonOwner(t, skillDefinition{})
	now := time.Now()
	w := lifeChantFixture()
	s.companion.hp = 10
	greater := (&attackSkill{id: 1219, rank: 1, hot: 9}).greaterEffect(now)
	s.companion.boons = map[int32]herbEffect{1219: greater}
	cast := func(at time.Time) {
		if _, err := s.deliverPartyPets(impact{spell: w, at: at, servitorID: s.pet.id}, 0); err != nil {
			t.Fatal(err)
		}
	}
	cast(now)
	s.expireServitor(now.Add(666 * time.Millisecond))
	cast(now)
	s.expireServitor(now.Add(666 * time.Millisecond))
	if s.companion.hp != 17 {
		t.Fatal("replayed tick")
	}
	w.rank, w.modifier.priority, w.modifier.factor = 2, 2, 15
	cast(now.Add(time.Second))
	w = lifeChantFixture()
	cast(now.Add(1500 * time.Millisecond))
	s.expireServitor(now.Add(1998 * time.Millisecond))
	if s.companion.hp != 43 || s.companion.boons[1229].level != 2 || len(s.companion.boons) != 2 {
		t.Fatal("priority or separate groups", s.companion.hp, s.companion.boons)
	}
	s.companion.hp = 0
	s.expireServitor(now.Add(3 * time.Second))
	if s.companion.hp != 0 {
		t.Fatal("healed dead summon")
	}
}

func TestLifeChantServitorResume(t *testing.T) {
	w := lifeChantFixture()
	d := skillDefinition{ID: 1229, DisplayLevel: 1, Attack: w}
	s := boonOwner(t, d)
	s.game.classes[50] = template{training: []skillLearn{{Def: d}}}
	s.pet.template.summon.ID, s.pet.template.summon.Rank = 25, 1
	now := time.Now()
	if ok, err := s.deliverPartyPets(impact{spell: w, at: now, servitorID: s.pet.id}, 0); err != nil || !ok {
		t.Fatal(err)
	}
	row := s.snapshotServitor(now.Add(6*time.Second), false)
	if row.Servitor == nil || len(row.Servitor.Effects) != 1 {
		t.Fatal("missing snapshot")
	}
	s.rememberServitor(row)
	s.companion.boons = nil
	later := now.Add(time.Minute)
	s.restoreServitorEffects(later)
	h := s.companion.boons[1229]
	if h.amount != 12 || !h.until.Equal(later.Add(9*time.Second)) || !h.next.Equal(later.Add(666*time.Millisecond)) {
		t.Fatal(h)
	}
}

func TestPartyPetForeignWorld(t *testing.T) {
	a, _ := peerPair(t)
	_, b := peerPair(t)
	b.pet = blessingPet()
	b.companion.hp = 30
	b.health = 0
	b.publishPeer()
	party := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(party)
	b.actor.party.Store(party)
	defer a.actor.party.Store(nil)
	defer b.actor.party.Store(nil)
	peer := knownPeer{actor: b.actor, view: b.actor.view.Load()}
	a.peers = map[int32]knownPeer{b.actor.id: peer}
	if a.partyPetOwner(peer) != nil {
		t.Fatal("foreign summon accepted through stale peer")
	}
}
