package interlude

import (
	"testing"
	"time"
)

func checkCorpseLessons(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	for class, sp := range map[int32][]int32{11: {11000, 18000}, 39: {11000, 18000}, 13: {11000, 18000, 32000, 35000, 55000}, 40: {11000, 18000, 28000, 37000, 57000}, 26: nil} {
		cls := p.classes[class]
		seen := map[int32]bool{}
		for _, v := range s.lessons(cls, nil) {
			if v.ID != 1151 || v.Required > 50 {
				continue
			}
			r := v.Level - 1
			if r < 0 || int(r) >= len(sp) || seen[r] || v.Cost != sp[r] || v.Required != [...]int32{30, 35, 40, 44, 48}[r] || v.Def.Attack.power != [...]int32{260, 299, 347, 384, 426}[r] {
				t.Fatal(class, v.Level)
			}
			seen[r] = true
			cls.training = []skillLearn{v}
			offer := func(level, known int32) bool {
				cls.level = level
				return len(s.lessons(cls, map[int32]int32{1151: known})) == 1
			}
			if !offer(v.Required, r) || offer(v.Required-1, r) || offer(v.Required, r+1) || r > 0 && offer(v.Required, r-1) {
				t.Fatal("rank", class, r)
			}
			if r == 0 {
				cls.training[0].Books = nil
				if offer(v.Required, r) {
					t.Fatal("book", class)
				}
			}
		}
		if len(seen) != len(sp) {
			t.Fatal(class, seen)
		}
	}
}
func TestCorpseLifeDrain(t *testing.T) {
	for _, mode := range []string{"normal", "cap", "consumed", "respawn", "busy", "range"} {
		w := &attackSkill{id: 1151, rank: 1, initial: 3, cost: 11, hit: 1500, reuse: 20000, power: 260, reach: 400, escape: 900}
		s := spellFixture(t, skillDefinition{ID: 1151, DisplayLevel: 1, DisplayID: 1151, MagicKind: "1", Attack: w}, 1)
		now := time.Now()
		n := s.visible[29]
		castShield(t, s, now)
		if len(s.pending) != 0 || s.mp != 500 {
			t.Fatal("live target")
		}
		n.hp, n.revive = 0, now.Add(time.Minute)
		s.mp = 13
		castShield(t, s, now)
		if len(s.pending) != 0 || s.mp != 13 {
			t.Fatal("short MP")
		}
		s.mp = 14
		if mode == "cap" {
			s.health = 4990
		}
		castShield(t, s, now)
		castShield(t, s, now)
		if len(s.pending) != 1 || s.mp != 11 {
			t.Fatal("start", s.mp)
		}
		for step := range 2 {
			if len(s.pending) != 1 {
				t.Fatal("cancelled", mode)
			}
			h := s.pending[0]
			s.pending = nil
			if step == 1 {
				switch mode {
				case "consumed":
					if !s.summonBody(n, h.at, 400, true) {
						t.Fatal("competitor")
					}
				case "busy":
					n.spoil = &spoilClaim{busy: true}
				case "respawn":
					n.revive = n.revive.Add(time.Second)
				case "range":
					s.selected.PosX += 1100
				}
			}
			if err := h.support(h.at); err != nil {
				t.Fatal(err)
			}
		}
		if mode == "normal" || mode == "cap" {
			if !n.consumedBody || s.mp != 0 || mode == "normal" && s.health != 360 || mode == "cap" && s.health != 5000 || s.summonBody(n, s.ready, 400, true) {
				t.Fatal(mode, s.health, s.mp)
			}
		} else if s.mp != 11 || s.health != 100 || n.consumedBody != (mode == "consumed") {
			t.Fatal(mode, s.mp, s.health)
		}
	}
}
