package interlude

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"l2solo/internal/storage"
)

// Standings belong to world-one service identities only. The day and
// season are UTC, and the same two opponents can score once per day.
type arenaScore struct{ class, games, wins int32 }

func (r arenaScore) points() int32 { return 3*r.wins - r.games }

type botLeague struct {
	month, day int32
	next       time.Time
	scores     map[int32]arenaScore
	heroes     map[int32]int32
	played     map[[2]int32]bool
	queue      map[int32]time.Time
	fights     []*arenaFight
}
type arenaFight struct {
	a, b          *play
	first, second *matchSeat
	end           func()
	until         time.Time
	day           int32
}

func pairKey(a, b int32) [2]int32 { return [2]int32{min(a, b), max(a, b)} }
func scoreFight(scores map[int32]arenaScore, r storage.BotOlympiad) {
	a, b := scores[r.Winner], scores[r.Loser]
	a.class, b.class = r.WinnerClass, r.LoserClass
	a.games++
	a.wins++
	b.games++
	scores[r.Winner], scores[r.Loser] = a, b
}
func champions(rows []storage.BotOlympiad) map[int32]int32 {
	scores := map[int32]arenaScore{}
	for _, r := range rows {
		scoreFight(scores, r)
	}
	champs := map[int32]int32{}
	for id, r := range scores {
		if r.games < 10 || r.wins == 0 {
			continue
		}
		old := champs[r.class]
		prev := scores[old]
		if old == 0 || r.points() > prev.points() || r.points() == prev.points() && (r.wins > prev.wins || r.wins == prev.wins && id < old) {
			champs[r.class] = id
		}
	}
	return champs
}
func arenaDay(now time.Time) int32 {
	y, m, d := now.UTC().Date()
	return int32(y*10000 + int(m)*100 + d)
}
func (l *botLeague) load(ctx context.Context, g *Game, now time.Time) error {
	day := arenaDay(now)
	if day == l.day {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if day/100 != l.month {
		y, m, _ := now.UTC().Date()
		prev := arenaDay(time.Date(y, m, 0, 0, 0, 0, 0, time.UTC)) / 100
		past, err := g.q.BotFights(ctx, prev)
		if err != nil {
			return err
		}
		l.heroes = champions(past)
	}
	rows, err := g.q.BotFights(ctx, day/100)
	if err != nil {
		return err
	}
	l.day, l.month = day, day/100
	l.scores = map[int32]arenaScore{}
	l.played = map[[2]int32]bool{}
	l.queue = map[int32]time.Time{}
	for _, r := range rows {
		scoreFight(l.scores, r)
		if r.FightDay == day {
			l.played[pairKey(r.Winner, r.Loser)] = true
		}
	}
	return nil
}
func (l *botLeague) finish(ctx context.Context, g *Game, f *arenaFight) error {
	defer f.end()
	if f.first.defeated == f.second.defeated {
		return nil
	}
	a, b := f.a, f.b
	if f.first.defeated {
		a, b = b, a
	}
	r := storage.BotOlympiad{FightDay: f.day, Winner: a.actor.id, Loser: b.actor.id, WinnerClass: a.selected.ClassID, LoserClass: b.selected.ClassID}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	n, err := g.q.RecordBotFight(ctx, storage.RecordBotFightParams(r))
	if err == nil && n == 1 && f.day == l.day {
		scoreFight(l.scores, r)
		l.played[pairKey(r.Winner, r.Loser)] = true
	}
	return err
}
func (l *botLeague) stop() {
	for _, f := range l.fights {
		f.end()
	}
	*l = botLeague{}
}

func (t *worldTrio) olympiad(ctx context.Context, now time.Time) error {
	l := &t.league
	if t.g.server.ID != 1 || !t.campus.arena || len(t.members) == 0 {
		if l.day != 0 {
			l.stop()
		}
		return nil
	}
	for i := len(l.fights) - 1; i >= 0; i-- {
		f := l.fights[i]
		if f.a.actor == nil || f.b.actor == nil || f.a.actor.match.Load() != f.first || f.b.actor.match.Load() != f.second || !now.Before(f.until) || f.day != arenaDay(now) {
			l.fights[i] = l.fights[len(l.fights)-1]
			l.fights[len(l.fights)-1] = nil
			l.fights = l.fights[:len(l.fights)-1]
			if f.a.actor == nil || f.b.actor == nil {
				f.end()
				continue
			}
			if err := l.finish(ctx, t.g, f); err != nil {
				return err
			}
			continue
		}
		for _, s := range []*play{f.a, f.b} {
			if err := s.arenaTurn(now); err != nil {
				return err
			}
		}
	}
	if now.Before(l.next) {
		return nil
	}
	l.next = now.Add(5 * time.Second)
	if err := l.load(ctx, t.g, now); err != nil {
		return err
	}
	l.register(t.parties, now)
	return nil
}

func (l *botLeague) register(parties []*huntingParty, now time.Time) {
	ready := map[int32]*play{}
	var order []int32
	groups := map[int32]*huntingParty{}
	for _, p := range parties {
		busy := p.trip != nil || p.focus != nil && p.focus.health(now, 0) > 0
		for _, s := range p.members {
			if s.actor.match.Load() != nil || s.actor.pendingInvite.Load() {
				busy = true
			}
			if r := s.actor.roster(); r != nil {
				for _, member := range r.members {
					if !slices.ContainsFunc(p.members, func(bot *play) bool { return bot.actor == member }) {
						busy = true
						break
					}
				}
			}
		}
		for _, s := range p.members {
			id := s.actor.id
			hero := l.heroes[s.selected.ClassID] == id && s.activeSlot == 0 && s.journal[247] == -1
			if s.hero != hero {
				s.hero = hero
				s.publishPeer()
			}
			s.arenaStatus = ""
			if !s.worldBot || s.journal[247] != -1 || s.activeSlot != 0 || s.selected.ClassID < 88 {
				continue
			}
			r := l.scores[id]
			s.arenaStatus = fmt.Sprintf("Олимпиада: %d боёв, %d побед, %d очков.", r.games, r.wins, r.points())
			if hero {
				s.arenaStatus = "Герой класса. " + s.arenaStatus
			}
			if busy || !s.marketReady(now) || s.store != nil || s.mount != 0 || s.bazaar.visit != nil || s.managing || !s.arenaReady(s.base()) {
				continue
			}
			if l.queue[id].IsZero() {
				l.queue[id] = now
			}
			groups[id] = p
			ready[id] = s
			order = append(order, id)
		}
	}
	for id := range l.queue {
		if ready[id] == nil {
			delete(l.queue, id)
		}
	}
	// Only consider peers already visible to both sessions.
	slices.SortFunc(order, func(a, b int32) int {
		if diff := l.queue[a].Compare(l.queue[b]); diff != 0 {
			return diff
		}
		return cmp.Compare(a, b)
	})
	for _, id := range order {
		s := ready[id]
		if l.queue[id].IsZero() {
			continue
		}
		if s.actor.match.Load() != nil {
			continue
		}
		var best *play
		var cost int64
		for other, peer := range s.peers {
			b := ready[other]
			if b == nil || groups[id] == groups[other] || b.actor.roster() != nil && b.actor.roster() == s.actor.roster() || l.queue[other].IsZero() || peer.actor != b.actor || b.peers[id].actor != s.actor || l.played[pairKey(id, other)] {
				continue
			}
			from, to := position(s.selected), position(b.selected)
			if distance3(from, to) > 900 || !s.game.geo.canSeeTarget(from, to) {
				continue
			}
			gap := l.scores[id].points() - l.scores[other].points()
			score := int64(max(gap, -gap))*10 - int64(now.Sub(l.queue[other])/time.Second)
			if s.selected.ClassID != b.selected.ClassID {
				score += 15
			}
			if best == nil || score < cost || score == cost && other < best.actor.id {
				best, cost = b, score
			}
		}
		if best == nil {
			continue
		}
		end, err := s.game.BeginPvP(id, best.actor.id, true)
		if err != nil {
			continue
		}
		for _, fighter := range []*play{s, best} {
			delete(l.queue, fighter.actor.id)
			for _, member := range groups[fighter.actor.id].members {
				delete(l.queue, member.actor.id)
			}
		}
		l.fights = append(l.fights, &arenaFight{a: s, b: best, first: s.actor.match.Load(), second: best.actor.match.Load(), end: end, until: now.Add(3 * time.Minute), day: l.day})
	}
}
