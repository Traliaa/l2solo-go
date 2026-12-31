package interlude

import (
	"encoding/xml"
	"math"
	"testing"
	"time"
)

// CT0 0.1.27 stats/skills/00000-00099.xml. Preserve repeated operations
// and both forms of the weapon conditions when decoding the same skill.
const rageXML = `<skill id="94" levels="2" name="Rage">
	<table name="#abnormalLevels">1 2</table>
	<table name="#accCombat">2 4</table>
	<table name="#effectPoints">235 523</table>
	<table name="#magicLevel">24 55</table>
	<table name="#mpConsume">11 25</table>
	<table name="#swordbluntpole">1.45 1.55</table>
	<table name="#twohands">1.07 1.06</table>
	<table name="#all">1.15 1.20</table>
	<icon>icon.skill0094</icon>
	<operateType>A2</operateType>
	<targetType>SELF</targetType>
	<abnormalLevel>#abnormalLevels</abnormalLevel>
	<abnormalTime>90</abnormalTime>
	<abnormalType>PA_UP_SPECIAL</abnormalType>
	<effectPoint>#effectPoints</effectPoint>
	<hitTime>1500</hitTime>
	<magicLevel>#magicLevel</magicLevel>
	<mpConsume>#mpConsume</mpConsume>
	<reuseDelay>300000</reuseDelay>
	<effects>
		<effect name="Buff">
			<mul stat="pAtk">
				<value>#all</value>
				<and>
					<using kind="BOW,DAGGER,FIST,DUALFIST" />
				</and>
			</mul>
			<mul stat="pAtk">
				<value>#swordbluntpole</value>
				<using kind="SWORD,BLUNT,POLE" />
			</mul>
			<mul stat="pAtk">
				<value>#twohands</value>
				<and>
					<using kind="SWORD,BLUNT" />
					<using slot="lrhand" />
				</and>
			</mul>
			<add stat="accCombat">
				<value>#accCombat</value>
				<and>
					<using kind="SWORD,BLUNT" />
					<using slot="lrhand" />
				</and>
			</add>
			<mul stat="pDef">0.8</mul>
			<sub stat="rEvas">3</sub>
		</effect>
	</effects>
</skill>`

func rageSkill(t *testing.T, rank int32) skillDefinition {
	t.Helper()
	return orcSpiritSkill(t, rank, rageXML)
}
func orcSpiritSkill(t *testing.T, rank int32, source string) skillDefinition {
	t.Helper()
	var d skillDefinition
	var ops spiritXML
	raw := []byte(source)
	if err := xml.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(raw, &ops); err != nil {
		t.Fatal(err)
	}
	d.DisplayID, d.DisplayLevel, d.spirit = d.ID, rank, &ops
	// resolveAttack calls bindFighterSelf -> bindSpirit -> spiritXML.bind.
	w, err := d.resolveAttack(rank)
	if err != nil {
		t.Fatal(err)
	}
	d.Attack = w
	return d
}

func TestRageXMLRanks(t *testing.T) {
	for i, level := range [...]int32{24, 55} {
		rank := int32(i + 1)
		w := rageSkill(t, rank).Attack
		if w.id != 94 || w.rank != rank || w.magicLevel != level || w.cost != [...]int32{11, 25}[i] ||
			w.initial != 0 || w.hit != 1500 || w.reuse != 300000 || w.hpCost != 0 {
			t.Fatalf("rank %d: %+v", rank, w)
		}
		m := w.modifier
		if m == nil || m.group != "PA_UP_SPECIAL" || m.duration != 90*time.Second || m.priority != rank ||
			m.spirit == nil || len(m.spirit.rules) != 6 {
			t.Fatalf("rank %d modifier: %+v", rank, m)
		}
	}
	d := rageSkill(t, 1)
	for _, rank := range []int32{0, 3} {
		if _, err := d.resolveAttack(rank); err == nil {
			t.Errorf("accepted rank %d", rank)
		}
	}
	d.spirit.Mul = d.spirit.Mul[1:]
	if _, err := d.resolveAttack(1); err == nil {
		t.Fatal("accepted missing weapon operation")
	}
}

func TestRageXMLWeaponSwap(t *testing.T) {
	now := time.Unix(100, 0)
	for i, sword := range [...]float64{1.45, 1.55} {
		rank := int32(i + 1)
		other := [...]float64{1.15, 1.20}[i]
		two := sword * [...]float64{1.07, 1.06}[i]
		bonus := [...]int32{2, 4}[i]
		// One active effect. Only the current weapon state changes.
		tpl := template{boosts: map[int32]herbEffect{94: rageSkill(t, rank).Attack.buff(now)}}
		for _, tc := range []struct {
			weapon   string
			twoHand  bool
			attack   float64
			accuracy int32
		}{
			{"SWORD", true, two, bonus}, {"SWORD", false, sword, 0},
			{"BLUNT", false, sword, 0}, {"BLUNT", true, two, bonus},
			{"POLE", true, sword, 0}, {"BOW", true, other, 0},
			{"DAGGER", false, other, 0}, {"FIST", false, other, 0},
			{"DUALFIST", true, other, 0}, {"DUAL", true, 1, 0},
			{"", false, 1, 0}, {"SWORD", true, two, bonus},
		} {
			tpl.pass.weapon, tpl.pass.twoHand = tc.weapon, tc.twoHand
			v := tpl.spiritStats()
			if math.Abs(v.attack-tc.attack) > 1e-12 || v.attackAdd != 0 || v.accuracy != tc.accuracy ||
				v.defence != .8 || v.evasion != -3 || v.magicDef != 1 || v.speed != 1 {
				t.Errorf("rank %d weapon %+v: %+v", rank, tc, v)
			}
		}
		delete(tpl.boosts, 94)
		if v := tpl.spiritStats(); v.attack != 1 || v.defence != 1 || v.evasion != 0 || v.accuracy != 0 {
			t.Fatal("residual Rage modifiers", rank, v)
		}
	}
}

func TestRageEquippedStats(t *testing.T) {
	now := time.Unix(100, 0)
	base := template{level: 24, pDef: 100, pAtk: 100, mods: &statMods{}}
	active := base
	active.boosts = map[int32]herbEffect{94: rageSkill(t, 1).Attack.buff(now)}
	b := bag{{def: itemDef{slot: 7, weaponType: "BLUNT", stats: map[string]int32{"pAtk": 100}}}}
	b[0].Quantity = 1
	// Recompute attributes from the equipped item. The buff is not recast.
	for _, step := range []struct {
		slot, mask int32
		mult       float64
		acc        int32
	}{
		{7, 16384, 1.45 * 1.07, 2},
		{7, 128, 1.45, 0},
		{-1, 128, 1, 0},
		{7, 16384, 1.45 * 1.07, 2},
	} {
		b[0].EquippedSlot, b[0].def.mask = step.slot, step.mask
		before, _, _ := b.attributes(base)
		after, _, _ := b.attributes(active)
		if before.attack <= 0 || before.defence <= 0 || math.Abs(after.attack-before.attack*step.mult) > 1e-9 ||
			math.Abs(after.defence-before.defence*.8) > 1e-9 || after.accuracy != before.accuracy+step.acc || after.evasion != before.evasion-3 {
			t.Fatalf("equipment %+v: attack %v, defence %v, accuracy %d, evasion %d", step, after.attack, after.defence, after.accuracy, after.evasion)
		}
	}
}
