package interlude

import (
	"context"
	"log/slog"
	"os"
	"time"
)

// TravelLog snapshots one selected NORMAL link, not each candidate. Slots
// exist only within a single trip. Both IDs are NPC templates. No account,
// character, position, packet, or session reference is retained.
type raidJourney struct {
	at                          time.Time
	boss, gate                  int32
	index                       int
	paid                        [3]int32
	landed                      int
	started, uncertain, walking bool
}

func (w *worldTrio) raidJourney(l *raidGate, now time.Time) *raidJourney {
	if w.qa || w.g.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_TRAVEL_LOG") != "1" ||
		os.Getenv("L2SOLO_BARTZ_RAID_ROUTE") != "1" || os.Getenv("L2SOLO_BARTZ_RAID_TRAVEL") != "1" || os.Getenv("L2SOLO_BARTZ_RAID") != "1" {
		return nil
	}
	p := l.seat.party
	if p.raid.routeBoss != nil || l.dest.Fee <= 0 || len(p.members) != 3 || l.seat.raid.roster == nil || len(l.seat.raid.roster.members) != 3 {
		return nil
	}
	for _, s := range p.members {
		if s == nil || s.game != w.g || !s.worldBot || s.qaPilot || s.localMapBot || s.actor == nil || !s.actor.mapBot || s.actor.roster() != l.seat.raid.roster {
			return nil
		}
	}
	return &raidJourney{at: now, boss: l.boss.data.ID, gate: l.gate.data.ID, index: l.index}
}

// Owned exclusively by the world loop. The bounded queue is drained on
// return from partyTick (including errors) and on shutdown. No worker,
// separate files or retry that could duplicate a fare.
const travelLogLimit = 64

type bartzTravelLog struct {
	pending           []raidJourney
	dropped, failures uint64
	sink              slog.Handler
}

func (l *bartzTravelLog) append(j raidJourney) {
	if len(l.pending) == travelLogLimit {
		l.dropped++
		return
	}
	l.pending = append(l.pending, j)
}

func (l *bartzTravelLog) flush() {
	if len(l.pending) == 0 {
		return
	}
	defer func() { clear(l.pending); l.pending = l.pending[:0] }()
	handler := l.sink
	if handler == nil {
		handler = slog.Default().Handler()
	}
	ctx := context.Background()
	if !handler.Enabled(ctx, slog.LevelInfo) {
		return
	}
	var started, uncertain, walking, paid, landed int
	var adena int64
	first := l.pending[0]
	same := true
	for _, j := range l.pending {
		if j.started {
			started++
		}
		if j.uncertain {
			uncertain++
		}
		if j.walking {
			walking++
		}
		landed += j.landed
		for _, fee := range j.paid {
			if fee > 0 {
				paid++
				adena += int64(fee)
			}
		}
		if j.boss != first.boss || j.gate != first.gate || j.index != first.index {
			same = false
		}
	}
	r := slog.NewRecord(first.at, slog.LevelInfo, "CT0 raid travel", 0)
	r.Add("selected", len(l.pending), "refused", len(l.pending)-started, "started", started, "uncertain", uncertain, "paid", paid, "adena", adena, "landed", landed, "walking", walking, "dropped_total", l.dropped, "failures_total", l.failures)
	if same {
		r.Add("boss", first.boss, "gate", first.gate, "normal", first.index)
	}
	if err := handler.Handle(ctx, r); err != nil {
		l.failures++
	}
}
