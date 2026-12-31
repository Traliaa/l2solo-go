package interlude

import (
	"fmt"
	pr "l2solo/internal/interlude/profession"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

func secondFighterStep(r pr.Second) fighterStep {
	step := fighterStep{parent: int32(r.Parent), class: int32(r.Class), level: 40, coupon: 8870}
	for _, proof := range r.Proofs() {
		step.proofs = append(step.proofs, int32(proof))
	}
	return step
}

func (s *play) careerMenu(n *npc, html string) string {
	c := s.game.careers
	clear(s.career.dialogs)
	var links string
	add := func(script string) {
		cmd := "Script " + script
		if !hasBypass(html, cmd) {
			links += fmt.Sprintf(`<br><a action="bypass -h %s">%s</a>`, cmd, strings.ReplaceAll(script, "_", " "))
		}
	}
	for _, id := range s.careerQuests() {
		if s.journal[id] < 0 {
			continue
		}
		if q := c.rules[id]; q != nil {
			if s.journal[id] == 0 && !slices.Contains(q.AddStartNpc, int(n.data.ID)) || !slices.Contains(q.AddTalkId, int(n.data.ID)) {
				continue
			}
		} else {
			q := c.sagas[id]
			if s.journal[id] == 0 && int(n.data.ID) != q.NPC[0] || !slices.Contains(q.NPC[:], int(n.data.ID)) {
				continue
			}
		}
		add(c.scripts[id])
	}
	for _, r := range pr.Routes(int(s.selected.ClassID)) {
		if r.Master(int(n.data.ID)) {
			add(r.Script())
			break
		}
	}
	if links == "" {
		return html
	}
	if html == "" {
		return "<html><body>" + links + "</body></html>"
	}
	if i := strings.LastIndex(strings.ToLower(html), "</body>"); i >= 0 {
		return html[:i] + links + html[i:]
	}
	return html + links
}
func (s *play) careerDialog(cmd string) (bool, error) {
	rest, yes := strings.CutPrefix(cmd, "Script ")
	if !yes {
		return false, nil
	}
	script, arg, _ := strings.Cut(rest, " ")
	pack := s.game.careers
	pages := pack.pages[script]
	if pages == nil {
		return false, nil
	}
	refuse := func() (bool, error) { return true, s.send(packet{37}) }
	n := s.serviceNPC()
	if !s.ownsCharacter() || n == nil || s.pageSource != n || !hasBypass(s.page, cmd) {
		return refuse()
	}
	now := time.Now()
	for _, id := range s.careerQuests() {
		if pack.scripts[id] != script {
			continue
		}
		e := pr.Request{Action: arg, Kind: "onTalk"}
		if arg != "" {
			e.Kind = "onEvent"
		}
		if pack.rules[id] != nil {
			return true, s.careerTrial(id, n, e, now)
		}
		return true, s.careerSaga(id, n, pr.Event{NPC: int(n.data.ID), Action: arg, Now: now})
	}
	for _, r := range pr.Routes(int(s.selected.ClassID)) {
		if r.Script() != script || !r.Master(int(n.data.ID)) {
			continue
		}
		if script == "DarkElfChange2" && s.activeSlot > 0 {
			return true, s.showPage(n, s.game.stories["noquest"])
		}
		if arg == "" {
			return true, s.showPage(n, pages[r.Entry()])
		}
		if page := pages[arg]; page != "" {
			return true, s.showPage(n, page)
		}
		a, err := strconv.Atoi(arg)
		if err != nil || !r.Action(a) {
			continue
		}
		// Match ConsumeFighterProof: only unequipped marks are spendable.
		bag := make(map[int]int, 3)
		for _, proof := range r.Proofs() {
			bag[proof] = int(s.count(int32(proof)))
		}
		lvl := int(s.base().level)
		page := pages[r.Response(lvl, bag)]
		if page == "" {
			return refuse()
		}
		if _, ok := pr.Promotion(int(n.data.ID), r.Parent, a, lvl, bag); ok {
			if err := s.promoteFighter(secondFighterStep(r)); err != nil {
				return true, s.exchangeResult(err)
			}
			if script == "DarkElfChange2" {
				if err := s.send(packet{0x98}.ints(0).text("ItemSound.quest_fanfare_2").zero(24)); err != nil {
					return true, err
				}
			}
		}
		return true, s.showPage(n, page)
	}
	if name := pr.RevisitPage(int(n.data.ID), int(s.selected.ClassID), script, arg); name != "" {
		if script == "DarkElfChange2" && s.activeSlot > 0 {
			return true, s.showPage(n, s.game.stories["noquest"])
		}
		if page := pages[name]; page != "" {
			return true, s.showPage(n, page)
		}
	}
	return refuse()
}

func (s *play) careerTrial(id int, n *npc, e pr.Request, now time.Time) error {
	return s.applyCareerTrial(id, n, e, now, nil)
}

func (s *play) applyCareerTrial(id int, n *npc, e pr.Request, now time.Time, credit *trialKill) error {
	if credit != nil && (e.Kind != "onKill" || !delayedTrial(id) || credit.quest != id || credit.source != n || !credit.valid(s)) {
		return errRefused
	}
	c := s.career
	var slot *duelRegistration
	locked := id == 230
	unlock := func() {
		if locked {
			s.game.duels.mu.Unlock()
			locked = false
		}
	}
	if locked {
		reg := &s.game.duels
		reg.mu.Lock()
		defer unlock()
		reg.syncOwner(s)
		if e.Kind == "onDeath" && c.worlds[230]["deathListener"] != int(s.selected.ObjectID) {
			return nil
		}
	}
	q := s.game.careers.rules[id]
	p := s.progress(id)
	e.Class, e.Level, e.Player = int(s.selected.ClassID), int(s.base().level), int(s.selected.ObjectID)
	e.Roll = s.pathRoll
	if id == 229 && p.Stage == 9 && e.Kind == "onTalk" && n.data.ID == 30633 {
		s.pruneZeruel(now)
	}
	e.World = c.worlds[id]
	e.Weapon = int(s.dutyHand())
	e.Object, e.NPC = int(n.id), int(n.data.ID)
	e.ScriptValue = c.flags[n]
	if credit != nil {
		credit.bind(s, &e)
	}
	if id == 230 {
		slot = s.game.duels.bind(&e, p)
	}
	if credit == nil && slices.Contains(q.Summons, e.NPC) && e.Kind != "timer" && !s.careerOwns(n, id, now) {
		return nil
	}
	var r pr.Transition
	var d pr.Dialog
	var err error
	if e.Kind == "timer" {
		r, err = q.Timer(p, e)
		r.Page = ""
	} else {
		r, d, err = q.Interact(os.DirFS(filepath.Join(s.game.careers.dir, strconv.Itoa(id))), p, e, c.dialogs[id])
	}
	if err != nil {
		unlock()
		if e.Kind == "onEvent" || e.Kind == "onTalk" {
			return s.send(packet{37})
		}
		return err
	}
	changed := careerChanged(p, r, 0)
	if changed {
		err = s.persistCareerEvent(id, p, r, 0, credit, int32(e.Level))
	}
	if err != nil {
		return err
	}
	if id == 230 {
		s.game.duels.publish(s, slot, e.NPC, r)
	}
	s.careerEffects(id, n, r, now)
	if e.Kind == "onTalk" && p.Stage == r.Stage && r.Page != "" {
		s.restoreTrialEncounter(id, e.NPC, p, now)
	}
	if r.Stage >= 0 {
		c.worlds[id] = r.World
	}
	unlock()
	if changed {
		if err = s.notifyCareer(); err != nil {
			return err
		}
	}
	if e.Kind == "onTalk" || e.Kind == "onEvent" {
		c.dialogs[id] = d
		if r.Page != "" {
			return s.showPage(n, s.game.careers.pages[q.Script][r.Page])
		}
		s.page = ""
		return s.send(packet{37})
	}
	return nil
}

func (s *play) careerSaga(id int, n *npc, e pr.Event) error {
	c := s.career
	pack := s.game.careers
	q := pack.sagas[id]
	p := s.progress(id)
	t := c.saga
	t.Class, t.Base, t.Level = int(s.selected.ClassID), int(s.selected.ClassID), int(s.base().level)
	t.Subclass = s.activeSlot > 0
	if t.Subclass {
		t.Base = int(s.baseClass)
	}
	t.Stage, t.Bag, t.Kills = p.Stage, p.Bag, p.Vars["kills"]
	e.Owned = s.careerOwns(n, id, e.Now)
	if e.Kill >= 21646 && e.Kill <= 21651 && p.Bag[q.Item[3]] < 700 {
		e.Marks = 1 + s.pathRoll(4)
	}
	r, ok := q.Next(t, e)
	if !ok {
		if e.NPC != 0 {
			return s.send(packet{37})
		}
		return nil
	}
	page := pack.pages[pack.scripts[id]][r.Page+".htm"]
	if r.Page != "" && page == "" {
		return fmt.Errorf("missing saga %d page %s", id, r.Page)
	}
	promote := 0
	if r.Stage == -1 {
		promote = r.Class
	}
	v := pr.Transition{Progress: pr.Progress{Stage: r.Stage, Bag: r.Bag, Diamonds: p.Diamonds, Vars: map[string]int{"kills": r.Kills}}, XP: r.XP}
	if r.Kills == 0 {
		v.Vars = nil
	}
	if err := s.saveCareer(id, p, v, promote); err != nil {
		return err
	}
	c.saga = r.Trial
	pointAt := func(i int) point { return point{int32(q.X[i]), int32(q.Y[i]), int32(q.Z[i])} }
	if r.Enemy != t.Enemy {
		if r.Enemy.IsZero() {
			s.removeCareerNPC(n)
		} else {
			switch r.Stage {
			case 8:
				s.spawnCareer(id, q.Mob[0], pointAt(0), r.Enemy)
			case 15:
				s.spawnCareer(id, q.Mob[1], position(s.selected), r.Enemy)
			case 17:
				enemy := s.spawnCareer(id, q.Mob[2], pointAt(1), r.Enemy)
				ally := s.spawnCareer(id, q.NPC[4], pointAt(2), r.Ally)
				s.startFight(enemy, ally, e.Now.Add(500*time.Millisecond))
			}
		}
	}
	if e.Action == "4-3" {
		s.removeCareerNPC(n)
		s.page = ""
	}
	if r.Visual != 0 {
		visual := func(object int32, p point) packet {
			return packet{0x48}.ints(object, object, int32(r.Visual), 1, 6000, 1, p.x, p.y, p.z, 0, p.x, p.y, p.z)
		}
		if err := s.send(visual(s.selected.ObjectID, position(s.selected)), visual(n.id, n.location())); err != nil {
			return err
		}
	}
	if r.Stage < 0 {
		s.clearCareer(id)
	}
	if page != "" {
		return s.showPage(n, page)
	}
	return nil
}

func (s *play) careerHit(n *npc, now time.Time, hp int32, kill bool, pet int32) error {
	if !s.ownsSessionCharacter() || !kill && s.health <= 0 {
		return nil
	}
	kind := "onAttack"
	if kill {
		kind = "onKill"
	}
	for _, id := range s.careerQuests() {
		if s.journal[id] <= 0 || s.health <= 0 && !delayedTrial(id) {
			continue
		}
		if q := s.game.careers.rules[id]; q != nil {
			ids := q.AddAttackId
			if kill {
				ids = q.AddKillId
			}
			if !slices.Contains(ids, int(n.data.ID)) {
				continue
			}
			if kill && delayedTrial(id) {
				s.queueTrialKill(n, id, now, hp, pet, false)
				continue
			}
			e := pr.Request{Kind: kind, HP: float64(hp), MaxHP: float64(n.maxHP), Pet: pet > 0, Summon: int(pet)}
			if err := s.careerTrial(id, n, e, now); err != nil {
				return err
			}
		} else {
			e := pr.Event{Now: now}
			if kill {
				e.Kill = int(n.data.ID)
			} else {
				e.Hit = int(n.data.ID)
			}
			if err := s.careerSaga(id, n, e); err != nil {
				return err
			}
		}
	}
	if kill {
		delete(s.career.flags, n)
		s.removeCareerNPC(n)
	}
	return nil
}
