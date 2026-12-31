package interlude

import (
	"os"
	"time"
)

// Expeditions.waiting, scoped to bots already near a registered CT0 spawn.
// Neither a countdown nor a party's arrival is allowed to revive an NPC.
type raidWatch struct {
	boss  *npc
	until time.Time
}

type raidWindow struct {
	boss *npc
	at   time.Time // zero means alive
}

func (w *worldTrio) raidWindows(now time.Time, planning bool) []raidWindow {
	var windows []raidWindow
	for _, b := range w.g.mobiles {
		if b.raid == nil || b.raid.boss != b || b.data.Type != "RaidBoss" || w.claims[b] != nil {
			continue
		}
		if !b.raid.down.Load() {
			windows = append(windows, raidWindow{boss: b})
			continue
		}
		if !planning {
			continue
		}
		b.mu.Lock()
		at := b.revive
		available := b.hp == 0 && !b.resolving && !b.killUncertain && !at.IsZero() && now.Before(at.Add(2*time.Second)) && at.Sub(now) <= 30*time.Second
		b.mu.Unlock()
		if available {
			windows = append(windows, raidWindow{b, at})
		}
	}
	return windows
}

// Wait only on a safe floor with an unobstructed approach. Leave the party
// at its own position; this never moves it onto a hidden spawn.
func (s bartzSeat) canWait(b *npc) bool {
	if s.low+1 < b.data.Level || s.high > b.data.Level+8 {
		return false
	}
	for _, guard := range b.raid.guards {
		if s.high > guard.data.Level+8 {
			return false
		}
	}
	for _, m := range s.party.members {
		from := position(m.selected)
		d := distance3(from, b.point)
		if d < 300 || d > 700 || absDelta(from.z, b.z) > 150 || m.game.bartzDamageAt(from) || m.game.bartzDamageAt(b.point) ||
			!m.game.geo.huntSight(from, b.point) || !m.game.geo.canMoveToTarget(from, b.point, geoPolicy{}) {
			return false
		}
		for _, peer := range m.peers {
			if peer.actor != nil && !peer.actor.mapBot && peer.view != nil && !peer.view.dead && distance3(peer.view.point, b.point) <= 700 {
				return false
			}
		}
	}
	return true
}

func (s bartzSeat) nextRaid(windows []raidWindow, claims huntClaims, radius float64) raidWindow {
	var best raidWindow
	bestDist := radius
	from := position(s.raid.tank.selected)
	for _, v := range windows {
		b := v.boss
		d := distance3(from, b.point)
		if v.at.IsZero() {
			d = distance3(from, b.location())
			if d > radius || !s.transitTarget(b, claims) {
				continue
			}
		} else if d > 700 || !s.canWait(b) {
			continue
		}
		if best.boss == nil || v.at.Before(best.at) || v.at.Equal(best.at) && (d < bestDist || d == bestDist && b.id < best.boss.id) {
			best, bestDist = v, d
		}
	}
	return best
}

func (w *worldTrio) bartzRaidPlan(now time.Time) {
	enabled := w.g != nil && !w.qa && w.g.server.ID == 1 && w.g.geo != nil && os.Getenv("L2SOLO_BARTZ_RAID_PLAN") == "1"
	mass := enabled && os.Getenv("L2SOLO_BARTZ_MASS") == "1"
	solo := enabled && os.Getenv("L2SOLO_BARTZ_RAID") == "1"
	var windows []raidWindow
	if solo || mass {
		windows = w.raidWindows(now, true)
	}
	candidates := map[*npc][]bartzSeat{}
	previous := map[*huntingParty]*raidWatch{}
	for _, p := range w.parties {
		if p.raid.coalition != nil || p.raid.regroup != nil {
			continue // the two clan leaders own the live-boss watch
		}
		old := p.raid.plan
		if old != nil {
			p.raid.plan = nil
			previous[p] = old
			// A real respawn releases the seats before MASS and RAID run.
			if !old.boss.raid.down.Load() {
				p.raid.assigned = os.Getenv("L2SOLO_BARTZ_RAID_MODEL") == "1"
				continue
			}
			if !now.Before(old.until) {
				continue
			}
		}
		if len(windows) == 0 || now.Before(p.raid.planCheck) || w.massBusy(p) {
			continue
		}
		seat, ok := w.massSeat(p, now)
		if !ok {
			continue
		}
		v := seat.nextRaid(windows, w.claims, 700)
		if v.at.IsZero() || old == nil && !v.at.After(now) || old != nil && old.boss != v.boss {
			continue
		}
		seat.distance = distance3(position(seat.raid.tank.selected), v.boss.point)
		candidates[v.boss] = append(candidates[v.boss], seat)
	}
	for _, v := range windows {
		seats := candidates[v.boss]
		if len(seats) == 0 {
			continue
		}
		var selected []bartzSeat
		if mass {
			selected = massSeats(seats)
		}
		if len(selected) == 0 && solo {
			selected = seats[:1]
			for i := range seats {
				if previous[seats[i].party] != nil {
					selected = seats[i : i+1]
					break
				}
			}
		}
		for _, seat := range selected {
			p := seat.party
			p.raid.plan = previous[p]
			if p.raid.plan == nil {
				p.raid.plan = &raidWatch{v.boss, v.at.Add(2 * time.Second)}
			}
		}
	}
	for p := range previous {
		if p.raid.plan == nil {
			p.raid.planCheck = now.Add(time.Minute)
		}
	}
}
