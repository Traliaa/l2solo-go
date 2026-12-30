package interlude

import (
	"fmt"
	"net"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
)

func TestProfessionTraits(t *testing.T) {
	for _, id := range []int32{328, 329} {
		var s play
		s.learned = []skillDefinition{{ID: id, Factor: float64(float32(1.2))}}
		tpl := s.withTraining(template{})
		for _, trait := range []string{"HOLD", "SLEEP", "DERANGEMENT", "POISON", "BLEED", "SHOCK", ""} {
			want := 1.
			if id == 328 && (trait == "HOLD" || trait == "SLEEP" || trait == "DERANGEMENT") || id == 329 && (trait == "POISON" || trait == "BLEED") {
				want = 2 - float64(float32(1.2))
			}
			if got := tpl.professionResistance(trait); got != want {
				t.Fatal(id, trait, got)
			}
		}
	}
}

func professionListenerPack(t *testing.T) gamePack {
	_, _, db, _ := quest404Database(t)
	ctx := t.Context()
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	row := storage.InterludeServersRow{ID: 1, Port: int32(ln.Addr().(*net.TCPAddr).Port), Address: "127.0.0.1"}
	bind := ln.Addr().String()
	if err = ln.Close(); err != nil {
		t.Fatal(err)
	}
	g, err := ListenGame(ctx, bind, db, row, "", os.Getenv("TEST_CT0_0127"))
	if err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	if g.report.ProfessionTrials != 20 || g.report.ProfessionSagas != 29 || g.advanced != nil {
		t.Fatal("unexpected gameplay pack", g.report)
	}
	checkModifierRoster(t, g.gamePack, true)
	for _, tier := range []bool{false, true} {
		total, bound := 0, 0
		missing := map[int32]int{}
		for class, tpl := range g.classes {
			if !profession.IsAdvanced(int(class)) || (class >= 88) != tier {
				continue
			}
			for _, v := range tpl.training {
				if !v.NPC || v.Auto || v.Cost <= 0 || v.Required < 40 || (v.Required >= 76) != tier {
					continue
				}
				total++
				if v.Def.ID == v.ID && v.Def.DisplayLevel == v.Level {
					bound++
				} else {
					missing[v.ID]++
				}
			}
		}
		t.Logf("third=%v unbound ranks by skill (%d IDs) %v", tier, len(missing), missing)
		t.Logf("third=%v class/rank bindings %d/%d", tier, bound, total)
	}
	if g.report.PlayerCap != 80 || g.classes[94].atXP(4199999999).level != 79 || g.classes[94].atXP(4200000000).level != 80 || g.classes[94].atXP(6300000000).level != 80 {
		t.Fatal("CT0 player level boundary", g.report.PlayerCap)
	}
	return g.gamePack
}

func checkProfessionTraining(t *testing.T, p gamePack) {
	t.Run("equipmentRoutes", func(t *testing.T) { checkEquipmentRoutes(t, p) })
	t.Run("craftAndCombat", func(t *testing.T) { checkCraftAndCombat(t, p) })
	t.Run("corpseDrain", func(t *testing.T) { checkCorpseLessons(t, p) })
	t.Run("enemyMagic", func(t *testing.T) { checkEnemyLessons(t, p) })
	t.Run("supportRanks", func(t *testing.T) { checkSupportRanks(t, p) })
	t.Run("linkAndFlare", func(t *testing.T) { checkLinkAndFlareLessons(t, p) })
	t.Run("greaterHealing", func(t *testing.T) { checkGreaterLessons(t, p) })
	t.Run("recoveryTraining", func(t *testing.T) { checkRecoveryLessons(t, p) })
	t.Run("skillAudit", func(t *testing.T) { auditSkillBindings(t, p) })
	t.Run("boonRestart", func(t *testing.T) { checkBoonRestart(t, p) })
	t.Run("servitorRestart", func(t *testing.T) { checkServitorRestart(t, p) })
	t.Run("deflectAndStun", func(t *testing.T) { checkDeflectAndStun(t, p) })
	t.Run("knightAggression", func(t *testing.T) { checkKnightAggression(t, p) })
	t.Run("firstCombat", func(t *testing.T) { checkFirstCombat(t, p) })
	t.Run("firstMagic", func(t *testing.T) { checkFirstMagic(t, p) })
	t.Run("firstControl", func(t *testing.T) { checkFirstControl(t, p) })
	t.Run("firstBoons", func(t *testing.T) { checkFirstBoons(t, p) })
	t.Run("second", func(t *testing.T) { checkSecondClasses(t, p) })
	t.Run("boonEnchant", func(t *testing.T) { checkBoonEnchant(t, p) })
	t.Run("buffRoutes", func(t *testing.T) { checkBuffRoutes(t, p) })
	t.Run("masteries", func(t *testing.T) { checkMasteryPack(t, p) })
	if m := p.gludio; m != nil {
		for class, lessons := range m.Lessons {
			if !profession.IsAdvanced(int(class)) {
				continue
			}
			for _, lesson := range lessons {
				if !slices.ContainsFunc(p.classes[class].training, func(v skillLearn) bool {
					return v.ID == lesson.ID && v.Level == lesson.Level && v.Def.ID == lesson.ID && v.Def.DisplayLevel == lesson.Level && v.Cost == lesson.Cost
				}) {
					t.Fatalf("missing summon lesson %d %d/%d", class, lesson.ID, lesson.Level)
				}
			}
		}
	}
	for id := int32(1); id <= 116; id++ {
		if id != 47 && id != 1 && id != 45 && id != 4 && !profession.IsAdvanced(int(id)) {
			continue
		}
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			ctx, open, db, c := quest404Database(t)
			lvl := 40
			switch id {
			case 1, 45:
				lvl = 36
			case 9, 24:
				lvl = 46
			case 21, 34:
				lvl = 55
			case 47:
				lvl = 36
			case 2:
				lvl = 72
			case 48, 46:
				lvl = 74
			case 51:
				lvl = 44
			case 17:
				lvl = 48
			case 40, 12, 27:
				lvl = 70
			case 16, 30:
				lvl = 58
			case 13:
				lvl = 62
			case 3:
				lvl = 62
			case 5, 14, 20, 28, 41:
				lvl = 58
			}
			if id >= 88 {
				lvl = 78
				if id == 100 || id == 91 || id == 101 || id == 108 {
					lvl = 79
				}
				if id == 97 || id == 105 || id == 112 || id == 94 || id == 95 || id == 96 || id == 104 || id == 111 || id == 103 || id == 110 {
					lvl = 80
				}
			}
			if id == 115 {
				lvl = 80
			}
			if id == 98 || id == 116 {
				lvl = 79
			}
			symbol := map[int32]int32{90: 454, 91: 454, 99: 454, 106: 454, 100: 455, 107: 455, 113: 456, 89: 457, 88: 458, 114: 458, 92: 459, 102: 459, 109: 459, 93: 460, 101: 460, 108: 460}[id]
			if symbol != 0 {
				lvl = 80
			}
			pos := p.classes[0].points[0]
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=$6,pos_x=$3,pos_y=$4,pos_z=$5,sp=CASE WHEN $6=97 THEN 600000000 ELSE 480000000 END WHERE object_id=$1", c.id, p.experience.ToLevel[lvl], pos.x, pos.y, pos.z, id)
			must(err)
			if id == 4 {
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_quests(character_id,quest_id,stage) VALUES($1,226,106)", c.id)
				must(err)
			}
			book := map[int32]int32{51: 4926, 5: 3053, 12: 4917, 16: 3430}[id]
			if book != 0 {
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, book)
				must(err)
			}
			extras := map[int32][]struct{ skill, book, price int32 }{
				90: {{438, 8877, 80000000}, {341, 0, 21340000}, {350, 0, 21340000}}, 91: {{342, 0, 21340000}, {439, 0, 80000000}, {350, 0, 21340000}}, 99: {{341, 0, 21340000}, {351, 0, 21340000}}, 106: {{342, 0, 21340000}, {351, 0, 21340000}},
				92: {{354, 0, 14670000}, {131, 0, 49000}}, 101: {{446, 0, 80000000}, {355, 0, 16000000}, {356, 0, 16000000}}, 108: {{447, 0, 80000000}, {355, 0, 16000000}, {357, 0, 16000000}}, 93: {{445, 0, 80000000}, {356, 0, 16000000}, {357, 0, 16000000}, {4, 0, 3400}, {111, 0, 11000}}, 102: {{354, 0, 14670000}, {369, 0, 21340000}, {413, 0, 264000}}, 109: {{354, 0, 14670000}, {369, 0, 21340000}, {414, 0, 220000}}, 1: {{75, 0, 18000}, {287, 0, 31000}, {78, 0, 3700}, {245, 0, 1200}}, 45: {{287, 0, 17000}, {245, 0, 1100}}, 9: {{24, 0, 22000}}, 24: {{24, 0, 17000}}, 21: {{407, 0, 220000}}, 34: {{84, 0, 170000}, {408, 0, 170000}}, 89: {{361, 0, 12250000}, {347, 0, 12800000}}, 113: {{362, 0, 13000000}, {347, 0, 16000000}},
				2:   {{287, 0, 31000}, {87, 0, 33000}, {104, 0, 43000}, {80, 0, 100000}, {88, 0, 153000}, {78, 0, 3700}, {297, 0, 320000}, {451, 0, 250000}, {260, 0, 11000}, {1, 0, 11000}, {190, 0, 11000}, {8, 0, 33000}, {5, 0, 14000}, {6, 0, 11000}, {7, 0, 22000}, {9, 0, 12000}, {261, 0, 44000}},
				47:  {{83, 0, 5300}, {76, 0, 17000}, {95, 0, 5300}, {50, 0, 10000}, {54, 0, 3300}, {284, 0, 13000}},
				48:  {{83, 0, 5300}, {76, 0, 17000}, {109, 0, 60000}, {282, 0, 39000}, {292, 0, 780000}, {298, 0, 400000}, {425, 0, 2000000}, {420, 0, 223000}, {423, 0, 223000}, {81, 0, 170000}, {95, 0, 5300}, {461, 0, 264000}, {281, 0, 13000}, {280, 0, 13000}, {50, 0, 10000}, {54, 0, 3300}, {284, 0, 13000}, {17, 0, 17000}, {35, 0, 36000}},
				100: {{437, 0, 80000000}},
				46:  {{94, 0, 5300}, {139, 0, 17000}, {176, 0, 17000}, {287, 0, 17000}, {420, 0, 181000}, {423, 0, 181000}, {36, 0, 11000}},
				3:   {{130, 0, 55000}, {287, 0, 31000}, {36, 0, 13000}, {48, 0, 13000}, {452, 0, 154000}, {286, 0, 46000}, {116, 0, 46000}},
				5:   {{82, 0, 4700}, {406, 0, 141000}, {18, 0, 12000}, {404, 0, 141000}, {97, 0, 125000}},
				6:   {{18, 0, 10000}},
				20:  {{18, 0, 10000}, {107, 0, 171000}},
				33:  {{18, 0, 9000}, {105, 1381, 14000}}, 17: {{1272, 4913, 39000}},
				30: {{1273, 4914, 41000}}, 16: {{1049, 3071, 36000}, {1399, 8399, 88000}}, 51: {{1213, 3108, 28000}, {1210, 3107, 28000}, {1209, 1537, 2900}, {1208, 1536, 5800}, {1101, 1532, 5800}, {1096, 1528, 11000}, {1099, 1530, 18000}, {1104, 3105, 22000}, {1247, 3110, 22000}},
				115: {{1367, 7835, 8340000}, {1366, 7676, 16000000}, {1246, 3109, 40000}, {1248, 3111, 40000}, {1108, 3106, 40000}},
				14:  {{1262, 4206, 32000}, {1383, 8383, 129000}},
				28:  {{1384, 8384, 147000}}, 41: {{1385, 8385, 129000}},
				13:  {{1159, 3066, 39000}, {1381, 8381, 88000}, {1234, 3067, 16000}, {1148, 3065, 35000}, {1298, 5811, 80000}, {1382, 8382, 88000}},
				52:  {{1107, 1535, 2900}, {1244, 3115, 27000}},
				114: {{441, 0, 21340000}, {443, 0, 80000000}, {346, 0, 21340000}}, 88: {{442, 0, 80000000}, {345, 0, 16000000}, {359, 0, 12250000}, {360, 0, 16000000}, {340, 0, 12250000}},
				98:  {{1352, 7662, 8340000}},
				105: {{1354, 7664, 8340000}, {1353, 7663, 11000000}},
				112: {{1354, 7664, 10000000}},
				97:  {{1353, 7663, 11000000}, {1360, 7670, 11000000}, {1361, 7671, 16000000}},
				94:  {{433, 0, 21340000}, {427, 0, 18000000}, {1419, 8899, 150000000}, {1339, 7649, 18000000}},
				103: {{433, 0, 21340000}, {1421, 8901, 150000000}, {1340, 7650, 14670000}, {1342, 7652, 12500000}},
				110: {{433, 0, 21340000}, {1420, 8900, 150000000}, {1341, 7651, 13000000}},
				96:  {{1424, 8904, 150000000}},
				104: {{1424, 8904, 150000000}},
				111: {{1424, 8904, 150000000}},
				95:  {{434, 0, 16000000}, {1422, 8902, 75000000}, {1344, 7654, 11000000}, {1345, 7655, 16000000}, {1423, 8903, 75000000}, {1343, 7653, 8340000}},
				40:  {{1159, 3066, 41000}, {1287, 4930, 320000}, {1288, 4931, 370000}, {1291, 4934, 470000}, {1176, 3089, 29000}, {1178, 1371, 1600}, {1266, 4908, 5800}, {1239, 3090, 14000}, {1267, 4909, 28000}, {1074, 3074, 28000}},
				12:  {{1231, 3081, 16000}, {1417, 8891, 129000}, {1285, 4928, 370000}, {1288, 4931, 410000}, {1289, 4932, 520000}, {1171, 3075, 16000}, {1296, 5810, 129000}, {1083, 1400, 5500}, {1230, 3076, 16000}, {1072, 3080, 41000}, {1233, 3078, 63000}, {1167, 1410, 5500}, {1181, 1052, 2900}},
				27:  {{1231, 3081, 14000}, {1174, 3083, 45000}, {1286, 4929, 320000}, {1288, 4931, 370000}, {1290, 4933, 430000}, {1236, 3086, 14000}, {1295, 5809, 110000}, {1071, 3082, 27000}, {1223, 1417, 21000}, {1175, 1370, 1600}, {1264, 4906, 6100}, {1235, 3085, 14000}, {1265, 4907, 27000}, {1237, 3087, 18000}, {1183, 3084, 35000}},
			}[id]
			extras = append(extras, map[int32][]struct{ skill, book, price int32 }{
				97:  {{1410, 8882, 80000000}, {1335, 7645, 8340000}, {1409, 8881, 16000000}, {1425, 8905, 150000000}, {1426, 8906, 150000000}},
				100: {{349, 0, 14670000}, {363, 0, 14670000}, {364, 0, 32000000}, {428, 0, 32000000}}, 107: {{367, 0, 14670000}, {365, 0, 32000000}, {366, 0, 14670000}, {428, 0, 32000000}},
				115: {{1427, 8907, 150000000}, {1364, 7674, 11000000}, {1365, 7675, 11000000}, {1414, 8886, 40000000}, {1415, 8887, 16000000}, {1416, 8888, 40000000}}, 116: {{1429, 8889, 16000000}, {1362, 7672, 14670000}, {1363, 7673, 16000000}, {1413, 8885, 80000000}},
				95: {{1336, 7646, 11000000}, {1337, 7647, 16000000}},
				94: {{1338, 7648, 21340000}}, 103: {{1338, 7648, 21340000}}, 110: {{1338, 7648, 21340000}},
				96: {{1346, 7656, 12500000}, {1349, 7659, 21340000}, {1350, 7660, 10000000}, {1351, 7661, 12500000}}, 104: {{1347, 7657, 14670000}, {1349, 7659, 21340000}, {1350, 7660, 12500000}}, 111: {{1348, 7658, 12500000}, {1349, 7659, 21340000}, {1351, 7661, 12500000}},
				98: {{1356, 7666, 21340000}, {1411, 8883, 40000000}, {1358, 7668, 11000000}, {1359, 7669, 11000000}, {1412, 8884, 40000000}}, 105: {{1428, 8908, 150000000}, {1355, 7665, 21340000}, {1359, 7669, 11000000}}, 112: {{1428, 8908, 150000000}, {1357, 7667, 21340000}, {1358, 7668, 13000000}},
			}[id]...)
			for _, skill := range map[int32][]int32{90: {353, 368}, 91: {353, 368}, 99: {352, 368}, 106: {352, 368}, 93: {358}, 101: {358}, 108: {358}}[id] {
				price := int32(13000000)
				if skill == 358 {
					price = 14670000
				}
				extras = append(extras, struct{ skill, book, price int32 }{skill, 0, price})
			}
			switch id {
			case 92, 102, 109:
				extras = append(extras, struct{ skill, book, price int32 }{343, 0, 12500000})
			case 93, 101, 108:
				extras = append(extras, struct{ skill, book, price int32 }{344, 0, 12500000})
			}
			if symbol != 0 {
				extras = append(extras, struct{ skill, book, price int32 }{symbol, 8892 + symbol - 454, 150000000})
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8875,1)", c.id)
				must(err)
			}
			for _, x := range extras {
				if x.book != 0 {
					_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", c.id, x.book)
					must(err)
				}
			}
			if id == 88 || id == 114 || id == 92 {
				_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=xp+20000000 WHERE object_id=$1", c.id)
				must(err)
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,6622,2)", c.id)
				must(err)
			}
			if id == 2 || id == 48 {
				qty := 15
				if id == 48 {
					qty = 10
				}
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,5589,$2)", c.id, qty)
				must(err)
			}
			if id == 12 || id == 13 || id == 14 || id == 28 || id == 41 {
				reagent, qty := 3031, 2
				if id == 13 {
					reagent, qty = 2508, 5
				}
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", c.id, reagent, qty)
				must(err)
			}
			if id == 96 || id == 104 || id == 111 || id == 98 || id == 105 || id == 112 || id == 115 || id == 116 {
				qty := 60
				if id < 115 {
					qty = 5
				}
				if id == 96 || id == 104 || id == 111 {
					qty = 30
				}
				if id == 116 {
					qty = 80
				}
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,3031,$2)", c.id, qty)
				must(err)
			}
			if id == 116 {
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8615,4)", c.id)
				must(err)
			}
			if id == 90 {
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8873,1)", c.id)
				must(err)
			}
			if id == 97 {
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8874,3)", c.id)
				must(err)
			}
			if lvl == 80 && symbol == 0 {
				_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8876,CASE WHEN $2::integer IN (95,97) THEN 2 ELSE 1 END)", c.id, id)
				must(err)
			}
			conn := open()
			g := &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}
			login := func() *play {
				s := &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				if s.career == nil || s.selected.ClassID != id {
					t.Fatal("career unavailable")
				}
				return s
			}
			s := login()
			defer func() { s.leave() }()
			if id == 4 {
				if s.journal[226] != 6 || s.progress(226).Vars["gupu"] != 1 {
					t.Fatal("lost Gupu choice")
				}
				careerVisit(t, s, 30658)
				must(s.process(ctx, packet{0x21}.text("Script "+p.careers.scripts[226])))
				if s.journal[226] != 9 {
					t.Fatal("Gupu refused", s.journal[226])
				}
			}
			var teacher int32
			for _, cell := range p.npcs {
				for _, n := range cell {
					if slices.Contains(p.teachers[n.data.ID], id) && strings.Contains(n.data.pages[0], "_SkillList") && (teacher == 0 || teacher > n.data.ID) {
						teacher = n.data.ID
					}
				}
			}
			if teacher == 0 {
				t.Fatal("no trainer")
				return
			}
			careerVisit(t, s, teacher)
			cmd := fmt.Sprintf("npc_%d_SkillList", s.pageSource.id)
			must(s.process(ctx, packet{0x21}.text(cmd)))
			if s.trainer != s.pageSource.id {
				t.Fatal("no menu", teacher)
			}
			xpBeforeControl := s.selected.Xp
			s.selected.Xp = p.experience.ToLevel[76]
			if slices.ContainsFunc(s.available(), func(v skillLearn) bool { return controlStrike(v.ID) || v.ID == 368 }) {
				t.Fatal("control before level 77", id)
			}
			s.selected.Xp = xpBeforeControl
			if symbol != 0 {
				xp := s.selected.Xp
				s.selected.Xp = p.experience.ToLevel[79]
				if slices.ContainsFunc(s.available(), func(v skillLearn) bool { return battleSymbol(v.ID) }) {
					t.Fatal("symbol before level 80")
				}
				s.selected.Xp = xp
			}
			toggle := map[int32]int32{2: 424, 3: 422, 20: 288, 48: 222, 51: 1283, 9: 312, 91: 335, 97: 336, 94: 337, 96: 338, 89: 339}[id]
			if id == 100 || id == 91 || id == 101 || id == 108 {
				xp := s.selected.Xp
				s.selected.Xp = p.experience.ToLevel[78]
				for _, lesson := range s.available() {
					if reactionSkill(lesson.ID) {
						t.Fatal("premature reaction lesson", id, lesson.ID)
					}
				}
				s.selected.Xp = xp
			}
			var choice skillLearn
			for _, v := range s.available() {
				if v.Def.ID != v.ID || v.Required > int32(lvl) {
					t.Fatal("unsupported lesson", v.ID)
				}
				if (v.ID == 433 || v.ID == 434) && (v.Required != 78 || v.Level != 1 || len(v.Books) != 0) {
					t.Fatal("mastery requirements", v.ID)
				}
				if protection(v.ID) && (v.Required != map[int32]int32{1352: 76, 1353: 77, 1354: 76}[v.ID] || v.Level != 1 || len(v.Books) != 1) {
					t.Fatal("protection requirements", v.ID)
				}
				if reactionSkill(v.ID) && (v.Required != 79 || v.Cost != 80000000 || v.Level != 1 || len(v.Books) != 0 || map[int32]int32{91: 439, 101: 446, 108: 447}[id] != v.ID) {
					t.Fatal("reaction lesson", id, v.ID)
				}
				if id == 4 && v.ID == 28 { // Purchased separately after relog below.
					continue
				}
				if v.ID == toggle || fighterSelf(v.ID) || fighterStrike(v.ID) || energySkill(v.ID) || hateAura(v.ID) {
					continue
				}
				if id == 6 && v.ID == 217 || id == 13 && v.ID == 213 {
					choice = v
					break
				}
				if len(v.Books) == 0 && (choice.ID == 0 || v.Required > choice.Required || v.ID == 328) {
					choice = v
				}
				if choice.ID == 328 {
					break
				}
			}
			if choice.ID == 0 || id >= 88 && choice.ID != 328 {
				t.Fatal("missing rank", choice.ID)
				return
			}
			beforeMP := s.base().mp
			if id == 13 && (choice.ID != 213 || choice.Level != 1 || choice.Cost != 2900) {
				t.Fatal("missing Wizard prerequisite", choice.ID, choice.Cost)
			}
			start := s.selected.Sp
			ask := func(op byte, rank int32) { must(s.process(ctx, packet{op}.ints(choice.ID, rank, 0))) }
			if id == 91 {
				for _, col := range []string{"sp", "xp", "class_id"} {
					bad, restore := int64(0), int64(start)
					switch col {
					case "xp":
						bad, restore = p.experience.ToLevel[75], p.experience.ToLevel[lvl]
					case "class_id":
						bad, restore = 6, 91
					}
					set := func(value int64) {
						_, e := db.ExecContext(ctx, "UPDATE interlude_characters SET "+col+"=$2 WHERE object_id=$1", c.id, value)
						must(e)
					}
					set(bad)
					ask(0x6c, choice.Level)
					var count int
					must(db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_training WHERE character_id=$1", c.id).Scan(&count))
					if count != 0 || s.selected.Sp != start {
						t.Fatal("learned with changed", col)
					}
					set(restore)
				}
			}
			ask(0x6c, choice.Level+1)
			ask(0x6b, choice.Level)
			if s.selected.Sp != start {
				t.Fatal("premature charge")
			}
			ask(0x6c, choice.Level)
			ask(0x6c, choice.Level)
			if s.selected.Sp != start-choice.Cost {
				t.Fatal("SP", choice.ID, choice.Level, s.selected.Sp)
			}
			spent := choice.Cost
			if id == 6 {
				if choice.ID != 217 || choice.Level != 1 {
					t.Fatal("Knight inheritance", choice)
				}
				for rank := int32(2); rank <= 9; rank++ {
					found := false
					for _, v := range s.available() {
						if v.ID != 217 || v.Level != rank {
							continue
						}
						if rank == 9 && (v.Required != 40 || v.Cost != 10000) {
							t.Fatal("Dark Avenger first mastery")
						}
						ask(0x6c, rank)
						spent += v.Cost
						found = true
						break
					}
					if !found {
						t.Fatal("unreachable rank", rank)
					}
				}
				choice.Level = 9
			}
			if id == 91 {
				if choice.Cost != 10000000 {
					t.Fatal("Wisdom cost")
				}
				must(s.process(ctx, packet{0x6c}.ints(329, 1, 0)))
				spent += 10000000
			}
			var mastery int32
			if id >= 88 {
				for _, v := range s.available() {
					// Arcane Roar and Necromancy have explicit price checks below.
					if v.ID < 429 || v.ID > 436 || v.ID == 433 || v.ID == 434 || len(v.Def.passive) == 0 {
						continue
					}
					if v.Required != 78 || v.Level != 1 {
						t.Fatal("mastery requirements", v.ID, v.Required)
					}
					mastery = v.ID
					for range 2 {
						must(s.process(ctx, packet{0x6c}.ints(v.ID, 1, 0)))
					}
					spent += v.Cost
					break
				}
				if id == 92 && (mastery != 431 || spent != choice.Cost+32000000) {
					t.Fatal("archery", mastery, spent)
				}
			}

			spell := map[int32]int32{5: 262, 12: 1275, 16: 1218, 27: 1275}[id]
			if spell != 0 {
				if !slices.ContainsFunc(s.available(), func(v skillLearn) bool { return v.ID == spell && v.Level == 1 && len(v.Books) == 1 }) {
					t.Fatal("missing spell lesson", spell)
				}
				before := s.selected.Sp
				for range 2 {
					must(s.process(ctx, packet{0x6c}.ints(spell, 1, 0)))
				}
				cost := map[int32]int32{5: 12000, 12: 32000, 16: 12000}[id]
				if before-s.selected.Sp != cost {
					t.Fatal("spell SP", id, spell, before, s.selected.Sp)
				}
				spent += cost
			}
			var toggleRank int32
			if toggle != 0 {
				rank, cost := buyCareerToggle(t, s, toggle)
				toggleRank = rank
				spent += cost
			}
			for _, x := range extras {
				before := s.selected.Sp
				if fighterSpirit(x.skill) || x.skill == 1231 || x.skill == 1159 {
					must(s.process(ctx, packet{0x6c}.ints(x.skill, 2, 0)))
					if s.selected.Sp != before {
						t.Fatal("skipped rank", id, x.skill)
					}
				}
				if x.skill == 1083 {
					must(s.process(ctx, packet{0x6c}.ints(1083, 4, 0)))
					if before != s.selected.Sp {
						t.Fatal("skipped Surrender ranks")
					}
				}
				for range 2 {
					must(s.process(ctx, packet{0x6c}.ints(x.skill, 1, 0)))
				}
				if battleSymbol(x.skill) && s.count(x.book) != 0 {
					t.Fatal("symbol book retained")
				}
				if before-s.selected.Sp != x.price {
					t.Fatal("lesson SP", s.base().level, s.selected.Sp, s.count(x.book), s.selected.Xp, id, x.skill, before-s.selected.Sp, x.price)
				}
				spent += x.price
				if fighterSpirit(x.skill) {
					for j, price := range spiritPrices(id, x.skill) {
						rank := int32(j + 2)
						must(s.process(ctx, packet{0x6c}.ints(x.skill, rank, 0)))
						spent += price
						if s.selected.Sp != start-spent {
							t.Fatal("spirit rank", id, x.skill, rank, s.selected.Sp, start-spent)
						}
					}
					continue
				}
				if fighterSelf(x.skill) && id != 1 {
					idx := slices.IndexFunc(s.learned, func(d skillDefinition) bool { return d.ID == x.skill })
					if idx < 0 {
						t.Fatal("missing fighter skill", x.skill)
					}
					checkFighterSelf(t, s.learned[idx])
					price := map[int32]int32{78: 35000, 297: 800000, 451: 490000, 461: 500000}[x.skill]
					must(s.process(ctx, packet{0x6c}.ints(x.skill, 2, 0)))
					if s.selected.Sp != before-x.price-price {
						t.Fatal("fighter rank 2", x.skill)
					}
					spent += price
				}
				if x.skill == 8 || x.skill == 50 {
					prices := []int32{35000, 65000, 133000, 190000, 440000, 620000}
					if x.skill == 50 {
						prices = []int32{29000, 39000, 150000, 264000, 500000, 1090000}
						if id == 47 {
							prices = prices[:1]
						}
					}
					for i, sp := range prices {
						before := s.selected.Sp
						must(s.process(ctx, packet{0x6c}.ints(x.skill, int32(i+2), 0)))
						if before-s.selected.Sp != sp {
							t.Fatal("focus rank", id, i+2, before-s.selected.Sp)
						}
						spent += sp
					}
				}
				if x.skill == 1083 {
					for rank, price := range []int32{11000, 18000, 32000} {
						must(s.process(ctx, packet{0x6c}.ints(1083, int32(rank+2), 0)))
						spent += price
					}
				}
			}
			spent += buyMasteryLessons(t, s, p.experience.ToLevel)
			if id == 13 {
				must(s.process(ctx, packet{0x6c}.ints(1262, 1, 0)))
			}
			s.leave()
			s = login()
			if id == 13 && (s.base().mp <= beforeMP || s.mp != int32(s.base().mp)) {
				t.Fatal("lost Boost Mana", beforeMP, s.mp, s.base().mp)
			}
			if id == 13 && slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == 1262 }) {
				t.Fatal("Transfer Pain without book")
			}
			for _, x := range extras {
				i := slices.IndexFunc(s.learned, func(d skillDefinition) bool { return d.ID == x.skill })
				if i < 0 || x.book != 0 && s.findItem(x.book) != nil {
					t.Fatal("lesson after login", x.skill)
				}
				if fighterSpirit(x.skill) && s.learned[i].DisplayLevel != int32(len(spiritPrices(id, x.skill))+1) {
					t.Fatal("spirit rank after login", id, x.skill)
				}
				if x.skill == 433 || x.skill == 434 {
					checkArcanePassive(t, s.learned[i])
					continue
				}
				if fighterSelf(x.skill) {
					checkFighterSelf(t, s.learned[i])
					continue
				}
				if x.skill == 428 {
					v, _, _ := s.attributes()
					if v.pass.rhythm != .9 {
						t.Fatal("inner rhythm", id)
					}
					continue
				}
				if x.skill == 341 {
					checkTouchLife(t, s.learned[i])
					continue
				}
				if servitorBuff(x.skill) {
					checkServitorBuff(t, s, s.learned[i])
					continue
				}
				if memberBlessing(x.skill) {
					checkBlessing(t, s, s.learned[i])
					continue
				}
				if x.skill == 342 || x.skill == 367 {
					checkDarkControl(t, s.learned[i])
					continue
				}
				if resurrectionBlessing(x.skill) {
					checkRevivalBlessing(t, s, s.learned[i])
					continue
				}
				if x.skill == 1335 {
					checkBalance(t, s.learned[i])
					continue
				}
				if x.skill == 1409 {
					checkCleanse(t, s, s.learned[i])
					continue
				}
				if requiredForce(x.skill) > 0 {
					checkRestoration(t, s, s.learned[i])
					continue
				}
				if careerChant(x.skill) {
					checkChant(t, s, s.learned[i])
					continue
				}
				if controlStrike(x.skill) || x.skill == 368 {
					checkControlLesson(t, s.learned[i])
					continue
				}
				if fighterStrike(x.skill) {
					checkStrike(t, s.learned[i])
					continue
				}
				if energySkill(x.skill) {
					continue
				}
				if rangedArea(x.skill) || danceArea(x.skill) {
					checkPhysicalArea(t, s.learned[i])
				} else if x.skill == 245 || x.skill == 347 {
					checkPoleArea(t, s.learned[i])
				} else if poleAura(x.skill) {
					checkPole(t, s.learned[i])
				} else if hateAura(x.skill) {
					checkHateAura(t, s.learned[i])
				} else if x.skill == 427 {
					checkForce(t, s.learned[i])
				} else if groundMagic(x.skill) || selfSymbol(x.skill) {
					continue
				} else if protection(x.skill) {
					checkProtection(t, s.learned[i])
				} else if seedSpell(x.skill) {
					checkSeed(t, s.learned[i])
				} else if _, ok := professionOffense[x.skill]; ok {
					checkOffense(t, s, s.learned[i])
				} else if elementalSpell(x.skill) {
					checkElementSpell(t, s.learned[i])
				} else {
					checkDefensiveSkill(t, s, x.skill)
				}
			}
			if spell != 0 && book != 0 {
				checkCareerSpell(t, s, spell)
			}
			if id == 27 && slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == 1275 }) {
				t.Fatal("learned without book")
			}
			if book != 0 && s.findItem(book) != nil {
				t.Fatal("unspent book", book)
			}
			if toggle != 0 {
				checkCareerToggle(t, s, toggle, toggleRank)
			}
			checkMasteryLessons(t, s)
			if mastery != 0 && !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == mastery && len(d.passive) > 0 }) {
				t.Fatal("lost mastery", mastery)
			}
			if id == 4 && s.journal[226] != 9 {
				t.Fatal("lost Gupu transition")
			}
			if id == 91 && s.base().professionResistance("POISON") >= 1 {
				t.Fatal("lost health resistance")
			}
			if s.selected.Sp != start-spent || !slices.ContainsFunc(s.learned, func(d skillDefinition) bool { return d.ID == choice.ID && d.DisplayLevel == choice.Level }) {
				t.Fatal("lost lesson")
			}
			if choice.ID == 328 && s.base().professionResistance("SLEEP") >= 1 {
				t.Fatal("inactive wisdom")
			}
			for _, d := range s.learned {
				if battleSymbol(d.ID) {
					checkSymbol(t, s, d)
				} else if fieldMagic(d.ID) {
					checkMagicField(t, s, d)
				}
			}
			for _, d := range s.learned {
				if groundMagic(d.ID) && !fieldMagic(d.ID) {
					checkGround(t, s, d)
				}
			}
			if id == 4 {
				visitClassTeacher(t, s)
				before := s.selected.Sp
				request := func(op byte, rank int32) { must(s.process(ctx, packet{op}.ints(28, rank, 0))) }
				request(0x6b, 1)
				request(0x6c, 2)
				_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET sp=3299 WHERE object_id=$1", c.id)
				must(err)
				request(0x6c, 1)
				var sp, count int32
				must(db.QueryRowContext(ctx, "SELECT sp,(SELECT count(*) FROM interlude_training WHERE character_id=$1 AND skill_id=28) FROM interlude_characters WHERE object_id=$1", c.id).Scan(&sp, &count))
				if sp != 3299 || count != 0 || s.selected.Sp != before {
					t.Fatal("failed Aggression purchase changed state")
				}
				_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET sp=$2 WHERE object_id=$1", c.id, before)
				must(err)
				for _, rank := range []int32{1, 1, 2, 2} {
					request(0x6c, rank)
				}
				s.leave()
				s = login()
				if s.selected.Sp != before-6600 || !slices.ContainsFunc(s.learned, func(d skillDefinition) bool {
					return d.ID == 28 && d.DisplayLevel == 2 && d.Attack != nil && d.Attack.hate == 2261
				}) {
					t.Fatal("Aggression rank, effect or SP after relog")
				}
			}
			if id == 88 || id == 114 || id == 92 || id == 102 || id == 109 || id == 113 || id == 93 || id == 101 || id == 108 {
				s.ready = time.Time{}
				checkDuelTraining(t, s)
			}
			if id == 2 || id == 48 || id == 47 {
				checkDuelTraining(t, s)
				checkEnergyTraining(t, s)
				s.leave()
				s = login()
				if s.energy.level != 0 || s.count(5589) != 0 {
					t.Fatal("energy or stones after login", id)
				}
			}
			if id == 88 || id == 114 || id == 92 {
				skill := int32(1)
				if id == 114 {
					skill = 280
				}
				if id == 92 {
					skill = 99
				}
				checkRankTraining(t, s, teacher, skill)
				s.leave()
				s = login()
				if !slices.ContainsFunc(s.learned, func(d skillDefinition) bool {
					return d.ID == skill && d.DisplayLevel == 141 && d.Attack.rank == 141 && (skill == 99 && d.Attack.modifier.spirit != nil || skill != 99 && d.Attack.cost == 96)
				}) {
					t.Fatal("lost cost enchant", id)
				}
			}
			t.Logf("npc %d rank %d/%d SP %d", teacher, choice.ID, choice.Level, spent)
		})
	}
}

func checkFirstControl(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	total := 0
	for class, prices := range map[int32][3]int32{
		11: {1800, 3500, 5900}, 15: {2300, 4400, 7300}, 26: {2000, 3900, 6900},
		29: {2200, 4100, 6900}, 39: {1900, 3700, 6200}, 42: {2200, 3900, 7700}, 50: {},
	} {
		tpl := p.classes[class]
		for _, id := range []int32{1069, 1201} {
			legal := class != 50 && (id == 1069 || class == 15 || class == 29 || class == 42)
			for rank := int32(1); rank <= 9; rank++ {
				idx := (rank - 1) / 3
				tpl.level = 25 + idx*5
				find := func(known int32) []skillLearn {
					return slices.DeleteFunc(s.lessons(tpl, map[int32]int32{id: known}), func(v skillLearn) bool { return v.ID != id || v.Level != rank })
				}
				list := find(rank - 1)
				if !legal {
					if len(list) != 0 {
						t.Fatal("wrong class", class, id)
					}
					continue
				}
				if len(list) != 1 || list[0].Cost != prices[idx] || list[0].Required != tpl.level || len(find(rank)) != 0 || rank > 1 && len(find(rank-2)) != 0 {
					t.Fatal("lesson", class, id, rank)
				}
				tpl.level--
				if len(find(rank-1)) != 0 {
					t.Fatal("early", class, id, rank)
				}
				if rank == 1 {
					v := list[0]
					v.Books = nil
					bad := tpl
					bad.training = []skillLearn{v}
					if len(s.lessons(bad, nil)) != 0 {
						t.Fatal("missing spellbook", id)
					}
					if class == 15 {
						checkOffense(t, &s, list[0].Def)
					}
				}
				total++
			}
		}
	}
	if total != 81 {
		t.Fatal(total)
	}
}

func checkFirstCombat(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	for _, tc := range []struct {
		class, id, count int32
		prices           [5]int32
	}{
		{1, 255, 15, [5]int32{1200, 2100, 4000, 6100, 10000}},
		{45, 255, 15, [5]int32{1100, 1800, 3600, 5600, 8600}},
		{19, 15, 15, [5]int32{1400, 2900, 5000, 8300, 13000}},
		{22, 15, 15, [5]int32{950, 1700, 3100, 5100, 8600}},
		{32, 223, 12, [5]int32{0, 2900, 4400, 7400, 9000}},
		{35, 223, 12, [5]int32{0, 1700, 2900, 4800, 7400}},
		{1, 312, 5, [5]int32{3700, 6400, 12000, 18000, 31000}},
		{7, 312, 5, [5]int32{3400, 5900, 11000, 18000, 31000}},
		{22, 312, 5, [5]int32{2800, 5000, 9200, 15000, 26000}},
		{35, 312, 5, [5]int32{2800, 5000, 8500, 14000, 22000}},
		{45, 312, 5, [5]int32{3400, 5300, 11000, 17000, 17000}},
	} {
		tpl := p.classes[tc.class]
		seen := map[int32]bool{}
		for _, v := range s.lessons(tpl, nil) {
			if v.ID != tc.id {
				continue
			}
			i := v.Level - 1
			idx := i / 3
			if v.ID == 223 {
				idx++
			}
			if v.ID == 312 {
				idx = i
			}
			if i < 0 || i >= tc.count || seen[v.Level] || v.Required != 20+4*idx || v.Cost != tc.prices[idx] {
				t.Fatal(tc, v.Level)
			}
			seen[v.Level] = true
			one := template{class: tc.class, level: v.Required, training: []skillLearn{v}}
			offers := func(rank int32) int { return len(s.lessons(one, map[int32]int32{v.ID: rank})) }
			if offers(i) != 1 || offers(i+1) != 0 || i > 0 && offers(i-1) != 0 {
				t.Fatal("rank gate", tc, v.Level)
			}
			one.class = 4
			if offers(i) != 0 {
				t.Fatal("class gate", tc)
			}
			w := v.Def.Attack
			switch v.ID {
			case 255:
				if !slices.Equal(w.weapons, []string{"SWORD", "BLUNT"}) || !w.follow || !w.overHit || w.cool != 720 || w.hit != 1080 || w.reuse != 13000 || w.reach != 40 || w.escape != 400 || w.power != [15]int32{90, 97, 105, 123, 132, 143, 165, 177, 191, 219, 235, 251, 287, 306, 326}[i] || w.cost != [15]int32{22, 22, 22, 23, 24, 25, 27, 29, 30, 31, 31, 33, 35, 36, 37}[i] {
					t.Fatal("Power Smash", w)
				}
				if i == 14 {
					checkStrike(t, v.Def)
				}
			case 15:
				if w.hate <= 0 || w.dealsPhysicalDamage() || i == 0 && (w.hate != 132 || w.initial != 2 || w.cost != 8) {
					t.Fatal("Charm", w)
				}
			case 223:
				if !slices.Equal(w.weapons, []string{"SWORD", "DAGGER", "DUAL"}) || w.curse == nil || w.curse.value != [2]float64{39, 51}[i/6] || w.curse.group != "BLEEDING" {
					t.Fatal("Sting", w)
				}
			case 312:
				a := v.Def.stance
				if a.critical != [5]float64{35, 48, 64, 84, 109}[i] || a.cost != [5]int32{4, 5, 5, 6, 7}[i] {
					t.Fatal("Vicious Stance", a)
				}
			}
		}
		if len(seen) != int(tc.count) {
			t.Fatal(tc, len(seen))
		}
	}
}

func checkFirstMagic(t *testing.T, p gamePack) {
	checkMysticUpgrades(t, p)
	s := play{game: &Game{gamePack: p}}
	for class, prices := range map[int32][4]int32{
		11: {1400, 2800, 5300, 8800}, 26: {1600, 3100, 5800, 10000}, 39: {1600, 2900, 5500, 9300},
		15: {1600, 3400, 6600, 11000}, 29: {1600, 3200, 6200, 10000}, 42: {1600, 3200, 5800, 12000},
	} {
		id, book, reach, hit, reuse, elem := int32(1172), int32(1411), int32(150), int32(1500), int32(2500), int32(-1)
		if class == 15 || class == 29 || class == 42 {
			id, book, reach, hit, reuse, elem = 1031, 1386, 400, 2500, 4000, 4
		}
		seen := map[int32]bool{}
		for _, v := range s.lessons(p.classes[class], nil) {
			if v.ID != 1172 && v.ID != 1031 {
				continue
			}
			i, w := v.Level-1, v.Def.Attack
			if v.ID != id || i < 0 || i >= 8 || seen[i] || v.Required != 20+i/2*5 || v.Cost != prices[i/2] || i == 0 && (len(v.Books) != 1 || v.Books[0].ID != book) {
				t.Fatal("lesson", class, v.ID, v.Level)
			}
			seen[i] = true
			if w.power != [8]int32{19, 21, 24, 25, 28, 30, 33, 36}[i] || w.initial != [8]int32{4, 4, 5, 5, 5, 6, 6, 6}[i] || w.cost != [8]int32{14, 16, 17, 18, 20, 21, 23, 24}[i] || w.reach != reach || w.escape != reach+500 || w.hit != hit || w.reuse != reuse || w.element != elem {
				t.Fatal(id, w)
			}
			if i == 0 {
				checkOffense(t, &s, v.Def)
			}
		}
		if len(seen) != 8 {
			t.Fatal(class, len(seen))
		}
	}
}

// Direct XML rows only. Inherited ranks are checked separately by the
// existing passive and dwarf-tree tests.
func checkCraftAndCombat(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	for _, tc := range []struct{ class, id, first, last, sp int32 }{
		{11, 285, 1, 8, 36600}, {26, 285, 1, 8, 41000}, {39, 285, 1, 8, 38600},
		{12, 285, 9, 27, 4326000}, {13, 285, 9, 27, 3302000}, {27, 285, 9, 27, 3855000}, {40, 285, 9, 27, 3837000},
		{3, 320, 1, 10, 4920000}, {46, 320, 1, 10, 4340000}, {55, 320, 1, 10, 6040000}, {57, 320, 1, 10, 5860000},
		{54, 302, 1, 2, 48000}, {55, 302, 3, 9, 4657000},
		{56, 248, 1, 1, 3700}, {57, 248, 2, 5, 1443000},
	} {
		seen := map[int32]bool{}
		var sp int32
		for _, v := range s.lessons(p.classes[tc.class], nil) {
			if v.ID != tc.id || v.Level < tc.first {
				continue
			}
			if seen[v.Level] || v.Level > tc.last || v.Cost <= 0 || len(v.Books) > 0 || !v.NPC || v.Auto {
				t.Fatal(tc, v.Level)
			}
			seen[v.Level] = true
			sp += v.Cost
			one := template{class: tc.class, level: v.Required, training: []skillLearn{v}}
			offers := func(rank int32) int { return len(s.lessons(one, map[int32]int32{v.ID: rank})) }
			if offers(v.Level-1) != 1 || offers(v.Level) != 0 || v.Level > 1 && offers(v.Level-2) != 0 {
				t.Fatal("rank", tc, v.Level)
			}
			one.level--
			if offers(v.Level-1) != 0 {
				t.Fatal("early", tc, v.Level)
			}
			w, i := v.Def.Attack, v.Level-1
			switch v.ID {
			case 285:
				if len(v.Def.passive) != 1 || v.Def.passive[0].value != [27]float64{22, 24, 28, 29, 31, 32, 38, 39, 41, 42, 48, 49, 50, 52, 53, 59, 61, 62, 64, 66, 72, 73, 75, 76, 78, 79, 81}[i] {
					t.Fatal("manaCharge", tc, v.Level)
				}
			case 320:
				if w == nil || w.cpPercent != [10]int32{7, 10, 12, 15, 17, 20, 22, 25, 27, 30}[i] || w.dealsPhysicalDamage() || w.reuse != 120000 || !slices.Equal(w.weapons, []string{"POLE"}) {
					t.Fatal("Wrath", tc, v.Level)
				}
			case 302:
				if w == nil || w.cost != [9]int32{73, 93, 113, 131, 150, 172, 183, 194, 204}[i] || w.area != 200 || !w.follow || w.reuse != 10000 {
					t.Fatal("Spoil Festival", tc, v.Level)
				}
			case 248:
				if v.Required != [5]int32{20, 40, 52, 60, 70}[i] || v.Def.Mode != "P" {
					t.Fatal("Crystallize", tc, v.Level)
				}
			}
		}
		if len(seen) != int(tc.last-tc.first+1) || sp != tc.sp {
			t.Fatal(tc, seen, sp)
		}
	}
}
