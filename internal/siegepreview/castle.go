package siegepreview

import (
	"encoding/json"
	"errors"
	"io"
	p "l2solo/internal/bots/population"
	"math"
)

type Point = p.SiegePoint
type location struct{ LocX, LocY, LocZ float64 }

func (v location) point() Point { return Point{X: v.LocX, Y: v.LocY, Z: v.LocZ} }

type Barrier struct {
	ID                                 int64
	X, Y, Plane, Low, High, MinZ, MaxZ float64
	Defence                            float64
}

type door struct {
	ID, HP                 int64
	Position               location
	Group                  string
	Bounds                 []float64
	Footprint              [][2]float64
	PDef                   float64
	Interior, Invulnerable bool
}

// Siege/Barriers.js projects each leaf onto its longest edge and closes
// the two-unit seam between leaves. The height check preserves bridges.
func (d door) barrier() (Barrier, error) {
	if len(d.Bounds) != 6 || d.ID <= 0 || d.HP <= 0 || d.PDef <= 0 {
		return Barrier{}, errors.New("invalid castle door")
	}
	a, b := d.Bounds, d.Footprint
	if len(b) == 0 {
		b = [][2]float64{{a[0], a[1]}, {a[3], a[1]}, {a[3], a[4]}, {a[0], a[4]}}
	}
	if len(b) < 3 || a[2] > a[5] {
		return Barrier{}, errors.New("invalid door bounds")
	}
	var x, y, length float64
	for i := range 2 {
		dx, dy := b[i+1][0]-b[i][0], b[i+1][1]-b[i][1]
		if n := math.Hypot(dx, dy); n > length {
			x = dx / n
			y = dy / n
			length = n
		}
	}
	if length == 0 {
		return Barrier{}, errors.New("empty door")
	}
	lo, hi, u, v := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, pt := range b {
		s, t := pt[0]*x+pt[1]*y, pt[1]*x-pt[0]*y
		lo = min(lo, s)
		hi = max(hi, s)
		u = min(u, t)
		v = max(v, t)
	}
	if d.Group != "wall" {
		lo--
		hi++
	}
	return Barrier{d.ID, x, y, (u + v) / 2, lo, hi, a[2], a[5], d.PDef}, nil
}
func (g Barrier) blocks(a, b Point) bool {
	dx, dy := b.X-a.X, b.Y-a.Y
	delta := dy*g.X - dx*g.Y
	if delta == 0 {
		return false
	}
	t := (g.Plane - a.Y*g.X + a.X*g.Y) / delta
	z := a.Z + t*(b.Z-a.Z)
	s := (a.X+t*dx)*g.X + (a.Y+t*dy)*g.Y
	return t >= 0 && t <= 1 && z >= g.MinZ && z <= g.MaxZ && s >= g.Low && s <= g.High
}

type CastleMap struct {
	Posts   []GuardPost
	Restart Point
	Field   []float64
	ID      int64
	Grounds []float64
	Gates   []Barrier
}

func (m CastleMap) Inside(v Point) bool {
	a := m.Grounds
	return len(a) == 6 && v.X >= a[0] && v.Y >= a[1] && v.Z >= a[2] && v.X <= a[3] && v.Y <= a[4] && v.Z <= a[5]
}
func (m CastleMap) Blocks(b *p.SiegeBattle, from, to Point, target int64) bool {
	for _, g := range m.Gates {
		if g.ID != target && !b.Doors[g.ID].Open && g.blocks(from, to) {
			return true
		}
	}
	return false
}

// ReadGludio consumes an operator-provided Gludio definition. No map files
// are bundled. The main approach follows BotSiegeProfiles.standardSteps.
func ReadGludio(r io.Reader) (CastleMap, p.SiegeBattle, error) {
	var src struct {
		ID              int64
		CastleGrounds   []float64
		Guards          [][]int64
		DefenderRestart location
		Battlefield     []float64
		Doors           []door
		Towers          []struct {
			ID       int64
			Position location
		}
		Artifact struct {
			NpcID    int64
			Position location
		}
	}
	var m CastleMap
	var b p.SiegeBattle
	if err := json.NewDecoder(r).Decode(&src); err != nil {
		return m, b, err
	}
	if src.ID != 1 || len(src.CastleGrounds) != 6 || src.Artifact.NpcID <= 0 {
		return m, b, errors.New("invalid Gludio profile")
	}
	m = CastleMap{ID: src.ID, Grounds: src.CastleGrounds, Restart: src.DefenderRestart.point(), Field: src.Battlefield}
	for _, slot := range src.Guards {
		if len(slot) < 7 || slot[0] <= 0 || slot[1] <= 0 || slot[6] < 0 {
			return m, b, errors.New("bad guard slot")
		}
		m.Posts = append(m.Posts, GuardPost{slot[0], slot[1], Point{X: float64(slot[2]), Y: float64(slot[3]), Z: float64(slot[4])}, slot[6] * 1000})
	}
	b.Castle = src.ID
	b.Finance.Castle = src.ID
	b.Doors = map[int64]p.SiegeStructure{}
	b.Towers = map[int64]p.SiegeStructure{}
	for _, d := range src.Doors {
		g, err := d.barrier()
		if err != nil {
			return m, b, err
		}
		if _, exists := b.Doors[d.ID]; exists {
			return m, b, errors.New("duplicate door")
		}
		m.Gates = append(m.Gates, g)
		b.Doors[d.ID] = p.SiegeStructure{Group: d.Group, HP: d.HP, MaxHP: d.HP, Position: d.Position.point(), Interior: d.Interior, Invulnerable: d.Invulnerable}
	}
	for _, t := range src.Towers {
		b.Towers[t.ID] = p.SiegeStructure{HP: 5000, MaxHP: 5000, Position: t.Position.point()}
	}
	if b.Doors[19210001].Group != "outer" || b.Doors[19210005].Group != "inner" || b.Towers[1].HP == 0 || b.Towers[3].HP == 0 {
		return m, b, errors.New("incomplete Gludio route")
	}
	id := src.Artifact.NpcID
	b.Artifacts = []p.SiegeArtifact{{ID: id, Position: src.Artifact.Position.point()}}
	b.Approaches = []p.AssaultRoute{{Door: 19210001, Heading: -math.Pi / 2, Outside: Point{X: -18416, Y: 113310, Z: -2768}, Inside: Point{X: -18416, Y: 112840, Z: -2768},
		Deploy: &Point{X: -18408, Y: 114640, Z: -2776}, Bridge: &Point{X: -18408, Y: 114024, Z: -2768}, Towers: []int64{1, 3},
		Firing: []Point{{X: -18460, Y: 113724, Z: -2768}, {X: -18275, Y: 113681, Z: -2768}},
		Steps: []p.AssaultStep{
			{Phase: "courtyard", Anchor: Point{X: -18535, Y: 112700, Z: -2768}},
			{Phase: "outer_tower", Target: 1, Anchor: Point{X: -18169, Y: 112775, Z: -2384}},
			{Phase: "inner", Target: 19210005, Anchor: Point{X: -18212, Y: 110650, Z: -2520}},
			{Phase: "inner_yard", Anchor: Point{X: -18180, Y: 110200, Z: -2512}},
			{Phase: "inner_tower", Target: 3, Anchor: Point{X: -18117, Y: 108593, Z: -2352}},
			{Phase: "seal_hall", Artifact: id, Anchor: Point{X: -18159, Y: 108140, Z: -2568}},
			{Phase: "seal", Artifact: id, Anchor: Point{X: -18108, Y: 108068, Z: -2448}},
		}}}
	return m, b, nil
}
