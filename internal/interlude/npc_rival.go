package interlude

import (
	"math"
	"math/rand/v2"
	"time"
)

// The quest owner drives one AI clock. Other sessions only consult the
// attacker's threat threshold under npc.mu and receive sector animations.
type scriptFight struct {
	started bool
	target  *npc
	start   time.Time
}

func (s *play) startFight(a, b *npc, start time.Time) {
	if a == b || !a.monster() || b.data.Type != "Folk" {
		return
	}
	if s.career.fights == nil {
		s.career.fights = make(map[*npc]scriptFight)
	}
	s.career.fights[a] = scriptFight{target: b, start: start}
}

func (s *play) clearFight(a *npc) {
	delete(s.career.fights, a)
	a.mu.Lock()
	a.scriptedHate = 0
	a.mu.Unlock()
}

func (s *play) scriptFights(now time.Time) error {
	for a, f := range s.career.fights {
		if now.Before(f.start) {
			continue
		}
		b := f.target
		if !now.Before(f.start.Add(120*time.Second)) || !nearCell(cellID(a.location()), cellID(b.location())) {
			s.clearFight(a)
			continue
		}
		if !f.started {
			a.mu.Lock()
			a.scriptedHate = 99999
			a.mu.Unlock()
			f.started = true
			s.career.fights[a] = f
		}
		msg := s.fightSwing(a, b, now, rand.Int32N)
		if msg == nil {
			continue
		}
		s.queueAttack(a, b, a.location(), b.location(), msg)
		if s.visible[a.id] == a && s.visible[b.id] == b {
			if err := s.send(msg); err != nil {
				return err
			}
		}
	}
	return nil
}

// AbstractSagaQuest and Q00227 only give hate to the monster. FolkStatus
// ignores reduceHp, so there is no return hit, kill, XP or quest callback.
func (s *play) fightSwing(a, b *npc, now time.Time, roll func(int32) int32) packet {
	p, heading := b.pose()
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.hp <= 0 || a.resolving {
		return nil
	}
	if a.scriptedHate == 0 || a.enemy() != nil || now.Before(a.ready) || a.victim != nil || s.game.geo == nil {
		return nil
	}
	a.tickCurses(now)
	for _, slot := range []string{"SLEEP", "STUN", "PARALYZE", "TURN_STONE"} {
		if _, ok := a.curses[slot]; ok {
			return nil
		}
	}
	// AttackableAI.checkTarget does not chase a non-autoattackable Folk.
	if distance2(a.location(), p) > float64(a.data.Stats.Attack.Reach)+math.Trunc(a.data.Radius.Value)+math.Trunc(b.data.Radius.Value) {
		return nil
	}
	d := b.data
	t := template{defence: math.Trunc(d.Stats.Defence.Physical) * float64(d.Level+89) / 100, evasion: accuracy(d.Stats.Dex, d.Level, 0)}
	msg, _ := s.swingAt(a, now, roll, meleeTarget{id: b.id, pos: p, heading: heading, radius: d.Radius.Value, stats: t})
	return msg
}
