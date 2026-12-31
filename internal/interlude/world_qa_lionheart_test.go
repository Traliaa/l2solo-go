package interlude

import (
	"testing"
	"time"
)

func TestLionheartCast(t *testing.T) {
	for _, mode := range []string{"normal", "cancel", "stun", "root", "mute", "lowMP", "dead"} {
		t.Run(mode, func(t *testing.T) {
			s := spellFixture(t, lionheartSkill(t, 1), 1)
			now := time.Now()
			s.regen = now.Add(time.Hour)
			s.mp = 16
			if mode == "mute" {
				s.boosts = map[int32]herbEffect{11: {group: "SILENCE_PHYSICAL", until: now.Add(time.Minute)}}
			}
			castShield(t, s, now)
			if mode == "mute" {
				if len(s.pending) > 0 || s.mp != 16 || !s.skillReuse[287].IsZero() {
					t.Fatal("mute")
				}
				return
			}
			at := s.ready
			reuse := s.skillReuse[287]
			if !s.keepsCastTarget() || s.mp != 16 || !reuse.After(at) {
				t.Fatal("launch")
			}
			tickShield(t, s, s.pending[0].at)
			switch mode {
			case "cancel":
				if err := s.action(packet{0x37, 0, 0}, at.Add(-time.Millisecond)); err != nil {
					t.Fatal(err)
				}
			case "stun":
				s.controlPackets("STUN")
			case "root":
				s.controlPackets("ROOT_MAGICALLY")
			case "lowMP":
				s.mp--
			case "dead":
				s.health = 0
			}
			if mode == "cancel" || mode == "stun" {
				if len(s.pending) != 0 || s.mp != 16 || !s.ready.IsZero() || !s.skillReuse[287].Equal(reuse) || s.boosts[287].id != 0 {
					t.Fatal("interrupt")
				}
				return
			}
			tickShield(t, s, at)
			b, ok := s.boosts[287]
			if mode == "lowMP" || mode == "dead" {
				if ok || s.mp == 0 {
					t.Fatal("aborted impact")
				}
				return
			}
			if !ok || s.mp != 0 || b.until.Before(at.Add(time.Minute)) {
				t.Fatal("impact", s.mp)
			}
			stats, _, _ := s.attributes()
			if stats.professionResistance("SHOCK") >= 1 || stats.traits.cancel != -60 {
				t.Fatal("missing defence")
			}
			s.mp = 16
			castShield(t, s, at.Add(time.Millisecond))
			if len(s.pending) > 0 || s.mp != 16 {
				t.Fatal("reuse")
			}
			s.expireBoosts(b.until)
			stats, _, _ = s.attributes()
			if stats.professionResistance("SHOCK") != 1 || stats.traits.cancel != 0 {
				t.Fatal("expiry")
			}
		})
	}
}
func TestQALionheartThreat(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("L2SOLO_BARTZ_COMBAT", mode)
			s := qaMidHunter(t, qaPaths[3])
			s.game.geo = &region{}
			tpl := s.game.classes[45]
			tpl.pSpeed = 300
			tpl.con = 30
			s.game.classes[45] = tpl
			s.selected.Xp = 3600
			s.health = 100
			s.mp = 41
			s.learned = []skillDefinition{lionheartSkill(t, 1)}
			n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 38, ID: 25084}, hp: 100, maxHP: 100}
			n.data.Reward.XP = 10
			s.target = n.id
			s.visible = map[int32]*npc{n.id: n}
			now := time.Now()
			check := func(want int32) {
				t.Helper()
				if got := s.qaOrcSpirit(now, n, s.base()); got != want {
					t.Fatal(got, want)
				}
			}
			check(0)
			w := &attackSkill{id: 4727, trait: "SHOCK", activation: 80, element: -1, curse: &npcCurse{group: "STUN"}}
			n.data.dotSkills[0] = []*attackSkill{w}
			check(0)          // Both chances hit the CT0 ceiling.
			w.activation = 20 // Controlled probability below the ceiling.
			check(287)
			w.trait = "POISON"
			check(0)
			w.trait = "SHOCK"
			s.mp--
			check(0)
			s.mp++
			s.boosts = map[int32]herbEffect{287: s.learned[0].Attack.buff(now)}
			check(0)
			delete(s.boosts, 287)
			n.hp = 0
			check(0)
			n.hp = 100
			s.skillReuse = map[int32]time.Time{287: now.Add(time.Minute)}
			check(0)
			delete(s.skillReuse, 287)
			if busy, err := s.attackWithSkill(now, n); err != nil || !busy || len(s.pending) != 1 || s.pending[0].spell == nil || s.pending[0].spell.id != 287 {
				t.Fatal("cast", busy, err)
			}
		})
	}
}
