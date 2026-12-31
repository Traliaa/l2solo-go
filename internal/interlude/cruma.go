package interlude

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
)

// CT0 scripts/ai/areas/CrumaTower/CrumaTower.java and teleporters/others/30484.xml.
const crumaEnter = "Script CrumaTower ENTER"
const crumaExit = "teleport OTHER 0"

var crumaLandings = [2]point{{17776, 113968, -11671}, {17680, 113968, -11671}}
var crumaOutside = point{17253, 114232, -3440}

func (d *npcData) loadCruma(root string) error {
	if d.ID == 30483 && d.Type == "Folk" {
		dir := filepath.Join(root, "scripts", "ai", "areas", "CrumaTower")
		var pages [2]string
		for i, name := range []string{"30483.html", "30483-1.html"} {
			html, err := advancedHTML(filepath.Join(dir, name))
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			pages[i] = html
		}
		if hasBypass(pages[0], crumaEnter) {
			d.pages[0], d.pages[1] = pages[0], pages[1]
			d.cruma = true
		}
	}
	if d.ID != 30484 || d.Type != "Teleporter" || !hasBypass(d.pages[0], "npc_%objectId%_"+crumaExit) {
		return nil
	}
	var doc struct {
		Rows []struct {
			ID    int32 `xml:"id,attr"`
			Lists []struct {
				Type string        `xml:"type,attr"`
				Dest []destination `xml:"location"`
			} `xml:"teleport"`
		} `xml:"npc"`
	}
	err := readDataXML(filepath.Join(root, "teleporters", "others", "30484.xml"), &doc)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(doc.Rows) == 1 && doc.Rows[0].ID == 30484 && len(doc.Rows[0].Lists) == 1 {
		l := doc.Rows[0].Lists[0]
		p := crumaOutside
		d.cruma = l.Type == "OTHER" && len(l.Dest) == 1 && l.Dest[0] == (destination{X: p.x, Y: p.y, Z: p.z})
	}
	return nil
}

// An incomplete pack must never admit a character to a floor without Ponti.
func (s *play) crumaReturnAvailable() bool {
	if _, ok := s.game.geo.entrySurface(crumaOutside); !ok {
		return false
	}
	for _, n := range s.game.npcs[cellID(point{17725, 113906, -11671})] {
		if n.data.ID != 30484 || !n.data.cruma || n.data.Type != "Teleporter" {
			continue
		}
		at := n.location()
		for _, p := range crumaLandings {
			if _, ok := s.game.geo.entrySurface(p); !ok || distance3(p, at) > 150 || !s.game.geo.canMoveToTarget(p, at, geoPolicy{}) {
				return false
			}
		}
		return true
	}
	return false
}

func (s *play) crumaTravel(cmd string) error {
	n := s.serviceNPC()
	if n == nil || n != s.pageSource || !n.data.cruma || !s.shopIdle() || s.game.geo == nil || !hasBypass(s.page, cmd) || s.page != strings.ReplaceAll(n.data.pages[0], "%objectId%", fmt.Sprint(n.id)) {
		return s.send(packet{37})
	}
	if n.data.ID == 30483 && n.data.Type == "Folk" && cmd == crumaEnter {
		if s.base().level > 55 {
			return s.showPage(n, n.data.pages[1])
		}
		if s.crumaReturnAvailable() {
			return s.travelNear(crumaLandings[rand.IntN(2)], 0)
		}
	}
	if n.data.ID == 30484 && n.data.Type == "Teleporter" && cmd == fmt.Sprintf("npc_%d_%s", n.id, crumaExit) {
		return s.travelNear(crumaOutside, 0)
	}
	return s.send(packet{37})
}
