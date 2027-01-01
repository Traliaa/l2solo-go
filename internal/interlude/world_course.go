package interlude

import (
	"fmt"
	"strings"
	"time"

	q402 "l2solo/internal/interlude/quest402"
	q404 "l2solo/internal/interlude/quest404"
)

// A plan contains only inputs to ordinary player commands. Quest state,
// rolls, item consumption, skill ranks and transfers stay server-owned.
type courseStep struct {
	shadowEntry int32
	shadowField *point
	holyBook    bool
	crystal     int32
	use, unused int32
	key         bool
	buy         offer
	restock     *supplyRun
	sale        *lootSale
	list        int32
	choice      string
	trial       int
	npc         int32
	commands    []string
	mobs        []int32
	lesson      skillLearn
}

func dialog(id int32, commands ...string) courseStep { return courseStep{npc: id, commands: commands} }

func (m *courseMap) firstMysticChange(s *play, class int32) courseStep {
	if s.game.levian == nil || s.game.classes[class].class != class {
		return courseStep{}
	}
	page, success := 2, 20
	switch class {
	case 11:
	case 15:
		if !s.game.report.ClericQuest {
			return courseStep{}
		}
		page, success = 5, 24
	default:
		return courseStep{}
	}
	last := fmt.Sprintf("%s %d", levianScript, class)
	var best courseStep
	var distance float64
	var local bool
	from := position(s.selected)
	// Match the exact instance that the ordinary course lookup would visit.
	// Older packs may only have Levian's human menu.
	for _, id := range mageMasters {
		n := m.find(s, courseStep{npc: id}, time.Time{})
		if n == nil {
			continue
		}
		menu := s.game.humanMenu(n)
		next := fmt.Sprintf("%s %d-%02d.htm", levianScript, id, page)
		if menu[success] == "" || !hasBypass(menu[0], levianScript) || !hasBypass(menu[1], next) || !hasBypass(menu[page], last) {
			continue
		}
		to := n.location()
		d := distance3(from, to)
		near := d <= 250 && s.visible[n.id] == n && s.game.geo != nil && s.game.geo.canSeeTarget(from, to)
		if best.npc == 0 || near && !local || near == local && d < distance {
			best, distance, local = dialog(id, levianScript, next, last), d, near
		}
	}
	return best
}

func (s *play) careerStep(m *courseMap) courseStep {
	if !s.worldBot || s.game.server.ID != 1 || !s.ownsCharacter() {
		return courseStep{}
	}
	return s.careerObjective(m, s.base().level)
}

func (s *play) careerObjective(m *courseMap, level int32) courseStep {
	if level < 19 {
		return courseStep{}
	}
	class := s.selected.ClassID
	expanded := m.racial && (s.qaPilot || strings.HasPrefix(s.user, "w1_starter_"))
	normal := m.normalPaths && !s.qaPilot && strings.HasPrefix(s.user, "w1_starter_")
	if !normal && expanded && m.noble && s.game.dwarves != nil && s.game.dwarves.destiny {
		if s.activeSlot != 0 || class == 118 || m.arena && class >= 88 || (class == 5 || class == 57) && s.journal[247] != -1 && (level == 75 || s.journal[234] != 0) {
			return s.destinyStep(m, level)
		}
	}
	var first int32
	if normal {
		first, _ = s.normalProfession(m)
		current, loaded := s.game.classes[class]
		if !expanded || !loaded || current.class != class || first == 0 || s.game.classes[first].class != first {
			return courseStep{}
		}
		if class == first {
			if level >= 35 && m.populationSecond {
				return s.secondStep(m, class, level)
			}
			return courseStep{}
		}
		if class != m.starterFor(first) {
			return courseStep{}
		}
		if step, handled := s.normalFirstStart(first); handled {
			if step.npc == 0 {
				return s.normalFirstTransfer(m, first, level)
			}
			return step
		}
	}
	if !normal && level >= 35 && (expanded && m.populationSecond || m.trioSecond && strings.HasPrefix(s.user, "world1_trio_")) {
		if level >= 76 && (expanded && m.populationThird || m.trioThird && strings.HasPrefix(s.user, "world1_trio_")) && secondParent(class) != 0 && class < 88 {
			return s.sagaStep(m)
		}
		if _, ok := secondChoices[class]; ok {
			return s.secondStep(m, class, level)
		}
	}
	alt := normal && (first == 15 || first == 22 || first == 35) || !normal && expanded && m.populationSecond && s.alternate(class)
	if expanded && class != 0 && class != 10 {
		step := s.racialStep(class, level, alt)
		if class == 18 && step.npc == firstPaths[18].master {
			if alt {
				return m.firstFighterChange(s.game, 22)
			}
			return m.firstFighterChange(s.game, 19)
		}
		return step
	}
	switch {
	case (expanded || m.knight && s.user == "world1_trio_1") && class == 0 && s.knight != nil && s.game.report.KnightQuest:
		if s.knight.saved.Count(q402.Proof) > 0 {
			if level >= 20 {
				return m.firstFighterChange(s.game, 4)
			}
			break
		}
		id, pages, mobs := s.knight.saved.Objective()
		if len(mobs) > 0 {
			return courseStep{mobs: mobs}
		}
		step := dialog(id, "Script")
		if id == 30332 {
			step.choice = knightScript + "talk"
		}
		for _, page := range pages {
			step.commands = append(step.commands, fmt.Sprintf("%s%d-%02d.htm", knightScript, id, page))
		}
		return step
	case class == 10 && (expanded && !alt || s.user == "world1_trio_2") && s.game.report.WizardQuest && s.journal[405] == 0:
		if s.count(q404.Proof) > 0 {
			if level >= 20 {
				return m.firstMysticChange(s, 11)
			}
			break
		}
		kind, id := q404.Objective(s.journal[404])
		switch kind {
		case q404.Kill:
			return courseStep{mobs: []int32{id}}
		case q404.Talk:
			return dialog(id, "Script")
		case q404.Confirm:
			if id == 30391 {
				return dialog(id, "Script", wizardScript+"30391-08.htm")
			}
			return dialog(id, "Script", wizardScript+"30410-02.htm", wizardScript+"30410-03.htm")
		}
	case class == 10 && (alt || s.user == "world1_trio_3") && s.game.report.ClericQuest && s.journal[404] == 0:
		if s.count(markOfFate) > 0 {
			if level >= 20 {
				return m.firstMysticChange(s, 15)
			}
			break
		}
		switch s.journal[405] {
		case 0:
			return dialog(30022, "Script", clericAccept)
		case 1:
			switch {
			case s.count(firstLetter+simplonBooks) < 3:
				return dialog(30253, "Script")
			case s.count(firstLetter+vivyanBook) == 0:
				return dialog(30030, "Script")
			case s.count(firstLetter+motherNecklace) > 0 && s.count(firstLetter+motherPendant) == 0:
				return courseStep{mobs: []int32{20026, 20029}}
			default:
				return dialog(30333, "Script")
			}
		case 2, 6:
			return dialog(30022, "Script")
		case 3, 5:
			return dialog(30408, "Script")
		case 4:
			return dialog(30017, "Script")
		}
	}
	return courseStep{}
}

// This only ranks an offer already filtered by available(). It never
// authorizes crystallization of any inventory item.
func (s *play) ordinaryCrystalLesson(v skillLearn) bool {
	if v.ID != 248 || !v.NPC || v.Auto || len(v.Books) != 0 || s.qaPilot || !s.worldBot || s.localMapBot || s.game.server.ID != 1 || s.activeSlot != 0 || !s.ownsCharacter() || !strings.HasPrefix(s.user, "w1_starter_") {
		return false
	}
	switch v.Level {
	case 1:
		return (s.selected.ClassID == 56 || s.selected.ClassID == 57) && v.Required == 20 && v.Cost == 3700
	case 2:
		return s.selected.ClassID == 57 && v.Required == 40 && v.Cost == 43000
	}
	return false
}

func (s *play) nextLesson() skillLearn {
	var best skillLearn
	priority := 100
	if s.selected.Sp <= 0 || len(s.game.teachers) == 0 {
		return best
	}
	growth := s.bartzGrowthEnabled()
	for _, v := range s.available() {
		if !v.NPC || v.Auto || v.Cost <= 0 || v.Cost > s.selected.Sp || v.Def.disabled || v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level {
			continue
		}
		score := 0
		arena := s.activeSlot == 0 && s.journal[247] == -1 && s.selected.ClassID >= 88
		if arena && v.Def.BlockedOlympiad == "true" {
			continue
		}
		if s.qaPilot && !s.qaLessonFits(v) {
			continue
		}
		switch v.ID {
		case 248:
			eligible := s.qaArtisan() && v.Level == 1 || s.qaWarsmith() && (v.Level == 1 || v.Level == 2)
			if (!eligible && !s.ordinaryCrystalLesson(v)) || v.Def.Mode != "P" {
				continue
			}
			score = 0
		case 172, 254, 42:
			score = 1
		case 1011, 1015, 1218:
			score = 1
		case 1016:
			score = 2
		case 1177, 3, 16, 29, 56:
			score = 3
		case 1040, 1010, 1068:
			score = 4
		case 70, 1090, 1147, 141, 142, 244, 249, 250:
			score = 5
		default:
			if growth && !arena && s.bartzGrowthLesson(v) {
				score = 6
				break
			}
			if s.qaPilot && (qaStarterLesson(s.selected.ClassID, v.ID) || qaFirstLesson(s.selected.ClassID, v.ID)) {
				score = 6
				if v.ID == 262 && v.Level == 1 {
					score = 0
				} else if qaStrikeForClass(s.selected.ClassID, v.ID) {
					score = 3
				}
				break
			}
			if !arena || v.Def.Attack == nil || v.Def.Attack.hit <= 0 {
				continue
			}
			score = 3
		}
		if arena && v.Def.Attack != nil && v.Def.Attack.hit > 0 {
			score = 0
		}
		if s.user == "world1_trio_2" && v.ID == 1177 {
			score = 0
		}
		if score > priority || score == priority && (v.Cost > best.Cost || v.Cost == best.Cost && v.ID >= best.ID) {
			continue
		}
		ready := true
		for _, b := range v.Books {
			if b.Count <= 0 || s.count(b.ID) < b.Count {
				ready = false
				break
			}
		}
		if ready {
			best, priority = v, score
		}
	}
	return best
}

// Re-open the menu on each visit. Never issue an unadvertised bypass.
// Shared menus may disappear when a competing quest is no longer available.
func (s *play) courseChoice(n *npc, step courseStep) bool {
	return n != nil && step.choice != "" && s.pageSource == n && hasBypass(s.page, step.choice)
}

func (s *play) visitCourse(n *npc, step courseStep, now time.Time) error {
	if n == nil || n.data == nil || n.monster() || s.visible[n.id] != n || s.game.geo == nil || !s.game.geo.canSeeTarget(position(s.selected), n.location()) || distance3(position(s.selected), n.location()) > 250 {
		return nil
	}
	if s.target != n.id {
		if err := s.action(packet{4}.ints(n.id, 0, 0, 0).bytes(0), now); err != nil {
			return err
		}
	}
	if s.target != n.id {
		return nil
	}
	s.trainer = 0
	if err := s.talk(n, 0); err != nil {
		return err
	}
	for index, cmd := range step.commands {

		if step.trial >= 234 && destinyQuest(int32(step.trial)) && cmd != "Script" && !hasBypass(s.page, cmd) {
			for _, mid := range destinyLinks(s.page, cmd, s.game.dwarves.pages[int32(step.trial)]) {
				if s.pageSource != n || !hasBypass(s.page, mid) {
					return nil
				}
				if err := s.process(s.ctx, packet{0x21}.text(mid)); err != nil {
					return err
				}
			}
		}
		if s.pageSource != n || !hasBypass(s.page, cmd) {
			if s.qaPilot {
				missing := qaMissing(n.data.ID, index, cmd)
				s.qaMiss = &missing
			}
			return nil
		}
		if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
			return err
		}
		if cmd == "Script" && s.courseChoice(n, step) {
			if err := s.process(s.ctx, packet{0x21}.text(step.choice)); err != nil {
				return err
			}
		}
		if s.page == beziqueMenu && cmd == "Script" {
			if err := s.process(s.ctx, packet{0x21}.text("Script")); err != nil {
				return err
			}
		}
	}
	if step.shadowEntry != 0 {
		return s.finishShadow(n, step, now)
	}
	if step.key && s.shop == 3000400 && s.merchant == n.id && !s.selling && s.count(1661) == 0 {
		return s.process(s.ctx, packet{0x1f}.ints(3000400, 1, 1661, 1))
	}
	if step.sale != nil {
		return step.sale.execute(s, n)
	}
	if step.restock != nil {
		return s.buyStock(n, step)
	}
	if step.buy.id != 0 && s.merchant == n.id && !s.selling && s.shop == step.list && s.count(step.buy.id) == 0 {
		for _, v := range s.offers(n) {
			if v.id == step.buy.id && v.price == step.buy.price && s.canBuySupply(v) {
				return s.process(s.ctx, packet{0x1f}.ints(step.list, 1, v.id, 1))
			}
		}
	}
	if v := step.lesson; v.ID != 0 && s.trainer == n.id {
		if s.qaPilot || s.bartzGrowthEnabled() {
			if current := s.nextLesson(); current.ID != v.ID || current.Level != v.Level {
				return nil
			}
		}
		return s.process(s.ctx, packet{0x6c}.ints(v.ID, v.Level, 0))
	}
	return nil
}
