package interlude

import (
	"context"
	"l2solo/internal/storage"
	"math"
	"time"
)

func (s *play) mountChange(npcID int32) error {
	s.mount = npcID
	typ, on := int32(mountKind(npcID)), int32(1)
	if npcID == 0 {
		on = 0
	}
	p := position(s.selected)
	msg := packet{0x86}.ints(s.actor.id, on, typ, npcID+1000000, p.x, p.y, p.z)
	s.publishPeer()
	s.game.broadcast(s.actor, p, msg)
	return s.send(msg, s.info(), s.base().skillList(), location(*s.selected))
}
func (s *play) canRide() bool {
	return s.ownsCharacter() && !s.sitting && s.stall == nil && !s.managing && s.auto == nil && len(s.pending) == 0 && len(s.move.path) == 0 && s.actor.match.Load() == nil && s.fishingSession == nil && !s.controlled(s.commandTime(), true)
}
func (s *play) ride() error {
	fail := func() error { return s.send(packet{37}) }
	if !s.canRide() {
		return fail()
	}
	if s.mount != 0 {
		if s.mount == 12621 {
			p := position(s.selected)
			if s.game.gludio == nil || insideAreas(s.game.gludio.NoLanding)(p.x, p.y, p.z) {
				return fail()
			}
			if !s.landMount() {
				return fail()
			}
		}
		return s.mountChange(0)
	}
	if s.pet.dead || s.pet.id == 0 || !s.hasPetControl() || distance3(position(s.selected), s.pet.pos) > 200 {
		return fail()
	}
	id := s.pet.template.npc.ID
	if id < 12526 || id > 12528 {
		return fail()
	}
	if e := s.dismissPet(); e != nil {
		return e
	}
	return s.mountChange(id)
}
func (s *play) landMount() bool {
	p := position(s.selected)
	if s.game.geo == nil {
		return false
	}
	layer, ok := s.game.geo.nearest(p)
	if !ok || layer.mask == 0 {
		return false
	}
	s.selected.PosZ = layer.z
	s.move = motion{dirty: true}
	return true
}
func (s *play) wyvern() error {
	fail := func() error { return s.send(packet{37}) }
	n := s.pageSource
	if !s.canRide() || s.mount < 12526 || s.mount > 12528 || n == nil || n.data.ID != 35101 || s.visible[s.target] != n || !hasBypass(s.page, "RideWyvern") || distance3(n.location(), position(s.selected)) > 250 || !s.actor.clan.leader || s.game.gludio == nil || s.count(1460) < 25 {
		return fail()
	}
	s.page = ""
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		c, e := q.CastleStatus(ctx, 1)
		if e != nil {
			return e
		}
		if c.Lord.Int32 != s.actor.id || c.Dusk {
			return errRefused
		}
		return s.spend(ctx, q, s.findItem(1460), 25)
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	if err = s.send(s.bag().list(0)); err != nil {
		return err
	}
	return s.mountChange(12621)
}
func (s *play) fly(from, to point, now time.Time) []packet {
	if absDelta(from.x, to.x) > 4096 || absDelta(from.y, to.y) > 4096 || absDelta(from.z, to.z) > 4096 {
		return []packet{{37}, location(*s.selected)}
	}
	d := distance3(from, to)
	if d < 1 || d > 4096 || to.z > 6000 || s.game.geo == nil {
		return []packet{{37}, location(*s.selected)}
	}
	steps := int(math.Ceil(d))
	path := make([]point, steps+1)
	for i := range path {
		f := float64(i) / float64(steps)
		p := point{from.x + int32(float64(to.x-from.x)*f), from.y + int32(float64(to.y-from.y)*f), from.z + int32(float64(to.z-from.z)*f)}
		floor, ok := s.game.geo.nearest(p)
		if !ok || floor.z > p.z || floor.mask == 0 {
			return []packet{{37}, location(*s.selected)}
		}
		path[i] = p
	}
	s.move = motion{path: path, start: now, dirty: true}
	return []packet{packet{1}.ints(s.actor.id, to.x, to.y, to.z, from.x, from.y, from.z)}
}
