package interlude

import (
	"context"
	"os"
	"time"
)

// State belongs to the world, not a connection. A bot relogging within
// this run keeps the same contribution cooldown, keyed by character ID.
type bartzClanWork struct {
	recruit, fund         time.Time
	recruitTurn, fundTurn int
	paid                  map[int32]time.Time
}

func (w *worldTrio) tryBartzClanWork(now time.Time) (*huntingParty, error) {
	if p, err := w.tryBartzClanRecruit(now); p != nil || err != nil {
		return p, err
	}
	return w.tryBartzClanFund(now)
}

func (w *worldTrio) bartzClanWorkEnabled(flag string) bool {
	return !w.qa && w.g != nil && w.g.server.ID == 1 && len(w.g.nobleSkills) > 0 && len(w.parties) > 0 && os.Getenv(flag) == "1"
}

// ClanLife.recruit: prefer established teammates. Require the actual
// hunting leader to be the clan founder, never an acting party deputy.
func (w *worldTrio) tryBartzClanRecruit(now time.Time) (*huntingParty, error) {
	state := &w.clanWork
	if now.Before(state.recruit) || !w.bartzClanWorkEnabled("L2SOLO_BARTZ_CLAN_RECRUIT") {
		return nil, nil
	}
	state.recruit = now.Add(5 * time.Second)
	promises := w.g.bartzPromiseEnabled()
	if promises {
		w.g.mu.Lock()
		w.g.cleanGuildPromisesLocked(now)
		w.g.mu.Unlock()
	}
	for i := range w.parties {
		index := (state.recruitTurn + i) % len(w.parties)
		p := w.parties[index]
		lead := w.bartzClanParty(p, now, false)
		if lead == nil {
			continue
		}
		mate := w.clanRecruitChoice(p, lead, now, promises)
		if mate == nil {
			continue
		}
		state.recruitTurn = (index + 1) % len(w.parties)
		state.recruit = now.Add(15 * time.Second)
		ok, err := w.bartzRecruitMate(p, lead, mate, now)
		if !ok || err != nil {
			return nil, err
		}
		return p, nil
	}
	return nil, nil
}

// ClanRoster avoids sending an invitation for a full clan. Enlist still
// checks capacity under the clan row lock when the bot actually accepts.
func (w *worldTrio) bartzRecruitMate(p *huntingParty, lead, mate *play, now time.Time) (bool, error) {
	var crew *bartzRecruitCrew
	if w.bartzClanWorkEnabled(clanCrewFlag) {
		crew = &bartzRecruitCrew{party: p, leader: lead, candidate: mate, roster: lead.actor.roster()}
		if !crew.ready(w, now) {
			return false, nil
		}
	}
	ctx, cancel := context.WithTimeout(lead.ctx, 3*time.Second)
	defer cancel()
	rows, err := lead.game.q.ClanRoster(ctx, lead.actor.id)
	if err != nil {
		return false, err
	}
	if len(rows) == 0 || rows[0].ObjectID != lead.actor.id || rows[0].ClanName != lead.actor.clan.name ||
		len(rows) >= int(clanCapacity(rows[0].Rank)) {
		return false, nil
	}
	for _, row := range rows {
		if row.ObjectID == mate.actor.id {
			if err := mate.resumeClan(); err != nil {
				return false, err
			}
			mate.publishPeer()
			return false, nil
		}
	}
	if crew != nil {
		return crew.invite(w, now)
	}
	return lead.bartzClanInvite(mate, now)
}

// ClanLife.invite uses native RequestJoinPledge and AnswerJoinPledge.
// Bind the acceptance to this inviter. An earlier player invitation,
// a refusal, or a full inbox must not turn into a different admission.
func (lead *play) bartzClanInvite(mate *play, now time.Time) (bool, error) {
	g := lead.game
	if mate == nil || mate.game != g || g.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_CLAN_RECRUIT") != "1" ||
		!lead.bartzClanFree(now) || !mate.bartzClanFree(now) || mate.actor.clan.id != 0 || !lead.actor.clan.leader || lead.actor.bartzClanID() != lead.actor.id {
		return false, nil
	}
	r := lead.actor.roster()
	if r == nil || len(r.members) != 3 || r.members[0] != lead.actor || mate.actor.roster() != r {
		return false, nil
	}
	if err := lead.processAt(lead.ctx, packet{0x24}.ints(mate.actor.id, 0), now); err != nil {
		return false, err
	}
	g.mu.Lock()
	invite := mate.actor.clanInvite
	valid := invite.clan && invite.from == lead.actor && mate.commandTime().Before(invite.until)
	g.mu.Unlock()
	if !valid {
		return false, nil
	}
	mate.clanGrowth.inviter = lead.actor
	defer func() { mate.clanGrowth.inviter = nil }()
	if err := mate.processAt(mate.ctx, packet{0x25}.ints(1), now); err != nil {
		return false, err
	}
	return mate.actor.bartzClanID() == lead.actor.id && !mate.actor.clan.leader, nil
}
