package interlude

import (
	"encoding/xml"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// CT0 00000-00099.xml, skill 34. No initial cost or weapon condition.
func bandageSkill(t *testing.T, rank int32) skillDefinition {
	t.Helper()
	var d skillDefinition
	if err := xml.Unmarshal([]byte(`<skill id="34" levels="3">
 <table name="#dispelAbnormals">BLEEDING,3 BLEEDING,7 BLEEDING,9</table>
 <table name="#magicLevel">20 46 62</table><table name="#mpConsume">19 41 55</table>
 <operateType>A1</operateType><targetType>SELF</targetType>
 <hitTime>1500</hitTime><magicLevel>#magicLevel</magicLevel>
 <mpConsume>#mpConsume</mpConsume><reuseDelay>3000</reuseDelay>
 <effects><effect name="DispelBySlot"><dispel>#dispelAbnormals</dispel></effect></effects>
 </skill>`), &d); err != nil {
		t.Fatal(err)
	}
	d.DisplayID, d.DisplayLevel = 34, rank
	w, err := d.resolveAttack(rank)
	if err != nil {
		t.Fatal(err)
	}
	d.Attack = w
	return d
}

func TestBandageRanks(t *testing.T) {
	for i, limit := range []int32{3, 7, 9} {
		rank := int32(i + 1)
		d := bandageSkill(t, rank)
		w := d.Attack
		if !fighterSelf(34) || !dwarfCombatSkill(34) || w.magicLevel != []int32{20, 46, 62}[i] || w.cost != []int32{19, 41, 55}[i] || w.bleedLimit != limit || w.hit != 1500 || w.reuse != 3000 || w.cure != 0 || w.heal != 0 || w.initial != 0 {
			t.Fatal(w)
		}
		for _, class := range []int32{45, 46, 54, 55, 56, 57, 44, 47, 53, 4} {
			first := class == 45 || class == 54 || class == 56
			valid := first && rank == 1 || class == 46 || class == 55 || class == 57
			if firstCombatSkill(class, 34, rank) != (first && rank == 1) || bandageRank(class, d) != valid {
				t.Fatal(class, rank)
			}
		}
		if _, err := d.resolveAttack(4); err == nil {
			t.Fatal("rank 4")
		}
		d.Effects[0].Dispel = "POISON,9"
		if _, err := d.resolveAttack(rank); err == nil {
			t.Fatal("wrong dispel")
		}
	}
}

func TestBandageChoice(t *testing.T) {
	for _, path := range qaPaths[3:] {
		s := qaMidHunter(t, path)
		now := time.Now()
		for i, class := range []int32{path.first, path.second} {
			d := bandageSkill(t, int32(i+1))
			w := d.Attack
			s.selected.ClassID = class
			tpl := s.game.classes[class]
			tpl.class, tpl.level, tpl.mp, tpl.pSpeed, tpl.skills = class, w.magicLevel, 100, 300, []skillDefinition{d}
			s.health, s.mp = 50, w.cost+25
			check := func(want int32) {
				t.Helper()
				if got := s.qaSelfSkill(now, tpl); got != want {
					t.Fatal(class, got, want)
				}
			}
			s.boosts = map[int32]herbEffect{1: {group: "POISON", priority: 1, until: now.Add(time.Minute)}}
			check(0)
			b := herbEffect{group: "BLEEDING", priority: w.bleedLimit + 1, until: now.Add(time.Minute)}
			s.boosts[2] = b
			check(0)
			b.priority--
			s.boosts[2] = b
			check(34)
			s.mp--
			check(0)
			s.mp++
			b.until = now.Add(1500 * time.Millisecond)
			s.boosts[2] = b
			check(0)
			b.until = b.until.Add(time.Millisecond)
			s.boosts[2] = b
			check(34)
			s.skillReuse = map[int32]time.Time{34: now.Add(time.Second)}
			check(0)
			s.skillReuse = nil
			s.boosts[3] = herbEffect{group: "SILENCE_PHYSICAL", until: now.Add(time.Second)}
			check(0)
		}
	}
}

func TestBandageCombat(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_COMBAT", mode)
		for _, path := range qaPaths[3:] {
			t.Run(path.name+mode, func(t *testing.T) {
				s := qaMidHunter(t, path)
				s.game.geo = &region{}
				tpl := s.game.classes[path.second]
				tpl.pSpeed = 300
				s.game.classes[path.second] = tpl
				s.selected.ClassID, s.selected.Xp = path.second, 4600
				s.learned = []skillDefinition{bandageSkill(t, 2)}
				s.health, s.mp = 100, 100
				n := &npc{id: 71, data: &npcData{Type: "Monster", ID: 20214, Level: 41}, hp: 100, maxHP: 100}
				n.data.Reward.XP = 10
				s.visible = map[int32]*npc{n.id: n}
				s.target = n.id
				now := time.Now()
				s.boosts = map[int32]herbEffect{4088: {id: 4088, level: 6, group: "BLEEDING", priority: 7, until: now.Add(time.Minute)}}
				busy, err := s.attackWithSkill(now, n)
				if err != nil || !busy || !s.keepsCastTarget() || s.pending[0].spell == nil || s.pending[0].spell.id != 34 || s.mp != 100 || s.target != n.id {
					t.Fatal("combat selection", busy, err)
				}
			})
		}
	}
}

func TestBandageCast(t *testing.T) {
	for _, mode := range []string{"normal", "stronger", "absent", "cancel", "lateCancel", "lowMP", "dead", "silence"} {
		t.Run(mode, func(t *testing.T) {
			d := bandageSkill(t, 2)
			s := spellFixture(t, d, 2)
			now := time.Now()
			s.mp = 40
			s.shots.loaded[1] = 1835
			hp := s.health
			s.boosts = map[int32]herbEffect{4088: {group: "BLEEDING", priority: 7, until: now.Add(time.Minute)}, 10: {group: "POISON", priority: 1, until: now.Add(time.Minute)}}
			if mode == "absent" {
				delete(s.boosts, 4088)
			}
			castShield(t, s, now)
			if len(s.pending) != 0 || s.mp != 40 || !s.skillReuse[34].IsZero() {
				t.Fatal("insufficient MP")
			}
			s.mp = 41
			if mode == "silence" {
				s.boosts[11] = herbEffect{group: "SILENCE_PHYSICAL", until: now.Add(time.Minute)}
			}
			castShield(t, s, now)
			if mode == "silence" {
				if len(s.pending) != 0 || s.mp != 41 || !s.skillReuse[34].IsZero() {
					t.Fatal("physical mute")
				}
				return
			}
			if !s.keepsCastTarget() || s.pending[0].support == nil || s.mp != 41 || !s.skillReuse[34].After(now) {
				t.Fatal("start")
			}
			reuse := s.skillReuse[34]
			if err := s.action(packet{4}.ints(30, 0, 0, 0).bytes(0), now); err != nil || s.target != 30 || !s.keepsCastTarget() {
				t.Fatal("selection", err)
			}
			advance := func() {
				t.Helper()
				h := s.pending[0]
				s.pending = s.pending[1:]
				if err := h.support(h.at); err != nil {
					t.Fatal(err)
				}
			}
			if mode != "cancel" {
				advance()
				if !s.keepsCastTarget() || s.mp != 41 || !s.pending[0].at.Equal(s.ready) {
					t.Fatal("launch")
				}
			}
			switch mode {
			case "cancel", "lateCancel":
				cancelAt := now.Add(time.Millisecond)
				if mode == "lateCancel" {
					cancelAt = s.ready.Add(-250 * time.Millisecond)
				}
				if err := s.action(packet{0x37, 0, 0}, cancelAt); err != nil || len(s.pending) != 0 || s.mp != 41 || !s.ready.IsZero() || !s.skillReuse[34].Equal(reuse) || s.boosts[4088].group == "" {
					t.Fatal("cancel", err)
				}
				return
			case "stronger":
				s.boosts[4088] = herbEffect{group: "BLEEDING", priority: 8, until: now.Add(time.Minute)}
			case "lowMP":
				s.mp = 40
			case "dead":
				s.health = 0
			}
			advance()
			wantMP := int32(0)
			if mode == "lowMP" {
				wantMP = 40
			}
			if mode == "dead" {
				wantMP = 41
				hp = 0
			}
			_, bleeding := s.boosts[4088]
			if bleeding != (mode != "normal" && mode != "absent") || s.boosts[10].group != "POISON" || s.health != hp || s.mp != wantMP || s.shots.loaded[1] != 1835 {
				t.Fatal("impact", bleeding, s.mp, s.health)
			}
			if mode == "normal" {
				s.mp = 41
				castShield(t, s, reuse.Add(-time.Millisecond))
				if len(s.pending) != 0 || s.mp != 41 {
					t.Fatal("early reuse")
				}
				castShield(t, s, reuse)
				if len(s.pending) != 1 || s.mp != 41 {
					t.Fatal("expired reuse")
				}
			}
		})
	}
}

func TestBandageMotion(t *testing.T) {
	s := spellFixture(t, bandageSkill(t, 1), 1)
	now := time.Now()
	from := position(s.selected)
	move := packet{1}.ints(from.x+96, from.y, from.z, from.x, from.y, from.z, 1)
	s.movement(move, now)
	if len(s.move.path) == 0 {
		t.Fatal("missing initial walk")
	}
	s.Conn.(*packetSink).buf.Reset()
	castShield(t, s, now)
	peerPackets(t, s, 0x47, 0x48, 0x76, 0x6d)
	if len(s.move.path)+len(s.move.remaining)+len(s.move.clickTail) != 0 || !s.keepsCastTarget() {
		t.Fatal("still walking")
	}
	end := s.skillReuse[34]
	s.advance(now.Add(time.Second))
	if position(s.selected) != from {
		t.Fatal("moved during cast")
	}
	if err := s.process(t.Context(), move); err != nil || len(s.pending) != 0 || !s.ready.IsZero() || len(s.move.path) == 0 || s.mp != 500 || !s.skillReuse[34].Equal(end) {
		t.Fatal("move cancellation", err)
	}
}

// Without CT0 files use a synthetic XP curve and trainer. Prices and levels come from
// OrcRaider/Destroyer and Artisan/Warsmith in the original CT0 trees.
func TestBandageTraining(t *testing.T) {
	checkQARecoveryTraining(t, 34, bandageSkill, [][3]int32{{20, 3400, 3700}, {46, 50000, 67000}})
}

func checkQARecoveryTraining(t *testing.T, id int32, skill func(*testing.T, int32) skillDefinition, prices [][3]int32) {
	t.Helper()
	for i, path := range qaPaths[3:] {
		if (id == 121 || id == 94 || id == 139 || id == 176 || id == 287) && path.first != 45 {
			continue
		}
		t.Run(path.name, func(t *testing.T) {
			db := qaCartDB(t)
			ctx := t.Context()
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			exec := func(query string, args ...any) { t.Helper(); _, err := db.ExecContext(ctx, query, args...); must(err) }
			exec("CREATE TEMP TABLE interlude_characters(object_id integer PRIMARY KEY,owner_name text NOT NULL,class_id integer NOT NULL,xp bigint NOT NULL,sp integer NOT NULL)")
			exec("CREATE TEMP TABLE interlude_training(character_id integer,skill_id integer,skill_level integer,PRIMARY KEY(character_id,skill_id))")
			s := qaMidHunter(t, path)
			g := s.game
			g.db, g.q, g.careers = db, storage.New(db), &careerPack{}
			g.experience = g.classes[path.first].curve
			n := &npc{id: 74, point: position(s.selected), data: &npcData{Type: "Trainer", ID: 90001}}
			classes := []int32{path.first, path.second}
			if qaDionTeacherFiles() {
				n, classes = qaDionRecoveryTeacher(t, s)
			}
			s.visible = map[int32]*npc{n.id: n}
			s.target = n.id
			g.teachers = map[int32][]int32{n.data.ID: classes}
			exec("INSERT INTO interlude_characters VALUES(1,$1,$2,0,0)", s.user, path.first)
			var tree []skillLearn
			for j, row := range prices {
				level, price := row[0], row[i+1]
				class := path.first
				if level >= 40 {
					class = path.second
				}
				rank := int32(j + 1)
				tree = append(tree, skillLearn{ID: id, Level: rank, Required: level, Cost: price, NPC: true, Def: skill(t, rank)})
				tpl := g.classes[class]
				tpl.training = tree
				g.classes[class] = tpl
				s.selected.ClassID, s.selected.Xp, s.selected.Sp = class, g.experience.ToLevel[level]-1, price
				if s.nextLesson().ID != 0 {
					t.Fatal("early lesson")
				}
				s.selected.Xp++
				s.selected.Sp--
				if s.nextLesson().ID != 0 {
					t.Fatal("unaffordable")
				}
				s.selected.Sp++
				if v := s.nextLesson(); v.ID != id || v.Level != rank || v.Cost != price {
					t.Fatal("missing", class, rank)
				}
				exec("UPDATE pg_temp.interlude_characters SET xp=$1,sp=$2,class_id=$3", s.selected.Xp, price, class)
				check := func(wantRank, wantSP int32) {
					t.Helper()
					var sp, got int32
					must(db.QueryRowContext(ctx, "SELECT sp, COALESCE((SELECT skill_level FROM pg_temp.interlude_training WHERE skill_id=$1),0) FROM pg_temp.interlude_characters", id).Scan(&sp, &got))
					if got != wantRank || sp != wantSP {
						t.Fatal("rank/SP", got, sp, wantRank, wantSP)
					}
				}
				request := packet{0x6c}.ints(id, rank, 0)
				s.trainer = 0
				must(s.learn(request))
				check(rank-1, price)
				if s.serviceNPC() != n {
					t.Fatal("unreachable teacher")
				}
				must(s.trainingMenu(n))
				if s.trainer != n.id {
					t.Fatal("training menu", class, n.data.ID)
				}
				exec("UPDATE pg_temp.interlude_characters SET xp=xp-1")
				must(s.learn(request))
				check(rank-1, price)
				exec("UPDATE pg_temp.interlude_characters SET xp=xp+1,class_id=0")
				must(s.learn(request))
				check(rank-1, price)
				exec("UPDATE pg_temp.interlude_characters SET class_id=$1", class)
				if rank > 1 {
					exec("DELETE FROM pg_temp.interlude_training")
					must(s.learn(request))
					check(0, price)
					exec("INSERT INTO pg_temp.interlude_training VALUES (1,$1,$2)", id, rank-1)
				}
				exec("UPDATE pg_temp.interlude_characters SET sp=sp-1")
				must(s.learn(request))
				check(rank-1, price-1)
				exec("UPDATE pg_temp.interlude_characters SET sp=sp+1")
				must(s.learn(request))
				must(s.learn(request))
				check(rank, 0)
				s.learned = nil
				must(s.resumeTraining(ctx))
				if len(s.learned) != 1 || s.learned[0].DisplayLevel != rank || s.learned[0].ID != id || !s.qaLessonFits(skillLearn{ID: id, Level: rank, Required: level, Cost: price, NPC: true, Def: s.learned[0]}) {
					t.Fatal("reload", rank)
				}
			}
		})
	}
}
