package interlude

// L2J CT0 GeoEngine, Region, FlatBlock, ComplexBlock and MultilayerBlock
// in the supplied Living Worlds archive. See NOTICE.
import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

const (
	regionX        = -655360 + 17*32768
	regionY        = -589824 + 25*32768
	maxRegionBytes = 128 << 20
	maxStep        = 40
)

type point struct{ x, y, z int32 }
type surface struct {
	z    int32
	mask byte
}
type region struct {
	lookup  func([2]int32) *region
	tiles   map[[2]int32]*region
	data    []byte
	offsets [256 * 256]int
}

func loadRegion(dir string) (*region, error) {
	if dir == "" {
		return nil, nil
	}
	world := &region{tiles: make(map[[2]int32]*region)}
	for x := int32(16); x <= 26; x++ {
		for y := int32(10); y <= 25; y++ {
			file := filepath.Join(dir, fmt.Sprintf("%d_%d.l2j", x, y))
			tile, err := loadTile(file)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return nil, fmt.Errorf("%s: %w", file, err)
			}
			world.tiles[[2]int32{x, y}] = tile
		}
	}
	if len(world.tiles) == 0 {
		return nil, errors.New("no CT0 regions in GEODATA_DIR")
	}
	return world, nil
}

func loadTile(file string) (*region, error) {
	f, err := os.Open(file)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxRegionBytes {
		return nil, errors.New("invalid geodata file type or size")
	}
	b := make([]byte, info.Size())
	if _, err = io.ReadFull(f, b); err != nil {
		return nil, err
	}
	return parseRegion(b)
}

// Index the immutable file once. Cell reads below rely on these bounds.
func parseRegion(b []byte) (*region, error) {
	r := &region{data: b}
	pos := 0
	for i := range r.offsets {
		if pos >= len(b) {
			return nil, io.ErrUnexpectedEOF
		}
		r.offsets[i] = pos
		kind := b[pos]
		pos++
		switch kind {
		case 0:
			pos += 2
		case 1:
			pos += 128
		case 2:
			for range 64 {
				if pos >= len(b) {
					return nil, io.ErrUnexpectedEOF
				}
				n := int(b[pos])
				if n == 0 || n > 125 {
					return nil, fmt.Errorf("block %d: invalid layer count", i)
				}
				pos += 1 + n*2
			}
		default:
			return nil, fmt.Errorf("block %d: unknown type %d", i, kind)
		}
		if pos > len(b) {
			return nil, io.ErrUnexpectedEOF
		}
	}
	if pos != len(b) {
		return nil, errors.New("unexpected trailing geodata")
	}
	return r, nil
}

func absDelta(a, b int32) int64 {
	d := int64(a) - int64(b)
	return max(d, -d)
}

func (r *region) block(p point) (byte, []byte, int) {
	if r != nil && r.lookup != nil {
		r = r.lookup([2]int32{(p.x >> 15) + 20, (p.y >> 15) + 18})
	} else if r != nil && r.tiles != nil {
		r = r.tiles[[2]int32{(p.x >> 15) + 20, (p.y >> 15) + 18}]
	} else if p.x < regionX || p.x >= regionX+32768 || p.y < regionY || p.y >= regionY+32768 {
		return 0, nil, 0
	}
	if r == nil {
		return 0, nil, 0
	}
	x, y := (p.x&32767)/16, (p.y&32767)/16
	b := r.data[r.offsets[x/8*256+y/8]:]
	idx := (x%8)*8 + y%8
	n := 1
	bType := b[0]
	switch bType {
	case 0:
		return 0, b[1:], 1
	case 1:
		b = b[1+2*idx:]
	case 2:
		b = b[1:]
		for range idx {
			b = b[1+2*int(b[0]):]
		}
		n = int(b[0])
		b = b[1:]
	}
	return bType, b, n
}

func (r *region) nearest(p point) (surface, bool) {
	return r.layerAt(p, true)
}

func (r *region) layerAt(p point, allowFallback bool) (surface, bool) {
	bType, b, n := r.block(p)
	if n == 0 {
		return surface{}, false
	}
	if bType == 0 {
		return surface{int32(int16(le.Uint16(b))), 15}, true
	}
	lower := int32(math.MinInt32)
	var best surface
	for i := range n {
		v := le.Uint16(b[2*i:])
		z := int32(int16(v&0xfff0)) >> 1
		if z <= p.z && z > lower {
			lower = z
		}
		if i == 0 || absDelta(z, p.z) < absDelta(best.z, p.z) {
			best = surface{z, byte(v & 15)}
		}
	}
	// MultilayerBlock.getNearestZ falls back to getNextLowerZ.
	// The NSWE mask still refers to getNearestLayer at the requested Z.
	if allowFallback && bType == 2 && int64(best.z)-int64(p.z) > 1000 {
		best.z = lower
		if lower == math.MinInt32 {
			best.z = p.z
		}
	}
	return best, true
}

// GridLineIterator2D from CT0. Midpoint ties stay on the dominant axis.
type gridLine struct{ x, y, dx, dy, sx, sy, remaining, err int32 }

func grid(from, to point) gridLine {
	x, y := from.x>>4, from.y>>4
	dx, dy := (to.x>>4)-x, (to.y>>4)-y
	sx, sy := int32(1), int32(1)
	if dx < 0 {
		sx = -1
		dx = -dx
	}
	if dy < 0 {
		sy = -1
		dy = -dy
	}
	n := max(dx, dy)
	return gridLine{x, y, dx, dy, sx, sy, n, n / 2}
}

func (g *gridLine) next() bool {
	if g.remaining == 0 {
		return false
	}
	g.remaining--
	if g.dy > g.dx {
		g.y += g.sy
		g.err -= g.dx
		if g.err < 0 {
			g.x += g.sx
			g.err += g.dy
		}
	} else {
		g.x += g.sx
		g.err -= g.dy
		if g.err < 0 {
			g.y += g.sy
			g.err += g.dx
		}
	}
	return true
}

func (r *region) allows(x, y, z int32, bits byte) bool {
	v, ok := r.nearest(point{x*16 + 8, y*16 + 8, z})
	return ok && v.mask&bits == bits
}

// GeoEngine.checkNearestNsweAntiCornerCut tests the side cells at the
// previous height, not at the destination layer.
func (r *region) cross(x, y, z, nx, ny int32) bool {
	var horizontal, vertical byte
	if nx > x {
		horizontal = 1
	} else if nx < x {
		horizontal = 2
	}
	if ny > y {
		vertical = 4
	} else if ny < y {
		vertical = 8
	}
	if horizontal != 0 && vertical != 0 {
		if !r.allows(x, ny, z, horizontal) || !r.allows(nx, y, z, vertical) {
			return false
		}
	}
	return r.allows(x, y, z, horizontal|vertical)
}

// Loaded terrain only. DoorData and FenceData are not yet available.
// canMoveToTarget excludes partially blocked nodes when configured.
// getValidLocation instead returns the centre of the last reachable cell.
type geoPolicy struct {
	avoidObstructed bool
	pathfinding     bool
}

func (r *region) trace(from, to point, policy geoPolicy, clip bool) (point, bool) {
	start, ok := r.nearest(from)
	if !ok {
		return from, false
	}
	from.z = start.z
	end, ok := r.nearest(to)
	if !ok {
		return from, false
	}
	to.z = end.z
	line := grid(from, to)
	x, y, z := line.x, line.y, from.z
	for line.next() {
		next, loaded := r.nearest(point{line.x*16 + 8, line.y*16 + 8, z})
		if !loaded {
			return point{x*16 + 8, y*16 + 8, z}, false
		}
		blocked := false
		if clip {
			blocked = policy.pathfinding && !r.anyDirection(line.x, line.y, next.z)
		} else if policy.avoidObstructed {
			blocked = !r.allows(line.x, line.y, next.z, 15)
		}
		if next.z-z > maxStep || blocked || !r.cross(x, y, z, line.x, line.y) {
			return point{x*16 + 8, y*16 + 8, z}, false
		}
		x, y, z = line.x, line.y, next.z
	}
	if z != to.z {
		return from, false
	}
	return to, true
}

func (r *region) anyDirection(x, y, z int32) bool {
	v, ok := r.nearest(point{x*16 + 8, y*16 + 8, z})
	return ok && v.mask != 0
}

func (r *region) canMoveToTarget(from, to point, policy geoPolicy) bool {
	_, ok := r.trace(from, to, policy, false)
	return ok
}

func (r *region) getValidLocation(from, to point, policy geoPolicy) point {
	end, _ := r.trace(from, to, policy, true)
	return end
}

func (r *region) destinations(from, to point) []point {
	// MoveToLocation.readImpl/runImpl: 9900 world units per click.
	d := math.Hypot(float64(to.x)-float64(from.x), float64(to.y)-float64(from.y))
	if d < 1 || d > 9900 || to.z < math.MinInt16 || to.z > math.MaxInt16 {
		return nil
	}
	surface, ok := r.nearest(to)
	if !ok || surface.mask == 0 {
		return nil
	}
	policy := geoPolicy{avoidObstructed: true, pathfinding: true}
	if d <= 3000 && !(int64(from.z)-int64(to.z) > 300 && d < 300) {
		clipped := r.getValidLocation(from, to, policy)
		distance := math.Hypot(float64(clipped.x-from.x), float64(clipped.y-from.y))
		// Creature.moveToLocation tries PathFinding when a player loses
		// more than 30 units after terrain correction.
		if d-distance > 30 {
			path := r.findPath(from, to, true)
			if len(path) > 1 {
				path[len(path)-1].x = to.x
				path[len(path)-1].y = to.y
				return path
			}
		}
		if distance < 1 {
			return nil
		}
		to = clipped
	} else {
		to.z = surface.z
	}
	return []point{to}
}

func (r *region) segment(from, to point) []point {
	d := math.Hypot(float64(to.x-from.x), float64(to.y-from.y))
	if d < 1 {
		return nil
	}
	n := int(math.Ceil(d))
	path := make([]point, n+1)
	path[0] = from
	for i := 1; i <= n; i++ {
		f := float64(i) / float64(n)
		p := point{from.x + int32(math.Round(float64(to.x-from.x)*f)), from.y + int32(math.Round(float64(to.y-from.y)*f)), path[i-1].z}
		if p.x>>4 != path[i-1].x>>4 || p.y>>4 != path[i-1].y>>4 {
			layer, loaded := r.nearest(p)
			if !loaded {
				return nil
			}
			p.z = layer.z
		}
		path[i] = p
	}
	path[n] = to
	return path
}
