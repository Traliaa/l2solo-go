package interlude

// CT0 MagicSkillUse already carries the final cast time in milliseconds,
// including weapon speed and shots. SetupGauge is local to the caster.
// Inspect only the player's own packets, never relay an observer's copy.
func (s *play) send(msgs ...packet) error {
	if !s.inside || s.actor == nil || s.actor.mapBot || s.selected == nil {
		return s.stream.send(msgs...)
	}
	for _, msg := range msgs {
		if err := s.stream.send(msg); err != nil {
			return err
		}
		if len(msg) < 5 || (msg[0] != 0x48 && msg[0] != 0x76 && msg[0] != 0x49) || int32(le.Uint32(msg[1:])) != s.actor.id {
			continue
		}
		target := s.actor.id
		switch msg[0] {
		case 0x48:
			if len(msg) != 53 {
				continue
			}
			target = int32(le.Uint32(msg[5:]))
			if duration := int32(le.Uint32(msg[17:])); duration > 0 {
				if err := s.stream.send(packet{0x6d}.ints(0, duration, duration)); err != nil {
					return err
				}
			}
		case 0x76:
			if len(msg) != 21 || le.Uint32(msg[13:]) != 1 {
				continue
			}
			target = int32(le.Uint32(msg[17:]))
		}
		if target == s.actor.id {
			s.queueVisual(msg, nil, nil)
		} else if n := s.visible[target]; n != nil {
			s.queueVisual(msg, n, nil)
		} else if peer := s.peers[target].actor; peer != nil && s.seat == nil {
			// Match opponents receive the animation through their combat seat.
			s.queueVisual(msg, nil, peer)
		}
	}
	return nil
}
