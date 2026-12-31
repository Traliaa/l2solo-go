package interlude

import (
	"testing"
	"time"
)

const gutsXML = `<skill id="139" levels="3" name="Guts">
		<table name="#abnormalLevels">1 2 3</table>
		<table name="#effectPoints">341 408 495</table>
		<table name="#magicLevel">36 43 52</table>
		<table name="#mpConsume">16 19 24</table>
		<table name="#pDef">2 2.5 3</table>
		<icon>icon.skill0139</icon>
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
				<mul stat="pDef">#pDef</mul>
			</effect>
		</effects>
	</skill>`

func gutsSkill(t *testing.T, rank int32) skillDefinition { return orcSpiritSkill(t, rank, gutsXML) }
func TestGutsTraining(t *testing.T) {
	checkQARecoveryTraining(t, 139, gutsSkill, [][3]int32{{36, 17000, 0}, {43, 38000, 0}})
}
func TestGutsThreshold(t *testing.T) {
	for i, mp := range []int32{16, 19, 24} {
		rank := int32(i + 1)
		d := gutsSkill(t, rank)
		s := spellFixture(t, d, 1)
		now := time.Now()
		s.regen = now.Add(time.Hour)
		s.health = s.base().hp*.30 + .01
		s.mp = mp
		castShield(t, s, now)
		if len(s.pending) != 0 || s.mp != mp || !s.skillReuse[139].IsZero() {
			t.Fatal("above threshold", rank)
		}
		s.health = s.base().hp * .30
		castShield(t, s, now)
		if !s.keepsCastTarget() || s.mp != mp || !s.skillReuse[139].After(now) {
			t.Fatal("threshold", rank)
		}
		at := s.ready
		tickShield(t, s, at)
		b := s.boosts[139]
		got := template{boosts: s.boosts}.spiritStats()
		if s.mp != 0 || b.group != "PINCH" || got.defence != 2+float64(i)/2 || got.attack != 1 || b.until.Before(at.Add(90*time.Second)) {
			t.Fatal("effect", rank, s.mp, got)
		}
		if !s.expireBoosts(b.until) || s.boosts[139].id != 0 {
			t.Fatal("expiry")
		}
	}
}
func TestQAGutsChoice(t *testing.T) {
	s := qaMidHunter(t, qaPaths[3])
	s.game.geo = &region{}
	tpl := s.game.classes[45]
	tpl.pSpeed = 300
	s.game.classes[45] = tpl
	s.selected.Xp = 3600
	s.learned = []skillDefinition{rageSkill(t, 1), gutsSkill(t, 1)}
	n := &npc{id: 71, data: &npcData{Type: "Monster", ID: 20190, Level: 35}, hp: 100, maxHP: 100}
	n.data.Reward.XP = 10
	s.visible = map[int32]*npc{n.id: n}
	s.target = n.id
	now := time.Now()
	s.mp = 41
	check := func(want int32) {
		t.Helper()
		if got := s.qaOrcSpirit(now, n, s.base()); got != want {
			t.Fatal(got, want)
		}
	}
	s.health = 30.01
	check(0)
	s.health = 30
	check(139)
	s.mp--
	check(0)
	s.mp++
	s.boosts = map[int32]herbEffect{176: {group: "PINCH", priority: 1, until: now.Add(time.Minute)}}
	check(0)
	delete(s.boosts, 176)
	if busy, err := s.attackWithSkill(now, n); err != nil || !busy || len(s.pending) != 1 || s.pending[0].spell == nil || s.pending[0].spell.id != 139 {
		t.Fatal("cast", busy, err)
	}
}
