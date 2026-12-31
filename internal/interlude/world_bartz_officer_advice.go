package interlude

import (
	"context"
	"database/sql"
	"log/slog"
	"time"

	"l2solo/internal/storage"
)

// Officer.earned and qualifies. No CT0 equivalent of a witnessed council
// decision is assumed. The only output is advice, never a rank or power.
type officerAdvice struct {
	candidate, speaker           *play
	supporters, points, evidence int
}

func (a officerAdvice) qualifies(opinion int) bool {
	return a.supporters >= 3 && a.points >= 60 && a.evidence >= 3 && opinion >= 0
}
func (a officerAdvice) better(b officerAdvice) bool {
	switch {
	case b.candidate == nil:
		return true
	case a.points != b.points:
		return a.points > b.points
	case a.evidence != b.evidence:
		return a.evidence > b.evidence
	case a.supporters != b.supporters:
		return a.supporters > b.supporters
	default:
		return a.candidate.actor.id < b.candidate.actor.id
	}
}
func (book *officerBook) choose(l *play, team map[int32]*play, now time.Time) officerAdvice {
	var best officerAdvice
	for _, s := range team {
		if s == l || s.actor.clan.leader || s.base().level < 40 || !s.bartzClanFree(now) {
			continue
		}
		a := officerAdvice{candidate: s}
		for _, b := range team {
			if s.actor.id == b.actor.id {
				continue
			}
			v := book.links[officerPair(s, b)]
			score := v.value(now)
			if score < 14 {
				continue
			}
			a.supporters++
			a.points += min(35, score)
			a.evidence += min(2, v.leads+v.wins+v.aids/3+v.delves/5)
			if b != l && (a.speaker == nil || b.actor.id < a.speaker.actor.id) {
				a.speaker = b
			}
		}
		if a.qualifies(book.links[officerPair(s, l)].value(now)) && a.better(best) {
			best = a
		}
	}
	return best
}

func (w *worldTrio) recommendOfficer(now time.Time) {
	book := &w.clanPlans.officers
	if !w.officerEnabled() || now.Before(book.next) {
		return
	}
	book.next = now.Add(30 * time.Second)
	for id, f := range book.fights {
		if now.Sub(f.start) > 10*time.Minute || f.roster.Value() == nil {
			delete(book.fights, id)
		}
	}
	for k, l := range book.links {
		if !l.last.IsZero() && now.Sub(l.last) > 115*24*time.Hour {
			delete(book.links, k)
		}
	}
	for k, until := range book.offered {
		if !now.Before(until) {
			delete(book.offered, k)
		}
	}
	if len(book.links) < 3 || w.g.db == nil || w.g.q == nil {
		return
	}
	groups := make(map[int32]map[int32]*play)
	for _, s := range w.members {
		if !w.officerBot(s) || s.actor.clan.rank < 3 {
			continue
		}
		clan := s.actor.clan.id
		if groups[clan] == nil {
			groups[clan] = make(map[int32]*play)
		}
		groups[clan][s.actor.id] = s
	}
	for _, leader := range w.members {
		if !w.officerBot(leader) || !leader.actor.clan.leader {
			continue
		}
		id := leader.actor.id
		team := groups[id]
		if len(team) < 4 || team[id] != leader || !leader.bartzClanFree(now) {
			continue
		}
		choice := book.choose(leader, team, now)
		if choice.candidate == nil {
			continue
		}
		key := [2]int32{id, choice.candidate.actor.id}
		if now.Before(book.offered[key]) {
			continue
		}
		if !w.officerVerified(leader, team, now) {
			continue
		}
		if w.sendOfficerAdvice(leader, team, choice) {
			if book.offered == nil {
				book.offered = make(map[[2]int32]time.Time)
			}
			book.offered[key] = now.Add(24 * time.Hour)
			slog.Info("CT0 bot officer recommendation", "leader", id, "candidate", key[1], "supporters", choice.supporters)
		}
		return
	}
}

func (w *worldTrio) officerVerified(l *play, team map[int32]*play, now time.Time) bool {
	ctx, cancel := context.WithTimeout(l.ctx, 3*time.Second)
	defer cancel()
	err := l.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		id := l.actor.id
		c, err := q.LockClan(ctx, id)
		if err != nil {
			return err
		}
		if c.Leader != id || c.Name != l.actor.clan.name || c.Rank != l.actor.clan.rank || c.Rank < 3 || len(team) > int(clanCapacity(c.Rank)) {
			return errRefused
		}
		rows, err := q.ClanRoster(ctx, id)
		if err != nil {
			return err
		}
		if len(rows) != len(team) {
			return errRefused
		}
		seen := make(map[int32]bool)
		for _, row := range rows {
			s := team[row.ObjectID]
			if seen[row.ObjectID] || !w.officerBot(s) || row.Leader != id || row.Rank != c.Rank || row.ClanName != c.Name || row.Name != s.actor.name || row.ClassID != s.selected.ClassID {
				return errRefused
			}
			seen[row.ObjectID] = true
			chars, err := q.InterludeCharacters(ctx, s.user)
			if err != nil {
				return err
			}
			if len(chars) != 1 || chars[0].ObjectID != row.ObjectID || chars[0].OwnerName != s.user {
				return errRefused
			}
		}
		return checkClanSiegeWindow(ctx, q, id, now)
	})
	return err == nil
}

func (w *worldTrio) sendOfficerAdvice(l *play, team map[int32]*play, a officerAdvice) bool {
	g := w.g
	g.mu.Lock()
	defer g.mu.Unlock()
	count := 0
	for m, in := range g.chat {
		if m.clan.id != l.actor.id {
			continue
		}
		s := team[m.id]
		if s == nil || s.actor != m || in == nil || in != s.inbox || !m.worldHunter || !m.mapBot || m.here.Load() == nil || m.bartzClanID() != l.actor.id || m.clan.rank != l.actor.clan.rank || m.clan.name != l.actor.clan.name {
			return false
		}
		count++
	}
	if count != len(team) || a.speaker == nil {
		return false
	}
	sender := a.speaker.actor
	return g.partySend(l.actor, packet{0x4a}.ints(sender.id, 2).text(sender.name).text("[Бот] Предлагаю обсудить кандидатуру "+a.candidate.actor.name+" на роль офицера по набору."))
}
