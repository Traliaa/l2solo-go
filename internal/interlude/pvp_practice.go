package interlude

import (
	"context"
	"time"

	"l2solo/internal/storage"
)

// Optional loopback-only harness. Both live GM sessions must select each
// other and explicitly request the same mode. No rank, rewards or PK changes.
type practiceRequest struct {
	target *participant
	mode   string
	until  time.Time
}

func (s *play) practiceCommand(cmd string) error {
	g := s.game
	actor := s.actor
	reply := func(text string) error { return s.send(packet{0x64}.ints(1983, 1, 0).text(text)) }
	if cmd == "//test_end" {
		g.mu.Lock()
		actor.request = practiceRequest{}
		if seat := actor.match.Load(); seat != nil && seat.practice {
			g.endMatchLocked(actor, seat)
		}
		g.mu.Unlock()
		return s.syncMatch()
	}
	peer := s.peers[s.target].actor
	if peer == nil || peer == actor || !peer.view.Load().selectable(position(s.selected)) {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, time.Second)
	defer cancel()
	ok, err := g.q.CharacterGM(ctx, storage.CharacterGMParams{ObjectID: peer.id, OwnerName: peer.owner})
	if err != nil || !ok {
		return s.send(packet{37})
	}
	g.mu.Lock()
	if g.chat[actor] == nil || g.chat[peer] == nil || actor.match.Load() != nil || peer.match.Load() != nil {
		g.mu.Unlock()
		return s.send(packet{37})
	}
	now := time.Now()
	invite := peer.request
	if invite.target != actor || invite.mode != cmd || !now.Before(invite.until) {
		actor.request = practiceRequest{peer, cmd, now.Add(30 * time.Second)}
		g.mu.Unlock()
		return reply("Waiting for the other GM to confirm the same mode.")
	}
	_, err = g.beginPairLocked(actor, peer, cmd == "//test_olympiad", true)
	g.mu.Unlock()
	if err != nil {
		return s.send(packet{37})
	}
	return s.syncMatch()
}
