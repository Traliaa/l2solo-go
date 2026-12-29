package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"l2solo/internal/gamedata"
)

func checkBuffRoutes(t *testing.T, p gamePack) {
	for _, class := range []int32{7, 8, 9, 22, 23, 24, 35, 36, 37, 92, 93, 101, 102, 108, 109} {
		for _, id := range []int32{99, 111} {
			count := 0
			for _, v := range p.classes[class].training {
				if v.ID == id && v.Level == 1 && v.Def.Attack != nil {
					count++
				}
			}
			if count != 1 {
				t.Errorf("class %d skill %d first rank count %d", class, id, count)
			}
		}
	}
	raw, err := os.ReadFile(filepath.Join(os.Getenv("TEST_CT0_0127"), "extra", "EnchantSkillTreeData.xml.json"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Rows []rankPrice `xml:"skill"`
	}
	if err = gamedata.DecodeDefinition(raw, &catalog); err != nil {
		t.Fatal(err)
	}
	counts := map[int32]int{}
	for _, v := range catalog.Rows {
		counts[v.ID]++
	}
	s := &play{game: &Game{gamePack: p}}
	for _, id := range []int32{76, 83, 109, 282, 287, 292, 298, 420, 423, 425} {
		if counts[id] != 0 || enchantableBuff(id) {
			t.Fatal("unexpected enchant path", id)
		}
		for level := int32(1); level <= 3; level++ {
			s.learned = append(s.learned, skillDefinition{ID: id, DisplayLevel: level, Attack: &attackSkill{}})
		}
	}
	if len(s.summonOptions()) != 0 {
		t.Fatal("unsupported enchantment offered")
	}
	get := func(id, rank int32) *attackSkill {
		t.Helper()
		r := p.fighterRanks[[2]int32{id, rank}]
		if r == nil || r.attack.rank != rank || r.attack.modifier == nil || r.attack.modifier.spirit == nil {
			t.Fatal("missing buff", id, rank)
		}
		return &r.attack
	}
	for id, n := range map[int32]int{99: 60, 111: 60, 130: 30, 131: 30} {
		if counts[id] != n {
			t.Fatal(id, counts[id])
		}
		for k := range n {
			get(id, 101+int32(k/30*40+k%30))
		}
	}
	if get(99, 101).modifier.duration != 1240*time.Second || get(99, 130).modifier.duration != 2400*time.Second || get(99, 170).cost != 10 || get(99, 170).initial != 3 || get(111, 130).modifier.duration != 52*time.Second || get(111, 170).reuse != 1200000 || get(131, 130).modifier.duration != 600*time.Second {
		t.Fatal("buff route endpoints")
	}
	now := time.Unix(100, 0)
	for rank, run := range map[int32]float64{101: .81, 130: 1} {
		stats := template{boosts: map[int32]herbEffect{130: get(130, rank).buff(now)}}.spiritStats()
		if stats.run != run || stats.speed != 1.1 {
			t.Fatal("Thrill Fight", rank, stats)
		}
	}
	if err = s.resumeSkills([]savedSkill{{skillStamp: skillStamp{ID: 99, Rank: 130}, Seconds: 1800}}, now); err != nil || s.boosts[99].level != 130 || !s.boosts[99].until.Equal(now.Add(1800*time.Second)) {
		t.Fatal("restore enchanted Rapid Shot", err)
	}
}

func TestBuffEnchantRejectsInvalidRoute(t *testing.T) {
	for _, id := range []int32{99, 111, 130, 131} {
		d := skillDefinition{ID: id}
		for _, rank := range []int32{100, 101, 131, 141, 171} {
			if err := d.applyRank(&attackSkill{}, summonSpec{Rank: rank, Base: 2, Previous: 2}); err == nil {
				t.Fatal("empty route accepted", id, rank)
			}
		}
	}
}
