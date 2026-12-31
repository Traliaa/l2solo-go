package interlude

import (
	"slices"
	"testing"
	"time"
)

func TestBartzClanRolesCover(t *testing.T) {
	w, all := meetupFixture(t)
	tank, dd, heal := all[0], all[1], all[2]
	tank.actor.clan = clanRecord{id: tank.actor.id, name: "Alpha", leader: true}
	p := &huntingParty{members: []*play{tank, dd, heal}}
	if !p.preferClanRole(tank, dd, heal) || p.preferClanRole(tank, heal, dd) || p.preferClanRole(tank, heal, all[3]) || !p.preferClanRole(tank, all[4], dd) || p.preferClanRole(tank, dd, all[4]) {
		t.Fatal("missing or duplicate roles")
	}
	p.members[2] = all[4]
	if got := w.clanRecruitChoice(p, tank, time.Now(), false); got != dd {
		t.Fatal("queue")
	}
	dd.actor.clan = clanRecord{id: tank.actor.id, name: "Alpha"}
	if !p.preferClanRole(tank, all[5], heal) || w.clanRecruitChoice(p, tank, time.Now(), false) != all[4] {
		t.Fatal("existing clan core or only candidate")
	}
}

func TestBartzClanRoles(t *testing.T) {
	for _, why := range []string{"healer", "off", "recruit off", "world", "qa", "pilot", "local", "human", "protected", "outsider", "tier", "promise", "reliable damage", "both reliable", "reliable healer", "regulars off", "clan"} {
		t.Run(why, func(t *testing.T) {
			w, all := meetupFixture(t)
			lead, first, healer := all[0], all[1], all[2]
			t.Setenv(clanRolesFlag, "1")
			t.Setenv("L2SOLO_BARTZ_CLAN_RECRUIT", "1")
			t.Setenv(clanRegularsFlag, "1")
			t.Setenv(bartzPromiseFlag, "")
			w.g.nobleSkills = []skillDefinition{{ID: 1323}}
			p := &huntingParty{members: []*play{lead, first, healer}}
			w.parties = []*huntingParty{p}
			now := time.Now()
			reliable := func(m *play) {
				meetupExperience(t, w, []*play{lead, m}, nil)
				meetupExperience(t, w, []*play{m, lead}, nil)
				if !w.clanRegular(lead.actor, m.actor) {
					t.Fatal("missing mutual record")
				}
			}
			want := first
			switch why {
			case "healer":
				want = healer
			case "off":
				t.Setenv(clanRolesFlag, "")
			case "recruit off":
				t.Setenv("L2SOLO_BARTZ_CLAN_RECRUIT", "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				w.qa = true
			case "pilot":
				healer.qaPilot = true
			case "local":
				healer.localMapBot = true
			case "human":
				healer.worldBot = false
			case "protected":
				first.user = "world1_trio_1"
			case "outsider":
				healer.user = "other"
			case "tier":
				healer.selected.Xp = 4700
			case "clan":
				healer.actor.clan = clanRecord{id: 42, name: "Rivals"}
			case "promise":
				t.Setenv(bartzPromiseFlag, "1")
				h := &participant{id: 101, clan: clanRecord{id: 101, name: "Wolf", leader: true}}
				h.here.Store(&presence{})
				w.g.mu.Lock()
				w.g.chat[h] = make(chan packet, 1)
				w.g.promiseGuildHelpLocked(healer.actor, h, now)
				w.g.mu.Unlock()
			case "reliable damage":
				reliable(first)
			case "both reliable":
				reliable(first)
				reliable(healer)
				want = healer
			case "reliable healer":
				reliable(healer)
				want = healer
			case "regulars off":
				reliable(first)
				t.Setenv(clanRegularsFlag, "")
				want = healer
			}
			lead.actor.clan = clanRecord{id: lead.actor.id, name: "Alpha", leader: true}
			if got := w.clanRecruitChoice(p, lead, now, w.g.bartzPromiseEnabled()); got != want || !slices.Equal(p.members, []*play{lead, first, healer}) {
				t.Fatal("unexpected candidate or order")
			}
		})
	}
}

func testClanRolesStorage(t *testing.T, w *worldTrio, now time.Time) {
	t.Helper()
	p := w.parties[0]
	lead, first, healer := p.members[0], p.members[1], p.members[2]
	roster := lead.actor.roster()
	t.Setenv(clanRolesFlag, "")
	if w.clanRecruitChoice(p, lead, now, false) != first || healer.selected.ClassID != 15 {
		t.Fatal("expected caster before healer")
	}
	t.Setenv(clanRolesFlag, "1")
	if got, err := w.tryBartzClanRecruit(now); err != nil || got != p || healer.actor.bartzClanID() != lead.actor.id || healer.actor.clan.leader || first.actor.clan.id != 0 {
		t.Fatal("healer admission", err)
	}
	if roster == nil || lead.actor.roster() != roster || !slices.Equal(roster.members, []*participant{lead.actor, first.actor, healer.actor}) || !slices.Equal(p.members, []*play{lead, first, healer}) {
		t.Fatal("party changed")
	}
	var ok bool
	err := w.g.db.QueryRowContext(t.Context(), `SELECT
 (SELECT count(*) FROM interlude_members WHERE clan=$1)=2
 AND (SELECT count(*) FROM interlude_members WHERE clan=$1 AND member IN ($1,$2))=2
 AND NOT EXISTS(SELECT FROM interlude_members WHERE member=$3)
 AND (SELECT quantity FROM interlude_items WHERE character_id=$3 AND item_id=57)=100000`, lead.actor.id, healer.actor.id, first.actor.id).Scan(&ok)
	if err != nil || !ok || first.count(57) != 100000 {
		t.Fatal("membership or wallet", err)
	}
	t.Log("healer recruited before caster, actual party order and wallet unchanged")
}
