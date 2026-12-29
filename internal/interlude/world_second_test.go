package interlude

import (
	"fmt"
	pr "l2solo/internal/interlude/profession"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// Minimal synthetic trial scripts exercise the real session, journal,
// event interpreter and promotion transaction without private pack files.
func testSecondHunt(t *testing.T, g *Game, start int64) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sql := func(q string) { t.Helper(); _, err := g.db.ExecContext(ctx, q); must(err) }
	setup, err := os.ReadFile("../../scripts/world_one_second_paths.sql")
	must(err)
	sql(string(setup))
	sql(`UPDATE bot_profile SET settings='{"BotPopulation.enabled":"true","BotPopulation.maxPlayingPopulation":"4"}' WHERE server_id=1;
 INSERT INTO interlude_items(character_id,item_id,quantity) SELECT actor,i,1 FROM world_one_starters CROSS JOIN unnest(ARRAY[6101,6102,6103]) AS i WHERE slot=4;`)
	for i, grade := range []string{"D", "C", "B"} {
		g.defs[6101+int32(i)] = itemDef{slot: 6, grade: grade, stats: map[string]int32{"pDef": 30 + int32(i)*10}}
	}
	home := point{-71354, 258267, -3104}
	g.npcs = cells{}
	g.mobiles = nil
	g.teachers = map[int32][]int32{}
	g.defs[8870] = itemDef{slot: -1, stackable: true}
	exp := &experienceData{Max: 41, ToLevel: make([]int64, 42)}
	copy(exp.ToLevel, g.experience.ToLevel)
	g.experience = exp
	c := g.classes[11]
	c.curve = exp
	c.pAtk = 50
	c.pSpeed = 450
	for i := 21; i <= 41; i++ {
		c.gains[i] = levelGain{Level: i, HP: 100, MP: 200}
		exp.ToLevel[i] = start + int64(i-20)*100
	}
	g.classes[11] = c
	c.class = 12
	g.classes[12] = c
	seq := int32(910000)
	spawn := func(id, lv int32, at point) *npc {
		seq++
		n := &npc{id: seq, point: at, data: &npcData{ID: id, Type: "Trainer", pages: map[int]string{0: "<html></html>"}}, hp: 1, maxHP: 1, respawn: time.Hour}
		if lv > 0 {
			n.data.Type = "Monster"
			n.data.Level = lv
			n.data.Stats.Defence.Physical = 50
			n.data.Stats.Defence.Magic = 50
			g.mobiles = append(g.mobiles, n)
		}
		g.npcs[cellID(at)] = append(g.npcs[cellID(at)], n)
		return n
	}
	for i := int32(0); i < 4; i++ {
		at := home
		at.x += i * 1100
		n := spawn(20200+i, 20+i*5, at)
		n.data.Reward.XP = 500
	}
	pack := &careerPack{rules: map[int]*pr.Rules{}, scripts: map[int]string{}, pages: map[string]map[string]string{}, dir: t.TempDir()}
	g.careers = pack
	r := pr.Routes(11)[0]
	link := func(cmd string) string { return "<a action=\"bypass Script " + cmd + "\">go</a>" }
	for i, id := range r.Quests {
		mark := r.Proofs()[i]
		g.defs[int32(mark)] = itemDef{category: 3, slot: -1, stackable: true, noSale: true}
		script := fmt.Sprintf("Q%05d_Test", id)
		npcID, mob := 31001+i, 21001+i
		spawn(int32(npcID), 0, home)
		spawn(int32(mob), 35, home)
		path := filepath.Join(pack.dir, strconv.Itoa(id))
		must(os.Mkdir(path, 0700))
		page := fmt.Sprintf("%d-01.htm", npcID)
		html := link(script + " begin")
		pack.pages[script] = map[string]string{page: html}
		must(os.WriteFile(filepath.Join(path, page), []byte(html), 0600))
		rules, err := pr.ReadRules([]byte(fmt.Sprintf(`{"Script":"%s","AddStartNpc":[%d],"AddTalkId":[%d],"AddKillId":[%d],"Events":{
 "onTalk":{"Op":"block","Args":[{"Op":"if","Args":[{"Op":"call:st.isCond","Args":[{"Op":"n:2"}]},{"Op":"block","Args":[{"Op":"call:giveItems","Args":[{"Op":"var:player"},{"Op":"n:%d"},{"Op":"n:1"}]},{"Op":"call:st.exitQuest"}]},{"Op":"return","Args":[{"Op":"s:%s"}]}]}]},
 "onEvent":{"Op":"block","Args":[{"Op":"call:st.startQuest"}]},
 "onKill":{"Op":"block","Args":[{"Op":"call:st.setCond","Args":[{"Op":"n:2"}]}]}
 }}`, script, npcID, npcID, mob, mark, page)))
		must(err)
		pack.rules[id] = &rules
		pack.scripts[id] = script
	}
	spawn(30115, 0, home)
	pack.pages[r.Script()] = map[string]string{r.Entry(): link(r.Script() + " 30115-03.htm"), "30115-03.htm": link(r.Script() + " 12"), r.Response(40, map[int]int{2674: 1, 2734: 1, 2840: 1}): "done"}
	conn, err := g.db.Conn(ctx)
	must(err)
	defer func() { _ = conn.Close() }()
	w := worldTrio{g: g, conn: conn}
	must(w.refresh(ctx))
	defer func() { must(w.close()) }()
	if len(w.members) != 4 || !w.campus.populationSecond {
		t.Fatal("admission", len(w.members))
	}
	s := w.members[3]
	var party *huntingParty
	for _, p := range w.parties {
		if p.members[0] == s {
			party = p
		}
	}
	if party == nil || s.base().level != 20 || s.career == nil {
		t.Fatal("initial class")
	}
	equipped := func(s *play) int32 {
		for _, v := range s.bag() {
			if v.EquippedSlot == 6 {
				return v.ItemID
			}
		}
		return 0
	}
	now := time.Now()
	sawD, restarted := false, false
	for i := 0; i < 500; i++ {
		now = now.Add(time.Second)
		must(party.pulse(now))
		if s.base().level < 40 {
			if equipped(s) != 6101 {
				t.Fatal("early gear", equipped(s))
			}
			sawD = true
		}
		if !restarted && s.journal[214] == -1 {
			if s.selected.ClassID != 11 || s.count(2674) != 1 || s.count(8870) != 0 {
				t.Fatal("premature transfer")
			}
			must(w.close())
			must(w.refresh(ctx))
			s = w.members[3]
			for _, p := range w.parties {
				if p.members[0] == s {
					party = p
				}
			}
			if party.members[0] != s || s.journal[214] != -1 || s.count(2674) != 1 {
				t.Fatal("lost trial")
			}
			restarted = true
		}
		if s.selected.ClassID == 12 && equipped(s) == 6102 {
			break
		}
	}
	if !sawD || !restarted || s.selected.ClassID != 12 || s.count(8870) != 15 || equipped(s) != 6102 {
		t.Fatal("second transfer", s.selected.ClassID, s.base().level, s.selected.Xp, equipped(s), s.journal[214], s.journal[217], s.journal[228], s.page, position(s.selected), party.home, s.target)
	}
	must(w.refresh(ctx))
	must(w.close())
	must(w.refresh(ctx))
	if len(w.members) != 4 {
		t.Fatal("re-entry")
	}
	s = w.members[3]
	for i, id := range r.Quests {
		if s.journal[id] != -1 || s.count(int32(r.Proofs()[i])) != 0 {
			t.Fatal("proof", id, s.journal[id])
		}
	}
	if s.selected.ClassID != 12 || s.base().level != 40 || s.count(8870) != 15 || equipped(s) != 6102 {
		t.Fatal("lost promotion")
	}
	t.Log("level 40, class 12, three proofs consumed, D to C gear persisted")
}
