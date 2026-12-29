package interlude

// Adapted from CT0 pathfinding/{GeoLocation,GeoNode,NodeBuffer,PathFinding}
// using GeoEngineConfig defaults. Each search owns its queue and cell cache.
import (
	"container/heap"
	"math"
	"slices"
)

type node struct {
	point  // cell coordinates X,Y, world height Z
	mask   byte
	parent *node
	g, h   float64
	slot   int
	closed bool
}
type frontier []*node

func (q frontier) Len() int { return len(q) }
func (q frontier) Less(i, j int) bool {
	a, b := q[i], q[j]
	if a.g+a.h == b.g+b.h {
		return a.h < b.h
	}
	return a.g+a.h < b.g+b.h
}
func (q frontier) Swap(i, j int) { q[i], q[j] = q[j], q[i]; q[i].slot = i; q[j].slot = j }
func (q *frontier) Push(x any)   { n := x.(*node); n.slot = len(*q); *q = append(*q, n) }
func (q *frontier) Pop() any     { a := *q; n := a[len(a)-1]; n.slot = -1; *q = a[:len(a)-1]; return n }

type search struct {
	r                  *region
	baseX, baseY, size int32
	target             point
	nodes              map[int32]*node
	floors             map[point]*node
	open               frontier
}

func (s *search) get(x, y, z int32) *node {
	i, j := x-s.baseX, y-s.baseY
	if i < 0 || j < 0 || i >= s.size || j >= s.size {
		return nil
	}
	if s.floors != nil {
		l, ok := s.r.nearest(point{x*16 + 8, y*16 + 8, z})
		if !ok {
			return nil
		}
		key := point{x, y, l.z}
		if v := s.floors[key]; v != nil {
			return v
		}
		v := &node{point: key, mask: l.mask, slot: -1}
		s.floors[key] = v
		return v
	}
	key := i*s.size + j
	if v := s.nodes[key]; v != nil {
		return v
	}
	l, ok := s.r.nearest(point{x*16 + 8, y*16 + 8, z})
	if !ok {
		return nil
	}
	v := &node{point: point{x, y, l.z}, mask: l.mask, slot: -1}
	s.nodes[key] = v
	return v
}
func (s *search) high(x, y, z int32) bool {
	v := s.get(x, y, z)
	return v == nil || v.mask != 15 || absDelta(v.z, z) > 16
}
func (s *search) add(cur *node, dx, dy int32) *node {
	x, y := cur.x+dx, cur.y+dy
	n := s.get(x, y, cur.z)
	if s.floors != nil && (n == nil || n.mask == 0 || n.z-cur.z > maxStep || !s.r.cross(cur.x, cur.y, cur.z, x, y)) {
		return nil
	}
	if n == nil || n.closed {
		return n
	}
	z := n.z
	weight := 0.5
	if n.mask != 15 || absDelta(z, cur.z) > 16 {
		weight = 3
	} else if s.high(x+1, y, z) || s.high(x-1, y, z) || s.high(x, y+1, z) || s.high(x, y-1, z) {
		weight = 2
	} else if dx != 0 && dy != 0 {
		weight = float64(float32(0.707))
	}
	cost := cur.g + weight
	if n.slot < 0 || cost < n.g {
		n.parent = cur
		n.g = cost
		n.h = heuristic(n.point, s.target)
		if n.slot >= 0 {
			heap.Remove(&s.open, n.slot)
		}
		heap.Push(&s.open, n)
	}
	return n
}
func heuristic(a, b point) float64 {
	x, y, z := a.x-b.x, a.y-b.y, a.z-b.z
	return math.Sqrt(float64(x*x+y*y) + float64(z*z)/256)
}
func (s *search) neighbors(cur *node) {
	// Visit in NodeBuffer order, including diagonals.
	var e, w, n, b *node
	if cur.mask&1 != 0 {
		e = s.add(cur, 1, 0)
	}
	if cur.mask&4 != 0 {
		b = s.add(cur, 0, 1)
	}
	if cur.mask&2 != 0 {
		w = s.add(cur, -1, 0)
	}
	if cur.mask&8 != 0 {
		n = s.add(cur, 0, -1)
	}
	if e != nil && b != nil && e.mask&4 != 0 && b.mask&1 != 0 {
		s.add(cur, 1, 1)
	}
	if b != nil && w != nil && w.mask&4 != 0 && b.mask&2 != 0 {
		s.add(cur, -1, 1)
	}
	if n != nil && e != nil && e.mask&8 != 0 && n.mask&1 != 0 {
		s.add(cur, 1, -1)
	}
	if n != nil && w != nil && w.mask&8 != 0 && n.mask&2 != 0 {
		s.add(cur, -1, -1)
	}
}
func (r *region) searchNodes(a, b point, size int32) *node {
	s := search{r: r, target: b, baseX: a.x + (b.x-a.x-size)/2, baseY: a.y + (b.y-a.y-size)/2, size: size, nodes: make(map[int32]*node)}
	return s.route(a, b)
}
func (s *search) route(a, b point) *node {
	start := s.get(a.x, a.y, a.z)
	if start == nil {
		return nil
	}
	start.h = heuristic(a, b)
	heap.Push(&s.open, start)
	for i := 0; i < 7000 && len(s.open) > 0; i++ {
		cur := heap.Pop(&s.open).(*node)
		if cur.x == b.x && cur.y == b.y && (cur.z == b.z || s.floors == nil && absDelta(cur.z, b.z) < 64) {
			return cur
		}
		cur.closed = true
		s.neighbors(cur)
	}
	return nil
}

func (r *region) layersNear(p point) []int32 {
	v, ok := r.nearest(p)
	if !ok {
		return nil
	}
	out := []int32{v.z}
	kind, data, n := r.block(p)
	if kind != 2 {
		return out
	}
	above, below := int32(math.MaxInt32), int32(math.MinInt32)
	for i := range n {
		z := int32(int16(le.Uint16(data[i*2:])&0xfff0)) >> 1
		if z > v.z {
			above = min(above, z)
		}
		if z < v.z {
			below = max(below, z)
		}
	}
	if above > v.z+1 && absDelta(above, p.z) <= 64 {
		out = append(out, above)
	}
	if below < v.z-1 && absDelta(below, p.z) <= 64 {
		out = append(out, below)
	}
	if len(out) == 3 && absDelta(out[2], p.z) < absDelta(out[1], p.z) {
		out[1], out[2] = out[2], out[1]
	}
	return out
}

func (r *region) findPath(from, to point, playable bool) []point {
	a, b := point{from.x >> 4, from.y >> 4, 0}, point{to.x >> 4, to.y >> 4, 0}
	need := 64 + 2*max(absDelta(a.x, b.x), absDelta(a.y, b.y))
	var size int32
	for _, v := range []int32{100, 128, 192, 256, 320, 384, 500} {
		if int64(v) >= need {
			size = v
			break
		}
	}
	if size == 0 {
		return nil
	}
	starts, ends := r.layersNear(from), r.layersNear(to)
	for _, z := range starts {
		a.z = z
		for _, tz := range ends {
			b.z = tz
			if goal := r.searchNodes(a, b, size); goal != nil {
				return r.postFilter(from, turns(goal), playable)
			}
		}
	}
	return nil
}
func turns(n *node) []point {
	path := make([]point, 0)
	var dx, dy int32
	for ; n.parent != nil; n = n.parent {
		x, y := n.x-n.parent.x, n.y-n.parent.y
		if dx != x || dy != y {
			dx, dy = x, y
			path = append(path, point{n.x*16 + 8, n.y*16 + 8, n.z})
		}
	}
	slices.Reverse(path)
	return path
}
func (r *region) postFilter(start point, path []point, playable bool) []point {
	for pass := 0; pass < 3 && len(path) > 2; pass++ {
		cur := start
		kept := path[:0]
		for i := 0; i < len(path)-1; i++ {
			if !r.canMoveToTarget(cur, path[i+1], geoPolicy{avoidObstructed: true, pathfinding: true}) {
				cur = path[i]
				kept = append(kept, cur)
			}
		}
		kept = append(kept, path[len(path)-1])
		if !playable || len(kept) == len(path) {
			return kept
		}
		path = kept
	}
	return path
}
