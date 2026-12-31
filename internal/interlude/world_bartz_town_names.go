package interlude

import (
	"slices"
	"strings"
)

// TownNames.ru aliases are only hints. Resolve to a CT0 region and use
// its existing Russian label, never arbitrary text from a menu.
func bartzTownRegion(name string) string {
	switch strings.ToLower(strings.Join(strings.Fields(name), " ")) {
	case "aden castle town", "town of aden", "aden":
		return "aden_town"
	case "darkelven town", "dark elven village", "dark elf village":
		return "darkelf_town"
	case "dion castle town", "town of dion", "dion":
		return "dion_castle_town"
	case "dwarven town", "dwarven village":
		return "dwarf_town"
	case "elven town", "elven village":
		return "elf_town"
	case "giran castle town", "town of giran", "giran":
		return "giran_castle_town"
	case "gludin castle town", "gludin village", "village of gludin", "gludin":
		return "gludin_town"
	case "gludio castle town", "town of gludio", "gludio":
		return "gludio_castle_town"
	case "goddard town", "town of goddard", "goddard":
		return "godard_town"
	case "heine town", "heine":
		return "heiness_town"
	case "hunters village", "hunters' village", "hunter's village":
		return "hunter_town"
	case "orc town", "orc village":
		return "orc_town"
	case "oren castle town", "town of oren", "oren":
		return "oren_castle_town"
	case "rune town", "rune township", "rune":
		return "rune_town"
	case "talking island town", "talking island village":
		return "talking_island_town"
	case "town of schuttgart", "schuttgart":
		return "town_of_schuttgart"
	}
	return ""
}

func (g *Game) bartzRouteTown(d destination, level int32) string {
	if !d.allowed(level) || g.geo == nil {
		return ""
	}
	region := bartzTownRegion(d.Name)
	at := point{d.X, d.Y, d.Z}
	if region == "" || g.restart.grid[xy{(at.x >> 15) + 20, (at.y >> 15) + 18}] != region || g.bartzDamageAt(at) {
		return ""
	}
	if _, ok := g.geo.entrySurface(at); !ok {
		return ""
	}
	for _, town := range gmTowns {
		if town.region != region {
			continue
		}
		for _, center := range g.restart.towns[region] {
			if distance3(center, at) <= 1600 {
				return town.label
			}
		}
	}
	return ""
}

const noBartzRoutes = "Не могу подтвердить маршруты. Проверь меню ближайшего ГК."

func (g *Game) bartzTownRoutes(from presence) string {
	if g.geo == nil || !strings.Contains(g.gateHTML, "%locations%") {
		return noBartzRoutes
	}
	var gate *npc
	best := 250.
	g.npcs.near(cellID(from.point), func(n *npc) {
		if n == nil || n.id <= 0 || n.data == nil || n.data.ID <= 0 || n.data.Type != "Teleporter" || n.monster() ||
			n.destroyed.Load() || n.control != nil || n.fieldOwner != 0 || n.mobileHire || n.flagClan != 0 || n.forestPeriod != "" || len(g.gates[n.data.ID]) == 0 {
			return
		}
		n.mu.Lock()
		unavailable := n.resolving || n.maxHP > 0 && n.hp <= 0 || !n.revive.IsZero()
		n.mu.Unlock()
		if unavailable {
			return
		}
		at := n.location()
		d := distance3(from.point, at)
		if d > best || d == best && gate != nil && gate.id <= n.id ||
			!hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports") && !hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports NORMAL") ||
			!g.geo.canSeeTarget(from.point, at) || !g.geo.canMoveToTarget(from.point, at, geoPolicy{}) {
			return
		}
		gate, best = n, d
	})
	if gate == nil {
		return noBartzRoutes
	}
	var names []string
	for _, d := range g.gates[gate.data.ID] {
		if name := g.bartzRouteTown(d, from.level); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
			if len(names) == 3 {
				break
			}
		}
	}
	if len(names) == 0 {
		return noBartzRoutes
	}
	return "В меню ближайшего ГК — " + strings.Join(names, ", ") + "."
}
