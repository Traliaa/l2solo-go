package interlude

import (
	"testing"
	"time"
)

// Original NPC/skill XML, isolated QA session on flat geodata. No live map or DB.
func checkExcuro(t *testing.T, data *npcData) {
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"hit", "expiry", "immune", "resist", "escape", "shortMP"} {
		t.Run(mode, func(t *testing.T) {
			s, n := responseFighter(t, geo, point{spawnX + 32, spawnY, spawnZ})
			n.data = data
			s.qaPilot = true
			s.selected.PosX = spawnX
			base := s.game.classes[0]
			base.mDef = 350
			s.game.classes[0] = base
			now := time.Now()
			roll := func(k int32) int32 {
				if k == 10000 {
					return 1999
				}
				return 0
			}
			reject := func(k int32) int32 {
				if k == 10000 {
					return 2000
				}
				return 0
			}
			if s.beginMonsterDot(n, now, reject) != nil || n.magic != nil {
				t.Fatal("failed slot spent MP or triggered cooldown")
			}
			if mode == "shortMP" {
				n.magic = &monsterMagic{mp: 34}
				if s.beginMonsterDot(n, now, roll) != nil || n.magic.mp != 34 || len(n.magic.cooldowns) != 0 {
					t.Fatal("short MP")
				}
				return
			}
			if s.beginMonsterDot(n, now, roll) == nil {
				t.Fatal("no sleep")
			}
			m := n.magic
			capacity := data.maxMonsterMP(s.game.mods)
			if m.spell.id != 4046 || m.spell.rank != 4 || m.mp != capacity-7 || m.cast != 2500*time.Millisecond || !m.cooldowns[4046].Equal(now.Add(8*time.Second)) {
				t.Fatal("launch", m.mp, m.cast, m.spell.id)
			}
			at := n.ready
			if mode == "escape" {
				s.selected.PosX += 1300
			}
			if len(s.finishMonsterDot(n, at.Add(-400*time.Millisecond), roll, nil)) == 0 {
				t.Fatal("no launch packet")
			}
			if mode == "escape" {
				if m.target != nil || m.mp != capacity-7 || s.controlled(at, false) {
					t.Fatal("escape")
				}
				return
			}
			if err := s.engageMob(n, at.Add(-100*time.Millisecond)); err != nil || s.auto == nil {
				t.Fatal("initial engagement", err)
			}
			if mode == "immune" {
				s.boosts = map[int32]herbEffect{442: {id: 442, until: at.Add(time.Second)}}
			}
			if mode == "resist" {
				roll = func(k int32) int32 { return k - 1 }
			}
			s.finishMonsterDot(n, at, roll, nil)
			if m.mp != capacity-35 || m.target != nil || s.beginMonsterDot(n, at, roll) != nil {
				t.Fatal("impact cost or reuse", m.mp)
			}
			if mode == "immune" || mode == "resist" {
				if s.controlled(at, false) || s.auto == nil {
					t.Fatal("rejected sleep interrupted attack")
				}
				return
			}
			wake := at.Add(30 * time.Second)
			if !s.controlled(at, false) || !s.controlled(wake.Add(-1), true) || s.controlled(wake, false) || s.auto != nil || len(s.pending) != 0 {
				t.Fatal("sleep did not interrupt for 30 seconds", s.boosts)
			}
			if err := s.engageMob(n, at.Add(time.Second)); err != nil || s.auto != nil || len(s.pending) != 0 {
				t.Fatal("attacked while asleep", err)
			}
			if mode == "hit" {
				wake = at.Add(2 * time.Second)
				before := s.health
				s.damageFrom(n, 1, wake, roll)
				if s.health != before-1 || s.controlled(wake, false) {
					t.Fatal("waking hit", s.health)
				}
			}
			if err := s.engageMob(n, wake); err != nil || s.auto == nil || s.target != n.id {
				t.Fatal("no resumed attack", err)
			}
		})
	}
}
