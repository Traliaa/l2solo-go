package interlude

import "slices"

// CT0 MagicSkillUse already carries the final cast time in milliseconds,
// including weapon speed and shots. SetupGauge is local to the caster.
// Inspect only the player's own packets, never relay an observer's copy.
func (s *play) send(msgs ...packet) error {
	return s.sendWithArea(nil, msgs...)
}

func (s *play) sendWithArea(area *impact, msgs ...packet) error {
	if !s.inside || s.actor == nil || s.actor.mapBot || s.selected == nil {
		return s.stream.send(msgs...)
	}
	for len(msgs) > 0 {
		msg := msgs[0]
		msgs = msgs[1:]
		var launch packet
		var targets []*npc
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
			// CT0 broadcasts both packets at cast start. Keep them together
			// in the observer queue, including for the selected player.
			if area != nil {
				// Launch validation compacts h.targets in place 400 ms before impact.
				targets = slices.Clone(area.targets)
				launch = areaLaunch(s.actor.id, area.spell, targets)
				area = nil
			} else if len(msgs) > 0 && matchingLaunch(msg, msgs[0]) {
				launch, msgs = msgs[0], msgs[1:]
			}
			if launch != nil {
				if err := s.stream.send(launch); err != nil {
					return err
				}
			}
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
		if targets != nil {
			at := position(s.selected)
			if target == s.actor.id || s.visible[target] != nil {
				s.queueVisualAt(at, at, &animation{mob: s.visible[target], msg: msg, launch: launch, targets: targets})
			}
		} else if target == s.actor.id {
			s.queueVisual(msg, launch, nil, nil)
		} else if n := s.visible[target]; n != nil {
			s.queueVisual(msg, launch, n, nil)
		} else if s.seat != nil && launch != nil && enemyMagic(int32(le.Uint32(launch[5:]))) {
			// The target may be the opponent's summon, which has no peer entry.
			if v := s.enemyView(target); v != nil {
				at := position(s.selected)
				s.queueVisualAt(at, at, &animation{recipient: s.seat.opponent, matchTarget: v.seat, targetLife: v.generation, msg: msg, launch: launch})
			}
		} else if peer := s.peers[target].actor; peer != nil && s.seat == nil {
			s.queueVisual(msg, launch, nil, peer)
		}
	}
	return nil
}

func matchingLaunch(use, launch packet) bool {
	return len(launch) == 21 && launch[0] == 0x76 && le.Uint32(launch[13:]) == 1 &&
		le.Uint32(launch[1:]) == le.Uint32(use[1:]) && le.Uint32(launch[17:]) == le.Uint32(use[5:]) &&
		le.Uint64(launch[5:]) == le.Uint64(use[9:])
}

func areaLaunch(caster int32, w *attackSkill, targets []*npc) packet {
	msg := make(packet, 1, 17+4*len(targets))
	msg[0] = 0x76
	msg = msg.ints(caster, w.id, w.rank, int32(len(targets)))
	for _, n := range targets {
		msg = msg.ints(n.id)
	}
	return msg
}
