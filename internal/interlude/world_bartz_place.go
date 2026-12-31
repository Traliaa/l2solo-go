package interlude

import (
	"math"
	"os"
	"strings"
)

func (s *play) bartzPlaceReply(q botQuestion, id int32, sender string) bool {
	g := s.game
	if q.group != nil || g == nil || !g.bartzChatEnabled() {
		return false
	}
	switch strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(q.text), " !?.")), " ")) {
	case "где я нахожусь", "какой город рядом со мной":
		return os.Getenv("L2SOLO_BARTZ_PLACE") == "1" && s.bartzMapReply(q, id, sender, g.bartzPlaceLine)
	case "куда ведет гк", "куда ведёт гк", "куда отсюда телепортироваться", "маршруты гк":
		return os.Getenv("L2SOLO_BARTZ_TOWN_NAMES") == "1" && s.bartzMapReply(q, id, sender, g.bartzTownRoutes)
	}
	return false
}

func placeDirection(at, anchor point) string {
	compass := [...]string{"восточнее", "юго-восточнее", "южнее", "юго-западнее", "западнее", "северо-западнее", "севернее", "северо-восточнее"}
	dx := float64(at.x) - float64(anchor.x)
	dy := float64(at.y) - float64(anchor.y)
	// CT0's positive Y points south. Java Math.round rounds negative
	// half-way values toward positive infinity, unlike Go math.Round.
	sector := int(math.Floor(math.Atan2(dy, dx)*4/math.Pi + 0.5))
	return compass[(sector+8)%8]
}

// Place.point uses landmarks. In CT0 the loaded non-chaotic restart
// points are the anchors. Iterate the town list and its XML points in
// source order to keep the first candidate when two scores are equal.
func (g *Game) bartzPlaceLine(from presence) string {
	best := math.Inf(1)
	var anchor point
	var title string
	for _, town := range gmTowns {
		for _, at := range g.restart.towns[town.region] {
			score := distance2(from.point, at) + min(35000, 2.5*float64(absDelta(from.z, at.z)))
			if score < best {
				best, anchor, title = score, at, town.label
			}
		}
	}
	if best > 19500 {
		region := g.restart.grid[xy{(from.x >> 15) + 20, (from.y >> 15) + 18}]
		for _, town := range gmTowns {
			if town.region == region {
				return "Ты в районе «" + town.label + "»."
			}
		}
		return "Не вижу поблизости знакомых ориентиров."
	}
	d := distance2(from.point, anchor)
	prefix := ""
	switch {
	case d < 1250:
		return "Ближайший ориентир — " + title + "."
	case d < 2500:
		prefix = "чуть "
	case d > 5800:
		prefix = "далеко "
	}
	return "Ты " + prefix + placeDirection(from.point, anchor) + " ориентира «" + title + "»."
}
