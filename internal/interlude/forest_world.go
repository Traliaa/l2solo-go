package interlude

import (
	"sync"
	"time"
)

// Tifaren and the well each have one active encounter per game world.
// The lock serializes their availability checks with quest commits.
type forestWorld struct {
	duke                 *npc
	dukeEnd              time.Time
	mu                   sync.Mutex
	priest, well         *npc
	owner, caller        int32
	priestEnd, wellStart time.Time
	released             bool
}

func (s *play) forestDialog(n *npc, x *dwarfStep) error {
	f := &s.game.forest
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	s.expireForest(now)
	if x.n == 31524 && (n != f.duke || !now.Before(f.dukeEnd)) || x.n == 31528 && n != f.priest {
		return errRefused
	}
	x.forest.dukeBusy = now.Before(f.dukeEnd.Add(-2 * time.Second))
	x.forest.priestBusy = f.priest != nil
	x.forest.priestOwner = f.owner == s.actor.id && !f.released
	x.forest.wellBusy = f.well != nil
	if err := s.runDwarf(x); err != nil {
		return err
	}
	w := &s.game.spirits
	now = time.Now()
	if x.forest.dig && s.digUntil.IsZero() {
		s.digUntil = now.Add(10 * time.Second)
	}
	switch x.forest.summon {
	case 31524:
		f.dukeEnd = now.Add(time.Minute)
		w.mu.Lock()
		f.duke = s.game.spawnTemporaryLocked(s.game.dwarves.summons[31524], point{51432, -54570, -3136}, f.dukeEnd)
		w.mu.Unlock()
		s.forestSpeech(f.duke, 23, 0)
	case 31528:
		f.owner, f.priestEnd, f.released = s.actor.id, now.Add(120*time.Second), false
		w.mu.Lock()
		f.priest = s.game.spawnTemporaryLocked(s.game.dwarves.summons[31528], point{38354, -49777, -1128}, f.priestEnd)
		w.mu.Unlock()
		s.forestActive = true
		s.forestSpeech(f.priest, 22, 0)
	case 27217:
		f.caller, f.wellStart = s.actor.id, now
		w.mu.Lock()
		f.well = s.game.spawnTemporaryLocked(s.game.dwarves.summons[27217], point{34706, -54590, -2054}, now.Add(120*time.Second))
		f.well.hate = map[*participant]int64{s.actor: 99999}
		w.mu.Unlock()
		s.forestActive = true
	}
	if n == f.priest && x.page == "31528-08.htm" {
		f.released, f.priestEnd = true, now.Add(3*time.Second)
		w.mu.Lock()
		w.live[n] = f.priestEnd
		w.mu.Unlock()
	}
	return nil
}

func (s *play) expireForest(now time.Time) {
	f := &s.game.forest
	if f.priest != nil && !now.Before(f.priestEnd) {
		if !f.released {
			s.forestSpeech(f.priest, 22, 1)
		}
		s.game.spirits.claim(f.priest, now)
		f.priest, f.owner = nil, 0
	}
	if f.well != nil && !now.Before(f.wellStart.Add(120*time.Second)) {
		s.dropWell(now)
	}
}

func (s *play) dropWell(now time.Time) {
	f := &s.game.forest
	n := f.well
	n.mu.Lock()
	n.hp = 0
	n.mu.Unlock()
	s.game.spirits.claim(n, now)
	f.well, f.caller = nil, 0
}

func (s *play) forestTick(now time.Time) {
	f := &s.game.forest
	f.mu.Lock()
	defer f.mu.Unlock()
	s.expireForest(now)
	s.forestActive = f.owner == s.actor.id || f.caller == s.actor.id
}

func (s *play) leaveForest() {
	f := &s.game.forest
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.priest != nil && f.owner == s.actor.id {
		s.game.spirits.claim(f.priest, time.Now())
		f.priest, f.owner = nil, 0
	}
	if f.well != nil && f.caller == s.actor.id {
		s.dropWell(time.Now())
	}
	s.forestActive = false
}

func (s *play) hitWell(n *npc, now time.Time, killed bool) error {
	f := &s.game.forest
	f.mu.Lock()
	defer f.mu.Unlock()
	s.expireForest(now)
	if n != f.well {
		return nil
	}
	if killed {
		defer s.dropWell(now)
	}
	if s.journal[22] != 10 {
		return nil
	}
	action := "hit"
	if !now.Before(f.wellStart.Add(90 * time.Second)) {
		action = "active"
	}
	return s.runDwarf(&dwarfStep{q: 22, n: 27217, action: action})
}
