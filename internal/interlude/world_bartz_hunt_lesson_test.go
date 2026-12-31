package interlude

import (
	"testing"
	"time"
)

func lessonMob(s *play, id, delta, offset int32) *npc {
	at := position(s.selected)
	at.x += offset
	n := &npc{id: id, data: &npcData{ID: 20001 + delta, Level: s.base().level + delta, Type: "Monster"}, point: at, hp: 100, maxHP: 100}
	n.data.Reward.XP = 10
	n.data.Stats.Defence.Physical = 50
	n.data.Stats.HP.Value = 100
	s.visible[id] = n
	return n
}

func lessonFixture(t *testing.T) (*huntingParty, *play, *npc, time.Time) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_HUNT_LESSON", "1")
	p, _ := bartzFieldsFixture(t)
	p.campus = nil
	s := p.members[0]
	s.actor.mapBot = true
	s.visible = map[int32]*npc{}
	n := lessonMob(s, 810021, 0, 35)
	return p, s, n, time.Now()
}

func TestBartzHuntLessonPulse(t *testing.T) {
	p, s, n, now := lessonFixture(t)
	if err := p.pulse(now); err != nil || p.focus != n || s.auto != n || p.response.lessons == nil {
		t.Fatal("ordinary solo engagement", err)
	}
	book := p.response.lessons
	trial := book.pending
	if trial == nil || trial.mob != n || trial.start != now || trial.action != raidAction(0, 35) {
		t.Fatal("missing start", trial)
	}
	p.beginHuntLesson(p.huntLessonChoice(), now.Add(time.Second))
	if book.pending != trial {
		t.Fatal("duplicate start")
	}
	n.damage = map[*participant]int64{s.actor: 15}
	n.resolving = true
	p.finishHuntLesson(now.Add(time.Second))
	if book.pending != trial {
		t.Fatal("premature settlement")
	}
	n.hp, n.resolving = 0, false
	s.selected.Xp += 10
	p.finishHuntLesson(now.Add(2 * time.Second))
	p.finishHuntLesson(now.Add(3 * time.Second))
	if book.pending != nil || book.typical[trial.level] != 10 || book.rows[trial.action].n != 1 || book.prior[trial.context][trial.action].n != 1 {
		t.Fatal("missing or duplicate win")
	}
}

func TestBartzHuntLessonConditions(t *testing.T) {
	for _, mode := range []string{"off", "qa", "world", "player", "local", "party", "trip", "siege", "arrival", "match", "claim", "guard", "raid", "dead", "owned", "hate", "damage", "invisible", "group"} {
		t.Run(mode, func(t *testing.T) {
			p, s, n, now := lessonFixture(t)
			p.focus = n
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_HUNT_LESSON", "")
			case "qa":
				s.qaPilot = true
			case "world":
				s.game.server.ID = 2
			case "player":
				s.actor.mapBot = false
			case "local":
				s.localMapBot = true
			case "party":
				s.actor.party.Store(&partyRoster{})
				defer s.actor.party.Store(nil)
			case "trip":
				p.trip = &courseTrip{}
			case "siege":
				s.battlefield = &NobleField{castle: CastleField{Inside: func(int32, int32, int32) bool { return true }}}
				defer func() { s.battlefield = nil }()
			case "arrival":
				s.arrival = &npcArrival{}
			case "match":
				s.actor.match.Store(&matchSeat{})
				defer s.actor.match.Store(nil)
			case "claim":
				p.claims[n] = &huntingParty{}
			case "guard":
				n.castleGuard = true
			case "raid":
				n.raid = &raidParty{}
			case "dead":
				n.hp = 0
			case "owned":
				n.fieldOwner = 55
			case "hate":
				n.hate = map[*participant]int64{{id: 99}: 1}
			case "damage":
				n.damage = map[*participant]int64{{id: 99}: 1}
			case "invisible":
				delete(s.visible, n.id)
			case "group":
				p.members = append(p.members, s)
			}
			if choice := p.huntLessonChoice(); choice.owner != nil {
				p.beginHuntLesson(choice, now)
			}
			if p.response.lessons != nil {
				t.Fatal("unexpected lesson")
			}
		})
	}
}

func TestBartzHuntLessonEnd(t *testing.T) {
	for _, mode := range []string{"death", "outsider", "timeout", "xp changed", "no xp", "no hit", "foreign", "lost", "invisible", "party", "disabled", "focus", "rollback"} {
		t.Run(mode, func(t *testing.T) {
			p, s, n, now := lessonFixture(t)
			p.focus = n
			s.target = n.id
			p.beginHuntLesson(p.huntLessonChoice(), now)
			book := p.response.lessons
			trial := book.pending
			n.damage = map[*participant]int64{s.actor: 10}
			p.finishHuntLesson(now.Add(65*time.Second - time.Nanosecond))
			if book.pending != trial {
				t.Fatal("early timeout")
			}
			want := raidEstimate{}
			switch mode {
			case "death":
				s.health = 0
				want = raidEstimate{1, -1}
			case "outsider":
				s.health = 0
				n.damage = nil
			case "timeout":
				want = raidEstimate{1, -.55}
			case "xp changed":
				s.selected.Xp++
			case "no xp":
				n.hp = 0
			case "no hit":
				n.hp = 0
				n.damage = nil
				s.selected.Xp++
			case "foreign":
				n.hp = 0
				s.selected.Xp++
				n.damage[&participant{id: 66}] = 1
			case "lost":
				s.target = 0
			case "invisible":
				delete(s.visible, n.id)
			case "party":
				s.actor.party.Store(&partyRoster{})
				defer s.actor.party.Store(nil)
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_HUNT_LESSON", "")
			case "focus":
				p.focus = nil
			case "rollback":
				n.resolving = true
				p.finishHuntLesson(now.Add(65 * time.Second))
				n.resolving = false
			}
			p.finishHuntLesson(now.Add(65 * time.Second))
			if mode == "party" || mode == "disabled" {
				if p.response.lessons != nil {
					t.Fatal("stale lesson")
				}
				return
			}
			if book.pending != nil || book.rows[trial.action] != want {
				t.Fatal(book.rows[trial.action])
			}
		})
	}
}

func TestBartzHuntLessonContext(t *testing.T) {
	p, s, n, now := lessonFixture(t)
	b := s.base()
	s.health = b.hp
	s.mp = int32(max(1, b.mp))
	c := p.huntLessonChoice()
	s.health = .79 * b.hp
	if p.huntLessonChoice().context != c.context-12 {
		t.Fatal("low HP")
	}
	s.health = b.hp
	s.mp = 0
	if p.huntLessonChoice().context != c.context-12 {
		t.Fatal("low MP")
	}
	s.mp = int32(max(1, b.mp))
	bow := peerPiece(s, 1, 44, 1)
	bow.EquippedSlot, bow.def.bow = 7, true
	s.bags[s.actor.id] = bag{bow}
	if p.huntLessonChoice().context != c.context-32 {
		t.Fatal("bow")
	}
	s.bags[s.actor.id] = nil
	s.selected.ClassID = 10
	if p.huntLessonChoice().context != c.context-64 {
		t.Fatal("mage")
	}
	s.selected.ClassID = 0
	p.focus = n
	for i, gain := range []int64{10, 100} {
		n.hp, n.damage = 100, nil
		p.beginHuntLesson(p.huntLessonChoice(), now)
		n.hp, n.damage = 0, map[*participant]int64{s.actor: 10}
		s.selected.Xp += gain
		p.finishHuntLesson(now.Add(time.Second))
		if i == 1 && p.response.lessons.typical[c.level] != 10.8 {
			t.Fatal("typical xp")
		}
	}
}

func TestBartzHuntLessonSelection(t *testing.T) {
	p, s, n, now := lessonFixture(t)
	p.focus = n
	p.beginHuntLesson(p.huntLessonChoice(), now)
	n.hp, n.damage = 0, map[*participant]int64{s.actor: 10}
	s.selected.Xp += 10
	p.finishHuntLesson(now.Add(time.Second))
	now = now.Add(2 * time.Second)
	nextLessonTarget(t, p, s, &now)
}

func nextLessonTarget(t *testing.T, p *huntingParty, s *play, now *time.Time) {
	t.Helper()
	near := lessonMob(s, 810023, 1, 36)
	far := lessonMob(s, 810024, 0, 40)
	for i := 0; i < 100; i++ {
		*now = now.Add(100 * time.Millisecond)
		if err := p.pulse(*now); err != nil {
			t.Fatal(err)
		}
		if p.focus == near {
			t.Fatal("prior win did not affect choice")
		}
		if p.focus == far && s.target == far.id {
			return
		}
	}
	t.Fatal("no second selection")
}

func testBartzHuntLessonStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_HUNT_LESSON", "1")
	t.Setenv("L2SOLO_BARTZ_GROWTH", "")
	c := g.classes[0]
	c.pAtk = 50
	g.classes[0] = c
	s := openBartzFarmStorage(t, g)
	defer s.leave()
	p := &huntingParty{members: []*play{s}, home: position(s.selected)}
	s.visible = map[int32]*npc{}
	n := lessonMob(s, 810021, 0, 32)
	n.hp, n.maxHP = 4, 4
	n.data.Stats.HP.Value = 4
	now := time.Now()
	for i := 0; i < 400 && n.hp > 0; i++ {
		now = now.Add(100 * time.Millisecond)
		if err := p.pulse(now); err != nil {
			t.Fatal(err)
		}
	}
	readXP := func() int64 {
		var xp int64
		if err := g.db.QueryRowContext(t.Context(), "SELECT xp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&xp); err != nil {
			t.Fatal(err)
		}
		return xp
	}
	xp := readXP()
	book := p.response.lessons
	if n.hp != 0 || xp <= 0 || book == nil || book.rows[raidAction(0, 32)].n != 1 {
		t.Fatal("expected one paid kill", xp, n.hp, book)
	}
	nextLessonTarget(t, p, s, &now)
	if readXP() != xp || book.rows[raidAction(0, 32)].n != 1 {
		t.Fatal("extra reward or sample")
	}
	t.Log("solo CT0 win changed the next target without changing persisted XP", xp)
}
