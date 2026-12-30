package interlude

import (
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

var secondLines = []int32{2, 11, 12, 15, 19, 28, 30, 49, 65, 92, 101, 102, 115, 122, 127, 129, 164, 216, 223, 263, 289, 402, 403, 412, 1028, 1036, 1040, 1042, 1059, 1064, 1068, 1069, 1075, 1077, 1085, 1086, 1087, 1126, 1127, 1160, 1164, 1169, 1170, 1182, 1189, 1191, 1201, 1222, 1240, 1242, 1245, 1263, 1269, 1304, 1386, 1394}

func checkSecondClasses(t *testing.T, p gamePack) {
	checkSecondBoons(t, p)
	for id, extra := range map[int32]int32{15: 4, 4834: 0} {
		weapon, err := p.readItem(os.Getenv("TEST_CT0_0127"), id)
		if err != nil || !weapon.pole || weapon.poleAngle != 120 || weapon.poleExtra != extra {
			t.Fatal("pole weapon", id, err, weapon.poleAngle, weapon.poleExtra)
		}
	}
	seen := map[int32]bool{}
	for id := int32(1); id < 88; id++ {
		if !profession.IsAdvanced(int(id)) {
			continue
		}
		var lessons []skillLearn
		for _, v := range p.classes[id].training {
			if slices.Contains(secondLines, v.ID) && v.NPC && !v.Auto && v.Cost > 0 && v.Required < 76 {
				lessons = append(lessons, v)
			}
		}
		if len(lessons) == 0 {
			continue
		}
		slices.SortFunc(lessons, func(a, b skillLearn) int {
			if a.ID != b.ID {
				return int(a.ID - b.ID)
			}
			return int(a.Level - b.Level)
		})
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			ctx, open, db, c := quest404Database(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			pos := p.classes[0].points[0]
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=$6,pos_x=$3,pos_y=$4,pos_z=$5,sp=480000000 WHERE object_id=$1", c.id, p.experience.ToLevel[75], pos.x, pos.y, pos.z, id)
			must(err)
			conn := open()
			g := &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}
			login := func() *play {
				s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				return s
			}
			s := login()
			defer func() { s.leave() }()
			visitClassTeacher(t, s)
			ranks := map[int32]int32{}
			for _, v := range lessons {
				if v.Level != ranks[v.ID]+1 {
					t.Errorf("missing prerequisite %d/%d, have %d", v.ID, v.Level, ranks[v.ID])
					break
				}
				if v.Def.Attack == nil && len(v.Def.passive) == 0 {
					t.Fatalf("missing attack %d/%d", v.ID, v.Level)
				}
				buy := func(rank int32) { must(s.process(ctx, packet{0x6c}.ints(v.ID, rank, 0))) }
				before := s.selected.Sp
				if v.ID == 19 && v.Level == 1 || secondBoon(v.ID).ranks > 0 && v.Level == 2 {
					for _, col := range []string{"sp", "xp", "class_id"} {
						_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET "+col+"=0 WHERE object_id=$1", c.id)
						must(err)
						buy(v.Level)
						if s.selected.Sp != before || slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == v.ID && d.DisplayLevel >= v.Level }) {
							t.Fatal("unexpected lesson", col)
						}
						_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET sp=$2,xp=$3,class_id=$4 WHERE object_id=$1", c.id, before, p.experience.ToLevel[75], id)
						must(err)
					}
				}
				buy(v.Level + 1)
				if s.selected.Sp != before {
					t.Fatal("rank skipped", v.ID, v.Level)
				}
				if len(v.Books) > 0 {
					buy(v.Level)
					if s.selected.Sp != before {
						t.Fatal("book not required", v.ID)
					}
					for _, b := range v.Books {
						_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", c.id, b.ID, b.Count)
						must(err)
					}
					must(s.loadBags(ctx))
				}
				buy(v.Level)
				buy(v.Level)
				if s.selected.Sp != before-v.Cost {
					t.Fatalf("SP %d/%d got %d want %d", v.ID, v.Level, before-s.selected.Sp, v.Cost)
				}
				for _, b := range v.Books {
					if s.count(b.ID) != 0 {
						t.Fatal("unspent book", b.ID)
					}
				}
				ranks[v.ID] = v.Level
				seen[v.ID] = true
			}
			before := s.selected.Sp
			s.leave()
			s = login()
			if s.selected.Sp != before {
				t.Fatal("SP after login")
			}
			for skill, rank := range ranks {
				i := slices.IndexFunc(s.learned, func(d skillDefinition) bool { return d.ID == skill && d.DisplayLevel == rank })
				if i < 0 {
					t.Fatal("lost lesson", skill, rank)
				}
				if threatControl(skill) {
					checkThreatControl(t, s.learned[i])
				} else if servitorRecovery(skill) {
					checkServitorRecovery(t, s.learned[i])
				} else if skill == 164 || skill == 216 {
					checkSecondPassive(t, s.learned[i])
				} else if skill == 15 || skill == 28 {
					checkSingleThreat(t, s.learned[i])
				} else if secondPhysical(skill) {
					checkSecondPhysical(t, s.learned[i])
				} else if advancedModifier(skill) && skill != 1164 {
					checkAdvancedBuff(t, s.learned[i])
				} else if singleHold(skill) {
					checkSingleHold(t, s.learned[i])
				} else if fighterStrike(skill) {
					checkStrike(t, s.learned[i])
				} else if !advancedModifier(skill) {
					checkOffense(t, s, s.learned[i])
				}
			}
		})
	}
	for _, id := range secondLines {
		if !seen[id] {
			t.Errorf("not learned %d", id)
		}
	}
}

func TestSecondCursePriority(t *testing.T) {
	now := time.Unix(100, 0)
	n := &npc{hp: 100}
	weaken := func(priority int32, factor float64) {
		n.weaken(now, attackModifier{group: "PA_DOWN", priority: priority, factor: factor, duration: 15 * time.Second})
	}
	powerBreak := func(priority int32, factor float64) {
		n.setCurse(now, &npcCurse{group: "PA_DOWN", priority: priority, value: factor, life: 15 * time.Second}, point{}, nil)
	}
	check := func(want float64) {
		t.Helper()
		n.tickCurses(now)
		if got := n.attackPower(100, now); got != want {
			t.Fatalf("attack %v, want %v", got, want)
		}
	}
	weaken(1, .83)
	check(83)
	powerBreak(2, .8)
	check(80)
	weaken(1, .83)
	check(80)
	weaken(3, .77)
	check(77)
	powerBreak(2, .8)
	check(77)
	now = now.Add(time.Second)
	powerBreak(3, .77)
	now = now.Add(14 * time.Second)
	check(77)
	now = now.Add(time.Second)
	check(100)
}

func TestSecondDistinctGroups(t *testing.T) {
	now := time.Unix(100, 0)
	n := &npc{hp: 100}
	for _, c := range []*npcCurse{
		{group: "PD_DOWN", value: .77, life: 30 * time.Second},
		{group: "PD_UP", value: 1.2, life: 10 * time.Second},
		{group: "CASTING_TIME_UP", value: .77, life: 10 * time.Second},
		{group: "vortex", vortex: &vortexEffect{cast: .8}, life: 30 * time.Second},
	} {
		n.setCurse(now, c, point{}, nil)
	}
	for _, step := range []struct {
		after         time.Duration
		defence, cast float64
	}{{0, .77 * 1.2, .77 * .8}, {10, .77, .8}, {30, 1, 1}} {
		at := now.Add(step.after * time.Second)
		n.tickCurses(at)
		if math.Abs(n.physicalDebuffs(at)-step.defence) > 1e-8 || math.Abs(n.curseFactor("vortexCast")-step.cast) > 1e-8 {
			t.Fatal(step, n.physicalDebuffs(at), n.curseFactor("vortexCast"))
		}
	}
}

func checkSingleHold(t *testing.T, d skillDefinition) {
	t.Helper()
	w := d.Attack
	reach, escape := int32(150), int32(300)
	if d.ID == 403 {
		reach, escape = 600, 900
	}
	if w.reach != reach || w.escape != escape || w.aura || w.dealsPhysicalDamage() || w.reuse != 8000 {
		t.Fatal("hold properties", w)
	}
	for _, roll := range []int{99, 0} {
		a := spellFixture(t, d, 2)
		n := a.visible[29]
		n.data.Level = w.magicLevel
		n.data.Stats.Men = 30
		castShield(t, a, time.Now())
		var h impact
		for range 2 {
			if len(a.pending) != 1 {
				t.Fatal("single hold cast", d.ID)
			}
			h = a.pending[0]
			a.pending = nil
			if err := a.elementImpact(h, h.at, func(int) int { return roll }); err != nil {
				t.Fatal(err)
			}
		}
		if n.hp != 10000 || a.mp != 500-w.cost || n.rooted() != (roll == 0) || a.visible[30].rooted() || n.hate[a.actor] <= 0 {
			t.Fatal("single hold", d.ID, roll, n.hp, a.mp, n.rooted(), n.hate)
		}
		if roll == 0 {
			n.setCurse(h.at.Add(time.Second), &npcCurse{group: "ROOT_MAGICALLY", life: 30 * time.Second, blocksTrait: true}, point{}, nil)
			n.tickCurses(h.at.Add(15 * time.Second))
			if n.rooted() {
				t.Fatal("overlapping hold", d.ID)
			}
		}
	}
}

func checkAdvancedBuff(t *testing.T, d skillDefinition) {
	t.Helper()
	w := d.Attack
	a, b := shieldPair(t, d, 32)
	a.mp = 500
	castShield(t, a, time.Now())
	if len(a.pending) != 1 {
		t.Fatal("buff start", d.ID)
	}
	at := a.ready
	tickShield(t, a, at)
	tickShield(t, b, at)
	h := b.boosts[d.ID]
	if h.level != d.DisplayLevel || h.amount != w.modifier.factor || h.group != w.modifier.group || !h.until.Equal(at.Add(20*time.Minute)) || len(a.boosts) != 0 || a.mp != 500-w.cost-w.initial {
		t.Fatal("recipient", d.ID, h, a.mp)
	}
	tickShield(t, b, h.until)
	if len(b.boosts) != 0 {
		t.Fatal("expiry", d.ID)
	}
}

func visitClassTeacher(t *testing.T, s *play) {
	t.Helper()
	id := s.selected.ClassID
	var teacher int32
	for _, cell := range s.game.npcs {
		for _, n := range cell {
			if slices.Contains(s.game.teachers[n.data.ID], id) && strings.Contains(n.data.pages[0], "_SkillList") && (teacher == 0 || teacher > n.data.ID) {
				teacher = n.data.ID
			}
		}
	}
	if teacher == 0 {
		t.Fatal("missing teacher")
	}
	careerVisit(t, s, teacher)
	if err := s.process(s.ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_SkillList", s.pageSource.id))); err != nil {
		t.Fatal(err)
	}
}
