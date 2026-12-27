package siegepreview

import (
	"maps"
	"math"
	"slices"
	"strings"
)

type Roaming struct {
	Leader       int64
	Children     []int64
	Grace, Think int64
	Destination  *Point
}

type behavior struct {
	hostile, raid      bool
	clan               string
	radius, help, walk float64
}
type minionRule struct{ BossID, MinionID, Min, Max int }
type spawnRule struct {
	period string
	bias   float64
	area   *polygon
}

func (r spawnRule) enabled(night bool) bool {
	return r.period != "night" && !night || r.period != "day" && night
}
func (r *RegionIndex) loadBehavior(read func(string, any) error, rows []npcTemplate) error {
	var ranges struct{ Ranges map[int]float64 }
	var excluded struct{ Groups map[string][]int }
	var groups []minionRule
	if err := read("Npcs/aggro-ranges", &ranges); err != nil {
		return err
	}
	if err := read("Npcs/wander-exclusions", &excluded); err != nil {
		return err
	}
	if err := read("Npcs/Minions/c4_group_leaders", &groups); err != nil {
		return err
	}
	r.packs = map[int][]minionRule{}
	for _, g := range groups {
		r.packs[g.BossID] = append(r.packs[g.BossID], g)
	}
	skip := map[int]bool{}
	for _, ids := range excluded.Groups {
		for _, id := range ids {
			skip[id] = true
		}
	}
	r.profiles = map[int]behavior{}
	for _, row := range rows {
		id := int(row.SelfID)
		radius, ok := ranges.Ranges[id]
		if !ok {
			radius = 500
		}
		walk := row.Speed.Walk
		if skip[id] || strings.EqualFold(row.Template.Title, "quest monster") {
			walk = 0
		}
		r.profiles[id] = behavior{row.Template.Hostile, row.Template.RaidBoss || row.Template.IsRaidBoss, strings.TrimSpace(row.Clan.ClanName), radius, row.Clan.HelpRadius, walk}
	}
	return nil
}

// Independent of spell and loot rolls. Slot iteration is sorted before drawing.
func (w *World) wildRoll() float64 {
	w.WildlifeSeed = w.WildlifeSeed*1664525 + 1013904223
	return float64(w.WildlifeSeed) / 4294967296
}

type polygon struct {
	vertices []spawnPoint
	lo, hi   Point
}

func territory(b []spawnPoint) *polygon {
	if len(b) < 3 {
		return nil
	}
	p := &polygon{vertices: b, lo: Point{X: b[0].LocX, Y: b[0].LocY, Z: b[0].MaxZ}}
	p.hi = p.lo
	for _, v := range b {
		p.lo.X = min(p.lo.X, v.LocX)
		p.lo.Y = min(p.lo.Y, v.LocY)
		p.hi.X = max(p.hi.X, v.LocX)
		p.hi.Y = max(p.hi.Y, v.LocY)
	}
	return p
}
func (p *polygon) inside(q Point) bool {
	inside := false
	for i, a := range p.vertices {
		b := p.vertices[(i+1)%len(p.vertices)]
		if (a.LocY > q.Y) != (b.LocY > q.Y) && q.X < (b.LocX-a.LocX)*(q.Y-a.LocY)/(b.LocY-a.LocY)+a.LocX {
			inside = !inside
		}
	}
	return inside
}
func (p *polygon) draw(w *World) Point {
	return Point{X: p.lo.X + w.wildRoll()*(p.hi.X-p.lo.X), Y: p.lo.Y + w.wildRoll()*(p.hi.Y-p.lo.Y), Z: p.lo.Z}
}
func (e *encounter) spawnFloor(x site) (Point, bool) {
	area := e.regions.rules[x.slot].area
	if area == nil {
		return e.regionalFloor(x.pos)
	}
	for range 64 {
		pos := area.draw(e.world)
		if !area.inside(pos) {
			continue
		}
		if floor, ok := airGround(e.geo, pos); ok {
			pos = floor
		}
		if v, ok := e.arrival(pos); ok && area.inside(v) {
			return v, true
		}
	}
	return Point{}, false
}
func (e *encounter) createWild(x site, pos Point, leader int64) *Guard {
	u := e.regions.templates[int64(x.id)]
	u.Actor.Position = pos
	u.Actor.Alive, u.Actor.OnField = true, true
	g := &Guard{Wild: true, Post: GuardPost{x.slot, int64(x.id), pos, x.delay}, Unit: u, Roam: &Roaming{Leader: leader, Grace: e.at + 10000, Think: e.at + 1000}}
	e.world.Guards[x.slot] = g
	return g
}
func (e *encounter) spawnPack(x site, pos Point) {
	if x.slot == bossSlot(x.id) {
		e.spawnRaid(x, pos)
		return
	}
	e.attachEscorts(e.createWild(x, pos, 0), x, pos)
}
func (e *encounter) attachEscorts(leader *Guard, x site, pos Point) {
	w := e.world
	n := int64(0)
	for _, rule := range e.regions.packs[x.id] {
		if e.regions.templates[int64(rule.MinionID)].NPCType != "Monster" {
			continue
		}
		low := max(1, rule.Min)
		count := low + int(w.wildRoll()*float64(max(low, rule.Max)-low+1))
		for range count {
			n++
			for range 8 {
				angle := w.wildRoll() * math.Pi * 2
				radius := 80 + w.wildRoll()*220
				p := Point{X: pos.X + radius*math.Cos(angle), Y: pos.Y + radius*math.Sin(angle), Z: pos.Z}
				floor, ok := e.regionalFloor(p)
				if !ok || !e.geo.Straight(pos, floor) {
					continue
				}
				child := site{id: rule.MinionID, slot: x.slot + (n << 46)}
				e.createWild(child, floor, x.slot)
				leader.Roam.Children = append(leader.Roam.Children, child.slot)
				break
			}
		}
	}
}

// Ordinary escorts survive their leader, then get replaced with the next group.
func (e *encounter) activate(active map[int64]site) {
	w := e.world
	for slot, g := range w.Guards {
		if !g.Wild {
			continue
		}
		owner := slot
		if g.Roam != nil && g.Roam.Leader != 0 {
			owner = g.Roam.Leader
		}
		if _, ok := active[owner]; ok {
			continue
		}
		if w.Sleeping == nil {
			w.Sleeping = map[int64]*Guard{}
		}
		w.Sleeping[slot] = g
		delete(w.Guards, slot)
	}
	if w.Guards == nil {
		w.Guards = map[int64]*Guard{}
	}
	for _, slot := range slices.Sorted(maps.Keys(active)) {
		x := active[slot]
		g := w.Guards[slot]
		if g == nil {
			g = w.Sleeping[slot]
			if g != nil {
				w.Guards[slot] = g
				delete(w.Sleeping, slot)
				if g.Roam != nil {
					for _, id := range g.Roam.Children {
						if child := w.Sleeping[id]; child != nil {
							w.Guards[id] = child
							delete(w.Sleeping, id)
						}
					}
				}
			}
		}
		// Snapshots from before group spawning retain their original slot and HP.
		if g != nil && g.Roam == nil {
			g.Roam = &Roaming{Think: e.at + 1000}
			if g.Unit.Actor.Alive {
				e.attachEscorts(g, x, g.Unit.Actor.Position)
			}
		}
		if g != nil && (g.Unit.Actor.Alive || g.ReturnAt == 0 || g.ReturnAt > e.at) {
			continue
		}
		pos, ok := e.spawnFloor(x)
		if !ok {
			continue
		}
		if g != nil && g.Roam != nil {
			for _, id := range g.Roam.Children {
				delete(w.Guards, id)
			}
		}
		e.spawnPack(x, pos)
	}
}
