package siegepreview

import "math"

type Wyvern struct {
	Path       []Point
	Land       bool
	LastGround Point
	Stats      companionStats
	Feed, Next int64
}

// MountWyvern handles an admitted castle service interaction. The caller supplies
// the NPC position from the scenario. Free flight uses the scenario's airspace checks.
func (w *World) MountWyvern(a *Academy, actor int64, npc Point, at int64) bool {
	s := w.Squads[w.Battle.Owner]
	if s == nil || s.Clan.Leader != actor || s.Clan.ID != w.Battle.Owner || at < w.At || a == nil {
		return false
	}
	u := s.Units[actor]
	if u == nil || !u.Actor.Alive || !u.Actor.OnField || u.Actor.Busy || u.Actor.CastingSeal != 0 || u.Casting != nil || u.ReadyAt > at || u.CrystalsB < 10 || distance(u.Actor.Position, npc) > 150 {
		return false
	}
	p := u.Companion
	if p == nil || p.Progress == nil || p.HP <= 0 || p.Target != 0 || p.Ready > at || p.Casting != nil || u.riding() || petCategory(p.Stats.NPCID) != "strider" || p.Stats.Level < 55 || distance(u.Actor.Position, p.Position) > 150 {
		return false
	}
	for _, m := range s.Clan.Members {
		if m.ID != actor {
			continue
		}
		v, ok := a.pets[[2]int{12621, min(80, max(1, m.Level))}]
		if !ok || v.MaxFeed <= 0 {
			return false
		}
		u.CrystalsB -= 10
		p.Progress.Mounted = true
		u.Wyvern = &Wyvern{LastGround: u.Actor.Position, Stats: v, Feed: v.MaxFeed, Next: at + 10000}
		p.Position = u.Actor.Position
		return true
	}
	return false
}

func (u *Fighter) LandWyvern(ground Point, at int64) bool {
	if u.Wyvern == nil || !validAir(ground) || at < u.Wyvern.Next-10000 || math.Abs(ground.Z-u.Actor.Position.Z) > 150 {
		return false
	}
	u.Actor.Position.Z = ground.Z
	u.stopFlight(at)
	return true
}
func (u *Fighter) stopFlight(at int64) {
	u.Wyvern = nil
	if p := u.Companion; p != nil && p.Progress != nil {
		p.Progress.Mounted = false
		p.Next = at + 10000
		p.Position = u.Actor.Position
	}
}
func (e *encounter) feedWyvern(c *combatant) {
	w := c.Wyvern
	for w.Next <= e.at {
		loss := w.Stats.FeedNormal
		if c.LastStrike > 0 && c.LastStrike <= w.Next && w.Next-c.LastStrike <= 10000 {
			loss = w.Stats.FeedBattle
		}
		w.Feed -= loss
		if w.Feed <= 0 {
			floor, ok := airGround(e.geo, c.Actor.Position)
			if !ok {
				floor = w.LastGround
			}
			c.Actor.Position = floor
			c.stopFlight(e.at)
			c.landed = true
			e.used[c.id] = true
			e.events = append(e.events, CombatEvent{"forced_landing", c.id, c.id, 12621})
			return
		}
		if w.Feed*100 < w.Stats.MaxFeed*55 && c.MountFood[6316] > 0 {
			w.Feed = min(w.Stats.MaxFeed, w.Feed+450)
			c.MountFood[6316]--
			e.events = append(e.events, CombatEvent{"feed", c.id, c.id, 6316})
		}
		w.Next += 10000
	}
}
