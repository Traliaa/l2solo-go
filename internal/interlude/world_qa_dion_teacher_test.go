package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// Exercise terrain and lesson eligibility without loading a world. When original
// data are supplied the PostgreSQL tests use the same teachers and endpoints.
func TestCT0DionRecoveryTeachers(t *testing.T) {
	if !qaDionTeacherFiles() {
		t.Skip("requires QA_CRUMA_DATA and QA_CRUMA_GEO")
	}
	for _, path := range qaPaths[3:] {
		t.Run(path.name, func(t *testing.T) { qaDionRecoveryTeacher(t, qaMidHunter(t, path)) })
	}
}

func qaDionTeacherFiles() bool {
	return os.Getenv("QA_CRUMA_DATA") != "" && os.Getenv("QA_CRUMA_GEO") != ""
}

func qaDionRecoveryTeacher(t *testing.T, s *play) (*npc, []int32) {
	t.Helper()
	dir := os.Getenv("QA_CRUMA_DATA")
	read := func(name string, v any) {
		if err := readDataXML(filepath.Join(dir, name+".xml"), v); err != nil {
			t.Fatal(err)
		}
	}
	curve, err := loadExperience(filepath.Dir(filepath.Clean(dir)))
	if err != nil || curve == nil || curve.Max <= 50 {
		t.Fatal("CT0 experience", err)
	}
	*s.game.classes[s.selected.ClassID].curve = *curve // qaMidHunter shares a private curve between both professions.
	var ls struct {
		Rows []struct {
			ID      int32   `xml:"id,attr"`
			Classes []int32 `xml:"classId"`
		} `xml:"npc"`
	}
	var sp struct {
		Rows []struct {
			ID int32 `xml:"id,attr"`
			X  int32 `xml:"x,attr"`
			Y  int32 `xml:"y,attr"`
			Z  int32 `xml:"z,attr"`
		} `xml:"spawn>npc"`
	}
	read("SkillLearn", &ls)
	read("spawns/Dion/DionNPCs", &sp)
	g := qaGateTerrain(t, [2]int32{20, 22})
	s.game.geo = g
	teacher := int32(30509)
	if s.selected.ClassID == 56 {
		teacher = 30458
	}
	var npcs struct {
		Rows []struct {
			ID   int32  `xml:"id,attr"`
			Kind string `xml:"type,attr"`
		} `xml:"npc"`
	}
	read(fmt.Sprintf("stats/npcs/%d-%d", teacher/100*100, teacher/100*100+99), &npcs)
	raw, err := os.ReadFile(filepath.Join(dir, "html", "trainer", fmt.Sprintf("%d.htm", teacher)))
	if err != nil || !hasBypass(string(raw), "npc_%objectId%_SkillList") {
		t.Fatal("bypass", teacher)
	}
	n := &npc{id: 74, data: &npcData{ID: teacher}}
	for _, v := range npcs.Rows {
		if v.ID == teacher {
			n.data.Type = v.Kind
		}
	}
	for _, v := range sp.Rows {
		if v.ID == teacher {
			n.point = point{v.X, v.Y, v.Z}
		}
	}
	var classes []int32
	for _, v := range ls.Rows {
		if v.ID == teacher {
			classes = v.Classes
		}
	}
	if n.data.Type != "Trainer" || !qaMerchantFloor(g, n.point) {
		t.Fatal(teacher, n.point, n.data.Type)
	}
	for _, class := range []int32{45, 46, 56, 57} {
		if slices.Contains(classes, class) != ((teacher == 30509) == (class <= 46)) {
			t.Fatal(teacher, class)
		}
	}
	from := qaDionHome[len(qaDionHome)-1]
	// Model 100 units/s, rounding each segment up and allowing an extra tick.
	now := time.Unix(100, 0)
	deadline := now.Add(120 * time.Second)
	for i := 0; i < 18; i++ {
		if distance3(from, n.point) <= 220 && g.canSeeTarget(from, n.point) {
			break
		}
		if s.qaTravel.stalled(now, from, n.point) {
			t.Fatal("stalled")
		}
		goal := n.point
		if distance3(from, goal) <= 900 {
			if pt, ok := g.qaTalkPoint(from, goal); ok {
				goal = pt
			}
		}
		if s.qaTravel.hasClick && from == s.qaTravel.lastClick && goal != s.qaTravel.lastGoal {
			s.huntWalk = huntWalk{}
		}
		s.qaPlanWalk(from, goal, now)
		pt, ok := s.huntWalk.waypoint(g, from, goal, now)
		if !ok {
			t.Fatal("no step", teacher, i)
		}
		s.qaTravel.lastClick, s.qaTravel.lastGoal, s.qaTravel.hasClick = pt, goal, true
		dest := g.destinations(from, pt)
		for _, to := range dest {
			path := g.segment(from, to)
			if len(path) == 0 {
				break
			}
			from = path[len(path)-1]
			now = now.Add(time.Duration(1+(len(path)+19)/20) * 200 * time.Millisecond)
		}
		if !now.Before(deadline) {
			t.Fatal("timeout")
		}
	}

	if distance3(from, n.point) > 220 || !g.canSeeTarget(from, n.point) {
		t.Fatal("approach", teacher, from, n.point)
	}
	t.Log(teacher, from, distance3(from, n.point), now.Sub(time.Unix(100, 0)))
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = from.x, from.y, from.z
	return n, classes
}
