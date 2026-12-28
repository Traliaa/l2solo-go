package interlude

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestRaidBowPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	for _, tc := range []struct {
		id     int32
		bonus  float64
		damage int32
	}{
		{25429, 0.28299999237060547, 10},
		{25437, 0.48500001430511475, 18},
		{25441, 1.1011000275611877, 41},
		{25517, 1, 37},
		{29001, 0.1820000410079956, 6},
		{29014, 0.1820000410079956, 6},
		{29019, 0.9900000095367432, 37},
	} {
		def := packBowDefence(t, root, tc.id)
		if def.multiplier() != tc.bonus {
			t.Fatalf("%d: %.17g", tc.id, def.multiplier())
		}
		checkResistedStrike(t, def, itemDef{bow: true}, 37.9, tc.damage)
		checkResistedStrike(t, def, itemDef{weaponType: "SWORD", mask: 128}, 37.9, 37)
	}
	dir := filepath.Join(root, "data")
	for _, tc := range []struct {
		id, rank int32
		factor   float32
		duration time.Duration
	}{
		{4519, 1, 1.9, 0}, {4520, 1, 0.9, 0}, {5098, 1, 0.7, time.Minute}, {5098, 2, 0.7, time.Minute},
	} {
		e, err := readNPCBowEffect(dir, tc.id, tc.rank)
		if err != nil || e.factor != tc.factor || e.duration != tc.duration || tc.id == 5098 && e.priority != tc.rank {
			t.Fatal(tc, e, err)
		}
	}
}

func TestNPCBowEffects(t *testing.T) {
	dir := t.TempDir()
	folder := filepath.Join(dir, "stats", "skills")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	const capture = `<list><skill id="5098" levels="2"><operateType>A2</operateType><targetType>NONE</targetType><abnormalType>SEIZURE_PENALTY</abnormalType><abnormalTime>60</abnormalTime><abnormalLevel>#abnormalLevels</abnormalLevel><table name="#abnormalLevels">1 2</table><effects><effect name="DefenceTrait"><BOW>-30</BOW></effect></effects></skill></list>`
	if err := os.WriteFile(filepath.Join(folder, "05000-05099.xml"), []byte(capture), 0600); err != nil {
		t.Fatal(err)
	}
	load := func(rank int32) npcBowEffect {
		t.Helper()
		e, err := readNPCBowEffect(dir, 5098, rank)
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	low, high := load(1), load(2)
	if _, err := readNPCBowEffect(dir, 5098, 3); err == nil {
		t.Fatal("invalid rank")
	}
	if _, err := readNPCBowEffect(dir, 112, 1); err == nil {
		t.Fatal("player buff accepted as NPC effect")
	}
	now := time.Unix(100, 0)
	at := func(seconds int) time.Time { return now.Add(time.Duration(seconds) * time.Second) }
	data := &npcData{Type: "Monster", Level: 11, bowDefence: bowResistance(float64(float32(1.01)) - 1)}
	data.Stats.Defence.Physical = 76
	n := &npc{id: 2, hp: 100, maxHP: 100, respawn: time.Second, point: point{x: 16}, heading: 0x8000, data: data}
	other := &npc{data: data, hp: 100}
	base := n.bowMultiplier(now)
	if !n.startBowEffect(now, low) || !n.startBowEffect(at(10), high) || n.startBowEffect(at(20), low) || !n.startBowEffect(at(25), high) {
		t.Fatal("priority or refresh")
	}
	if other.bowMultiplier(at(25)) != base || n.bowMultiplier(at(85).Add(-time.Nanosecond)) != 1.293000042438507 {
		t.Fatal("shared effect or wrong lifetime")
	}
	s := &play{game: &Game{reference: now}, selected: &character{ObjectID: 1}, stream: &stream{Conn: &packetSink{}}}
	equipTestWeapon(s, itemDef{bow: true})
	stats := template{attack: 37.9, pSpeed: 500, spread: 5}
	fire := func(when time.Time) {
		t.Helper()
		draws := []int32{0, 999, 0, 10}
		if err := s.strike(when, n, stats, func(int32) int32 { v := draws[0]; draws = draws[1:]; return v }); err != nil {
			t.Fatal(err)
		}
	}
	fire(at(85).Add(-time.Nanosecond))
	if n.bowMultiplier(at(85)) != base || n.stopBowEffect(at(85), 5098) {
		t.Fatal("late expiry")
	}
	fire(at(87))
	if len(s.pending) != 2 || s.pending[0].damage != 48 || s.pending[1].damage != 37 {
		t.Fatal("wrong launch snapshot", s.pending)
	}
	if !n.startBowEffect(at(88), low) {
		t.Fatal("reapply")
	}
	n.health(at(89), 100)
	if n.startBowEffect(at(89), high) || n.health(at(90), 0) != 100 || n.bowMultiplier(at(90)) != base {
		t.Fatal("death or respawn")
	}
}

func TestBossBowToggle(t *testing.T) {
	now := time.Unix(100, 0)
	n := &npc{hp: 100, data: &npcData{Type: "RaidBoss", bowDefence: bowResistance(float64(float32(1.01)) - 1)}}
	defend := npcBowEffect{id: 4519, factor: 1.9}
	rampage := npcBowEffect{id: 4520, factor: 0.9}
	for range 2 {
		if !n.startBowEffect(now, defend) {
			t.Fatal("toggle")
		}
	}
	if n.bowMultiplier(now.Add(time.Hour)) != 0.08100008964538574 {
		t.Fatal("toggle expired or stacked")
	}
	now = now.Add(time.Hour)
	if !n.startBowEffect(now, rampage) || n.bowMultiplier(now) != 0.2729001045227051 {
		t.Fatal("independent effects")
	}
	if !n.stopBowEffect(now, 4519) || n.stopBowEffect(now, 4519) || n.bowMultiplier(now) != 1.0910000205039978 {
		t.Fatal("removal")
	}
	if !n.stopBowEffect(now, 4520) || n.bowMultiplier(now) != n.data.bowDefence.multiplier() {
		t.Fatal("restore")
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				n.startBowEffect(now, defend)
				n.bowMultiplier(now)
				n.stopBowEffect(now, 4519)
			}
		})
	}
	wg.Wait()
	if n.bowMultiplier(now) != n.data.bowDefence.multiplier() {
		t.Fatal("concurrent removal")
	}
}

// A parameter referenced by a summon command is not an NPC AI skill.
func TestBowActivationCatalog(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator pack")
	}
	files, err := definitionGlob(filepath.Join(root, "data", "stats", "npcs", "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	type param struct {
		ID   int32  `xml:"id,attr"`
		Name string `xml:"name,attr"`
		Rank int32  `xml:"level,attr"`
	}
	seen := map[int32][2]bool{}
	for _, path := range files {
		var doc struct {
			Rows []struct {
				ID     int32         `xml:"id,attr"`
				Skills []npcSkillRef `xml:"skillList>skill"`
				Params []param       `xml:"parameters>skill"`
			} `xml:"npc"`
		}
		if err := readDataXML(path, &doc); err != nil {
			t.Fatal(err)
		}
		for _, row := range doc.Rows {
			for _, s := range row.Skills {
				if s.ID == 4519 || s.ID == 4520 || s.ID == 5098 {
					t.Fatalf("review new AI skill %d on %d", s.ID, row.ID)
				}
			}
			for _, p := range row.Params {
				switch p.ID {
				case 4519, 4520:
					t.Fatalf("review boss parameter %v on %d", p, row.ID)
				case 5098:
					ranks := seen[row.ID]
					if row.ID < 22215 || row.ID > 22217 || p.Rank < 1 || p.Rank > 2 || p.Name != [2]string{"DeBuff1", "DeBuff2"}[p.Rank-1] || ranks[p.Rank-1] {
						t.Fatal(row.ID, p)
					}
					ranks[p.Rank-1] = true
					seen[row.ID] = ranks
				}
			}
		}
	}
	for id := int32(22215); id <= 22217; id++ {
		if seen[id] != [2]bool{true, true} {
			t.Fatal(id, seen[id])
		}
	}
}
