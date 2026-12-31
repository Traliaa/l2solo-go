package interlude

import (
	"encoding/xml"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func growthHunter(t *testing.T) (*huntingParty, *play, *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_GROWTH", "1")
	s, n := combatHunter(t, 0, 20)
	s.game.server.ID = 1
	s.actor.mapBot = true
	c := s.game.classes[0]
	c.curve = &experienceData{Max: 4, ToLevel: []int64{0, 0, 100, 200}}
	c.gains = map[int]levelGain{2: {HP: 100, MP: 100}, 3: {HP: 100, MP: 100}}
	s.game.classes[0] = c
	p := &huntingParty{members: []*play{s}, home: position(s.selected)}
	return p, s, n
}

func TestBartzGrowthSample(t *testing.T) {
	p, s, _ := growthHunter(t)
	now := time.Now()
	watch := func(sec int) bartzGrowthPlan {
		return p.bartzWatchGrowth(now.Add(time.Duration(sec)*time.Second), false)
	}
	watch(0)
	r := p.growth.members[s.actor.id]
	watch(10)
	watch(10)
	if r.active != 10*time.Second {
		t.Fatal("duplicate observation", r.active)
	}
	s.actor.publishAward(storage.AwardInterludeRow{Xp: 90})
	watch(11)
	if r.xp != 90 || r.streak != 1 || r.active != 0 || s.selected.Xp != 0 {
		t.Fatal("published award", r)
	}
	s.selected.Xp = 90
	s.actor.progress.Store(nil)
	watch(12)
	if r.streak != 1 {
		t.Fatal("award counted twice")
	}
	s.selected.Xp = 100
	if watch(13).level != 2 || r.streak != 0 || r.active != 0 {
		t.Fatal("level", r)
	}
	s.selected.Xp = 99
	if watch(14).level != 1 || r.active != 0 {
		t.Fatal("xp loss", r)
	}
	s.health = 0
	watch(15)
	s.health = 100
	if !watch(16).careful {
		t.Fatal("death ignored")
	}
	for i := 26; i <= 76; i += 10 {
		watch(i)
	}
	if watch(76).careful {
		t.Fatal("setback never expired")
	}
	if watch(100).stalled || p.growth.members[s.actor.id].active != 0 {
		t.Fatal("offline time counted")
	}
}

func TestBartzGrowthStallPulse(t *testing.T) {
	p, s, n := growthHunter(t)
	now := time.Now()
	p.campus = &courseMap{grounds: map[int32][]*npc{1: {n}}}
	p.nextCourse = now.Add(time.Hour)
	for sec := 0; sec <= 60; sec += 10 {
		if p.bartzWatchGrowth(now.Add(time.Duration(sec)*time.Second), false).stalled {
			t.Fatal("early stall")
		}
	}
	s.sitting = true
	p.bartzWatchGrowth(now.Add(70*time.Second), false)
	s.sitting = false
	p.bartzWatchGrowth(now.Add(80*time.Second), true)
	if p.growth.members[s.actor.id].active != 60*time.Second {
		t.Fatal("rest counted")
	}
	at := now.Add(86 * time.Second)
	if err := p.pulse(at); err != nil || !p.bartzFailedField(position(s.selected), at) || p.growth.members[s.actor.id].active != 0 {
		t.Fatal("no retry after active timeout", err, p.growth.members[s.actor.id])
	}
	p.trip = &courseTrip{actor: s}
	for i := 1; i < 10; i++ {
		if p.bartzWatchGrowth(at.Add(time.Duration(i)*10*time.Second), false).stalled {
			t.Fatal("quest counted")
		}
	}
}

func TestBartzGrowthParty(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GROWTH", "1")
	p, lead, mate := spacingPair(t)
	lead.game.server.ID = 1
	c := lead.game.classes[0]
	c.curve = &experienceData{Max: 3, ToLevel: []int64{0, 0, 100}}
	c.gains = map[int]levelGain{2: {HP: 100, MP: 80}}
	lead.game.classes[0] = c
	lead.selected.Xp = 100
	mate.health = 65
	now := time.Now()
	for i := 0; i <= 10; i++ {
		lead.selected.Xp++
		plan := p.bartzWatchGrowth(now.Add(time.Duration(i)*10*time.Second), false)
		if plan.level != 1 || !plan.careful || plan.stalled != (i == 10) {
			t.Fatal("weakest member", i, plan)
		}
	}
	if p.growth.members[lead.actor.id].streak != 10 || p.growth.members[mate.actor.id].streak != 0 {
		t.Fatal("shared a player's xp")
	}
	mate.actor.mapBot = false
	if plan := p.bartzWatchGrowth(now.Add(101*time.Second), false); plan.level != 0 || p.growth.members != nil {
		t.Fatal("tracked guest")
	}
}

func TestBartzGrowthPull(t *testing.T) {
	for _, mode := range []string{"off", "normal", "hurt", "stable", "unarmed", "stronger", "reserve", "defend", "recover", "too high"} {
		t.Run(mode, func(t *testing.T) {
			p, s, n := growthHunter(t)
			now := time.Now()
			n.data.Level = 2
			s.selected.Xp = 100
			s.visualLevel = s.base().level // Already at this level when the scenario starts.
			alt := &npc{id: 72, point: point{spawnX + 90, spawnY, spawnZ}, data: &npcData{Type: "Monster", Level: 1, ID: 20002}, hp: 100, maxHP: 100}
			alt.data.Reward.XP = 1000
			alt.data.Stats.Defence.Physical = 50
			s.visible[alt.id] = alt
			want := n
			switch mode {
			case "too high":
				n.data.Level, want = 4, alt
			case "off":
				t.Setenv("L2SOLO_BARTZ_GROWTH", "")
				s.health = 65
			case "hurt":
				s.health, want = 65, alt
			case "stable", "unarmed", "stronger":
				alt.data.Level = 2
				count := 5
				if mode != "unarmed" {
					equipTestWeapon(s, bartzTestWeapon("SWORD", 50))
					want = alt
				}
				if mode == "stronger" {
					count, alt.data.Level = 10, 3
				}
				for i := 0; i <= count; i++ {
					s.selected.Xp++
					p.bartzWatchGrowth(now.Add(time.Duration(i-count)*time.Second), false)
				}
			case "reserve", "defend", "recover":
				b := s.game.classes[0]
				b.class = 11
				s.game.classes[11] = b
				s.selected.ClassID = 11
				s.mp, want = 10, nil
				if mode == "defend" {
					n.provoke(s.actor)
					want = n
				}
				if mode == "recover" {
					s.mp, want = 40, alt
				}
			}
			if err := p.pulse(now); err != nil || p.focus != want || want == nil && !p.resting {
				t.Fatal("unexpected target", s.target, p.resting, err)
			}
		})
	}
}

func TestBartzGrowthCombatLesson(t *testing.T) {
	_, s, _ := growthHunter(t)
	v := skillLearn{ID: 1230, Level: 1, Def: combatRank(1230, 900)}
	if s.bartzGrowthLesson(v) {
		t.Fatal("fighter picked mage attack")
	}
	s.selected.ClassID = 11
	if !s.bartzGrowthLesson(v) {
		t.Fatal("missing usable attack")
	}
	t.Setenv("L2SOLO_BARTZ_COMBAT", "")
	if s.bartzGrowthLesson(v) {
		t.Fatal("spent SP on disabled attack")
	}
}

func TestBartzGrowthLesson(t *testing.T) {
	p, s, n := growthHunter(t)
	now := time.Now()
	s.game.teachers = map[int32][]int32{30001: {0}}
	teacher := &npc{id: 100, point: position(s.selected), data: &npcData{ID: 30001, Type: "Folk"}}
	p.campus = &courseMap{teachers: map[int32][]*npc{0: {teacher}}}
	c := s.game.classes[0]
	v := skillLearn{ID: 150, Level: 1, Required: 1, Cost: 50, NPC: true, Def: skillDefinition{ID: 150, DisplayLevel: 1, Mode: "P", Bonus: 1.2}}
	c.training = []skillLearn{v}
	s.game.classes[0] = c
	p.nextCourse = now.Add(time.Minute)
	s.selected.Sp = 49
	p.bartzWatchGrowth(now, false)
	if s.nextLesson().ID != 0 {
		t.Fatal("too little SP")
	}
	s.selected.Sp = 50
	t.Setenv("L2SOLO_BARTZ_GROWTH", "")
	if s.nextLesson().ID != 0 {
		t.Fatal("legacy lesson changed")
	}
	t.Setenv("L2SOLO_BARTZ_GROWTH", "1")
	if err := xml.Unmarshal([]byte(`<skill><item id="999" count="1"/></skill>`), &c.training[0]); err != nil {
		t.Fatal(err)
	}
	if s.nextLesson().ID != 0 {
		t.Fatal("missing book")
	}
	c.training[0] = v
	now = now.Add(time.Second)
	p.bartzWatchGrowth(now, false)
	if p.nextCourse.After(now) || s.nextLesson().ID != 150 {
		t.Fatal("did not reconsider lesson")
	}
	p.trip = p.chooseCourse(now)
	if p.trip == nil || p.trip.target != teacher || p.trip.step.lesson.ID != 150 || s.selected.Sp != 50 || len(s.learned) > 0 {
		t.Fatal("expected ordinary teacher route")
	}
	// Simulate the session after the trainer transaction completed.
	s.learned = []skillDefinition{v.Def}
	s.selected.Sp = 0
	p.trip.back = true
	if err := p.pulse(now); err != nil || p.trip != nil || p.focus != n || len(s.pending) == 0 {
		t.Fatal("hunt did not resume", err, s.target)
	}
}
