package interlude

import (
	"math"
	"testing"
	"time"
)

func TestBattleRoarChoice(t *testing.T) {
	s := qaMidHunter(t, qaPaths[3])
	now := time.Now()
	d := battleRoarSkill(t, 1)
	tpl := template{class: 45, level: 28, pSpeed: 300, hp: 1000, mp: 100, skills: []skillDefinition{d}}
	s.health = 549
	check := func(want int32) {
		t.Helper()
		if got := s.qaSelfSkill(now, tpl); got != want {
			t.Fatal(got, want)
		}
	}
	s.mp = 37
	check(0)
	s.mp++
	check(121)
	s.health++
	check(0)
	s.health = 100
	tpl.level--
	check(0)
	tpl.level++
	tpl.class = 56
	check(0)
	tpl.class = 46
	s.skillReuse = map[int32]time.Time{121: now.Add(time.Second)}
	check(0)
	delete(s.skillReuse, 121)
	s.boosts = map[int32]herbEffect{1045: {group: "MAX_HP_UP", priority: 2, until: now.Add(time.Second)}}
	check(0)
	delete(s.boosts, 1045)
	check(121)
}
func TestBattleRoarImpact(t *testing.T) {
	for _, mode := range []string{"normal", "cap", "repeat", "stronger", "cancel", "lowMP", "silence"} {
		t.Run(mode, func(t *testing.T) {
			d := battleRoarSkill(t, 1)
			s := spellFixture(t, d, 1)
			now := time.Now()
			s.regen = now.Add(time.Hour)
			s.health = 100
			s.mp = 13
			hp := s.base().hp
			want := 100 + math.Trunc(hp)*.10
			switch mode {
			case "cap":
				s.health = hp - 1
				want = hp
			case "repeat":
				s.applyModifier(now, d.Attack.buff(now))
				s.health = hp * .93
				want = hp
			case "stronger":
				s.applyModifier(now, herbEffect{id: 1045, amount: 1.2, priority: 3, group: "MAX_HP_UP", until: now.Add(time.Hour)})
				want = 100 + math.Trunc(s.base().hp)*.1
			case "silence":
				s.boosts = map[int32]herbEffect{11: {group: "SILENCE_PHYSICAL", until: now.Add(time.Minute)}}
			}
			castShield(t, s, now)
			if mode == "silence" {
				if len(s.pending) != 0 || s.mp != 13 || !s.skillReuse[121].IsZero() {
					t.Fatal("mute")
				}
				return
			}
			if !s.keepsCastTarget() || s.mp != 13 || !s.skillReuse[121].After(now) {
				t.Fatal("launch")
			}
			at := s.ready
			tickShield(t, s, s.pending[0].at)
			if len(s.pending) != 1 || s.mp != 13 {
				t.Fatal("charge before impact")
			}
			if mode == "cancel" {
				if err := s.action(packet{0x37, 0, 0}, at.Add(-time.Millisecond)); err != nil || len(s.pending) != 0 || s.mp != 13 || s.health != 100 || !s.ready.IsZero() || !s.skillReuse[121].After(at) {
					t.Fatal("cancel", err)
				}
				return
			}
			if mode == "lowMP" {
				s.mp--
			}
			tickShield(t, s, at)
			b, ok := s.boosts[121]
			if mode == "lowMP" {
				if ok || s.health != 100 || s.mp != 12 {
					t.Fatal("free buff")
				}
				return
			}
			if s.mp != 0 || math.Abs(s.health-want) > 1e-6 || len(s.pending) != 0 {
				t.Fatal("impact", s.mp, s.health, want)
			}
			if mode == "stronger" {
				if ok || s.boosts[1045].priority != 3 {
					t.Fatal("overwritten")
				}
				return
			}
			if !ok || b.stat != "maxHp" || math.Abs(s.base().hp-hp*1.1) > 1e-6 || b.until.Before(at.Add(600*time.Second)) {
				t.Fatal("buff", s.base().hp, hp)
			}
			s.mp = 13
			castShield(t, s, at.Add(time.Millisecond))
			if len(s.pending) != 0 || s.mp != 13 {
				t.Fatal("reuse")
			}
			s.health = s.base().hp
			if !s.expireBoosts(b.until) || s.health != hp || s.base().hp != hp {
				t.Fatal("expiry", s.health, hp)
			}
		})
	}
}
