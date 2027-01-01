package interlude

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// Read the actual starting templates and autoGet skills without a full game world.
func TestWorldBotWindStrike(t *testing.T) {
	root := os.Getenv("TEST_TRIO_PACK")
	if root == "" {
		t.Skip("requires CT0 starter templates, statBonus, skill trees and skills")
	}
	classes, err := loadRoster(root, 2)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	pack := gamePack{classes: classes, geo: geo}
	if err = pack.applyBonuses(root); err != nil || pack.mods == nil {
		t.Fatal("stat bonuses", err)
	}
	if err = classes.loadSkills(root); err != nil {
		t.Fatal(err)
	}
	for _, id := range []int32{10, 25, 38, 49} {
		var wind *attackSkill
		for _, d := range classes[id].skills {
			if d.ID == 1177 {
				wind = d.Attack
			}
		}
		if id == 49 {
			if wind != nil {
				t.Fatal("unexpected orc Wind Strike")
			}
			continue
		}
		if wind == nil || wind.rank != 1 || wind.initial != 2 || wind.cost != 7 || wind.hit != 4000 || wind.reuse != 6000 || wind.reach != 600 {
			t.Fatalf("class %d Wind Strike I: %+v", id, wind)
		}
		for _, combat := range []string{"0", "1"} {
			for _, low := range []bool{false, true} {
				t.Run(fmt.Sprintf("class%d/combat%s/low%t", id, combat, low), func(t *testing.T) {
					t.Setenv("L2SOLO_BARTZ_COMBAT", combat)
					testWindHunt(t, pack, id, low)
				})
			}
		}
	}
}

func testWindHunt(t *testing.T, pack gamePack, id int32, low bool) {
	near := &npc{id: 71, data: &npcData{Type: "Monster", Level: 3, ID: 20003}, point: point{spawnX, spawnY, spawnZ}, hp: 100, maxHP: 100}
	near.data.Reward.XP = 10
	s := testFighter(pack, id, near)
	t.Cleanup(s.leave)
	s.ctx, s.worldBot, s.actor.mapBot = t.Context(), true, true
	s.game.server.ID = 1
	if s.qaPilot || len(s.learned) != 0 || s.base().level != 1 {
		t.Fatal("not an ordinary starter")
	}
	full := s.mp
	if low {
		s.mp = 8
	}
	target := lessonMob(s, 72, 1, 32)
	target.hp, target.maxHP = 5000, 5000
	target.data.Stats.Defence.Magic = 50
	p := huntingParty{members: []*play{s}, home: near.point, fieldLevel: 1, fieldFound: true}
	now := time.Now()
	tick := func(at time.Time) {
		t.Helper()
		if err := p.pulse(at); err != nil {
			t.Fatal(err)
		}
	}
	casting := func(n *npc) bool {
		return len(s.pending) == 1 && s.pending[0].target == n && s.pending[0].spell != nil && s.pending[0].spell.id == 1177
	}
	tick(now)
	if p.focus != target || s.target != target.id {
		t.Fatal("wrong level priority or no attack", s.target, s.mp)
	}
	if low {
		if s.mp != 8 || !s.skillReuse[1177].IsZero() {
			t.Fatal("unfunded Wind Strike", s.mp)
		}
	} else {
		if !casting(target) || s.mp != full-2 {
			t.Fatal("missing initial cast", s.mp, full)
		}
		now = s.ready
		tick(now)
		if s.mp != full-9 {
			t.Fatal("cast charges", s.mp, full)
		}
	}
	// Wind Strike reaches farther than unarmed attacks. Let the bot close
	// the remaining gap on the regular movement clock before the first hit.
	for i := 0; i < 10 && s.closingOn == target; i++ {
		now = now.Add(100 * time.Millisecond)
		tick(now)
	}
	if s.auto != target || len(s.pending) != 1 || s.pending[0].spell != nil {
		t.Fatal("did not close for melee", s.target, s.mp, s.closingOn == target, position(s.selected))
	}
	now = s.ready
	tick(now)
	if s.auto != target || len(s.pending) != 1 || !s.ready.After(now) || s.pending[0].spell != nil {
		t.Fatal("no normal follow-up", s.target, s.mp, s.ready, now)
	}
	// Simulate the end of combat without assigning a kill, XP or loot.
	target.hp, target.revive = 0, now.Add(10*time.Minute)
	now = s.ready
	tick(now)
	before := s.mp
	for i := 0; i < 100 && s.mp < full; i++ {
		now = now.Add(regenPeriod)
		tick(now)
	}
	if s.mp != full || p.focus != nil || s.auto != nil {
		t.Fatal("did not recover out of combat", before, s.mp, full)
	}
	next := lessonMob(s, 73, 0, 45)
	next.data.Stats.Defence.Magic = 50
	tick(now.Add(time.Second))
	if !casting(next) || s.mp != full-2 || s.selected.Xp != 0 || len(s.bag()) != 0 {
		t.Fatal("did not resume Wind Strike", s.target, s.mp, full)
	}
	t.Logf("MP after combat %d, restored %d, recast %d", before, full, s.mp)
}
