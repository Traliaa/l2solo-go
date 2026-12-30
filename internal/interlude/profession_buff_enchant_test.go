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
	checkDeflectRanks(t, p)
	checkAreaRanks(t, p)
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
	for _, id := range []int32{99, 111, 112, 130, 131} {
		d := skillDefinition{ID: id}
		for _, rank := range []int32{100, 101, 131, 141, 171} {
			if err := d.applyRank(&attackSkill{}, summonSpec{Rank: rank, Base: 2, Previous: 2}); err == nil {
				t.Fatal("empty route accepted", id, rank)
			}
		}
	}
}

func checkDeflectRanks(t *testing.T, p gamePack) {
	for _, class := range []int32{5, 90, 91, 99, 100, 106, 107} {
		s := play{game: &Game{gamePack: p}, selected: &character{ClassID: class}}
		s.learned = []skillDefinition{{ID: 112, DisplayLevel: 4, Attack: &attackSkill{}}}
		want := 0
		if class == 90 || class == 91 || class == 99 || class == 106 {
			want = 2
		}
		s.learned[0].ID, s.learned[0].DisplayLevel = 28, 49
		if got := len(s.summonOptions()); got != want {
			t.Fatalf("class %d Aggression options %d want %d", class, got, want)
		}
		s.learned[0].ID, s.learned[0].DisplayLevel = 112, 4
		if got := len(s.summonOptions()); got != want {
			t.Fatalf("class %d options %d want %d", class, got, want)
		}
	}
	for _, start := range []int32{101, 141} {
		for i := int32(0); i < 30; i++ {
			rank := start + i
			aggro := p.fighterRanks[[2]int32{28, rank}]
			cost := int32(68)
			if start == 141 {
				cost -= (i*2 + 2) / 3
			}
			if aggro == nil || aggro.attack.rank != rank || aggro.attack.cost != cost || aggro.attack.hate != 6542 || aggro.attack.activation != 60 || aggro.attack.dealsPhysicalDamage() {
				t.Fatal("Aggression", rank, aggro)
			}
			r := p.fighterRanks[[2]int32{112, rank}]
			if r == nil || r.price.Base != 4 || r.attack.rank != rank || r.attack.magicLevel != 76+i/3 || r.attack.modifier == nil {
				t.Fatal("Deflect Arrow enchant", rank)
			}
			w := r.attack
			h := w.buff(time.Time{})
			def := template{boosts: map[int32]herbEffect{112: h}}
			if h.priority != 4 || def.weaponFactor("BOW") != 2-float64(float32(1.4)) {
				t.Fatal("changed bow resistance", rank)
			}
			if start == 101 {
				if w.cost != 22 || h.shieldScale != 0 || w.modifier.duration != time.Duration(1240+i*40)*time.Second {
					t.Fatal("time", rank)
				}
			} else if w.modifier.duration != 20*time.Minute || w.cost != [30]int32{21, 21, 20, 20, 19, 19, 18, 18, 17, 17, 16, 16, 16, 15, 15, 14, 14, 14, 13, 13, 12, 12, 12, 11, 11, 10, 10, 10, 9, 9}[i] || h.shieldScale != [30]float64{1.01, 1.01, 1.01, 1.02, 1.02, 1.02, 1.03, 1.03, 1.03, 1.04, 1.04, 1.04, 1.04, 1.05, 1.05, 1.05, 1.06, 1.06, 1.06, 1.07, 1.07, 1.07, 1.07, 1.08, 1.08, 1.08, 1.09, 1.09, 1.09, 1.10}[i] {
				t.Fatal("cost", rank)
			}
		}
	}
}

func TestDeflectShieldScale(t *testing.T) {
	shield := &itemDef{stats: map[string]int32{"rShld": 20, "sDef": 200}}
	t0 := template{boosts: map[int32]herbEffect{112: {id: 112, stat: "bowDefence", amount: 1.4, shieldScale: 1.10}}}
	rate, def, angle := t0.blockStats(shield)
	if rate != 20 || def != 220 || angle != 120 {
		t.Fatal(rate, def, angle)
	}
	delete(t0.boosts, 112)
	if _, def, _ := t0.blockStats(shield); def != 200 {
		t.Fatal("expired defence", def)
	}
}
