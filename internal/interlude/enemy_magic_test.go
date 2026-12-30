package interlude

import (
	"bytes"
	"testing"
	"time"
)

func checkEnemyLessons(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	for _, class := range []int32{14, 28, 41, 16, 17, 30, 43} {
		cls := p.classes[class]
		seen := map[[2]int32]bool{}
		for _, v := range s.lessons(cls, nil) {
			if !enemyMagic(v.ID) {
				continue
			}
			k := [2]int32{v.ID, v.Level}
			w := v.Def.Attack
			if seen[k] || w == nil || v.Level < 1 || v.Level > 10 || w.rank != v.Level || w.cost <= 0 || w.initial <= 0 || !combatBook(v) || w.hate <= 0 {
				t.Fatal(class, k)
			}
			seen[k] = true
			if v.ID == 1398 {
				if w.power <= 0 || w.consumeID != 0 {
					t.Fatal(k)
				}
			} else if w.consumeID != 3031 || w.consumeCount != [...]int32{3, 3, 3, 3, 4, 4, 4, 5, 5, 5}[w.rank-1] {
				t.Fatal(k, w.consumeCount)
			}
			cls.training = []skillLearn{v}
			offered := func(level, known int32) bool {
				cls.level = level
				return len(s.lessons(cls, map[int32]int32{v.ID: known})) == 1
			}
			if !offered(v.Required, v.Level-1) || offered(v.Required-1, v.Level-1) || offered(v.Required, v.Level) || v.Level > 1 && offered(v.Required, v.Level-2) {
				t.Fatal(class, k)
			}
			if v.Level == 1 {
				cls.training[0].Books = nil
				if offered(v.Required, 0) {
					t.Fatal("book", k)
				}
			}
		}
		for rank := int32(1); rank <= 10; rank++ {
			summoner := class == 14 || class == 28 || class == 41
			for _, id := range []int32{1380, 1395, 1398} {
				if seen[[2]int32{id, rank}] != (summoner == (id == 1380)) {
					t.Fatal(class, id, rank)
				}
			}
		}
	}
}

func enemyPair(t *testing.T, w *attackSkill) (*play, *play) {
	t.Helper()
	a, b := shieldPair(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, MagicKind: "1", Attack: w}, 32)
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	b.pet = blessingPet()
	b.pet.pos = position(b.selected)
	b.pet.template.stats["org_mdefend"] = 100
	b.companion.hp = 50
	b.companion.expires = time.Now().Add(time.Hour)
	if a.syncMatch() != nil || b.syncMatch() != nil {
		t.Fatal("match")
	}
	syncPlayers(t, a, b, a)
	clickPlayer(t, a, b.pet.id)
	if a.target != b.pet.id {
		t.Fatal("selection")
	}
	return a, b
}
func TestEnemyMagicOwner(t *testing.T) {
	now := time.Now()
	w := &attackSkill{id: 1395, rank: 1, activation: 33, magicLevel: 68, consumeID: 3031, consumeCount: 3, initial: 10, cost: 42, reach: 600, escape: 900, hit: 4000, reuse: 32000}
	a, b := enemyPair(t, w)
	castShield(t, a, now)
	if len(a.pending) != 0 || a.mp != 80 {
		t.Fatal("missing crystals")
	}
	h := enemyHit{spell: w, pet: b.pet.id, at: now, magic: 100, shot: 1}
	if h.chance(77, 0, 1) != 33 || h.chance(78, 0, 1) != 0 {
		t.Fatal("erase level gate")
	}
	if err := b.receiveEnemy(h, now, .33); err != nil || b.pet.id == 0 {
		t.Fatal("resisted", err)
	}
	b.pet.id++
	if err := b.receiveEnemy(h, now, 0); err != nil || b.pet.id == 0 {
		t.Fatal("replacement", err)
	}
	b.pet.id--
	h.spell = &attackSkill{id: 1380, rank: 1, magicLevel: 76, activation: 50, levelBonus: 2}
	if err := b.receiveEnemy(h, now, 0); err != nil || !b.betrayed(now) {
		t.Fatal("betray", err)
	}
	b.companion.betrayal.hit = now
	b.companion.betrayal.damage = 5
	b.matchCP = 0
	if err := b.betrayTick(now); err != nil || b.health != 95 || a.health != 100 {
		t.Fatal(err, b.health, a.health)
	}
	if b.betrayed(now.Add(10 * time.Second)) {
		t.Fatal("duration")
	}
	h.spell = w
	if err := b.receiveEnemy(h, now, 0); err != nil || b.pet.id != 0 {
		t.Fatal("erase", err)
	}
}
func TestManaBurnMatch(t *testing.T) {
	now := time.Now()
	w := &attackSkill{id: 1398, rank: 1, power: 117, initial: 15, cost: 62, magicLevel: 56, reach: 900, escape: 1250, hit: 4000, reuse: 32000}
	for _, replace := range []bool{false, true} {
		a, b := enemyPair(t, w)
		a.mp = 76
		castShield(t, a, now)
		if len(a.pending) != 0 || a.mp != 76 {
			t.Fatal("insufficient mana")
		}
		a.mp = 80
		castShield(t, a, now)
		castShield(t, a, now)
		if len(a.pending) != 1 || a.mp != 65 {
			t.Fatal("duplicate cast", a.mp)
		}
		for step := range 2 {
			if len(a.pending) != 1 {
				t.Fatal("missing stage", step)
			}
			h := a.pending[0]
			a.pending = nil
			if step == 1 && replace {
				b.pet.id++
				b.publishPeer()
			}
			if err := h.support(h.at); err != nil {
				t.Fatal(err)
			}
		}
		if replace {
			if a.mp != 65 || len(b.seat.hits) != 0 {
				t.Fatal("stale target")
			}
		} else if a.mp != 3 || len(b.seat.hits) != 1 {
			t.Fatal("cost", a.mp)
		}
	}
	h := enemyHit{spell: w, magic: 100, shot: 1}
	if h.drain(56, 970, 100, shieldResult{}, func(int) int { return 0 }) != 117 || h.drain(56, 970, 100, shieldResult{perfect: true}, func(int) int { return 0 }) != 1 || magicAffected(50, 100, 0) {
		t.Fatal("mana damage")
	}
}

func TestEnemyMagicVisual(t *testing.T) {
	for _, mode := range []string{"pet", "player", "cancel", "replace", "unknown"} {
		t.Run(mode, func(t *testing.T) {
			w := &attackSkill{id: 1398, rank: 1, power: 117, initial: 15, cost: 62, magicLevel: 56, reach: 900, escape: 1250, hit: 4000, reuse: 32000}
			a, b := enemyPair(t, w)
			observer := &play{inside: true, game: a.game, selected: &character{ObjectID: 3, Name: "Three", PosX: a.selected.PosX, PosY: a.selected.PosY}, stream: &stream{Conn: &packetSink{}}}
			observer.enter()
			t.Cleanup(observer.leave)
			syncPlayers(t, observer, a, b, observer)
			if mode == "player" {
				clickPlayer(t, a, b.actor.id)
			}
			if mode == "unknown" {
				delete(observer.peers, b.actor.id)
			}
			for _, s := range []*play{a, b, observer} {
				s.watchAnimations()
				s.Conn.(*packetSink).buf.Reset()
			}
			now := time.Now()
			castShield(t, a, now)
			own := peerPackets(t, a, 0x48, 0x76, 0x6d, 14)
			if !matchingLaunch(own[0], own[1]) || int32(le.Uint32(own[1][17:])) != a.target || len(b.seat.hits) != 0 || a.mp != 65 {
				t.Fatal("cast start")
			}
			if mode == "replace" {
				b.pet.id++
				b.publishPeer()
			}
			for _, s := range []*play{b, observer} {
				if err := s.flushAnimations(); err != nil {
					t.Fatal(err)
				}
				if mode == "replace" || mode == "unknown" && s == observer {
					peerPackets(t, s)
					continue
				}
				got := peerPackets(t, s, 0x48, 0x76)
				if !bytes.Equal(own[0], got[0]) || !bytes.Equal(own[1], got[1]) {
					t.Fatal("different visual")
				}
			}
			if mode == "cancel" {
				if err := a.action(packet{0x37, 0, 0}, now.Add(time.Millisecond)); err != nil {
					t.Fatal(err)
				}
			} else {
				for step := 0; step < 2 && len(a.pending) > 0; step++ {
					h := a.pending[0]
					a.pending = nil
					if err := h.support(h.at); err != nil {
						t.Fatal(err)
					}
				}
			}
			cancelled := mode == "cancel" || mode == "replace"
			for _, s := range []*play{b, observer} {
				if err := s.flushAnimations(); err != nil {
					t.Fatal(err)
				}
				if cancelled {
					peerPackets(t, s, 0x49)
				} else {
					peerPackets(t, s)
				}
			}
			if len(a.pending) != 0 {
				t.Fatal("unfinished cast")
			}
			if cancelled {
				if a.mp != 65 || len(b.seat.hits) != 0 {
					t.Fatal("cancelled impact")
				}
			} else {
				if a.mp != 3 || len(b.seat.hits) != 1 {
					t.Fatal("impact")
				}
				h := <-b.seat.hits
				if h.enemy == nil || len(h.animation) != 0 {
					t.Fatal("late visual")
				}
				peerPackets(t, a, 14)
			}
		})
	}
}

func TestEnemyMagicRejectsNeutralOwner(t *testing.T) {
	for _, id := range []int32{1380, 1395} {
		w := &attackSkill{id: id, rank: 1, initial: 10, cost: 42, reach: 600, escape: 900, hit: 4000, reuse: 32000}
		a, b := enemyPair(t, w)
		a.game.mu.Lock()
		a.game.endMatchLocked(a.actor, a.seat)
		a.game.mu.Unlock()
		// Both sessions still hold their old local seats and peer views.
		castShield(t, a, time.Now())
		if len(a.pending) != 0 || a.mp != 80 || len(b.seat.hits) != 0 || !a.skillReuse[id].IsZero() {
			t.Fatal("stale authorization", id)
		}
	}
}
