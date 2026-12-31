package interlude

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Test the ordinary spawn centres against the XML pack and one terrain tile.
// This does not execute travelNear's random offset or send movement packets.
func TestQAHolyOrenCT0(t *testing.T) {
	root, geoDir := os.Getenv("LW_TRIAL_FIXTURES"), os.Getenv("QA_IVORY_GEODATA")
	if root == "" || geoDir == "" {
		t.Skip("requires unpacked CT0 and 22_19.l2j")
	}
	gameDir := filepath.Join(root, "dist", "game")
	p, s, _ := qaHolyHunter(t)
	raw := func(path string) []byte {
		b, e := os.ReadFile(filepath.Join(gameDir, "data", path))
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	read := func(path string, v any) {
		if e := xml.Unmarshal(raw(path), v); e != nil {
			t.Fatal(e)
		}
	}
	m := &s.game.restart
	if err := m.load(gameDir); err != nil {
		t.Fatal(err)
	}
	tile, e := loadTile(filepath.Join(geoDir, "22_19.l2j"))
	if e != nil {
		t.Fatal(e)
	}
	g := &region{tiles: map[[2]int32]*region{{22, 19}: tile}}
	s.game.geo = g
	var skills struct {
		Rows []struct {
			ID      int32   `xml:"id,attr"`
			Classes []int32 `xml:"classId"`
		} `xml:"npc"`
	}
	read("SkillLearn.xml", &skills)
	var spawns struct {
		Rows []struct {
			ID int32 `xml:"id,attr"`
			X  int32 `xml:"x,attr"`
			Y  int32 `xml:"y,attr"`
			Z  int32 `xml:"z,attr"`
		} `xml:"spawn>npc"`
	}
	read("spawns/Oren/OrenNPCs.xml", &spawns)
	var npcs struct {
		Rows []npcData `xml:"npc"`
	}
	read("stats/npcs/30100-30199.xml", &npcs)
	p.campus.teachers[5] = nil
	for _, n := range spawns.Rows {
		if n.ID != 30184 && n.ID != 30185 {
			continue
		}
		if !hasBypass(string(raw(fmt.Sprintf("html/trainer/%d.htm", n.ID))), "npc_%objectId%_SkillList") {
			t.Fatal(n.ID)
		}
		for _, v := range skills.Rows {
			if v.ID == n.ID && slices.Contains(v.Classes, 5) {
				for i := range npcs.Rows {
					d := &npcs.Rows[i]
					if d.ID == n.ID {
						s.game.teachers[n.ID] = v.Classes
						p.campus.teachers[5] = append(p.campus.teachers[5], &npc{id: n.ID, data: d, point: point{n.X, n.Y, n.Z}})
					}
				}
			}
		}
	}
	if len(p.campus.teachers[5]) != 2 {
		t.Fatal("master count", len(p.campus.teachers[5]))
	}
	now := time.Unix(100, 0)
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = 84584, 21992, -5288
	s.bags[1] = append(s.bag(), held{storage.InterludeItem{ItemID: 736, ObjectID: 3, EquippedSlot: -1, Quantity: 1}, itemDef{handler: "ItemSkills", shotSkill: 2013, shotLevel: 1, stackable: true}}, held{storage.InterludeItem{ItemID: 3053, ObjectID: 4, EquippedSlot: -1, Quantity: 1}, s.game.defs[3053]})
	if !p.qaHolyRecall(s, now) {
		t.Fatal("recall", m.townName(position(s.selected), 0))
	}
	dests := s.townScrollDestinations(now)
	if len(dests) != 14 {
		t.Fatal(len(dests))
	}
	for _, at := range dests {
		l, _ := g.entrySurface(at)
		at.z = l.z + 5
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
		trip := p.chooseCourse(now)
		if trip == nil || trip.target == nil || trip.step.lesson.ID != 262 || trip.step.lesson.Cost != 12000 {
			t.Fatal(at)
		}
		to := trip.target.location()
		if via, ok := g.qaTalkPoint(at, to); ok {
			to = via
		}
		if !g.canMoveToTarget(at, to, geoPolicy{}) {
			path := g.huntPath(at, to)
			if len(path) == 0 || !g.validHuntRoute(at, to, path, 64) {
				t.Fatal("no path", at, trip.target.id, len(path))
			}
		}
	}
}
