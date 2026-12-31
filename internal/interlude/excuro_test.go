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
			base.pDef = 2000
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
			neverSlot := func(k int32) int32 {
				if k == 10000 {
					t.Fatal("slot roll before eligibility")
				}
				return 0
			}
			n.curses = map[string]appliedCurse{"SILENCE_PHYSICAL": {until: now.Add(time.Second)}}
			if s.beginMonsterDot(n, now, neverSlot) != nil {
				t.Fatal("physical mute")
			}
			n.curses = nil
			n.magic = &monsterMagic{mp: 28}
			if s.beginMonsterDot(n, now, neverSlot) != nil {
				t.Fatal("MP equals cost")
			}
			n.magic = nil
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
				s.publishPeer()
				n.provoke(s.actor)
				before := s.health
				miss := func(k int32) int32 { return k - 1 }
				// First the monster misses. Neither the swing nor a missed impact wakes us.
				respond := func(when time.Time, draw func(int32) int32) {
					t.Helper()
					if err := s.respondWithRoll(n, when, draw); err != nil {
						t.Fatal(err)
					}
				}
				respond(at.Add(time.Second), miss)
				if n.victim != s.actor || n.amount != 0 {
					t.Fatal("expected miss", n.amount)
				}
				respond(n.hit, miss)
				if s.health != before || !s.controlled(n.hit, false) {
					t.Fatal("miss woke target")
				}
				respond(n.ready, roll)
				wake = n.hit
				damage := n.amount
				if n.victim != s.actor || damage <= 0 || !s.controlled(wake.Add(-1), false) {
					t.Fatal("expected pending hit", damage)
				}
				respond(wake, roll)
				if s.health != before-float64(damage) || s.health <= 0 || s.controlled(wake, false) {
					t.Fatal("waking hit", s.health, damage)
				}
			} else if !s.expireBoosts(wake) {
				t.Fatal("sleep did not expire")
			}
			s.writes = &pulseWrites{at: wake}
			if err := s.engageMob(n, wake); err != nil || s.auto == nil || s.target != n.id {
				t.Fatal(mode, "no resumed attack", err, s.target, s.health, s.controlled(wake, false), s.partyReady(wake))
			}
		})
	}
}

func checkFieldSlots(t *testing.T, data map[int32]*npcData) {
	s := qaMidHunter(t, qaPaths[3])
	s.health = 100
	for _, tc := range []struct {
		id, skill, dist, draw int32
		ok                    bool
	}{
		{20213, 4073, 30, -1, true}, // no matching named slot
		{20218, 4073, 30, 999, true}, {20218, 4073, 30, 1000, false},
		{20219, 4046, 30, 1999, true}, // LowHP is not HighHP in AttackableAI
		{20219, 4047, 30, -1, true},
		{20222, 4047, 30, -1, false}, // Type alone is insufficient
		{21035, 4072, 150, 999, true}, {21035, 4072, 151, 999, false},
	} {
		n := &npc{data: data[tc.id], hp: 100, maxHP: 100}
		if n.data == nil {
			t.Fatal(tc)
		}
		var w *attackSkill
		for _, list := range n.data.dotSkills {
			for _, spell := range list {
				if spell.id == tc.skill {
					w = spell
				}
			}
		}
		if w == nil {
			t.Fatal("missing", tc)
		}
		draws := 0
		ok := s.fieldControlAllowed(n, w, point{}, point{x: tc.dist}, func(k int32) int32 {
			if k != 10000 || tc.draw < 0 {
				t.Fatal("unexpected roll", tc, k)
			}
			draws++
			return tc.draw
		})
		if ok != tc.ok || (tc.draw >= 0 && draws != 1) {
			t.Fatal(tc, ok, draws)
		}
		if tc.id == 20222 && s.lionheartHelps(n, lionheartSkill(t, 1).Attack) {
			t.Fatal("blocked Torfe hold")
		}
	}
}
