package interlude

import (
	"encoding/xml"
	"strings"
	"testing"
	"time"
)

// CT0 0.1.27 stats/skills/00100-00199.xml, non-enchanted ranks.
const battleRoarXML = `<skill id="121" levels="6" name="Battle Roar" enchantGroup1="1">
	<table name="#abnormalLevels">1 2 3 4 5 6</table>
	<table name="#power">10 15 20 25 30 35</table>
	<table name="#amount">10 15 20 25 30 35</table>
	<table name="#effectPoints">268 379 467 549 597 635</table>
	<table name="#magicLevel">28 40 49 58 64 70</table>
	<table name="#mpConsume">13 18 22 27 30 33</table>
	<operateType>A2</operateType><targetType>SELF</targetType>
	<abnormalLevel>#abnormalLevels</abnormalLevel>
	<abnormalTime>600</abnormalTime><abnormalType>MAX_HP_UP</abnormalType>
	<effectPoint>#effectPoints</effectPoint><hitTime>1500</hitTime>
	<magicLevel>#magicLevel</magicLevel><mpConsume>#mpConsume</mpConsume>
	<reuseDelay>600000</reuseDelay>
	<effects>
		<effect name="MaxHp"><power>#power</power><type>PER</type><heal>false</heal></effect>
		<effect name="HealPercent"><power>#amount</power></effect>
	</effects>
</skill>`

func battleRoarSkill(t *testing.T, rank int32) skillDefinition {
	t.Helper()
	var d skillDefinition
	if err := xml.Unmarshal([]byte(battleRoarXML), &d); err != nil {
		t.Fatal(err)
	}
	d.DisplayID, d.DisplayLevel = d.ID, rank
	w, err := d.resolveAttack(rank)
	if err != nil {
		t.Fatal(err)
	}
	d.Attack = w
	return d
}

func TestBattleRoarXMLRanks(t *testing.T) {
	for i, percent := range [...]int32{10, 15, 20, 25, 30, 35} {
		rank := int32(i + 1)
		w := battleRoarSkill(t, rank).Attack
		if w.id != 121 || w.rank != rank || w.roarPercent != percent || w.initial != 0 || w.power != 0 || w.heal != 0 ||
			w.hit != 1500 || w.reuse != 600000 || w.magicLevel != [...]int32{28, 40, 49, 58, 64, 70}[i] ||
			w.cost != [...]int32{13, 18, 22, 27, 30, 33}[i] {
			t.Fatalf("rank %d: %+v", rank, w)
		}
		m := w.modifier
		if m == nil || m.group != "MAX_HP_UP" || m.duration != 600*time.Second || m.priority != rank || m.factor != 1+float64(percent)/100 {
			t.Fatalf("rank %d modifier: %+v", rank, m)
		}
	}
}

func TestBattleRoarXMLReject(t *testing.T) {
	for _, rank := range []int32{0, 7} {
		if _, err := battleRoarSkill(t, 1).resolveAttack(rank); err == nil {
			t.Errorf("accepted rank %d", rank)
		}
	}
	for _, edit := range [][2]string{
		{"SELF", "ONE"}, {"MAX_HP_UP", "MAX_MP_UP"}, {"PER", "DIFF"}, {"false", "true"},
		{"HealPercent", "Heal"}, {"#amount</power>", "#power</power>"},
		{"1 2 3 4 5 6", "1 2 4 4 5 6"}, {"10 15 20 25", "10 15 21 25"},
		{"13 18 22", "13 18 0"}, {"<abnormalTime>600", "<abnormalTime>60"},
	} {
		var d skillDefinition
		raw := strings.Replace(battleRoarXML, edit[0], edit[1], 1)
		if err := xml.Unmarshal([]byte(raw), &d); err != nil {
			t.Fatal(err)
		}
		if _, err := d.resolveAttack(3); err == nil {
			t.Errorf("accepted %v", edit)
		}
	}
}
