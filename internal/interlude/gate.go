// CT0 TeleportHolder.NORMAL and Creature.teleToLocation.
package interlude

import (
	"context"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"l2solo/internal/storage"
)

func (d destination) allowed(level int32) bool {
	return level >= d.Min && (d.Max <= 0 || level <= d.Max) && (d.Item == 0 || d.Item == 57) && d.Fee >= 0
}
func (d destination) cost(level int32, now time.Time) int32 {
	return d.normalCost(level, false, now)
}

// TeleportHolder.calculateFee: an active subclass does not qualify
// for the low-level exemption. The server clock is sampled per request.
func (d destination) normalCost(level int32, subclass bool, now time.Time) int32 {
	if !subclass && level <= 40 {
		return 0
	}
	if now.Hour() >= 20 && (now.Weekday() == time.Monday || now.Weekday() == time.Tuesday) {
		return d.Fee / 2
	}
	return d.Fee
}
func (s *play) gateMenu(n *npc) error {
	var lines strings.Builder
	level := s.base().level
	now := s.commandTime()
	for i, d := range s.game.gates[n.data.ID] {
		if !d.allowed(level) {
			continue
		}
		name := d.Name
		if price := d.normalCost(level, s.activeSlot > 0, now); price != 0 {
			name += fmt.Sprintf(" - %d Adena", price)
		}
		fmt.Fprintf(&lines, `<a action="bypass -h npc_%d_teleport NORMAL %d" msg="811;%s">%s</a><br1>`, n.id, i, d.Name, name)
	}
	if lines.Len() == 0 {
		return s.send(packet{37})
	}
	return s.showPage(n, strings.ReplaceAll(s.game.gateHTML, "%locations%", lines.String()))
}
func (s *play) travel(n *npc, i int) error {
	if n == nil || n != s.pageSource || n != s.serviceNPC() || !s.ownsCharacter() || !hasBypass(s.page, fmt.Sprintf("npc_%d_teleport NORMAL %d", n.id, i)) {
		return s.send(packet{37})
	}
	routes := s.game.gates[n.data.ID]
	level := s.base().level
	if i < 0 || i >= len(routes) || !routes[i].allowed(level) || s.game.geo == nil {
		return s.send(packet{37})
	}
	d := routes[i]
	fee := d.normalCost(level, s.activeSlot > 0, s.commandTime())
	if fee > s.count(57) || s.qaPilot && s.qaTravel.materialQuote != nil && fee > *s.qaTravel.materialQuote {
		return s.send(packet{37})
	}
	origin := point{d.X, d.Y, d.Z}
	return s.travelNear(origin, fee)
}
func (s *play) travelNear(origin point, fee int32) error {
	geo := s.game.geo
	if geo == nil {
		return s.send(packet{37})
	}
	if _, ok := geo.entrySurface(origin); !ok {
		return s.send(packet{37})
	}
	at := origin
	policy := geoPolicy{avoidObstructed: true, pathfinding: true}
	for range 101 {
		candidate := point{origin.x + rand.Int32N(101) - 50, origin.y + rand.Int32N(101) - 50, origin.z}
		if distance3(origin, candidate) >= min(50, 2*s.base().radius[s.selected.Sex]) && geo.canSeeTarget(origin, candidate) && geo.canMoveToTarget(origin, candidate, policy) {
			at = candidate
			break
		}
	}
	at = geo.getValidLocation(origin, at, policy)
	at.z += 5
	return s.travelTo(at, fee)
}
func (s *play) travelTo(at point, fee int32) error {
	c := s.selected
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if fee > 0 {
			if e := s.spend(ctx, q, s.findItem(57), fee); e != nil {
				return e
			}
		}
		count, e := q.SaveInterludePosition(ctx, storage.SaveInterludePositionParams{OwnerName: s.user, ObjectID: c.ObjectID, PosX: at.x, PosY: at.y, PosZ: at.z})
		if e != nil {
			return e
		}
		if count != 1 {
			return errRefused
		}
		return nil
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	return s.finishTravel(at)
}
func (s *play) finishTravel(at point) error {
	c := s.selected
	c.PosX, c.PosY, c.PosZ, c.Heading = at.x, at.y, at.z, 0
	s.move = motion{}
	s.target, s.picking, s.approaching = 0, 0, 0
	s.closingOn, s.closingSpell = nil, nil
	s.page = ""
	s.actor.here.Store(&presence{at, s.base().level})
	return s.send(s.teleportPacket(c.ObjectID, at), s.bag().list(0), s.info())
}

// CT0 Appearing ends the map load. Keep the old IDs only for removal;
// they must not suppress the new snapshot, even for a same-cell teleport.
type npcArrival struct {
	previous []int32
	deadline time.Time
	ready    bool
}

func (s *play) teleportPacket(id int32, at point) packet {
	if !s.worldBot && !s.localMapBot && s.writes == nil {
		if s.arrival == nil {
			s.arrival = &npcArrival{previous: make([]int32, 0, len(s.visible))}
			for oid := range s.visible {
				s.arrival.previous = append(s.arrival.previous, oid)
			}
		}
		// Player.ini recommends 60s when enabling TeleportWatchdogTask.
		// routeReader polls syncNPCs even without another client command.
		s.arrival.deadline = s.commandTime().Add(time.Minute)
		s.arrival.ready = false
		// Drop follow/approach intentions from the old map as well as its path.
		// Keep dirty: a town restart still needs to persist the new position.
		s.move = motion{dirty: s.move.dirty}
		s.shieldWalk, s.closingOn, s.closingSpell = nil, nil, nil
		s.picking, s.approaching, s.target = 0, 0, 0
		clear(s.visible)
		s.observed = nil
		s.hp = nil
		s.spiritCount = 0
	}
	return packet{0x28}.ints(id, at.x, at.y, at.z, 0, 0)
}
