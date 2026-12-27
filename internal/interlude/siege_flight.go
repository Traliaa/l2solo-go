//go:build siegepreview

package interlude

import (
	sp "l2solo/internal/siegepreview"
	"math"
)

func (g siegeTerrain) AirGround(p sp.Point) (sp.Point, bool) {
	if !(math.Abs(p.X) <= 655360 && math.Abs(p.Y) <= 655360 && math.Abs(p.Z) <= 32767) {
		return sp.Point{}, false
	}
	v, ok := g.geo.nearest(point{int32(math.Round(p.X)), int32(math.Round(p.Y)), int32(math.Round(p.Z))})
	if !ok {
		return sp.Point{}, false
	}
	p.Z = float64(v.z)
	return p, true
}
