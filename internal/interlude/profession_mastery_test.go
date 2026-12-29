package interlude

import (
	"math"
	"testing"
	"time"
)

type masteryLesson struct {
	skill, level int32
	prices       map[int32]int32
}

var masteryLessons = []masteryLesson{
	{426, 77, map[int32]int32{88: 12250000, 89: 12250000, 90: 13000000, 91: 13000000, 92: 14670000, 93: 14670000, 99: 13000000, 100: 14670000, 101: 14670000, 102: 14670000, 106: 13000000, 107: 14670000, 108: 14670000, 109: 14670000, 113: 13000000, 114: 13000000}},
	{330, 77, map[int32]int32{88: 12250000, 89: 12250000, 92: 14670000, 93: 14670000, 101: 14670000, 102: 14670000, 108: 14670000, 109: 14670000, 113: 13000000, 114: 13000000}},
	{331, 77, map[int32]int32{94: 18000000, 95: 11000000, 96: 12500000, 97: 11000000, 98: 11000000, 103: 14670000, 104: 14670000, 105: 11000000, 110: 13000000, 111: 12500000, 112: 13000000, 115: 11000000, 116: 14670000}},
	{334, 78, map[int32]int32{92: 32000000, 93: 16000000, 101: 16000000, 102: 21340000, 108: 16000000, 109: 21340000}},
	{440, 78, map[int32]int32{88: 16000000, 89: 12800000, 113: 16000000}},
}

func buyMasteryLessons(t *testing.T, s *play, levels []int64) int32 {
	t.Helper()
	var spent int32
	for _, lesson := range masteryLessons {
		price := lesson.prices[s.selected.ClassID]
		xp := s.selected.Xp
		for _, delta := range []int32{-1, 0} {
			s.selected.Xp = levels[lesson.level+delta]
			offered := 0
			for _, v := range s.available() {
				if v.ID != lesson.skill {
					continue
				}
				offered++
				if v.Required != lesson.level || v.Level != 1 || len(v.Books) != 0 || v.Cost != price {
					t.Fatal("lesson", lesson.skill, v.Required, v.Cost, price)
				}
			}
			if (price != 0 && delta == 0) != (offered == 1) || offered > 1 {
				t.Fatal("offer", s.selected.ClassID, lesson.skill, delta, offered)
			}
		}
		s.selected.Xp = xp
		if price == 0 {
			continue
		}
		before := s.selected.Sp
		for range 2 {
			if err := s.process(s.ctx, packet{0x6c}.ints(lesson.skill, 1, 0)); err != nil {
				t.Fatal(err)
			}
		}
		if before-s.selected.Sp != price {
			t.Fatal("mastery SP", lesson.skill, before, s.selected.Sp)
		}
		spent += price
	}
	return spent
}
func checkMasteryLessons(t *testing.T, s *play) {
	t.Helper()
	for _, l := range masteryLessons {
		if l.prices[s.selected.ClassID] == 0 {
			continue
		}
		found := 0
		for _, d := range s.learned {
			if d.ID != l.skill {
				continue
			}
			found++
			switch d.ID {
			case 426:
				checkForce(t, d)
				if s.selected.ClassID == 88 {
					checkMixedForce(t, s.game.classes[94].training, d)
				}
			case 330, 331:
				v, _, _ := s.attributes()
				if v.masteryChance() != 0 || v.pass.masterySelector != 2 || v.pass.masteryMultiplier != 1 {
					t.Fatal("selector", v.pass)
				}
			case 334:
				checkFocusMastery(t, s)
			case 440:
				checkBraveheart(t, d)
			}
		}
		if found != 1 {
			t.Fatal("lost mastery after login", l.skill, found)
		}
	}
}
func checkFocusMastery(t *testing.T, s *play) {
	t.Helper()
	now := time.Now()
	toggle := func() {
		if err := s.action(packet{0x2f}.ints(334, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
	}
	s.setMana(35)
	toggle()
	if len(s.stances) != 0 || s.mp != 35 {
		t.Fatal("MP gate")
	}
	s.setMana(500)
	toggle()
	v, _, _ := s.attributes()
	if v.masteryChance() != 0 || v.pass.masterySelector != 2 || v.pass.masteryMultiplier != 11 || s.mp != 464 || len(s.stances) != 1 {
		t.Fatal("focus", v.pass, s.mp)
	}
	next := now.Add(3330 * time.Millisecond)
	s.tickStances(next.Add(-time.Millisecond), v.level)
	if s.mp != 464 {
		t.Fatal("early tick")
	}
	s.tickStances(next, v.level)
	want := 464 - float64(float32(3.33))*float64(v.level-1)/7.5
	if math.Abs(float64(s.mp)+s.mpPart-want) > 1e-5 {
		t.Fatal("upkeep", s.mp, want)
	}
	toggle()
	if len(s.stances) != 0 {
		t.Fatal("toggle off")
	}
	s.setMana(36)
	toggle()
	lost, _ := s.tickStances(next, v.level)
	v, _, _ = s.attributes()
	if lost != 1 || s.mp != 0 || len(s.stances) != 0 || v.pass.masterySelector != 2 || v.pass.masteryMultiplier != 1 {
		t.Fatal("MP exhaustion")
	}
}
func checkBraveheart(t *testing.T, d skillDefinition) {
	t.Helper()
	a, b := shieldPair(t, d, 32)
	cls := a.game.classes[0]
	cls.cp = 2500
	a.game.classes[0] = cls
	a.publishPeer()
	b.publishPeer()
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if err = a.syncMatch(); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	a.matchCP = 400
	a.mp = 56
	castShield(t, a, now)
	if len(a.pending) > 0 || a.mp != 56 {
		t.Fatal("Braveheart MP gate")
	}
	a.mp = 500
	castShield(t, a, now)
	if a.matchCP != 400 || d.Attack.reuse != 120000 || d.Attack.hit != 1500 {
		t.Fatal("early CP")
	}
	for range 2 {
		if len(a.pending) != 1 {
			t.Fatal("cast missing")
		}
		h := a.pending[0]
		a.pending = nil
		if err = h.support(h.at); err != nil {
			t.Fatal(err)
		}
	}
	if a.mp != 443 || a.matchCP != 1400 || a.actor.view.Load().currentCP != 1400 || len(a.boosts) != 0 {
		t.Fatal("CP recovery", a.mp, a.matchCP)
	}
	castShield(t, a, a.ready)
	if len(a.pending) != 0 || a.matchCP != 1400 {
		t.Fatal("CP reuse")
	}
	if a.restoreMatchCP(1000) != 1000 || a.restoreMatchCP(1000) != 100 || a.restoreMatchCP(1000) != 0 {
		t.Fatal("CP cap")
	}
	a.boosts = map[int32]herbEffect{1326: {id: 1326, until: now.Add(time.Minute)}}
	if a.restoreMatchCP(1000) != 0 || a.matchCP != 2500 {
		t.Fatal("over cap")
	}
	a.matchCP = 1150
	if a.restoreMatchCP(1000) != 50 {
		t.Fatal("siege cap", a.matchCP)
	}
	now = a.skillReuse[440].Add(time.Millisecond)
	castShield(t, a, now)
	if len(a.pending) != 1 {
		t.Fatal("missing second cast")
	}
	stop()
	if a.restoreMatchCP(1000) != 0 {
		t.Fatal("ended match")
	}
	again, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer again()
	if err = a.syncMatch(); err != nil {
		t.Fatal(err)
	}
	a.matchCP = 10
	for len(a.pending) > 0 {
		h := a.pending[0]
		a.pending = a.pending[1:]
		if err = h.support(h.at); err != nil {
			t.Fatal(err)
		}
	}
	if a.matchCP != 10 {
		t.Fatal("stale CP heal in rematch")
	}
	again()
	if a.restoreMatchCP(1000) != 0 {
		t.Fatal("ended match")
	}
}

func TestSkillMasterySelector(t *testing.T) {
	v := template{mods: &statMods{}, str: 40, intel: 25}
	v.mods.str[40] = 1.25
	v.mods.intel[25] = .75
	for _, tc := range []struct {
		selector int32
		want     float64
	}{{0, 0}, {1, 1.25}, {2, 0}, {4, .75}} {
		v.pass.masterySelector = tc.selector
		for _, m := range []float64{1, 11} {
			v.pass.masteryMultiplier = m
			if v.masteryChance() != tc.want*m {
				t.Fatal(tc, m)
			}
		}
	}
}
