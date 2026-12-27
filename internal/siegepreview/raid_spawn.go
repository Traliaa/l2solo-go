package siegepreview

import (
	"maps"
	"math"
	"slices"
)

// RaidUnit stays in the world snapshot with its own timer and template slot.
type RaidUnit struct {
	PulseAt, WarpAt int64
	Zone            RaidZone
	Cursor          int
	Damage          map[int64]int64 `json:",omitempty"`
	Boss            int
	Pack, Index     int
	Lair, Engaged   bool
	Check, Next     int64
}

func (e *encounter) raidSites(active map[int64]site) {
	b := e.regions.boss
	ids := map[int]bool{}
	for _, g := range e.world.Guards {
		if g.Raid != nil && g.Roam.Leader == 0 {
			ids[g.Raid.Boss] = true
		}
	}
	for _, clan := range slices.Sorted(maps.Keys(e.world.Raids)) {
		p := e.world.Raids[clan]
		if p == nil {
			continue
		}
		if s := e.world.Squads[clan]; s != nil && s.RaidStore != nil {
			e.collectDues(s, s.RaidStore)
		}
		if p.Calendar == nil || e.schedule(clan, p, ids) {
			e.recruit(clan, p)
		}
		p.AccessBoss = 0
		e.prepareAccess(clan, p, active)
		if p.Boss != 0 {
			ids[p.Boss] = true
		}
	}
	for _, id := range slices.Sorted(maps.Keys(ids)) {
		locations := b.sites[id]
		if len(locations) == 0 {
			continue
		}
		slot := bossSlot(id)
		pos := locations[0]
		if g := e.world.Guards[slot]; g != nil && (g.Unit.Actor.Alive || g.ReturnAt > e.at) {
			pos = g.Post.Spawn
		} else if id == 12169 && len(locations) == 3 {
			roll := e.world.wildRoll()
			if roll >= .7 {
				pos = locations[2]
			} else if roll >= .4 {
				pos = locations[1]
			}
		}
		active[slot] = site{id, slot, pos, raidDelay}
	}
}
func (e *encounter) spawnRaid(x site, pos Point) {
	boss := e.createWild(x, pos, 0)
	boss.Raid = &RaidUnit{Boss: x.id, Check: e.at + 120000}
	for j, rule := range e.regions.boss.packs[x.id] {
		n := max(1, rule.Min)
		if rule.Max > n {
			n += int(e.world.wildRoll() * float64(rule.Max-n+1))
		}
		for i := range n {
			id := x.slot + 1<<43 + int64(j*256+i+1)<<24
			if e.raidAdd(boss, id, j, i) {
				boss.Roam.Children = append(boss.Roam.Children, id)
			}
		}
	}
	e.events = append(e.events, CombatEvent{"raid_spawn", -x.slot, 0, int64(x.id)})
}

func (e *encounter) raidAdd(boss *Guard, slot int64, j, i int) bool {
	id := boss.Raid.Boss
	rule := e.regions.boss.packs[id][j]
	if e.regions.templates[int64(rule.MinionID)].MaxHP == 0 {
		return false
	}
	home := boss.Unit.Actor.Position
	for attempt := range 12 {
		pos := home
		switch {
		case i < len(rule.Coords):
			pos = rule.Coords[i].point()
		case i < len(rule.Offsets):
			v := rule.Offsets[i]
			pos.X += v.LocX
			pos.Y += v.LocY
			pos.Z += v.LocZ
		default:
			a := e.world.wildRoll() * math.Pi * 2
			radius := 80 + 220*e.world.wildRoll()
			pos.X += math.Cos(a) * radius
			pos.Y += math.Sin(a) * radius
		}
		if attempt > 0 && (i < len(rule.Coords) || i < len(rule.Offsets)) {
			pos.X += e.world.wildRoll()*96 - 48
			pos.Y += e.world.wildRoll()*96 - 48
		}
		floor, ok := e.regionalFloor(pos)
		if !ok {
			continue
		}
		x := site{rule.MinionID, slot, floor, rule.RespawnMS}
		g := e.createWild(x, floor, boss.Post.Slot)
		g.Raid = &RaidUnit{Boss: id, Pack: j, Index: i}
		if rule.Passive {
			g.Unit.Attack = 0
			g.Unit.Speed = 0
		}
		return true
	}
	return false
}

func (e *encounter) refillRaids() {
	w := e.world
	for _, slot := range slices.Sorted(maps.Keys(w.Guards)) {
		boss := w.Guards[slot]
		if boss.Raid == nil || boss.Roam.Leader != 0 || !boss.Unit.Actor.Alive {
			continue
		}
		for _, id := range boss.Roam.Children {
			g := w.Guards[id]
			if g == nil || g.Unit.Actor.Alive || g.ReturnAt == 0 || g.ReturnAt > e.at {
				continue
			}
			if e.raidAdd(boss, id, g.Raid.Pack, g.Raid.Index) {
				e.events = append(e.events, CombatEvent{"raid_refill", -slot, -id, g.Post.Template})
			}
		}
	}
}
func (e *encounter) raidDeath(g *Guard) {
	r := g.Raid
	if g.Roam.Leader != 0 {
		e.raidLoot(g, g.Unit.Aggressor)
		rule := e.regions.boss.packs[r.Boss][r.Pack]
		if rule.RespawnMS > 0 {
			jitter := rule.RespawnJitterMS
			g.ReturnAt = e.at + rule.RespawnMS - jitter + 1000*int64(e.world.wildRoll()*float64(2*jitter)/1000)
		}
		return
	}
	g.ReturnAt = e.at + e.regions.boss.delay(r.Boss, e.world.wildRoll())
	for _, id := range g.Roam.Children {
		if child := e.world.Guards[id]; child != nil {
			child.Unit.Actor.OnField = false
		}
	}
	winner := g.Unit.Aggressor
	var high int64
	for _, id := range slices.Sorted(maps.Keys(r.Damage)) {
		if a := e.byID[id]; a != nil && a.Actor.OnField && distance(a.Actor.Position, g.Unit.Actor.Position) <= 1600 && r.Damage[id] > high {
			high, winner = r.Damage[id], id
		}
	}
	e.raidLoot(g, winner)
	r.Zone = RaidZone{}
	for _, p := range e.world.Raids {
		if p != nil && p.Boss == r.Boss && (p.Stage == "passage" || p.Stage == "approach" || p.Stage == "awakening" || p.Stage == "scout" || p.Stage == "fight" || p.Stage == "withdraw" || p.Stage == "waiting" || p.Stage == "gather" || p.Stage == "supply") {
			p.Patrol = nil
			if p.Calendar != nil {
				p.Review.Reason = ""
			}
			p.Stage = "failed"
			if slices.Contains(p.Members, winner) {
				p.Stage = "won"
				if p.Calendar != nil {
					delete(p.Calendar.Failures, p.Boss)
				}
			}
			p.Next = g.ReturnAt
		}
	}
	e.events = append(e.events, CombatEvent{"raid_dead", -g.Post.Slot, winner, g.ReturnAt})
}
