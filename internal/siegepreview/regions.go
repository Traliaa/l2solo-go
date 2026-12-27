package siegepreview

import (
	"encoding/json"
	"io/fs"
	"math"
	"slices"
)

// RegionalTerrain adds the global spawn catalogue to a training scenario.
// The catalogue is shared read-only. Active and sleeping actors belong to World.
type RegionalTerrain struct {
	TrainingTerrain
	*RegionIndex
}

func (t RegionalTerrain) regions() *RegionIndex { return t.RegionIndex }

type spawnPoint struct{ LocX, LocY, LocZ, MinZ, MaxZ float64 }
type spawnZone struct {
	Bounds []spawnPoint
	Spawns []struct {
		SelfID, Total int
		Respawn       float64
		Coords        []spawnPoint
	}
}
type site struct {
	id    int
	slot  int64
	pos   Point
	delay int64
}
type RegionIndex struct {
	byID      map[int][]site
	cells     map[[2]int][]site
	templates map[int64]Fighter
}

const view = 6000

func gridCell(v Point) [2]int {
	return [2]int{int(math.Floor(v.X / view)), int(math.Floor(v.Y / view))}
}
func (r *RegionIndex) index(zones []spawnZone, slot *int64) {
	for _, z := range zones {
		var center spawnPoint
		for _, p := range z.Bounds {
			center.LocX += p.LocX
			center.LocY += p.LocY
			center.LocZ += (p.MinZ + p.MaxZ) / 2
		}
		if n := float64(len(z.Bounds)); n > 0 {
			center.LocX /= n
			center.LocY /= n
			center.LocZ /= n
		}
		for _, s := range z.Spawns {
			if s.SelfID <= 0 || s.Total <= 0 {
				continue
			}
			coords := s.Coords
			if len(coords) == 0 && len(z.Bounds) > 0 {
				coords = []spawnPoint{center}
			}
			for _, p := range coords {
				pos := Point{X: p.LocX, Y: p.LocY, Z: p.LocZ}
				if !validAir(pos) {
					continue
				}
				*slot++
				x := site{s.SelfID, *slot, pos, int64(s.Respawn * 1000)}
				r.byID[x.id] = append(r.byID[x.id], x)
				if r.templates[int64(x.id)].NPCType == "Monster" {
					cell := gridCell(pos)
					r.cells[cell] = append(r.cells[cell], x)
				}
			}
		}
	}
}

// ReadRegions borrows no open files and does not instantiate any monsters.
func ReadRegions(data fs.FS) (*RegionIndex, error) {
	read := func(name string, dst any) error {
		b, err := fs.ReadFile(data, name+".json")
		if err != nil {
			return err
		}
		return json.Unmarshal(b, dst)
	}
	var pets struct {
		NPCs   []npcTemplate
		Spawns []spawnZone
	}
	if err := read("Pets/c4-quest-npcs", &pets); err != nil {
		return nil, err
	}
	var rows []npcTemplate
	for _, name := range []string{"npcs", "c4_mobius_monsters", "c4_quest_content"} {
		var group []npcTemplate
		if err := read("Npcs/"+name, &group); err != nil {
			return nil, err
		}
		rows = append(rows, group...)
	}
	r := &RegionIndex{byID: map[int][]site{}, cells: map[[2]int][]site{}, templates: npcFighters(append(rows, pets.NPCs...))}
	slot := int64(1 << 40)
	for _, name := range []string{"spawns", "c4_mobius_monsters", "c4_low_level_raid_bosses", "c4_raid_bosses", "c4_quest_content", "c4_heine", "c4_goddard_rune", "c4_symbol_makers"} {
		var zones []spawnZone
		if err := read("Npcs/Spawns/"+name, &zones); err != nil {
			return nil, err
		}
		r.index(zones, &slot)
	}
	r.index(pets.Spawns, &slot)
	return r, nil
}

// Nearest returns a catalogue position, never a claim that an actor is alive.
func (r *RegionIndex) Nearest(id int, from Point) (Point, bool) {
	best := math.Inf(1)
	var pos Point
	for _, x := range r.byID[id] {
		if d := distance(from, x.pos); d < best {
			pos, best = x.pos, d
		}
	}
	return pos, best < math.Inf(1)
}

func (e *encounter) inBounds(pos Point, traveler bool) bool {
	if traveler {
		return e.allowed(pos)
	}
	return e.world.Layout.onField(pos)
}

func (e *encounter) allowed(pos Point) bool {
	if e.regions != nil {
		return validAir(pos)
	}
	return e.world.Layout.onField(pos)
}

func (e *encounter) regionalFloor(p Point) (Point, bool) {
	if v, ok := airGround(e.geo, p); ok && math.Abs(v.Z-p.Z) <= 512 {
		p = v
	}
	return e.arrival(p)
}

func (e *encounter) wanted(c *combatant) []int {
	q := c.PetPlan
	if q == nil || q.Done {
		return nil
	}
	if ids := q.prey(); len(ids) > 0 {
		return ids
	}
	if q.Goal == 421 && c.Companion != nil && c.Companion.Progress != nil && c.Companion.Progress.Quest == 2 {
		var ids []int
		for i := range 4 {
			if c.Companion.Progress.Trees&(1<<i) == 0 {
				ids = append(ids, 5185+i)
			}
		}
		return ids
	}
	needs := q.requirements()
	if len(needs) == 0 {
		return nil
	}
	var ids []int
	for id, groups := range e.academy.materials {
		if useful(groups, needs, q.Items) > 0 {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

func (e *encounter) stream() {
	w := e.world
	active := map[int64]site{}
	for _, c := range e.all {
		if !c.present() || c.PetPlan == nil {
			continue
		}
		ids := slices.Clone(e.wanted(c))
		slices.Sort(ids)
		if len(ids) == 0 {
			continue
		}
		p := c.Actor.Position
		key := gridCell(p)
		for i := key[0] - 1; i <= key[0]+1; i++ {
			for j := key[1] - 1; j <= key[1]+1; j++ {
				for _, x := range e.regions.cells[[2]int{i, j}] {
					if _, found := slices.BinarySearch(ids, x.id); found && math.Hypot(p.X-x.pos.X, p.Y-x.pos.Y) < view {
						active[x.slot] = x
					}
				}
			}
		}
	}
	for slot, g := range w.Guards {
		if !g.Wild {
			continue
		}
		if _, ok := active[slot]; ok {
			continue
		}
		if !g.Unit.Actor.Alive || g.Unit.HP < g.Unit.MaxHP {
			if w.Sleeping == nil {
				w.Sleeping = map[int64]*Guard{}
			}
			w.Sleeping[slot] = g
		}
		delete(w.Guards, slot)
	}
	for slot, x := range active {
		if w.Guards[slot] != nil {
			continue
		}
		pos, ok := e.regionalFloor(x.pos)
		if !ok {
			continue
		}
		if w.Guards == nil {
			w.Guards = map[int64]*Guard{}
		}
		if g := w.Sleeping[slot]; g != nil {
			w.Guards[slot] = g
			delete(w.Sleeping, slot)
			continue
		}
		u := e.regions.templates[int64(x.id)]
		u.Actor.Position = pos
		u.Actor.Alive, u.Actor.OnField = true, true
		w.Guards[slot] = &Guard{Wild: true, Post: GuardPost{slot, int64(x.id), pos, x.delay}, Unit: u}
	}
}

func (e *encounter) seek(c *combatant, ids []int, tree bool) bool {
	if e.regions == nil {
		return false
	}
	p := c.Actor.Position
	best := math.Inf(1)
	var target site
	needs := c.PetPlan.requirements()
	for _, id := range ids {
		if e.regions.templates[int64(id)].NPCType != "Monster" {
			continue
		}
		weight := 1.
		if len(needs) > 0 && len(c.PetPlan.prey()) == 0 {
			weight = useful(e.academy.materials[id], needs, c.PetPlan.Items)
			if weight <= 0 {
				continue
			}
		}
		for _, x := range e.regions.byID[id] {
			if c.PetPlan.RetrySpawn[x.slot] > e.at || e.world.Guards[x.slot] != nil || math.Hypot(p.X-x.pos.X, p.Y-x.pos.Y) < view {
				continue
			}
			if g := e.world.Sleeping[x.slot]; g != nil && !g.Unit.Actor.Alive && (g.ReturnAt == 0 || g.ReturnAt > e.at) {
				continue
			}
			if score := (1000 + distance(p, x.pos)) / weight; score < best {
				best, target = score, x
			}
		}
	}
	if target.id == 0 {
		return false
	}
	e.used[c.id] = true
	goal, ok := e.regionalFloor(target.pos)
	if ok && e.travel(c, goal, 0) {
		return true
	}
	if ok && e.move(c, goal, "region_hunt") {
		if tree {
			e.followQuest(c, c.Actor.Position)
		}
		return true
	}
	// Avoid paying for a missing tile or repeatedly picking a blocked site.
	q := c.PetPlan
	if q.RetrySpawn == nil {
		q.RetrySpawn = map[int64]int64{}
	}
	for id, due := range q.RetrySpawn {
		if due <= e.at {
			delete(q.RetrySpawn, id)
		}
	}
	q.RetrySpawn[target.slot] = e.at + 60000
	e.log("region_blocked", c, c, int64(target.id))
	return true
}
