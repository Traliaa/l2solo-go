package interlude

import (
	"math"
	"os"
	"time"
)

// Use ordinary, rewarding spawns only. Scripted quest summons, siege
// actors and bosses must never become the party's permanent camp.
func huntSpawn(n *npc) bool {
	return n.data.Type == "Monster" && n.data.ID >= 20000 && n.data.ID < 27000 && n.data.Level > 0 && n.data.Reward.XP > 0 && n.raid == nil && !n.castleGuard && !n.castleTower && n.dwarfOwner == 0
}

func highFieldCost(cost float64, n *npc) float64 {
	return math.Max(0, cost-math.Min(1200, math.Log1p(float64(n.data.Reward.XP))*80))
}

// Reconsider the field early only on positive evidence. An empty visibility
// list after a cell change is not evidence that the spawn was exhausted.
func (t *huntingParty) depleted(now time.Time) bool {
	if t.fieldLevel < 1 {
		return false
	}
	found := false
	for _, n := range t.members[0].visible {
		if !huntSpawn(n) || n.data.Level > t.fieldLevel+1 || n.data.Level+7 < t.fieldLevel || distance3(n.location(), t.home) > 900 {
			continue
		}
		n.mu.Lock()
		soon := n.hp > 0 || n.revive.IsZero() || !n.revive.After(now.Add(12*time.Second))
		n.mu.Unlock()
		if soon {
			return false
		}
		found = true
	}
	return found
}

// Evaluate at the end of combat. Use the weakest member's level and
// stay put while there are still suitable monsters in the current field.
func (t *huntingParty) chooseField(now time.Time) {
	lead := t.members[0]
	if t.campus == nil || lead.game.server.ID != 1 || lead.game.geo == nil || len(t.campus.grounds) == 0 {
		return
	}
	level := lead.base().level
	highest := level
	for _, s := range t.members {
		if (s == lead || !t.scattered()) && (len(s.move.path) != 0 || len(s.move.remaining) != 0) {
			return
		}
		l := s.base().level
		level, highest = min(level, l), max(highest, l)
	}
	if level < 1 || level == t.fieldLevel && now.Before(t.nextField) {
		return
	}
	from := position(lead.selected)
	// A previous destination may sit across an impassable ridge. After a
	// full evaluation interval without movement, try another area.
	blocked := t.fieldLevel == level && distance3(t.fieldFrom, from) < 50 && distance3(from, t.home) > 900
	t.fieldFrom = from
	known := t.fieldFound
	t.fieldFound = false
	t.fieldLevel = level
	t.nextField = now.Add(30*time.Second + time.Duration(lead.selected.ObjectID%10)*time.Second)
	fields := !lead.qaPilot && os.Getenv("L2SOLO_BARTZ_FIELDS") == "1"
	if fields && t.chooseBartzField(now, level, highest, known, blocked) {
		return
	}
	var best *npc
	var fallback []bartzFieldSpot
	score := math.Inf(1)
	floor := level - 3
	if level < 20 {
		floor = level - 7
	}
	for l := max(1, floor); l <= level+1; l++ {
		for _, n := range t.campus.grounds[l] {
			if fields && (n == nil || n.data == nil || !huntSpawn(n)) || t.response.avoid(n, now) {
				continue
			}
			at := n.location()
			if fields && (t.claims[n] != nil && t.claims[n] != t || lead.game.bartzDamageAt(at)) {
				continue
			}
			d := distance3(from, at)
			cost := d + math.Abs(float64(l-level))*600
			if now.Before(t.survey.until) && distance3(at, t.survey.avoid) < 900 && absDelta(at.z, t.survey.avoid.z) <= 64 {
				continue
			}
			// An empty visibility scan can overwrite survey.avoid before
			// the failed field's exclusion expires.
			if lead.qaPilot && now.Before(lead.qaTravel.failedUntil) && distance3(at, lead.qaTravel.failedField) < 900 && absDelta(at.z, lead.qaTravel.failedField.z) <= 64 {
				continue
			}
			if level < 20 {
				if d > 20000 && distance3(t.origin, at) > 20000 {
					continue
				}
				if l < level-3 {
					cost += 4500
				}
			}
			if level >= 70 {
				// Bound the XP advantage. Only route the winning destination through gates.
				cost = highFieldCost(cost, n)
			}
			// Growth may run alone. Push failed sectors beyond the CT0 map
			// diameter but keep the only reachable site as a last resort.
			if len(t.failedFields) != 0 && t.bartzFailedField(at, now) {
				cost += 1e7
			} else if absDelta(t.home.z, at.z) <= 64 && distance3(t.home, at) <= 850 && l >= level-3 && (known || d <= 900) && (!fields || !lead.game.bartzDamageAt(t.home)) {
				if blocked {
					continue
				}
				cost = -1
			}
			if cost > score || cost == score && best != nil && n.id >= best.id {
				continue
			}
			if n.health(now, 0) <= 0 {
				continue
			}
			n.mu.Lock()
			enemy := n.enemy()
			stoned := fields && n.stone(now)
			n.mu.Unlock()
			if stoned || enemy != nil && t.threatRank(enemy) == 0 {
				continue
			}
			surface, ok := lead.game.geo.entrySurface(at)
			if !ok {
				continue
			}
			// The fallback widens the level band, never the walkable
			// layers. A respawn during health() can also reset location.
			if fields {
				if at != n.location() || absDelta(surface.z, at.z) > 64 {
					continue
				}
				fallback = append(fallback, bartzFieldSpot{n: n, at: at, cost: cost})
				continue
			}
			if cost < 0 {
				t.fieldFound = true
				return
			}
			best, score = n, cost
		}
	}
	if fields {
		t.home = from
		if spot, ok := t.bartzReachableField(fallback, now); ok {
			t.home = spot.at
			t.fieldFound = spot.n.data.Level >= level-3
		}
	} else if best != nil {
		t.fieldFound = best.data.Level >= level-3
		t.home = best.location()
	}
}
