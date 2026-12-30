package interlude

import "os"

func (g *Game) bartzClanEnabled() bool {
	return g != nil && g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_CLAN") == "1"
}

// CT0 LiveClan identifies the clan by the founder's character ID. Never
// infer membership from names, party slots or the bot account prefix.
func (a *participant) bartzClanID() int32 {
	c := a.clan
	if c.id <= 0 || c.leader != (a.id == c.id) || !clanName.MatchString(c.name) {
		return 0
	}
	return c.id
}

type bartzClans map[*play]struct{ clan, level int32 }

// Take a fresh snapshot for each formation pass. Previous parties have
// already been retained by formTeams; never disband them to unite a clan.
func (t *worldTrio) bartzClanTeam(sessions []*play) bartzClans {
	if t.qa || !t.g.bartzClanEnabled() {
		return nil
	}
	var clans bartzClans
	t.g.mu.Lock()
	defer t.g.mu.Unlock()
	for _, s := range sessions {
		a := s.actor
		if a == nil || !a.worldHunter || t.g.chat[a] == nil || a.here.Load() == nil {
			continue
		}
		id := a.bartzClanID()
		if id == 0 {
			continue
		}
		if clans == nil {
			clans = make(bartzClans)
		}
		clans[s] = struct{ clan, level int32 }{id, a.matchLevel()}
	}
	return clans
}

// ClanMeeting only redirects free candidates. Prefer a clanmate after
// role selection. Preserve the level and job constraints of PARTY, and
// leave an already preferred clanmate in place when MEMORY is enabled.
func (c bartzClans) prefer(team, queue []*play, at int, fit bartzPartyFit) {
	lead := team[0]
	first := queue[at]
	clan := c[lead].clan
	if clan == 0 || c[first].clan == clan || bartzProtected(lead) || bartzProtected(first) || first.actor == nil || first.actor.roster() != nil || first.actor.pendingInvite.Load() {
		return
	}
	lo, hi := c[lead].level, c[lead].level
	for _, s := range team[1:] {
		if s.actor == nil {
			return
		}
		l := s.actor.matchLevel()
		lo, hi = min(lo, l), max(hi, l)
	}
	if lo <= 0 {
		return
	}
	for i, s := range queue {
		r := c[s]
		if r.clan != clan || bartzProtected(s) || fit != nil && fit[first] != fit[s] || s.actor.roster() != nil || s.actor.pendingInvite.Load() || s.actor.match.Load() != nil {
			continue
		}
		if r.level <= 0 || max(hi, r.level)-min(lo, r.level) > bartzPartySpan {
			continue
		}
		queue[at], queue[i] = queue[i], queue[at]
		return
	}
}
