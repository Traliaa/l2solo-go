//go:build botworldtest

package interlude

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	pop "l2solo/internal/bots/population"
)

func TestBotSupportRank(t *testing.T) {
	good := skillDefinition{ID: 1011, DisplayLevel: 7, Ranks: "18", Cost: 24, Hit: 5000, Delay: 10000, Bonus: 121, RawRange: "600"}
	if r, ok := supportRank(good); !ok || r != 600 {
		t.Fatal("valid rank rejected")
	}
	for _, change := range []func(*skillDefinition){
		func(d *skillDefinition) { d.DisplayLevel = 0 }, func(d *skillDefinition) { d.Ranks = "6" },
		func(d *skillDefinition) { d.RawRange = "#range" }, func(d *skillDefinition) { d.RawRange = "4294967295" },
		func(d *skillDefinition) { d.Cost = 0 }, func(d *skillDefinition) { d.Initial = 1 },
		func(d *skillDefinition) { d.Bonus = math.NaN() }, func(d *skillDefinition) { d.Bonus = 0 },
		func(d *skillDefinition) { d.Delay = -1 }, func(d *skillDefinition) { d.Hit = 0 },
		func(d *skillDefinition) { d.ID = 1016; d.Bonus = 101 }, func(d *skillDefinition) { d.ID = 28 },
	} {
		d := good
		change(&d)
		if _, ok := supportRank(d); ok {
			t.Fatal("accepted invalid support rank", d)
		}
	}
}

// Read only the operator's L2Solo reference data. These checks never install
// a class, grant a rank or substitute JSON for the Interlude game pack.
func TestBotReferenceData(t *testing.T) {
	root := os.Getenv("TEST_L2SOLO_SOURCE")
	if root == "" {
		t.Skip("local reference directory required")
	}
	read := func(path string, dst any) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatal(err)
		}
		if err = json.Unmarshal(b, dst); err != nil {
			t.Fatal(path, err)
		}
	}
	var classes []struct {
		ClassID  int
		Template struct{ Class string }
	}
	var trees []struct {
		ClassID int
		Skills  []struct {
			SelfID int
			Levels []struct{ Level, PLevel int }
		}
	}
	var active []struct {
		SelfID   int
		Template struct {
			Distance int
			Name     string
		}
		Time   struct{ HitTime, Reuse int32 }
		Levels []struct {
			Level                     int
			Power                     float64
			MP, HP, ItemID, ItemCount int32
		}
	}
	read("Templates/templates.json", &classes)
	read("Skills/Tree/tree.json", &trees)
	read("Skills/Active/active.json", &active)
	var skills []pop.PartySkill
	for _, want := range []struct {
		class, id, rank, required int
		name                      string
	}{{5, 28, 13, 40, "Paladin"}, {2, 1, 1, 40, "Gladiator"}, {15, 1011, 7, 20, "Cleric"}, {15, 1016, 1, 20, "Cleric"}} {
		var templates, treeCount, entries, defs, ranks int
		for _, c := range classes {
			if c.ClassID == want.class {
				templates++
				if c.Template.Class != want.name {
					t.Fatal("class mismatch", want)
				}
			}
		}
		for _, c := range trees {
			if c.ClassID != want.class {
				continue
			}
			treeCount++
			for _, s := range c.Skills {
				if s.SelfID == want.id {
					for _, l := range s.Levels {
						if l.Level == want.rank {
							entries++
							if l.PLevel != want.required {
								t.Fatal("level mismatch", want)
							}
						}
					}
				}
			}
		}
		for _, s := range active {
			if s.SelfID != want.id {
				continue
			}
			defs++
			for _, l := range s.Levels {
				if l.Level != want.rank {
					continue
				}
				ranks++
				if l.MP <= 0 || l.HP != 0 || l.ItemID != 0 || l.ItemCount != 0 || s.Time.HitTime <= 0 || s.Time.Reuse <= 0 || s.Template.Distance <= 0 || s.Template.Name == "" || want.id != 1016 && !finitePositive(l.Power) {
					t.Fatal("invalid costs or power", want)
				}
				t.Logf("%s lv%d: %s %d/%d MP=%d power=%g", want.name, want.required, s.Template.Name, want.id, l.Level, l.MP, l.Power)
				if want.class == 15 {
					d := skillDefinition{ID: int32(s.SelfID), DisplayLevel: int32(l.Level), Cost: l.MP, Hit: s.Time.HitTime, Delay: s.Time.Reuse, Bonus: l.Power, RawRange: strconv.Itoa(s.Template.Distance)}
					if _, ok := supportRank(d); !ok {
						t.Fatal("invalid support", want)
					}
					a := pop.PartySkill{ID: s.SelfID, Level: l.Level, MP: float64(l.MP), Power: l.Power, Range: float64(s.Template.Distance), Kind: "heal", Target: "friendly"}
					if want.id == 1016 {
						a.Kind, a.Target = "resurrect", "corpse_player"
					}
					skills = append(skills, a)
				}
			}
		}
		if templates != 1 || treeCount != 1 || entries != 1 || defs != 1 || ranks != 1 {
			t.Fatal("missing or ambiguous rank", want, templates, treeCount, entries, defs, ranks)
		}
	}
	var party pop.Party
	for i, role := range []string{"tank", "dps", "healer"} {
		party = append(party, pop.PartyCandidate{Hunter: pop.Hunter{ID: int64(i + 1), Role: role}})
	}
	v := pop.FightView{1: {HP: 25, MaxHP: 100}, 2: {HP: 100, MaxHP: 100}, 3: {HP: 100, MaxHP: 100, MP: 24, MaxMP: 100, Skills: skills}}
	if a := party.Heal(v, 3, 1, 1); a.Skill != 1011 || a.Target != 1 {
		t.Fatal(a)
	}
	v[1] = pop.PartyFighter{MaxHP: 100}
	for _, mp := range []float64{58, 59} {
		f := v[3]
		f.MP = mp
		v[3] = f
		a, ok := party.Revival(v, "reference", 1)
		if ok != (mp == 59) || ok && (a.Target != 1 || a.Cost != 59 || a.Skill != 1016) {
			t.Fatal("revival threshold", a)
		}
	}
	var npcs []struct {
		SelfID   int
		Template struct {
			Kind  string
			Level int
		}
		Stats struct{ PAtk, PDef float64 }
	}
	read("Npcs/c4_alligator_island.json", &npcs)
	matches := 0
	for _, n := range npcs {
		if n.SelfID == 135 {
			matches++
			if n.Template.Kind != "Monster" || n.Template.Level != 40 || !finitePositive(n.Stats.PAtk) || !finitePositive(n.Stats.PDef) {
				t.Fatal("invalid reference monster")
			}
		}
	}
	if matches != 1 {
		t.Fatal("ambiguous NPC 135")
	}
	tile, err := loadTile(filepath.Join(root, "Geodata", "17_25.l2j"))
	if err != nil {
		t.Fatal(err)
	}
	cell, ok := tile.nearest(point{spawnX, spawnY, spawnZ})
	if !ok {
		t.Fatal("missing terrain")
	}
	t.Logf("reference only: templates=%d trees=%d active=%d NPC=135 tile=17_25 z=%d", len(classes), len(trees), len(active), cell.z)
}
