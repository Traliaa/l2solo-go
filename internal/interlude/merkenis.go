// Adapted from CT0 Q00170_DangerousSeduction, Npc.broadcastSay and NpcSay.
package interlude

func (s *play) knowsSpeaker(msg packet) bool {
	if len(msg) < 15 || msg[0] != 0x02 || s.arrival != nil {
		return false
	}
	n := s.visible[int32(le.Uint32(msg[1:]))]
	return n != nil && n.data != nil && int32(le.Uint32(msg[9:])) == npcSpeakerID(n)
}

func npcSpeakerID(n *npc) int32 {
	id := n.data.Display
	if id == 0 {
		id = n.data.ID
	}
	return 1000000 + id
}

// runDwarf validates the previous stage under lock and publishes the new
// journal only after the transaction commits and the bag has been reloaded.
func (s *play) merkenisKill(n *npc, grant func(*dwarfStep) error) error {
	if n.data.ID != 27022 || s.journal[170] != 1 {
		return nil
	}
	x := &dwarfStep{q: 170, n: n.data.ID, action: "kill"}
	if err := grant(x); err != nil {
		return err
	}
	if s.journal[170] != 2 || x.stage != 2 || x.delta[1046] != 1 {
		return nil
	}
	msg := packet{0x02}.ints(n.id, 0, npcSpeakerID(n)).text("Send my soul to Lich King Icarus...")
	// Use NPC visibility cells, not the player chat radius. Each recipient
	// confirms the object is still known before writing the queued message.
	cell := cellID(n.location())
	g := s.game
	g.mu.Lock()
	for a := range g.chat {
		if a == s.actor || a.mapBot {
			continue
		}
		if h := a.here.Load(); h != nil && nearCell(cell, cellID(h.point)) {
			g.partySend(a, msg)
		}
	}
	g.mu.Unlock()
	if s.knowsSpeaker(msg) {
		return s.send(msg)
	}
	return nil
}
