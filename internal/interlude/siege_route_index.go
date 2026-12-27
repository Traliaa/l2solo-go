//go:build siegepreview

package interlude

// Node numbers start at one. Blocks never move when a search grows, and
// contain no pointers for the collector to scan. Only visited XY pages are
// allocated. Each cell chains all of its distinct tower layers.
type routeNode struct {
	point
	parent, lower uint32
	cost, slot    int32
	h             float64
}
type routePage [256]uint32
type routeSearch struct {
	pages  map[[2]int32]*routePage
	blocks []*[4096]routeNode
	count  uint32
	open   []uint32
}

func (s *routeSearch) node(id uint32) *routeNode {
	return &s.blocks[(id-1)>>12][(id-1)&4095]
}
func (s *routeSearch) cell(x, y int32) *uint32 {
	key := [2]int32{x >> 4, y >> 4}
	p := s.pages[key]
	if p == nil {
		p = &routePage{}
		s.pages[key] = p
	}
	return &p[(x&15)*16+(y&15)]
}
func (s *routeSearch) add(head *uint32, p point, h float64) uint32 {
	if s.count&4095 == 0 {
		s.blocks = append(s.blocks, new([4096]routeNode))
	}
	s.count++
	*s.node(s.count) = routeNode{point: p, h: h, lower: *head, slot: -1}
	*head = s.count
	return s.count
}

func (s *routeSearch) Less(i, j int) bool {
	a, b := s.node(s.open[i]), s.node(s.open[j])
	x, y := float64(a.cost)+a.h, float64(b.cost)+b.h
	return x < y || x == y && a.h < b.h
}
func (s *routeSearch) Swap(i, j int) {
	s.open[i], s.open[j] = s.open[j], s.open[i]
	s.node(s.open[i]).slot = int32(i)
	s.node(s.open[j]).slot = int32(j)
}

// A shorter path only decreases a score, so an existing entry moves up.
func (s *routeSearch) offer(id uint32) {
	n := s.node(id)
	i := int(n.slot)
	if i < 0 {
		i = len(s.open)
		n.slot = int32(i)
		s.open = append(s.open, id)
	}
	for i > 0 {
		p := (i - 1) / 2
		if !s.Less(i, p) {
			break
		}
		s.Swap(i, p)
		i = p
	}
}
func (s *routeSearch) pop() uint32 {
	id := s.open[0]
	last := len(s.open) - 1
	s.Swap(0, last)
	s.open = s.open[:last]
	s.node(id).slot = -2
	for i := 0; ; {
		child := 2*i + 1
		if child >= last {
			break
		}
		if child+1 < last && s.Less(child+1, child) {
			child++
		}
		if !s.Less(child, i) {
			break
		}
		s.Swap(child, i)
		i = child
	}
	return id
}
