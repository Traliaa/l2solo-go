package interlude

import (
	"testing"
	"time"
)

// CT0 0.1.27 stats/skills/00200-00299.xml, Lionheart.
const lionheartXML = `<skill id="287" levels="3" name="Lionheart">
	<table name="#abnormalLevels">1 2 3</table>
	<table name="#effectPoints">341 467 582</table>
	<table name="#magicLevel">36 49 62</table>
	<table name="#mpConsume">16 22 29</table>
	<table name="#traits">40 60 80</table>
	<icon>icon.skill0287</icon>
	<operateType>A2</operateType>
	<targetType>SELF</targetType>
	<abnormalLevel>#abnormalLevels</abnormalLevel>
	<abnormalTime>60</abnormalTime>
	<abnormalType>RESIST_SPIRITLESS</abnormalType>
	<effectPoint>#effectPoints</effectPoint>
	<hitTime>1500</hitTime>
	<magicLevel>#magicLevel</magicLevel>
	<mpConsume>#mpConsume</mpConsume>
	<reuseDelay>900000</reuseDelay>
	<effects>
		<effect name="DefenceTrait">
			<SHOCK>#traits</SHOCK>
			<HOLD>#traits</HOLD>
			<SLEEP>#traits</SLEEP>
			<PARALYZE>#traits</PARALYZE>
		</effect>
		<effect name="Buff">
			<sub stat="cancelVuln">60</sub>
		</effect>
	</effects>
</skill>`

func lionheartSkill(t *testing.T, rank int32) skillDefinition {
	t.Helper()
	return orcSpiritSkill(t, rank, lionheartXML)
}

func TestLionheartXMLResistance(t *testing.T) {
	now := time.Unix(100, 0)
	// DefenceTrait stores Java floats. Against neutral attack traits,
	// Formulas applies 2 - defence (roughly 60%, 40% and 20%).
	for i, defence := range [...]float32{1.4, 1.6, 1.8} {
		rank := int32(i + 1)
		w := lionheartSkill(t, rank).Attack
		level := [...]int32{36, 49, 62}[i]
		if w.id != 287 || w.rank != rank || w.magicLevel != level || w.cost != [...]int32{16, 22, 29}[i] ||
			w.hit != 1500 || w.reuse != 900000 || w.initial != 0 || w.hpCost != 0 {
			t.Fatalf("rank %d: %+v", rank, w)
		}
		h := w.buff(now)
		if h.group != "RESIST_SPIRITLESS" || h.priority != rank || !h.until.Equal(now.Add(time.Minute)) {
			t.Fatalf("rank %d buff: %+v", rank, h)
		}
		tpl := template{level: level, mods: &statMods{}, boosts: map[int32]herbEffect{287: h}}
		tpl.calculate(0, 0)
		for _, trait := range []string{"SHOCK", "HOLD", "SLEEP", "PARALYZE"} {
			if got, want := tpl.professionResistance(trait), 2-float64(defence); got != want {
				t.Errorf("rank %d %s: got %.9f, want %.9f", rank, trait, got, want)
			}
		}
		for _, trait := range []string{"POISON", "BLEED", "DERANGEMENT"} {
			if got := tpl.professionResistance(trait); got != 1 {
				t.Errorf("rank %d changed %s to %v", rank, trait, got)
			}
		}
		if tpl.traits.cancel != -60 {
			t.Errorf("rank %d cancelVuln %d", rank, tpl.traits.cancel)
		}
	}
}

func TestLionheartXMLCancel(t *testing.T) {
	base := template{level: 49, mods: &statMods{}}
	boosted := base
	boosted.boosts = map[int32]herbEffect{287: lionheartSkill(t, 2).Attack.buff(time.Unix(100, 0))}
	base.calculate(0, 0)
	boosted.calculate(0, 0)
	// Equal-level raid dispel. The game truncates 25 / 1.6 to 15.
	hit := areaImpact{spell: &attackSkill{magicLevel: base.level}}
	for _, roll := range []int32{14, 15, 24, 25} {
		draw := func(int32) int32 { return roll }
		if hit.cancels(base.level, base.traits.cancel, draw) != (roll < 25) ||
			hit.cancels(boosted.level, boosted.traits.cancel, draw) != (roll < 15) {
			t.Errorf("unexpected dispel result at roll %d", roll)
		}
	}
}
