package interlude

import (
	"encoding/xml"
	"math"
	"testing"
	"time"
)

// CT0 0.1.27 base ranks through level 49. Rank 25 requires 52.
func qaStingLessons(t *testing.T) []skillLearn {
	t.Helper()
	var d skillDefinition
	if err := xml.Unmarshal([]byte(`<skill id="223" levels="49">
 <table name="#abnormalLevels">3 3 3 3 3 3 4 4 4 4 4 4 4 4 5 5 5 5 5 5 5 5 5 5</table>
 <table name="#dot">39 39 39 39 39 39 51 51 51 51 51 51 51 51 66 66 66 66 66 66 66 66 66 66</table>
 <table name="#effectPoints">-111 -115 -119 -128 -132 -136 -145 -150 -154 -164 -169 -173 -183 -188 -193 -198 -203 -208 -213 -218 -223 -228 -233 -237</table>
 <table name="#magicLevel">22 23 24 26 27 28 30 31 32 34 35 36 38 39 40 41 42 43 44 45 46 47 48 49</table>
 <table name="#mpConsume">23 24 25 27 29 30 31 31 33 35 36 37 40 41 43 43 44 45 47 48 49 51 52 54</table>
 <table name="#power">41 44 48 55 59 64 73 79 84 96 102 109 123 131 139 148 157 166 175 185 196 206 217 229</table>
 <operateType>A2</operateType><targetType>ONE</targetType>
 <abnormalLevel>#abnormalLevels</abnormalLevel><abnormalTime>20</abnormalTime><abnormalType>BLEEDING</abnormalType>
 <activateRate>50</activateRate><basicProperty>CON</basicProperty><trait>BLEED</trait>
 <castRange>40</castRange><effectRange>400</effectRange><coolTime>720</coolTime>
 <effectPoint>#effectPoints</effectPoint><hitTime>1080</hitTime><isDebuff>true</isDebuff>
 <lvlBonusRate>1</lvlBonusRate><magicLevel>#magicLevel</magicLevel><mpConsume>#mpConsume</mpConsume>
 <nextActionAttack>true</nextActionAttack><overHit>true</overHit><power>#power</power><reuseDelay>11000</reuseDelay>
 <conditions><using kind="SWORD,DAGGER,DUAL"/></conditions>
 <effects><effect name="PhysicalDamage"/><effect name="DamOverTime" ticks="5"><power>#dot</power></effect></effects>
 </skill>`), &d); err != nil {
		t.Fatal(err)
	}
	var rows []skillLearn
	for i := int32(0); i < 24; i++ {
		d.DisplayLevel = i + 1
		w, err := d.resolveAttack(i + 1)
		if err != nil || w.curse == nil || w.curse.period != 3330*time.Millisecond || w.curse.life != 20*time.Second || w.reuse != 11000 || w.hit != 1080 || w.cool != 720 || w.activation != 50 || w.levelBonus != 1 {
			t.Fatal(i, w, err)
		}
		d.Attack = w
		rows = append(rows, skillLearn{ID: 223, Level: i + 1, NPC: true, Required: [...]int32{24, 28, 32, 36, 40, 43, 46, 49}[i/3], Cost: [...]int32{2900, 4400, 7400, 9000, 9000, 10000, 13000, 19000}[i/3], Def: d})
	}
	return rows
}

func TestQAStingTraining(t *testing.T) {
	rows := qaStingLessons(t)
	s := qaMidHunter(t, qaPaths[2])
	s.game.careers = &careerPack{}
	s.game.teachers = map[int32][]int32{30360: {32, 33}}
	for _, v := range rows {
		class, limit := int32(32), 12
		if v.Level > 12 {
			class, limit = 33, 24
		}
		s.selected.ClassID = class
		tpl := s.game.classes[class]
		tpl.training = rows[:limit]
		s.game.classes[class] = tpl
		s.selected.Sp, s.selected.Xp = v.Cost, int64(v.Required)*100-1
		equipTestWeapon(s, itemDef{weaponType: "SWORD"})
		if s.nextLesson().ID != 0 {
			t.Fatal("early", v.Level)
		}
		s.selected.Xp++
		s.selected.Sp--
		if s.nextLesson().ID != 0 {
			t.Fatal("SP", v.Level)
		}
		s.selected.Sp++
		equipTestWeapon(s, itemDef{weaponType: "BLUNT"})
		if s.nextLesson().ID != 0 {
			t.Fatal("blunt")
		}
		equipTestWeapon(s, itemDef{weaponType: "DAGGER"})
		if got := s.nextLesson(); got.ID != 223 || got.Level != v.Level || got.Cost != v.Cost || len(got.Books) != 0 {
			t.Fatal("lesson", v.Level)
		}
		s.learned = []skillDefinition{v.Def}
	}
	if qaStrikeForClass(35, 223) || qaStrikeForClass(19, 223) {
		t.Fatal("wrong QA path")
	}
}

func TestQAStingBleed(t *testing.T) {
	rows := qaStingLessons(t)
	st := time.Unix(100, 0)
	n := &npc{hp: 1000}
	apply := func(i int, at time.Time) { n.setCurse(at, rows[i].Def.Attack.curse, point{}, nil) }
	check := func(at time.Time, hp float64) {
		t.Helper()
		n.tickCurses(at)
		n.tickCurses(at)
		if got := float64(n.hp) + n.fraction; math.Abs(got-hp) > .0001 {
			t.Fatal(at, got, hp)
		}
	}
	apply(0, st)
	check(st.Add(3329*time.Millisecond), 1000)
	check(st.Add(19980*time.Millisecond), 220.78)
	check(st.Add(20*time.Second), 220.78)
	if len(n.curses) != 0 {
		t.Fatal("expiry")
	}
	n.hp, n.fraction = 1000, 0
	apply(0, st)
	at := st.Add(3330 * time.Millisecond)
	apply(0, at)
	check(at, 870.13)
	apply(6, at.Add(time.Second))
	apply(0, at.Add(2*time.Second))
	if b := n.curses["BLEEDING"]; b.priority != 4 || b.next != at.Add(4330*time.Millisecond) {
		t.Fatal("weaker overwrite", b)
	}
	check(at.Add(4330*time.Millisecond), 700.30)
	check(at.Add(21*time.Second), 1)
}

func TestQAStingReady(t *testing.T) {
	rows := qaStingLessons(t)
	s := qaMidHunter(t, qaPaths[2])
	s.selected.Xp, s.mp = 2400, 48
	s.learned = []skillDefinition{rows[0].Def}
	n := &npc{id: 71, data: &npcData{Type: "Monster", Level: 24, ID: 20228}, hp: 100, maxHP: 100}
	n.data.Reward.XP = 10
	s.visible = map[int32]*npc{n.id: n}
	now := time.Now()
	check := func(want int32) {
		t.Helper()
		if got := s.qaSecondStrike(now, n, s.base()); got != want {
			t.Fatal(got, want)
		}
	}
	for _, kind := range []string{"BLUNT", "BOW", "DUALFIST", "POLE"} {
		equipTestWeapon(s, itemDef{weaponType: kind})
		check(0)
	}
	for _, kind := range []string{"DUAL", "DAGGER", "SWORD"} {
		equipTestWeapon(s, itemDef{weaponType: kind})
		check(223)
	}
	s.mp--
	check(0)
	s.mp++
	n.setCurse(now, rows[0].Def.Attack.curse, point{}, nil)
	s.skillReuse = map[int32]time.Time{223: now.Add(11 * time.Second)}
	check(0)
	now = now.Add(11 * time.Second)
	check(223)
	n.resolving = true
	check(0)
	n.resolving = false
	n.hp = 0
	check(0)
	n.hp = 100
	s.selected.ClassID, s.selected.Xp = 33, 4900
	s.learned = []skillDefinition{rows[23].Def}
	s.mp = 79
	check(223)
	n.raid = &raidParty{boss: n}
	check(0)
	n.raid = nil
	delete(s.visible, n.id)
	check(0)
}

func TestQAStingCombat(t *testing.T) {
	rows := qaStingLessons(t)
	for _, mode := range []string{"0", "1"} {
		for _, weapon := range []string{"SWORD", "DAGGER", "DUAL"} {
			s, n := qaCombatHunter(t, 33, mode, weapon, rows[12].Def)
			expectCombatSkill(t, s, n, 223)
			if !s.keepsCastTarget() || s.pending[0].target != n || s.mp != 100 || s.skillReuse[223].IsZero() {
				t.Fatal(mode, weapon)
			}
		}
	}
}

func TestQAStingImpact(t *testing.T) {
	d := qaStingLessons(t)[0].Def
	for _, mode := range []string{"land", "resist", "immune", "escape", "lost", "corpse", "mp"} {
		t.Run(mode, func(t *testing.T) {
			s := spellFixture(t, d, 2)
			n, other := s.visible[29], s.visible[30]
			n.data.Stats.Defence.Physical = 100
			equipTestWeapon(s, bartzTestWeapon("SWORD", 40))
			s.mp = 23
			s.shots.loaded[1] = 1835
			now := time.Now()
			castShield(t, s, now)
			castShield(t, s, now)
			if len(s.pending) != 1 || !s.keepsCastTarget() || s.mp != 23 {
				t.Fatal("cast")
			}
			if err := s.action(packet{4}.ints(other.id, 0, 0, 0).bytes(0), now.Add(time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if s.target != other.id || len(s.pending) != 1 || s.pending[0].target != n {
				t.Fatal("selection redirected or interrupted Sting")
			}
			switch mode {
			case "immune":
				n.data.SkillList = []npcSkillRef{{ID: 4437, Level: "5"}}
			case "escape":
				n.y = s.selected.PosY + 500
			case "lost":
				delete(s.visible, n.id)
			case "corpse":
				n.hp = 0
				n.revive = now.Add(time.Minute)
			case "mp":
				s.mp = 22
			}
			for range 2 {
				if len(s.pending) == 0 {
					break
				}
				h := s.pending[0]
				s.pending = nil
				if err := s.elementImpact(h, h.at, func(k int) int {
					if k == 100 && (mode == "land" || mode == "immune") {
						return 0
					}
					return k / 2
				}); err != nil {
					t.Fatal(err)
				}
			}
			if len(s.pending) != 0 || other.hp != other.maxHP || len(other.curses) != 0 {
				t.Fatal("redirected")
			}
			switch mode {
			case "land", "resist", "immune":
				if s.mp != 0 || s.shots.loaded[1] != 0 || n.hp >= n.maxHP || (n.curses["BLEEDING"].npcCurse != nil) != (mode == "land") {
					t.Fatal("hit", s.mp, n.hp)
				}
			case "corpse":
				if s.mp != 0 || n.hp != 0 || s.shots.loaded[1] != 0 || len(n.curses) != 0 {
					t.Fatal("dead target")
				}
			default:
				if s.mp == 0 || s.shots.loaded[1] == 0 || n.hp != n.maxHP || len(n.curses) != 0 {
					t.Fatal("cancel")
				}
			}
		})
	}
}

func TestQAStingTraits(t *testing.T) {
	w := qaStingLessons(t)[0].Def.Attack
	n := &npc{data: &npcData{Level: 24}}
	n.data.Stats.Con = 40
	// Before the 25% cap, (22 - 24 + 3 + 50 + 30 - 40) * 1.01.
	for _, tc := range []struct {
		refs []npcSkillRef
		want float64
	}{
		{nil, 25},
		{[]npcSkillRef{{ID: 4045, Level: "1"}}, 25},
		{[]npcSkillRef{{ID: 4284, Level: "5"}}, 20.705},
		{[]npcSkillRef{{ID: 4437, Level: "4"}}, 4.141},
		{[]npcSkillRef{{ID: 4437, Level: "5"}}, 0},
		{[]npcSkillRef{{ID: 4437, Level: "5"}, {ID: 4437, Level: "4"}}, 4.141},
		{[]npcSkillRef{{ID: 4284, Level: "5"}, {ID: 4437, Level: "4"}}, 2.0705},
	} {
		n.data.SkillList = tc.refs
		if got := w.elementChance(n.data, &statMods{}, 0, 1, 1); math.Abs(got-tc.want) > .00001 {
			t.Fatal(tc.refs, got, tc.want)
		}
	}
	now := time.Now()
	caster := template{}
	caster.traits.power = elements{20, 0, 40}
	power := caster.strikePower(w)
	if power.element != 2 || power.elementPower != 40 {
		t.Fatal("neutral strike element")
	}
	n.data.SkillList = []npcSkillRef{{ID: 4284, Level: "5"}}
	n.data.elementDefence[2] = 60
	attr := n.elementBonus(&power, now)
	if got := w.elementChance(n.data, &statMods{}, 0, 1, attr); got >= 20.705 || got < 20 {
		t.Fatal("resistance", attr, got)
	}
	n.data.elementDefence[2] = 20
	attr = n.elementBonus(&power, now)
	if got := w.elementChance(n.data, &statMods{}, 0, 1, attr); got <= 20.705 || got > 22 {
		t.Fatal("weakness", attr, got)
	}
}
