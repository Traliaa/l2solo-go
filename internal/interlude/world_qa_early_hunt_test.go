package interlude

import (
	"testing"
	"time"
)

func qaEarlyHunter(t *testing.T, path qaPath, xp int64) *play {
	t.Helper()
	r, err := parseRegion(flatMap(spawnZ))
	if err != nil {
		t.Fatal(err)
	}
	s := qaMidHunter(t, path)
	s.game.geo, s.health, s.selected.Xp = r, 100, xp
	tpl := s.game.classes[s.selected.ClassID]
	tpl.class = path.starter
	s.game.classes[path.starter], s.selected.ClassID = tpl, path.starter
	s.visible = make(map[int32]*npc)
	return s
}

func TestQAOrcFieldRotation(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_FIELDS", "")
	s := qaEarlyHunter(t, qaPaths[3], 900)
	from := position(s.selected)
	var mobs []*npc
	for i, offset := range []int32{3000, 5000, 7000} {
		n := &npc{id: int32(i + 1), data: &npcData{Type: "Monster", Level: 9, ID: 20100}, point: point{from.x + offset, from.y, from.z}, hp: 100, maxHP: 100}
		n.data.Reward.XP = 10
		mobs = append(mobs, n)
	}
	p := huntingParty{members: []*play{s}, home: from, origin: from, campus: &courseMap{grounds: map[int32][]*npc{9: mobs}}}
	now := time.Now()
	for i, want := range mobs {
		p.chooseField(now)
		if p.home != want.point {
			t.Fatalf("field %d: got %v, want %v", i, p.home, want.point)
		}
		if i == 2 {
			break
		}
		if p.qaAvoidField(now, nil) {
			t.Fatal("abandoned a fresh route")
		}
		now = now.Add(time.Minute)
		if !p.qaAvoidField(now, nil) || s.qaTravel.reason != "field_no_approach" {
			t.Fatal("missed timeout")
		}
	}
	// If there is no fresh destination the older failure is a fallback.
	p.campus.grounds[9] = mobs[:2]
	p.home, p.nextField = from, now
	p.chooseField(now)
	if p.home != mobs[0].point || position(s.selected) != from || s.selected.Xp != 900 {
		t.Fatal("lost fallback or changed character", p.home)
	}
	upper := mobs[1].point
	upper.z += 65
	if skip, retry := s.qaTravel.fieldFailure(upper, now); skip || retry {
		t.Fatal("blocked a different floor")
	}
	if skip, retry := s.qaTravel.fieldFailure(mobs[1].point, now.Add(qaInterval)); skip || retry {
		t.Fatal("failed field never expired")
	}
	s.qaPilot = false
	p.campus.grounds[9] = mobs
	p.home, p.nextField = from, now
	p.chooseField(now)
	if p.home != mobs[0].point {
		t.Fatal("QA history affected ordinary hunt")
	}
}

func TestQADwarfClosingRecovery(t *testing.T) {
	s := qaEarlyHunter(t, qaPaths[4], 1500)
	old := &npc{id: 71, data: &npcData{Type: "Monster", ID: 20106, Level: 16}, point: point{spawnX + 845, spawnY, spawnZ}, hp: 100, maxHP: 100}
	old.data.Reward.XP = 570
	s.visible[old.id] = old
	s.target, s.closingOn = old.id, old
	from := position(s.selected)
	a := qaActor{path: qaPaths[4], current: qaProgress{level: 15, class: 53}, session: worldTrio{members: []*play{s}}}
	a.party = huntingParty{members: a.session.members, focus: old, home: from, fieldLevel: 15, fieldFound: true}
	now := time.Now()
	for i := 0; i <= 60; i++ {
		a.observeHunt(now, 0, nil)
		if i < 60 {
			now = now.Add(time.Second)
		}
	}
	a.watch.attempts = 1
	if got, err := a.reselectHunt(now); err != nil || got != "no_local_alternative" || s.closingOn != old {
		t.Fatal("pursuit without an alternative", got, err)
	}
	next := &npc{id: 72, data: old.data, point: point{spawnX + 32, spawnY, spawnZ}, hp: 100, maxHP: 100}
	s.visible[next.id] = next
	check := func(want string) {
		t.Helper()
		if got, err := a.reselectHunt(now); err != nil || got != want || s.closingOn != old || a.party.focus != old {
			t.Fatal("unsafe cancellation", got, err)
		}
	}
	a.current.quest = 418
	check("protected")
	a.current.quest = 0
	a.watch.attempts = qaLimit
	check("unconfirmed")
	a.watch.attempts = 1
	s.huntWatch.started = true
	check("busy")
	s.huntWatch.started = false
	next.hp = 0
	check("no_local_alternative")
	next.hp = 100
	next.x = spawnX + 800
	check("no_local_alternative")
	next.x = spawnX + 32
	if got, err := a.reselectHunt(now); err != nil || got != "closing_rescan" || s.closingOn != nil || a.party.focus != next {
		t.Fatal("failed to release pursuit", got, err)
	}
	if s.auto != nil || s.selected.Xp != 1500 || position(s.selected) != from || a.watch.attempts != 1 || !a.party.response.avoid(old, now) {
		t.Fatal("recovery bypassed the ordinary combat tick")
	}
}
