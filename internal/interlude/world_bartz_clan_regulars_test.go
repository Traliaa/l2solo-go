package interlude

import (
	"slices"
	"testing"
	"time"
)

func TestBartzClanRegulars(t *testing.T) {
	for _, why := range []string{"mutual", "once", "same leader", "one sample", "evicted", "negative", "tie", "relogin", "promise", "level", "clan", "protected", "disabled", "memory", "meetups", "world", "qa", "local", "human"} {
		t.Run(why, func(t *testing.T) {
			t.Setenv(clanRegularsFlag, "1")
			w, all := meetupFixture(t)
			lead, first, known := all[1], all[2], all[3]
			a, b := lead.actor, known.actor
			meetupExperience(t, w, []*play{lead, known}, nil)
			if why == "same leader" {
				meetupExperience(t, w, []*play{lead, known}, nil)
			} else if why != "once" {
				meetupExperience(t, w, []*play{known, lead}, nil)
			}
			now := time.Now()
			a.clan = clanRecord{id: a.id, name: "Alpha", leader: true, rank: 1}
			want := first
			switch why {
			case "mutual":
				want = known
			case "one sample":
				k := bartzPair{b.id, a.id}
				stat := w.memory[k]
				stat.n = 1
				w.memory[k] = stat
			case "evicted":
				delete(w.memory, bartzPair{a.id, b.id})
			case "negative":
				w.memory[bartzPair{b.id, a.id}] = bartzStat{n: 2, avg: -1}
			case "tie":
				meetupExperience(t, w, []*play{lead, first}, nil)
				meetupExperience(t, w, []*play{first, lead}, nil)
			case "relogin":
				known.leave()
				known.inside = true
				known.enter()
			case "promise":
				t.Setenv(bartzPromiseFlag, "1")
				h := &participant{id: 101, clan: clanRecord{id: 101, name: "Wolf", leader: true}}
				h.here.Store(&presence{})
				w.g.mu.Lock()
				w.g.chat[h] = make(chan packet, 1)
				w.g.promiseGuildHelpLocked(b, h, now)
				w.g.mu.Unlock()
			case "level":
				known.selected.Xp = 4700
			case "clan":
				known.actor.clan = clanRecord{id: 90, name: "Rivals"}
			case "protected":
				first.user = "world1_trio_1"
			case "disabled":
				t.Setenv(clanRegularsFlag, "")
			case "memory":
				t.Setenv("L2SOLO_BARTZ_MEMORY", "")
			case "meetups":
				t.Setenv("L2SOLO_BARTZ_MEETUPS", "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				w.qa = true
			case "local":
				known.localMapBot = true
			case "human":
				known.worldBot = false
			}
			p := &huntingParty{members: []*play{lead, first, known}}
			if got := w.clanRecruitChoice(p, lead, now, w.g.bartzPromiseEnabled()); got != want || !slices.Equal(p.members, []*play{lead, first, known}) {
				t.Fatal("unexpected candidate or reordered party")
			}
		})
	}
}

// TestWorldOneTrio on the isolated DB. The first kill is supplied by the
// normal meetups scenario. Reverse the pair and earn a second actual kill.
func testBartzClanRegularsStorage(t *testing.T, g *Game) {
	t.Helper()
	t.Setenv(clanRegularsFlag, "1")
	t.Setenv("L2SOLO_BARTZ_CLAN_RECRUIT", "1")
	runMeetupDuoStorage(t, g, checkClanRegularsStorage)
}

func checkClanRegularsStorage(t *testing.T, w *worldTrio) {
	t.Helper()
	g := w.g
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	lead, first, known := w.members[1], w.members[2], w.members[3]
	xp := func(s *play) int64 {
		t.Helper()
		var value int64
		must(g.db.QueryRowContext(ctx, "SELECT xp FROM interlude_characters WHERE object_id=$1", s.actor.id).Scan(&value))
		return value
	}
	beforeA, beforeB := xp(lead), xp(known)
	at := position(lead.selected)
	now := time.Now().Add(-35 * time.Second)
	duo := &huntingParty{members: []*play{known, lead}, home: at, origin: at}
	if !duo.assemble(now) {
		t.Fatal("reverse duo")
	}
	prev := g.mobiles[len(g.mobiles)-1]
	n := &npc{id: prev.id + 1, point: prev.point, hp: prev.maxHP, maxHP: prev.maxHP, respawn: time.Hour, data: prev.data}
	g.mobiles = append(g.mobiles, n)
	g.npcs[cellID(n.point)] = []*npc{n}
	for _, s := range duo.members {
		s.visible = nil
	}
	for range 200 {
		now = now.Add(100 * time.Millisecond)
		w.beginHunts()
		must(w.hunt(duo, now))
		if n.hp == 0 && duo.focus == nil && lead.auto == nil && known.auto == nil && len(lead.pending)+len(known.pending) == 0 {
			break
		}
	}
	if n.hp != 0 || xp(lead) <= beforeA || xp(known) <= beforeB || !w.clanRegular(lead.actor, known.actor) {
		t.Fatal("missing second shared kill", n.hp, w.memory)
	}
	if !g.partyRequest(known.actor, packet{0x2b}, now) {
		t.Fatal("cannot disband reverse duo")
	}
	g.nobleSkills = []skillDefinition{{ID: 1323}}
	exec := logisticsSQL(t, w)
	exec("INSERT INTO interlude_clans(leader,name,rank) VALUES($1,'Hunters',1)", lead.actor.id)
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$1)", lead.actor.id)
	must(lead.resumeClan())
	lead.publishPeer()
	now = time.Now().Add(time.Minute)
	party := &huntingParty{members: []*play{lead, first, known}, home: at, origin: at}
	w.parties = []*huntingParty{party}
	if !party.assemble(now) {
		t.Fatal("clan trio")
	}
	roster := lead.actor.roster()
	if got, err := w.tryBartzClanRecruit(now); got != party || err != nil || first.actor.clan.id != 0 || known.actor.clan.id != lead.actor.id {
		t.Fatal("regular not selected", err, known.actor.clan, first.actor.clan, w.bartzClanParty(party, now, false) == lead)
	}
	if roster == nil || lead.actor.roster() != roster || !slices.Equal(roster.members, []*participant{lead.actor, first.actor, known.actor}) || !slices.Equal(party.members, []*play{lead, first, known}) {
		t.Fatal("party changed during recruitment")
	}
	var ok bool
	must(g.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM interlude_members WHERE clan=$1)=2
 AND EXISTS(SELECT FROM interlude_members WHERE clan=$1 AND member=$2)
 AND NOT EXISTS(SELECT FROM interlude_members WHERE member=$3)`, lead.actor.id, known.actor.id, first.actor.id).Scan(&ok))
	if !ok {
		t.Fatal("unexpected enlistment")
	}
	t.Log("verified mutual leadership, two shared XP awards and recruitment of the proven second candidate")
}
