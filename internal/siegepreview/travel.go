package siegepreview

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
)

// Derived from the pinned TravelRoutes, TownRespawn and shop tables by testdata/travel.cjs.
//
//go:embed travel.json
var travelData []byte

type travelTown struct {
	Point
	Key  string
	Gate int
}
type travelEdge struct {
	Point
	From, To string
	Fee      int64
}
type itinerary struct {
	fee   int64
	steps []travelEdge
}
type travelTable struct {
	Towns []travelTown
	Cells map[string]string
	Zones []struct {
		Group  string
		Points [][2]float64
	}
	Dungeons []struct {
		Cell, Group string
		BelowZ      float64
	}
	Edges    []travelEdge
	Supplies [][3]int
	paths    map[string]map[string]itinerary
}

var network = buildNetwork()

func buildNetwork() *travelTable {
	var t travelTable
	if err := json.Unmarshal(travelData, &t); err != nil {
		panic(err)
	}
	t.paths = map[string]map[string]itinerary{}
	for _, v := range t.Towns {
		t.paths[v.Key] = map[string]itinerary{v.Key: {}}
	}
	for _, v := range t.Edges {
		t.paths[v.From][v.To] = itinerary{v.Fee, []travelEdge{v}}
	}
	for _, mid := range t.Towns {
		for _, from := range t.Towns {
			first, ok := t.paths[from.Key][mid.Key]
			if !ok {
				continue
			}
			for _, to := range t.Towns {
				second, ok := t.paths[mid.Key][to.Key]
				if !ok {
					continue
				}
				cost := first.fee + second.fee
				current, found := t.paths[from.Key][to.Key]
				if !found || cost < current.fee || cost == current.fee && len(first.steps)+len(second.steps) < len(current.steps) {
					steps := append([]travelEdge{}, first.steps...)
					t.paths[from.Key][to.Key] = itinerary{cost, append(steps, second.steps...)}
				}
			}
		}
	}
	return &t
}
func (t *travelTable) town(pos Point) travelTown {
	cell := fmt.Sprintf("%d_%d", (int(pos.X)>>15)+20, (int(pos.Y)>>15)+18)
	key := t.Cells[cell]
	for _, z := range t.Zones {
		inside := false
		for i, a := range z.Points {
			b := z.Points[(i+len(z.Points)-1)%len(z.Points)]
			if (a[1] > pos.Y) != (b[1] > pos.Y) && pos.X < (b[0]-a[0])*(pos.Y-a[1])/(b[1]-a[1])+a[0] {
				inside = !inside
			}
		}
		if inside {
			key = z.Group
			break
		}
	}
	for _, d := range t.Dungeons {
		if d.Cell == cell && pos.Z < d.BelowZ {
			key = d.Group
			break
		}
	}
	if key == "floran_village" {
		key = "dion_town"
	}
	var nearest travelTown
	dist := math.Inf(1)
	for _, v := range t.Towns {
		if v.Key == key {
			return v
		}
		if d := math.Hypot(v.X-pos.X, v.Y-pos.Y); d < dist {
			nearest, dist = v, d
		}
	}
	return nearest
}
func (e *encounter) arrival(pos Point) (Point, bool) {
	if !validAir(pos) || !e.allowed(pos) {
		return Point{}, false
	}
	v, ok := e.geo.Floor(pos, pos)
	return v, ok && e.allowed(v) && distance(v, pos) <= 64
}
func (e *encounter) relocate(c *combatant, pos Point, action string, cost int64) {
	e.used[c.id] = true
	c.Actor.Position = pos
	c.Actor.Last = nil
	c.Focus, c.FocusUntil = 0, 0
	if p := c.Companion; p != nil {
		p.Position = pos
		p.Target, p.PetHate, p.OwnerHate = 0, 0, 0
	}
	e.log(action, c, c, cost)
}
func (e *encounter) recall(c *combatant) {
	q := c.PetPlan
	if q == nil || q.Karma > 0 || c.riding() {
		return
	}
	if pos, ok := e.arrival(network.town(c.Actor.Position).Point); ok {
		e.relocate(c, pos, "escape_scroll", 736)
	}
}

// Return false to let a hot bot walk when a route or its fare is unavailable.
func (e *encounter) travel(c *combatant, to Point, keep int64) bool {
	q := c.PetPlan
	if q == nil || q.Karma > 0 || q.Reserve < 0 || q.Adena < q.Reserve || c.riding() || c.rooted() || distance(c.Actor.Position, to) <= 2500 {
		return false
	}
	from, dest := network.town(c.Actor.Position), network.town(to)
	route, ok := network.paths[from.Key][dest.Key]
	if !ok || len(route.steps) == 0 || q.Adena-q.Reserve < route.fee+keep {
		return false
	}
	first := route.steps[0]
	gate, ok := e.petStop(c, from.Gate)
	if !ok {
		return false
	}
	landing, ok := e.arrival(first.Point)
	if !ok {
		return false
	}
	if distance(c.Actor.Position, gate) > 120 {
		if q.Items[736] > 0 && math.Hypot(c.Actor.Position.X-from.X, c.Actor.Position.Y-from.Y) > 2500 && !c.has("silence") {
			if _, valid := e.arrival(from.Point); valid {
				e.used[c.id] = true
				q.Items[736]--
				c.Casting = &SpellCast{Skill: Skill{ID: 2013, Kind: "recall", CastMS: 20000}, Due: e.at + 20000, Target: c.id, Takeover: e.world.Battle.Takeover}
				e.log("read_scroll", c, c, 736)
				return true
			}
		}
		if c.access != nil || c.raid != nil && highEpics[c.raid.Boss].pass != 0 {
			return e.questWalk(c, gate, 96, "gatekeeper_walk")
		}
		return e.move(c, gate, "gatekeeper_walk")
	}
	if !e.geo.Sight(c.Actor.Position, gate, 0) {
		return false
	}
	q.Adena -= first.Fee
	e.relocate(c, landing, "gatekeeper", first.Fee)
	return true
}
