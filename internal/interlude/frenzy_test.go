package interlude

import (
	"math"
	"testing"
	"time"
)

const frenzyXML = `<skill id="176" levels="3" name="Frenzy">
		<table name="#abnormalLevels">1 2 3</table>
		<table name="#accCombat">2 4 6</table>
		<table name="#bowfist">1.3 1.4 1.5</table>
		<table name="#effectPoints">303 438 523</table>
		<table name="#magicLevel">32 46 55</table>
		<table name="#mpConsume">14 21 25</table>
		<table name="#swordbluntPole">2 2.5 3</table>
		<table name="#twohandbonus">1.2 1.25 1.34</table>
		<icon>icon.skill0176</icon>
		<operateType>A2</operateType>
		<targetType>SELF</targetType>
		<abnormalLevel>#abnormalLevels</abnormalLevel>
		<abnormalTime>90</abnormalTime>
		<abnormalType>PINCH</abnormalType>
		<effectPoint>#effectPoints</effectPoint>
		<hitTime>1500</hitTime>
		<magicLevel>#magicLevel</magicLevel>
		<mpConsume>#mpConsume</mpConsume>
		<reuseDelay>600000</reuseDelay>
		<conditions msgId="113" addName="1">
			<player hp="30" />
		</conditions>
		<effects>
			<effect name="Buff">
				<mul stat="pAtk">
					<value>#bowfist</value>
					<and>
						<using kind="BOW,DUALFIST" />
					</and>
				</mul>
				<mul stat="pAtk">
					<value>#swordbluntPole</value>
					<and>
						<using kind="SWORD,BLUNT,POLE" />
					</and>
				</mul>
				<mul stat="pAtk">
					<value>#twohandbonus</value>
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
			</effect>
		</effects>
	</skill>`

func frenzySkill(t *testing.T, rank int32) skillDefinition { return orcSpiritSkill(t, rank, frenzyXML) }
func TestFrenzyTraining(t *testing.T) {
	checkQARecoveryTraining(t, 176, frenzySkill, [][3]int32{{32, 17000, 0}, {46, 50000, 0}})
}
func TestFrenzyImpact(t *testing.T) {
	for i, mp := range []int32{14, 21, 25} {
		d := frenzySkill(t, int32(i+1))
		s := spellFixture(t, d, 1)
		now := time.Now()
		s.regen = now.Add(time.Hour)
		s.health = s.base().hp*.3 + .01
		s.mp = mp
		castShield(t, s, now)
		if len(s.pending) != 0 || s.mp != mp || !s.skillReuse[176].IsZero() {
			t.Fatal("threshold", i)
		}
		s.health = s.base().hp * .3
		castShield(t, s, now)
		if !s.keepsCastTarget() || s.mp != mp || !s.skillReuse[176].After(now) {
			t.Fatal("cast", i)
		}
		at := s.ready
		tickShield(t, s, at)
		b := s.boosts[176]
		if s.mp != 0 || b.group != "PINCH" || b.until.Before(at.Add(90*time.Second)) {
			t.Fatal("impact", i, s.mp, b)
		}
		sword := 2 + float64(i)*.5
		for _, tc := range []struct {
			weapon string
			attack float64
			acc    int32
		}{
			{"BLUNT", sword * []float64{1.2, 1.25, 1.34}[i], 2 * int32(i+1)},
			{"POLE", sword, 0}, {"BOW", 1.3 + float64(i)*.1, 0}, {"DUALFIST", 1.3 + float64(i)*.1, 0}, {"DAGGER", 1, 0}, {"FIST", 1, 0}, {"", 1, 0},
		} {
			v := template{boosts: s.boosts, pass: passiveState{weapon: tc.weapon, twoHand: true}}.spiritStats()
			if math.Abs(v.attack-tc.attack) > 1e-8 || v.accuracy != tc.acc || v.defence != 1 {
				t.Fatal(i, tc, v)
			}
		}
	}
}
func TestQAPinchPriority(t *testing.T) {
	s := qaMidHunter(t, qaPaths[3])
	s.health, s.mp = 30, 50
	n := &npc{id: 71, data: &npcData{Type: "Monster", ID: 20190, Level: 35}, hp: 100, maxHP: 100}
	n.data.Reward.XP = 10
	s.visible = map[int32]*npc{n.id: n}
	now := time.Now()
	tpl := s.base()
	tpl.class = 46
	tpl.level = 46
	tpl.hp = 100
	tpl.mp = 100
	tpl.pSpeed = 300
	tpl.skills = []skillDefinition{frenzySkill(t, 2), rageSkill(t, 1)}
	check := func(want int32) {
		t.Helper()
		if got := s.qaOrcSpirit(now, n, tpl); got != want {
			t.Fatal(got, want)
		}
	}
	check(0)
	equipTestWeapon(s, itemDef{weaponType: "SWORD", mask: 16384, stats: map[string]int32{"pAtk": 50, "pAtkSpd": 300}})
	check(176)
	tpl.skills = append(tpl.skills, gutsSkill(t, 2))
	check(139)
	s.skillReuse = map[int32]time.Time{139: now.Add(time.Minute)}
	check(176)
	s.boosts = map[int32]herbEffect{139: gutsSkill(t, 1).Attack.buff(now)}
	check(0)
	delete(s.boosts, 139)
	s.mp = 45
	check(0)
}
