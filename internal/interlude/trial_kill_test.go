package interlude

import (
	"fmt"
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

func trialHunter(t *testing.T, path int, quest int, mob int32) (*play, *npc) {
	t.Helper()
	s := qaMidHunter(t, qaPaths[path])
	s.selected.Xp = 3500
	s.career = &career{objects: map[*npc]int{}, flags: map[*npc]int{}, worlds: map[int]map[string]any{}}
	s.game.careers = &careerPack{rules: map[int]*pr.Rules{quest: {AddKillId: []int{int(mob)}}}}
	s.journal[quest] = 1
	return s, &npc{id: 100, data: &npcData{ID: mob}, maxHP: 100}
}

func TestTrialKillDelay(t *testing.T) {
	now := time.Unix(100, 0)
	for i, path := range qaPaths {
		for _, tc := range [5][3][2]int{
			{{212, 20200}, {217, 20013}, {226, 27123}},
			{{212, 20200}, {218, 27077}, {226, 27123}},
			{{212, 20200}, {219, 20144}, {229, 20557}},
			{{211, 27110}, {220, 20192}, {223, 20145}},
			{{216, 20154}, {221, 20233}, {231, 20225}},
		}[i] {
			q, mob := tc[0], int32(tc[1])
			t.Run(fmt.Sprintf("%s/%d", path.name, q), func(t *testing.T) {
				s, n := trialHunter(t, i, q, mob)
				if q == 212 {
					s.journal[q] = 5
				}
				hit := func(at time.Time) {
					if i == 4 {
						s.queueTrialKill(n, q, at, 0, 0, true)
					} else if err := s.careerHit(n, at, 75, true, 17); err != nil {
						t.Fatal(err)
					}
				}
				hit(now)
				s.health = 0
				s.actor.publishAward(storage.AwardInterludeRow{Xp: 3600})
				hit(now.Add(time.Millisecond))
				if err := s.trialKillTick(now.Add(2499 * time.Millisecond)); err != nil || len(s.trialKills) != 1 {
					t.Fatal("early, missing or duplicate", err, len(s.trialKills))
				}
				c := s.nextTrialKill(now.Add(2500 * time.Millisecond))
				if c == nil || c.quest != q || c.mob != mob || s.ownsCharacter() || c.level(s) != 36 || s.selected.Xp != 3500 {
					t.Fatal("lost credit or changed dead character", c)
				}
				if i == 4 && !c.spoiled || i != 4 && (c.pet != 17 || c.hp != 75) {
					t.Fatal("lost hit context")
				}
				if i != 4 {
					before := pr.Progress{Stage: int(c.stage)}
					after := pr.Transition{Progress: before}
					if !c.permits(s, q, before, after, 0) || c.permits(s, q, before, after, 5) {
						t.Fatal("kill scope")
					}
					after.XP = 1
					if c.permits(s, q, before, after, 0) {
						t.Fatal("reward bypass")
					}
				}
				hit(now.Add(3 * time.Second))
				if len(s.trialKills) != 0 || s.nextTrialKill(now.Add(time.Minute)) != nil {
					t.Fatal("replayed corpse")
				}
			})
		}
	}
}

func TestTrialKillInvalidation(t *testing.T) {
	now := time.Unix(100, 0)
	for _, change := range []func(*play){
		func(s *play) { s.journal[212]++ },
		func(s *play) { s.cancelTrialKills(212); s.journal[212] = 1 },
		func(s *play) { s.selected.ClassID = 5 },
		func(s *play) { s.activeSlot++ },
		func(s *play) { s.actor = &participant{id: s.actor.id, owner: s.user} },
		func(s *play) { s.career = &career{} },
		func(s *play) { s.inside = false },
	} {
		s, n := trialHunter(t, 0, 212, 20200)
		s.queueTrialKill(n, 212, now, 1, 0, false)
		change(s)
		if c := s.nextTrialKill(now.Add(3 * time.Second)); c != nil || len(s.trialKills) != 0 {
			t.Fatal("stale credit", c)
		}
	}
	s, n := trialHunter(t, 4, 221, 20233)
	s.journal[231] = 1
	for range 2 {
		n.battle = battle{}
		s.queueTrialKill(n, 221, now, 1, 0, false)
		s.queueTrialKill(n, 231, now, 1, 0, false)
	}
	if len(s.trialKills) != 4 {
		t.Fatal("shared targets and respawns", len(s.trialKills))
	}
	s.cancelTrialKills(221)
	if len(s.trialKills) != 2 || s.trialKills[0].quest != 231 || s.trialKills[1].quest != 231 {
		t.Fatal("unrelated quest cancelled")
	}
}

func TestTrialKillAlreadyDead(t *testing.T) {
	now := time.Unix(100, 0)
	s, n := trialHunter(t, 0, 212, 20200)
	s.journal[212] = 5
	s.health = 0
	if err := s.careerHit(n, now, 10, true, 0); err != nil {
		t.Fatal(err)
	}
	c := s.nextTrialKill(now.Add(2500 * time.Millisecond))
	if c == nil || c.stage != 5 || s.ownsCharacter() {
		t.Fatal("dead killer lost a settled kill or can act")
	}
}

func TestTrialKillRightHandAtCallback(t *testing.T) {
	now := time.Unix(100, 0)
	for _, tc := range []struct {
		path, quest      int
		stage, mob, hand int32
	}{{0, 212, 2, 27119, 3027}, {1, 218, 18, 27077, 3026}} {
		s, n := trialHunter(t, tc.path, tc.quest, tc.mob)
		s.journal[tc.quest] = tc.stage
		s.queueTrialKill(n, tc.quest, now, 1, 0, false)
		s.bags[s.selected.ObjectID] = bag{{InterludeItem: storage.InterludeItem{ItemID: tc.hand, EquippedSlot: 7, Quantity: 1}}}
		c := s.nextTrialKill(now.Add(2500 * time.Millisecond))
		if c == nil {
			t.Fatal("lost credit", tc.quest)
		}
		e := pr.Request{Weapon: int(s.dutyHand())}
		c.bind(s, &e)
		if e.Weapon != int(tc.hand) {
			t.Fatal("overrode the hand at callback time", tc.quest)
		}
	}
}

func TestTrialKillSummon(t *testing.T) {
	now := time.Unix(100, 0)
	s, n := trialHunter(t, 2, 229, 27101)
	s.journal[229] = 9
	s.game.careers.rules[229].Summons = []int{27101}
	s.game.spirits.live = map[*npc]time.Time{n: now.Add(time.Second)}
	s.queueTrialKill(n, 229, now, 1, 0, false)
	if len(s.trialKills) != 0 {
		t.Fatal("foreign summon")
	}
	s.career.objects[n] = 229
	s.queueTrialKill(n, 229, now.Add(time.Second), 1, 0, false)
	if len(s.trialKills) != 0 {
		t.Fatal("expired summon")
	}
	s.career.flags[n] = 7
	s.career.worlds[229] = map[string]any{"_swordOfBinding": true}
	s.bags[s.selected.ObjectID] = bag{{InterludeItem: storage.InterludeItem{ItemID: 3029, EquippedSlot: 7, Quantity: 1}}}
	if err := s.careerHit(n, now, 1, true, 0); err != nil {
		t.Fatal(err)
	}
	s.bag()[0].EquippedSlot = -1
	if !s.pruneZeruel(now.Add(2*time.Second)) || s.career.worlds[229]["_swordOfBinding"] != true || s.careerOwns(n, 229, now) {
		t.Fatal("pending binding or despawn")
	}
	c := s.nextTrialKill(now.Add(2500 * time.Millisecond))
	if c == nil {
		t.Fatal("lost summon")
	}
	e := pr.Request{}
	c.bind(s, &e)
	if e.Weapon != 3029 || e.ScriptValue != 7 {
		t.Fatal("attack context", e)
	}
}
