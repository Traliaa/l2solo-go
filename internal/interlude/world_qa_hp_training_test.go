package interlude

import (
	"encoding/xml"
	"math"
	"testing"
	"time"
)

func qaHealthPassive(t *testing.T, id, rank int32) skillDefinition {
	t.Helper()
	raw := []byte(`<skill id="211" levels="10"><table name="#hp">60 100 150 200 250 300 350 400 440 480</table><operateType>P</operateType><targetType>SELF</targetType><effects><effect name="Buff"><add stat="maxHp">#hp</add></effect></effects></skill>`)
	if id == 212 {
		raw = []byte(`<skill id="212" levels="8"><table name="#hp">1.1 1.6 1.7 2.1 2.6 2.7 3.4 4</table><operateType>P</operateType><targetType>SELF</targetType><effects><effect name="Buff"><add stat="regHp">#hp</add></effect></effects></skill>`)
	}
	var d skillDefinition
	var doc struct {
		Effects []passiveNode `xml:"effects>effect"`
	}
	if err := xml.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	d.DisplayID, d.DisplayLevel = id, rank
	if err := d.bindPassive(doc.Effects[0].Children); err != nil {
		t.Fatal(err)
	}
	return d
}
func TestQAHealthTraining(t *testing.T) {
	for _, tc := range []struct {
		name   string
		id     int32
		prices [][3]int32
	}{
		{"BoostHP", 211, [][3]int32{{20, 3400, 3700}, {28, 11000, 13000}, {36, 17000, 34000}, {43, 38000, 46000}, {49, 82000, 98000}}},
		{"FastHPRecovery", 212, [][3]int32{{24, 5300, 7000}, {32, 17000, 25000}, {40, 33000, 43000}, {43, 38000, 46000}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkQARecoveryTraining(t, tc.id, func(t *testing.T, rank int32) skillDefinition { return qaHealthPassive(t, tc.id, rank) }, tc.prices)
		})
	}
}
func TestBattleRoarBoostHP(t *testing.T) {
	d := battleRoarSkill(t, 3)
	s := spellFixture(t, d, 1)
	base := s.base().hp
	s.learned = append(s.learned, qaHealthPassive(t, 211, 5))
	if s.base().hp != base+250 {
		t.Fatal("passive", s.base().hp)
	}
	now := time.Now()
	s.health = 100
	s.regen = now.Add(time.Hour)
	castShield(t, s, now)
	tickShield(t, s, s.ready)
	if s.health != 100+(base+250)*.2 || math.Abs(s.base().hp-(base+250)*1.2) > 1e-6 {
		t.Fatal("heal or cap", s.health, s.base().hp)
	}
	s.health = s.base().hp
	if !s.expireBoosts(s.boosts[121].until) || s.health != base+250 || s.base().hp != base+250 {
		t.Fatal("lost passive", s.health, s.base().hp)
	}
}
