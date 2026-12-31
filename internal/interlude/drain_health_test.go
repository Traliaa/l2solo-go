package interlude

import (
	"encoding/xml"
	"testing"
	"time"
)

// Base row from CT0 0.1.27 skill 70, without enchant tables.
func TestDrainHealthCT0(t *testing.T) {
	var d skillDefinition
	if err := xml.Unmarshal([]byte(`<skill id="70" levels="53">
 <operateType>A1</operateType><targetType>ONE</targetType><isMagic>1</isMagic>
 <castRange>600</castRange><effectRange>1100</effectRange><magicLevel>13</magicLevel>
 <element>5</element><elementPower>20</elementPower><power>20</power>
 <hitTime>3000</hitTime><reuseDelay>15000</reuseDelay><mpConsume>9</mpConsume><mpInitialConsume>3</mpInitialConsume>
 <effects><effect name="HpDrain"><power>0.2</power></effect></effects></skill>`), &d); err != nil {
		t.Fatal(err)
	}
	d.DisplayLevel = 1
	w, err := d.resolveAttack(1)
	if err != nil || !w.directMysticAttack() || w.element != 5 || w.elementPower != 20 || w.reach != 600 || w.escape != 1100 || w.initial != 3 || w.cost != 9 || w.hit != 3000 || w.reuse != 15000 || w.drain != .2 {
		t.Fatal(w, err)
	}
	d.TargetKind = "SELF"
	if _, err := d.resolveAttack(1); err == nil {
		t.Fatal("self drain")
	}
	now := time.Now()
	caster := template{level: 15, magic: 100, mods: &statMods{}}
	n := &npc{data: &npcData{Level: 11}}
	n.data.Stats.Defence.Magic = 100
	// Level 11 gives a defence multiplier of 1. Zero weapon spread.
	for _, tc := range []struct {
		resist int32
		rolls  []int
		want   int32
	}{
		{20, []int{999, 0, 0}, 182}, {0, []int{999, 0, 0}, 187}, {40, []int{999, 0, 0}, 176},
		{20, []int{0, 0, 0}, 546}, {20, []int{0, 99, 0, 0}, 91}, {20, []int{0, 99, 99, 0}, 1},
	} {
		n.data.elementDefence[5] = tc.resist
		roll := func(int) int { x := tc.rolls[0]; tc.rolls = tc.rolls[1:]; return x }
		if got := elementDamage(caster, n, w, 1, n.elementBonus(w, now), true, now, roll); got != tc.want {
			t.Fatal(tc.resist, got, tc.want)
		}
	}
}
