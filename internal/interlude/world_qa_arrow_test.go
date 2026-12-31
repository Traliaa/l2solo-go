package interlude

import (
	"encoding/xml"
	"testing"
	"time"
)

func qaArrowRank(t *testing.T, rank int32) skillDefinition {
	t.Helper()
	const fixture = `<skill id="112" levels="4">
	<table name="#abnormalLevels">1 2 3 4</table><table name="#magicLevel">24 32 43 49</table>
	<table name="#mpConsume">11 14 19 22</table><table name="#trait_bow">16 24 32 40</table>
	<operateType>A2</operateType><targetType>SELF</targetType>
	<abnormalLevel>#abnormalLevels</abnormalLevel><abnormalTime>1200</abnormalTime>
	<abnormalType>PD_UP_BOW</abnormalType><hitTime>1500</hitTime><magicLevel>#magicLevel</magicLevel>
	<mpConsume>#mpConsume</mpConsume><reuseDelay>10000</reuseDelay>
	<effects><effect name="DefenceTrait"><BOW>#trait_bow</BOW></effect></effects></skill>`
	var d skillDefinition
	if err := xml.Unmarshal([]byte(fixture), &d); err != nil {
		t.Fatal(err)
	}
	d.DisplayLevel = rank
	w, err := d.resolveAttack(rank)
	if err != nil {
		t.Fatal(err)
	}
	if w.cost != [...]int32{11, 14, 19, 22}[rank-1] || w.hit != 1500 || w.reuse != 10000 || w.modifier == nil ||
		bowDefenceFactor(w.modifier.factor, false) != 2-float64(float32(108+8*rank)/100) {
		t.Fatal("CT0 Deflect Arrow", rank, w)
	}
	d.Attack = w
	return d
}

func TestQAArrowTraining(t *testing.T) {
	costs := [3][4]int32{{10000, 25000, 42000, 82000}, {8800, 25000, 35000, 82000}, {8800, 22000, 29000, 58000}}
	for i, path := range qaPaths[:3] {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			s.game.careers = &careerPack{}
			s.game.teachers = map[int32][]int32{30691: {path.first, path.second}}
			for j, level := range []int32{24, 32, 43, 49} {
				if level >= 40 {
					s.selected.ClassID = path.second
				}
				rank := int32(j + 1)
				v := skillLearn{ID: 112, Level: rank, Required: level, Cost: costs[i][j], NPC: true, Def: qaArrowRank(t, rank)}
				tpl := s.game.classes[s.selected.ClassID]
				tpl.training = []skillLearn{v}
				s.game.classes[s.selected.ClassID] = tpl
				s.selected.Xp, s.selected.Sp = int64(level)*100-1, v.Cost
				if s.nextLesson().ID != 0 {
					t.Fatal("early lesson", rank)
				}
				s.selected.Xp++
				s.selected.Sp--
				if s.nextLesson().ID != 0 {
					t.Fatal("insufficient SP", rank)
				}
				s.selected.Sp++
				if got := s.nextLesson(); got.ID != 112 || got.Level != rank {
					t.Fatalf("rank %d offered %d/%d", rank, got.ID, got.Level)
				}
				s.learned = []skillDefinition{v.Def}
				if s.nextLesson().ID != 0 {
					t.Fatal("duplicate lesson", rank)
				}
			}
		})
	}
}

func TestQAArrowCombat(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_COMBAT", mode)
		for _, path := range qaPaths[:3] {
			t.Run(path.name+mode, func(t *testing.T) {
				s := qaMidHunter(t, path)
				s.game.geo = &region{}
				tpl := s.game.classes[path.first]
				tpl.pSpeed = 300
				s.game.classes[path.first] = tpl
				s.selected.Xp = 3200
				s.learned = []skillDefinition{qaArrowRank(t, 2)}
				s.health, s.mp = 100, 39
				n := &npc{id: 71, data: &npcData{Type: "Monster", ID: 20190, Level: 29}, hp: 100, maxHP: 100}
				n.data.Reward.XP = 10
				n.data.Stats.Attack.Kind = "BOW"
				n.data.Equipment.RightHand = 14
				s.visible = map[int32]*npc{n.id: n}
				s.target = n.id
				now := time.Now()
				until := now.Add(time.Second)
				check := func(want bool) {
					t.Helper()
					if s.qaArrowReady(now, n, s.base()) != want {
						t.Fatalf("want ready=%t", want)
					}
				}
				check(true)
				s.game.npcWeapons = map[int32]string{14: "SWORD"}
				check(false)
				s.game.npcWeapons[14] = "BOW"
				n.data.Stats.Attack.Kind = "SWORD"
				check(true)
				s.mp--
				check(false)
				s.mp++
				s.skillReuse = map[int32]time.Time{112: until}
				check(false)
				now = until
				n.hp = 0
				check(false)
				n.hp = 100
				s.qaPilot = false
				check(false)
				s.qaPilot = true
				s.boosts = map[int32]herbEffect{1: {group: "SILENCE_PHYSICAL", until: now.Add(time.Minute)}}
				check(false)
				s.boosts[1] = herbEffect{group: "PD_UP_BOW", priority: 2, until: now.Add(time.Minute)}
				check(false)
				s.boosts[1] = herbEffect{group: "PD_UP_BOW", priority: 1, until: now.Add(time.Minute)}
				check(true)
				if busy, err := s.attackWithSkill(now, n); err != nil || !busy || len(s.pending) != 1 ||
					s.pending[0].support == nil || !s.skillReuse[112].After(now) || s.target != n.id {
					t.Fatalf("self cast busy=%t err=%v target=%d", busy, err, s.target)
				}
			})
		}
	}
}
