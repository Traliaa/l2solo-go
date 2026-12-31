package interlude

import (
	"testing"
	"time"
)

func TestQARageChoice(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_COMBAT", mode)
			s := qaMidHunter(t, qaPaths[3])
			s.game.geo = &region{}
			tpl := s.game.classes[45]
			tpl.pSpeed = 300
			s.game.classes[45] = tpl
			s.selected.Xp = 2400
			s.learned = []skillDefinition{rageSkill(t, 1)}
			s.health, s.mp = 100, 36
			n := &npc{id: 71, data: &npcData{Type: "Monster", ID: 20190, Level: 24}, hp: 100, maxHP: 100}
			n.data.Reward.XP = 10
			s.visible = map[int32]*npc{n.id: n}
			s.target = n.id
			now := time.Now()
			check := func(want bool) {
				t.Helper()
				if got := s.qaOrcSpirit(now, n, s.base()) == 94; got != want {
					t.Fatal(got, want)
				}
			}
			check(false)
			equip := func(kind string) {
				equipTestWeapon(s, itemDef{weaponType: kind, stats: map[string]int32{"pAtk": 50, "pAtkSpd": 300}})
			}
			equip("DUAL")
			check(false)
			equip("BLUNT")
			check(true)
			s.mp--
			check(false)
			s.mp++
			s.health = 45
			check(false)
			s.health = 100
			s.selected.Xp--
			check(false)
			s.selected.Xp++
			n.hp = 0
			check(false)
			n.hp = 100
			delete(s.visible, n.id)
			check(false)
			s.visible[n.id] = n
			s.boosts = map[int32]herbEffect{78: {id: 78, group: "PA_UP_SPECIAL", priority: 1, until: now.Add(time.Minute)}}
			check(false)
			delete(s.boosts, 78)
			if busy, err := s.attackWithSkill(now, n); err != nil || !busy || len(s.pending) != 1 || (s.pending[0].spell == nil || s.pending[0].spell.id != 94) || s.target != n.id {
				t.Fatal("attack", busy, err)
			}
		})
	}
}

func TestRageCast(t *testing.T) {
	for _, mode := range []string{"normal", "cancel", "mute", "lowMP", "stronger", "equal"} {
		t.Run(mode, func(t *testing.T) {
			s := spellFixture(t, rageSkill(t, 1), 1)
			now := time.Now()
			s.regen = now.Add(time.Hour)
			s.mp = 11
			if mode == "mute" {
				s.boosts = map[int32]herbEffect{11: {group: "SILENCE_PHYSICAL", until: now.Add(time.Minute)}}
			}
			if mode == "stronger" || mode == "equal" {
				p := int32(1)
				if mode == "stronger" {
					p++
				}
				s.applyModifier(now, herbEffect{id: 78, group: "PA_UP_SPECIAL", priority: p, amount: 1.5, until: now.Add(time.Minute)})
			}
			castShield(t, s, now)
			if mode == "mute" {
				if len(s.pending) > 0 || s.mp != 11 || !s.skillReuse[94].IsZero() {
					t.Fatal("mute")
				}
				return
			}
			if !s.keepsCastTarget() || s.mp != 11 || !s.skillReuse[94].After(now) {
				t.Fatal("launch")
			}
			at := s.ready
			tickShield(t, s, s.pending[0].at)
			if mode == "cancel" {
				if err := s.action(packet{0x37, 0, 0}, at.Add(-time.Millisecond)); err != nil || len(s.pending) != 0 || s.mp != 11 || !s.ready.IsZero() || !s.skillReuse[94].After(at) {
					t.Fatal("cancel", err)
				}
				return
			}
			if mode == "lowMP" {
				s.mp--
			}
			tickShield(t, s, at)
			b, ok := s.boosts[94]
			if mode == "lowMP" {
				if ok || s.mp != 10 {
					t.Fatal("free buff")
				}
				return
			}
			if s.mp != 0 {
				t.Fatal("cost", s.mp)
			}
			if mode == "stronger" {
				if ok || s.boosts[78].priority != 2 {
					t.Fatal("overwritten")
				}
				return
			}
			if !ok || b.spirit == nil || b.until.Before(at.Add(90*time.Second)) || s.boosts[78].id != 0 {
				t.Fatal("buff")
			}
			s.mp = 11
			castShield(t, s, at.Add(time.Millisecond))
			if len(s.pending) != 0 || s.mp != 11 {
				t.Fatal("reuse")
			}
			if !s.expireBoosts(b.until) || s.boosts[94].id != 0 {
				t.Fatal("expiry")
			}
		})
	}
}
