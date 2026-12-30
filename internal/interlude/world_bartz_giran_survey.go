package interlude

import (
	"slices"
	"time"
)

type giranSurvey struct {
	next    time.Time
	average int32
	fair    bool
}

// GiranHold.survey. Only the aggregate survives this pass. Read published
// views under the chat roster lock, never another owner's live session.
func (m *giranSurvey) sample(g *Game, now time.Time) {
	if now.Before(m.next) {
		return
	}
	m.next = now.Add(time.Minute)
	var sum, count int64
	g.mu.Lock()
	for a, inbox := range g.chat {
		if inbox == nil || a.mapBot && !a.worldHunter || a.here.Load() == nil {
			continue
		}
		v := a.view.Load()
		if v == nil || v.dead || v.level < 1 || v.originalClass != 0 {
			continue
		}
		sum += int64(min(v.level, maximumPlayerLevel-1))
		count++
	}
	g.mu.Unlock()
	m.average = 0
	if count > 0 {
		m.average = int32((sum + count/2) / count)
	}
}

func giranExpertise(level int32) string {
	if level < 20 {
		return "NG"
	}
	if level < 40 {
		return "D"
	}
	return supplyGrade(level)
}

// GiranShift.rate: all candidates are already local, and CT0 has
// neither junior-only seats nor a Rhythm merchant profile.
func (m *giranSurvey) rate(level int32) int32 {
	level = min(level, maximumPlayerLevel-1)
	delta := level - m.average
	if delta < 0 {
		delta = -delta
	}
	score := min(delta, 60) * 4
	if giranExpertise(m.average) != giranExpertise(level) {
		score += 36
	}
	return score
}

func (t *worldTrio) localStallCandidate(p *huntingParty, now time.Time, survey bool) *play {
	if p.trip != nil || p.focus != nil || len(p.members) != 1 {
		return nil
	}
	s := p.members[0]
	if t.giranTravelBusy(p) || !t.peerFree(s, now) || s.actor.roster() != nil || now.Before(s.bazaar.reopen) {
		return nil
	}
	if survey && (s.activeSlot != 0 || p.raid.boss != nil) {
		return nil
	}
	at := position(s.selected)
	if !giranCenter(at) {
		return nil
	}
	surface, ok := s.game.geo.nearest(at)
	if !ok || absDelta(surface.z, at.z) > maxStep || surface.mask != 15 || !s.shopSite() {
		return nil
	}
	return s
}

type giranCandidate struct {
	s     *play
	score int32
}

// Only sort the current window. After a ranked opening the next pass
// resumes FIFO at the old cursor, so a less popular grade gets its turn.
func (t *worldTrio) rankedStalls(now time.Time, n int) []giranCandidate {
	m := &t.giranStalls
	var pool []giranCandidate
	for i := range n {
		p := t.parties[(m.turn+i)%len(t.parties)]
		s := t.localStallCandidate(p, now, true)
		if s != nil {
			pool = append(pool, giranCandidate{s, m.survey.rate(s.base().level)})
		}
	}
	slices.SortStableFunc(pool, func(a, b giranCandidate) int { return int(a.score - b.score) })
	return pool
}
