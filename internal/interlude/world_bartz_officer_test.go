package interlude

import (
	"strings"
	"testing"
	"time"
)

func TestBartzOfficerStanding(t *testing.T) {
	now := time.Now()
	var l officerLink
	l.victory(now, false, false, false)
	if l.trust != 0 {
		t.Fatal("one nonleader kill")
	}
	l.victory(now, false, false, false)
	if l.trust != 2 || l.delves != 1 {
		t.Fatal(l)
	}
	l.victory(now.Add(119*time.Second), true, true, true)
	if l.trust != 6 || l.wins != 0 || l.aids != 1 {
		t.Fatal(l)
	}
	l.victory(now.Add(120*time.Second), true, true, true)
	if l.trust != 13 || l.wins != 1 || l.leads != 1 || l.aids != 1 {
		t.Fatal(l)
	}
	l.loss(now.Add(3 * time.Minute))
	l.loss(now.Add(3 * time.Minute))
	if l.trust != 10 {
		t.Fatal(l)
	}
	l.loss(now.Add(4 * time.Minute))
	l.loss(now.Add(4 * time.Minute))
	if l.trust != 10 || l.value(l.last.Add(15*24*time.Hour)) != 9 {
		t.Fatal(l)
	}
	l.add(now, 200)
	if l.trust != 100 {
		t.Fatal("upper cap")
	}
	l.add(now, -200)
	if l.trust != -60 || l.value(now.Add(16*24*time.Hour)) != -58 {
		t.Fatal("lower cap")
	}
	for _, tc := range []struct {
		n, sum, evidence, opinion int
		want                      bool
	}{{3, 60, 3, 0, true}, {2, 90, 4, 0, false}, {3, 59, 3, 1, false}, {3, 60, 2, 1, false}, {3, 60, 3, -1, false}} {
		a := officerAdvice{supporters: tc.n, points: tc.sum, evidence: tc.evidence}
		if a.qualifies(tc.opinion) != tc.want {
			t.Fatal(tc)
		}
	}
}

func officerFixture(t *testing.T) (*worldTrio, []*play) {
	t.Helper()
	t.Setenv(officerFlag, "1")
	w, all := meetupFixture(t)
	for i, s := range all {
		s.actor.clan = clanRecord{id: all[0].actor.id, name: "Alpha", leader: i == 0, rank: 3}
	}
	w.members = all
	return w, all
}

func TestBartzOfficerSelection(t *testing.T) {
	w, all := officerFixture(t)
	now := time.Now()
	book := &w.clanPlans.officers
	book.links = map[officerKey]officerLink{}
	l, a, b := all[0], all[1], all[2]
	team := map[int32]*play{}
	for _, s := range all {
		team[s.actor.id] = s
	}
	for _, candidate := range []*play{a, b} {
		for i, s := range append([]*play{candidate}, all[3:]...) {
			book.links[officerPair(candidate, s)] = officerLink{trust: []int{100, 100, 14, 13}[i], leads: 5, last: now}
		}
	}
	if book.choose(l, team, now).candidate != nil {
		t.Fatal("self vote or below threshold")
	}
	for _, candidate := range []*play{b, a} {
		book.links[officerPair(candidate, all[5])] = officerLink{trust: 14, aids: 3, last: now}
	}
	pick := book.choose(l, team, now)
	if pick.candidate != a || pick.points != 63 || pick.evidence != 5 || pick.supporters != 3 {
		t.Fatal("unstable tie, cap or evidence", pick)
	}
	book.links[officerPair(a, l)] = officerLink{trust: -1, last: now}
	if book.choose(l, team, now).candidate != b {
		t.Fatal("leader veto")
	}
}

func TestBartzOfficerObserve(t *testing.T) {
	for _, why := range []string{"normal", "off", "memory", "world", "qa", "local", "guest", "clan", "changed", "weak", "no XP", "raid", "rescue", "too far"} {
		t.Run(why, func(t *testing.T) {
			w, all := officerFixture(t)
			s, b := all[1], all[0]
			p := &huntingParty{members: []*play{s, b}}
			now := time.Now()
			if !p.assemble(now) {
				t.Fatal("assembly")
			}
			n := &npc{hp: 100, maxHP: 100, data: &npcData{Type: "Monster"}}
			n.damage = map[*participant]int64{s.actor: 8}
			n.data.Reward.XP = 100
			p.focus = n
			want := 0
			switch why {
			case "normal":
				want = 4
			case "off":
				t.Setenv(officerFlag, "")
			case "memory":
				t.Setenv("L2SOLO_BARTZ_MEMORY", "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				w.qa = true
			case "local":
				s.localMapBot = true
			case "guest":
				b.worldBot = false
			case "clan":
				b.actor.clan = clanRecord{}
			case "weak":
				n.damage[s.actor] = 7
			case "raid":
				n.raid = &raidParty{boss: n}
				p.raid.boss, p.raid.target = n, n
				n.damage[s.actor] = 1
				want = 7
			case "rescue":
				b.health = b.base().hp * .4
				n.victim = b.actor
				want = 8
			case "too far":
				s.selected.PosX += 1550
			}
			w.observeBartzPull(p, now)
			if why == "changed" {
				r := &partyRoster{members: s.actor.roster().members}
				s.actor.party.Store(r)
				b.actor.party.Store(r)
			}
			s.selected.Xp++
			if why != "no XP" {
				b.selected.Xp++
			}
			n.hp = 0
			w.observeBartzPull(p, now.Add(time.Second))
			w.observeBartzPull(p, now.Add(4*time.Minute))
			if got := w.clanPlans.officers.links[officerPair(s, b)].trust; got != want {
				t.Fatalf("got %d want %d", got, want)
			}
		})
	}
}

func testBartzOfficerStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv(officerFlag, "1")
	runMeetupDuoStorage(t, g, checkOfficerStorage)
}

func checkOfficerStorage(t *testing.T, w *worldTrio) {
	t.Helper()
	g := w.g
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	exec := logisticsSQL(t, w)
	g.nobleSkills = []skillDefinition{{ID: 1323}}
	c := g.classes[0]
	c.curve = &experienceData{Max: 43, ToLevel: make([]int64, 44)}
	c.gains = map[int]levelGain{}
	for i := 1; i < len(c.curve.ToLevel); i++ {
		c.curve.ToLevel[i] = int64(i * 10000)
		c.gains[i] = levelGain{Level: i, HP: 1000, MP: 400}
	}
	g.experience = c.curve
	g.classes[0] = c
	mixedTemplates(g, c)
	a, l, b, d := w.members[0], w.members[4], w.members[2], w.members[5]
	id := l.actor.id
	exec("INSERT INTO interlude_clans(leader,name,rank) VALUES($1,'Hunters',3)", id)
	team := []*play{a, l, b, d}
	for _, s := range team {
		exec("INSERT INTO interlude_members(member,clan) VALUES($1,$2)", s.actor.id, id)
		exec("UPDATE interlude_characters SET xp=400000 WHERE object_id=$1", s.actor.id)
		s.selected.Xp = 400000
		must(s.resumeClan())
		s.health = s.base().hp
		s.actor.here.Store(&presence{point: position(s.selected), level: s.base().level})
		s.publishPeer()
	}
	now := time.Now()
	for round, mate := range []*play{b, d} {
		p := &huntingParty{members: []*play{a, l, mate}, home: position(a.selected), origin: position(a.selected)}
		w.parties = []*huntingParty{p}
		if !p.assemble(now) {
			t.Fatal("new trio")
		}
		for i := range 5 {
			n := &npc{id: 810300 + int32(i+round*5), point: position(a.selected), hp: 100, maxHP: 100, respawn: time.Hour, data: &npcData{ID: 20001, Type: "Monster", Level: 40}}
			n.data.Reward.XP, n.data.Reward.SP = 100, 10
			p.focus = n
			w.observeBartzPull(p, now)
			must(a.land(n, now, 25))
			w.observeBartzPull(p, now.Add(100*time.Millisecond))
			must(a.land(n, now.Add(200*time.Millisecond), 100))
			w.observeBartzPull(p, now.Add(300*time.Millisecond))
			p.focus = nil
			now = now.Add(125 * time.Second)
		}
		if !g.partyRequest(a.actor, packet{0x2b}, now) {
			t.Fatal("disband")
		}
		if mate == b {
			w.recommendOfficer(now)
			if len(w.clanPlans.officers.offered) != 0 {
				t.Fatal("only two supporters")
			}
		}
	}
	for _, s := range team {
		var xp int64
		must(g.db.QueryRowContext(ctx, "SELECT xp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&xp))
		if xp <= 400000 {
			t.Fatal("missing durable combat reward", s.actor.id)
		}
		for len(s.inbox) > 0 {
			<-s.inbox
		}
	}
	now = now.Add(time.Minute)
	outsider := w.members[1].actor.id
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$2)", outsider, id)
	w.recommendOfficer(now)
	if len(w.clanPlans.officers.offered) > 0 {
		t.Fatal("unverified member")
	}
	exec("DELETE FROM interlude_members WHERE member=$1 AND clan=$2", outsider, id)
	now = now.Add(time.Minute)
	_, err := w.tryBartzClanPlans(now)
	must(err)
	until := w.clanPlans.officers.offered[[2]int32{id, a.actor.id}]
	if !until.Equal(now.Add(24*time.Hour)) || len(l.inbox) != 1 {
		t.Fatal("missing recommendation", w.clanPlans.officers.links, until, len(l.inbox))
	}
	msg := <-l.inbox
	_, tail := readText(msg[9:], 32)
	text, _ := readText(tail, 105)
	if msg[0] != 0x4a || le.Uint32(msg[5:]) != 2 || !strings.Contains(text, a.actor.name) {
		t.Fatal("bad advice", text)
	}
	w.recommendOfficer(now.Add(time.Hour))
	if len(l.inbox) != 0 {
		t.Fatal("repeated recommendation")
	}
	var unchanged bool
	must(g.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM interlude_members WHERE clan=$1)=4
 AND EXISTS (SELECT FROM interlude_clans WHERE leader=$1 AND rank=3 AND name='Hunters')
 AND (SELECT count(*) FROM interlude_members WHERE clan=$1 AND member IN ($1,$2,$3,$4))=4`, id, a.actor.id, b.actor.id, d.actor.id).Scan(&unchanged))
	if !unchanged || a.actor.clan.leader || !l.actor.clan.leader {
		t.Fatal("rights or roster changed")
	}
	t.Log("ten rewarded fights across two trios, three witnesses, one private recommendation, clan unchanged")
}
