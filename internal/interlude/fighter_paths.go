// Adapted from CT0 0.1.27 Path of the Warrior and Path of the Rogue. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"strings"
	"time"

	"l2solo/internal/storage"
)

const (
	pathAbort   = "abort"
	pathKill    = "kill"
	beziqueMenu = `<html><body>Guard Bezique:<br><a action="bypass Script">Path of the Human Knight</a><br><a action="bypass Script Q00403_PathOfTheRogue start">Path of the Rogue</a></body></html>`
)

type pathEvent struct {
	npc  int32
	cmd  string
	roll int
}

// Warrior uses offsets 0..7 from 1138, Rogue 0..10 from 1180.
// hand records only a weapon belonging to this path.
type pathItems [25]int32
type fighterState struct {
	stage, hand, counter int32
	items                pathItems
}

func pathRange(q int32) (int32, int) {
	if ids := elvenItems[q]; ids != nil {
		return ids[0], len(ids)
	}
	if q == 401 {
		return 1138, 8
	}
	return 1180, 11
}

func (s fighterState) advance(q int32, e pathEvent, class, level int32) (fighterState, string) {
	if s.stage < 0 || s.stage > pathLimit(q) {
		return s, ""
	}
	if e.cmd == pathAbort && s.stage > 0 {
		return fighterState{}, ""
	}
	if q == 418 {
		return s.artisan(e, class, level)
	}
	if q == 416 || q == 417 {
		return s.northern(q, e, class, level)
	}
	if q == 414 || q == 415 {
		return s.orc(q, e, class, level)
	}
	if q == 412 || q == 413 {
		return s.darkMystic(q, e, class, level)
	}
	if q == 410 || q == 411 {
		return s.dark(q, e, class, level)
	}
	if q == 408 || q == 409 {
		return s.mage(q, e, class, level)
	}
	if q == 406 || q == 407 {
		return s.elven(q, e, class, level)
	}
	if s.stage == 0 {
		id, profession, script, wrong, already := int32(30010), int32(1), warriorScript, "02b", "03"
		if q == 403 {
			id, profession, script, wrong, already = 30379, 7, rogueScript, "02", "02a"
		}
		if e.npc != id {
			return s, ""
		}
		_, count := pathRange(q)
		switch e.cmd {
		case "Script":
			return s, "01"
		case script + fmt.Sprintf("%d-05.htm", id):
			switch {
			case class == profession:
				return s, already
			case class != 0:
				return s, wrong
			case level < 19:
				return s, "02"
			case s.items[count-1] > 0:
				return s, "04"
			default:
				return s, "05"
			}
		case script + fmt.Sprintf("%d-06.htm", id):
			if class == 0 && level >= 19 && s.items == (pathItems{}) {
				s.stage = 1
				s.items[0] = 1
				return s, "06"
			}
		}
		return s, ""
	}
	if class != 0 {
		return s, ""
	}
	if e.cmd == pathKill {
		return s.kill(q, e), ""
	}
	if q == 401 {
		return s.warrior(e)
	}
	return s.rogue(e)
}

func (s fighterState) warrior(e pathEvent) (fighterState, string) {
	i := &s.items
	switch e.npc {
	case 30010:
		if e.cmd == "Script" {
			switch s.stage {
			case 1:
				return s, "07"
			case 2, 3:
				return s, "08"
			case 4:
				return s, "09"
			case 5:
				return s, "12"
			case 6:
				if i[4] == 1 && i[6] == 20 && i[7] == 0 {
					s = fighterState{}
					s.items[7] = 1
					return s, "13"
				}
			}
		} else if s.stage == 4 && i[3] == 1 && i[5] == 1 {
			switch e.cmd {
			case warriorScript + "30010-10.htm":
				return s, "10"
			case warriorScript + "30010-11.htm":
				s.stage = 5
				i[3], i[5], i[4] = 0, 0, 1
				return s, "11"
			}
		}
	case 30253:
		if e.cmd == warriorScript+"30253-02.htm" && s.stage == 1 && i[0] == 1 {
			s.stage = 2
			i[0], i[1] = 0, 1
			return s, "02"
		}
		if e.cmd == "Script" {
			switch s.stage {
			case 1:
				return s, "01"
			case 2:
				if i[2] == 0 {
					return s, "03"
				}
				return s, "03b"
			case 3:
				if i[1] == 1 && i[2] == 10 {
					s.stage = 4
					i[1], i[2], i[3], i[5] = 0, 0, 1, 1
					return s, "04"
				}
			case 4:
				return s, "05"
			}
		}
	}
	return s, ""
}

func (s fighterState) rogue(e pathEvent) (fighterState, string) {
	i := &s.items
	switch e.npc {
	case 30379:
		if e.cmd != "Script" {
			return s, ""
		}
		switch s.stage {
		case 1:
			return s, "07"
		case 2, 3:
			return s, "10"
		case 4:
			if i[4] == 1 {
				s.stage = 5
				i[4], i[5] = 0, 1
				return s, "08"
			}
		case 5:
			return s, "11"
		case 6:
			if i[0] == 1 && i[1] == 1 && i[2] == 1 && i[5] == 1 && i[6] == 1 && i[7] == 1 && i[8] == 1 && i[9] == 1 && i[10] == 0 {
				s = fighterState{}
				s.items[10] = 1
				return s, "09"
			}
		}
	case 30425:
		if s.stage == 1 && i[0] == 1 {
			switch e.cmd {
			case "Script":
				return s, "01"
			case rogueScript + "30425-02.htm":
				return s, "02"
			case rogueScript + "30425-03.htm":
				return s, "03"
			case rogueScript + "30425-04.htm":
				return s, "04"
			case rogueScript + "30425-05.htm":
				s.stage = 2
				i[1], i[2] = 1, 1
				return s, "05"
			}
		} else if e.cmd == "Script" {
			switch s.stage {
			case 2:
				return s, "06"
			case 3:
				if i[3] == 10 {
					s.stage = 4
					i[3], i[4] = 0, 1
					return s, "07"
				}
			case 4, 5, 6:
				return s, "08"
			}
		}
	}
	return s, ""
}

// Number of successful outcomes out of ten. The four stolen objects use
// a separate draw with replacement, including misses on already owned items.
func (s fighterState) chance(q, id int32) int {
	if q == 406 || q == 407 {
		return s.elvenChance(q, id)
	}
	if q == 401 {
		if s.stage == 2 && s.items[1] == 1 && (id == 20035 || id == 20042) {
			return 4
		}
		if s.stage == 5 && s.hand == 1142 && s.items[4] == 1 && (id == 20038 || id == 20043) {
			return 10
		}
		return 0
	}
	netiWeapon := s.hand == 1181 && s.items[1] == 1 || s.hand == 1182 && s.items[2] == 1
	if !netiWeapon {
		return 0
	}
	if s.stage == 5 && id == 27038 && s.items[5] == 1 {
		return 10
	}
	if s.stage == 2 {
		switch id {
		case 20035, 20045, 20051:
			return 2
		case 20042:
			return 3
		case 20054, 20060:
			return 8
		}
	}
	return 0
}
func (s fighterState) kill(q int32, e pathEvent) fighterState {
	if e.roll < 0 || e.roll >= s.chance(q, e.npc) {
		return s
	}
	if q == 403 && s.stage == 5 {
		if e.roll >= 4 {
			return s
		}
		s.items[6+e.roll] = 1
		if s.items[6] == 1 && s.items[7] == 1 && s.items[8] == 1 && s.items[9] == 1 {
			s.stage = 6
		}
		return s
	}
	idx, limit := 2, int32(10)
	if q == 403 {
		idx = 3
	} else if s.stage == 5 {
		idx, limit = 6, 20
	}
	if s.items[idx] < limit {
		s.items[idx]++
		if s.items[idx] == limit {
			s.stage++
		}
	}
	return s
}

func (c characterKey) applyFighterPath(ctx context.Context, db *sql.DB, q int32, before fighterState, e pathEvent, minXP int64) (bool, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	first, count := pathRange(q)
	var saved fighterState
	var class, sp int32
	var xp int64
	if err = c.lockPath(ctx, tx, q, first, &saved.stage, saved.items[:count], &class, &xp, &sp, &saved.hand, &saved.counter); err != nil {
		return false, err
	}
	if saved != before {
		return false, nil
	}
	var level int32
	if xp >= minXP {
		level = 19
	}
	after, _ := saved.advance(q, e, class, level)
	if saved == after {
		return false, nil
	}
	if saved.counter != after.counter {
		if _, err = tx.ExecContext(ctx, "UPDATE interlude_quests SET path_counter=$3 WHERE character_id=$1 AND quest_id=$2", c.id, q, after.counter); err != nil {
			return false, err
		}
	}
	if saved.hand != 0 && after.hand == 0 {
		queries := storage.New(tx)
		slots := []int32{7}
		if saved.hand == 1181 {
			slots = append(slots, 8)
		}
		for _, slot := range slots {
			n, err := queries.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: c.owner, CharacterID: c.id, EquippedSlot: slot})
			if err != nil {
				return false, err
			}
			if slot == 7 && n != 1 {
				return false, errRefused
			}
		}
	}
	xp, sp = 0, 0
	if after.items[count-1] > saved.items[count-1] {
		xp, sp = 3200, 1500
		switch q {
		case 416:
			sp = 2600
			if saved.stage == 21 {
				sp = 3250
			}
		case 418:
			sp = 3490
			if e.cmd == artisanScript+"30317-10.htm" {
				sp = 6980
			}
		case 417:
			sp = 7080
		case 414:
			sp = 2360
		case 415:
			if saved.stage == 20 {
				sp = 4230
			}
		case 412:
			sp = 1650
		case 413:
			sp = 3120
		case 411:
			sp = 3930
		case 408:
			sp = 1890
		case 409:
			sp = 1130
		case 406:
			sp = 2280
		case 407:
			sp = 1000
		}
	}
	return c.commitPath(ctx, tx, q, first, before.stage, after.stage, before.items[:count], after.items[:count], xp, sp)
}

func (s *play) pathState(q int32) fighterState {
	state := fighterState{stage: s.journal[q]}
	if q == 416 || q == 417 {
		state.counter = s.pathCounters[q-416]
	}
	first, count := pathRange(q)
	for _, v := range s.bag() {
		idx := questItemIndex(q, first, v.ItemID)
		if idx < 0 || int(idx) >= count {
			continue
		}
		state.items[idx] = v.Quantity
		if v.EquippedSlot == 7 {
			state.hand = v.ItemID
		}
	}
	return state
}

// A batched monster death can settle after the killer dies. CT0 checks
// the quest condition on kill, not the killer's remaining HP. enter creates
// a new participant even when the same character reconnects.
type knightPathCredit struct {
	killer            *participant
	quest, stage, mob int32
	due               time.Time
}

func (s *play) knightPathHit(mob int32) *knightPathCredit {
	if !s.inside || s.selected == nil || s.actor == nil {
		return nil
	}
	var q int32
	switch s.selected.ClassID {
	case 18:
		if s.game.pathPages != nil && s.journal[406] > 0 && s.pathState(406).elvenChance(406, mob) > 0 {
			q = 406
		}
	case 31:
		stage := s.journal[410]
		if s.game.report.DarkFighters && (stage == 1 && mob == 20049 || stage == 4 && (mob == 20038 || mob == 20043)) {
			q = 410
		}
	}
	if q == 0 {
		return nil
	}
	return &knightPathCredit{killer: s.actor, quest: q, stage: s.journal[q], mob: mob}
}

// Attackable.doDie schedules OnAttackableKill independently of loot.
// Queue only settled deaths. The session clock drives both players and bots.
func (s *play) queueKnightPath(c *knightPathCredit, now time.Time) {
	if c == nil || c.killer == nil || c.killer != s.actor || !c.due.IsZero() {
		return
	}
	c.due = now.Add(2500 * time.Millisecond)
	s.pathKills = append(s.pathKills, c)
}

func (s *play) nextKnightPath(now time.Time) (int32, pathEvent, bool) {
	for len(s.pathKills) > 0 && !now.Before(s.pathKills[0].due) {
		c := s.pathKills[0]
		s.pathKills[0] = nil
		s.pathKills = s.pathKills[1:]
		if e, ok := c.take(s); ok {
			return c.quest, e, true
		}
	}
	return 0, pathEvent{}, false
}

func (c *knightPathCredit) take(s *play) (pathEvent, bool) {
	if c == nil {
		return pathEvent{}, false
	}
	killer := c.killer
	c.killer = nil
	if killer == nil || !s.inside || killer != s.actor || killer.owner != s.user || s.selected == nil ||
		s.selected.OwnerName != s.user || s.selected.ObjectID != killer.id || s.journal[c.quest] != c.stage {
		return pathEvent{}, false
	}
	e := pathEvent{npc: c.mob, cmd: pathKill}
	switch c.quest {
	case 406:
		if s.selected.ClassID != 18 {
			return pathEvent{}, false
		}
		e.roll = s.pathRoll(10)
	case 410:
		if s.selected.ClassID != 31 {
			return pathEvent{}, false
		}
	default:
		return pathEvent{}, false
	}
	return e, true
}

func (s *play) fighterKill(id int32) error {
	draw := s.pathDraw
	if draw == nil {
		draw = rand.IntN
	}
	for _, q := range []int32{401, 403, 407} {
		if s.journal[q] <= 0 {
			continue
		}
		chance := s.pathState(q).chance(q, id)
		if chance == 0 {
			continue
		}
		roll := 0
		if chance < 10 {
			roll = draw(10)
		} else if q == 403 {
			roll = draw(4)
		}
		if err := s.fighterEvent(q, pathEvent{id, pathKill, roll}, nil); err != nil {
			return err
		}
	}
	return nil
}

func (s *play) fighterEvent(q int32, e pathEvent, n *npc) error {
	if !s.ownsCharacter() {
		return s.send(packet{37})
	}
	return s.applyPathEvent(q, e, n)
}

func (s *play) applyPathEvent(q int32, e pathEvent, n *npc) error {
	before := s.pathState(q)
	after, page := before.advance(q, e, s.selected.ClassID, s.base().level)
	if before != after {
		ctx, cancel := context.WithTimeout(s.questContext(s.ctx), 5*time.Second)
		defer cancel()
		key := characterKey{s.user, s.selected.ObjectID}
		ok, err := key.applyFighterPath(ctx, s.game.db, q, before, e, s.game.experience.ToLevel[19])
		if err != nil {
			return err
		}
		if !ok {
			return s.send(packet{37})
		}
		// Abort and immediate re-admission can reuse the same stage number.
		if (q == 406 || q == 410) && before.stage != after.stage {
			s.pathKills = nil
		}
		if q == 416 || q == 417 {
			s.pathCounters[q-416] = after.counter
			if e.cmd == pathKill && n != nil {
				if err = s.northernEffects(n, e, before, after); err != nil {
					return err
				}
			}
			// Hidden counters do not trigger inventory updates, quest sounds or a journal refresh.
			if before.stage == after.stage && before.items == after.items {
				if e.cmd == pathKill {
					return nil
				}
				if n == nil || page == "" {
					return s.send(packet{37})
				}
				return s.showPage(n, s.game.orcPages[q][fmt.Sprintf("%d-%s.htm", n.data.ID, page)])
			}
		}
		if q == 414 && e.cmd == pathKill && e.npc == 20320 && after.items[0] == 0 && n != nil {
			s.game.spawnKuruka(n.location(), time.Now())
			if err = s.syncNPCs(); err != nil {
				return err
			}
		}
		if before.hand != 0 && after.hand == 0 {
			if err = s.resetWeaponShots(); err != nil {
				return err
			}
		}
		if err = s.syncPathQuest(ctx, q, after.stage, after.stage == 0 && e.cmd != pathAbort, e.cmd == pathAbort, pathItemSound(q, e, before, after)); err != nil {
			return err
		}
	}
	if q == 409 && s.selected.ClassID == 25 && (after.stage == 2 && e.npc == 30424 && after.items[0] == 1 && e.cmd == spawnLizards || after.stage == 4 && e.cmd == spawnTamil && page == "06") {
		s.game.spawnOracle(after.stage)
		if err := s.syncNPCs(); err != nil {
			return err
		}
		if e.cmd == spawnLizards {
			s.page = ""
			return s.send(packet{37})
		}
	}
	if e.cmd == pathKill {
		return nil
	}
	if n == nil {
		return s.send(packet{37})
	}
	if page == "" {
		return s.showPage(n, s.game.stories["noquest"])
	}
	pages := s.game.pathPages
	if q >= 414 && q <= 418 {
		pages = s.game.orcPages[q]
	}
	if q == 412 || q == 413 {
		pages = s.game.darkMysticPages
	}
	return s.showPage(n, pages[fmt.Sprintf("%d-%s.htm", n.data.ID, page)])
}

func (s *play) monkContact(id int32) bool {
	stage := s.journal[415]
	switch id {
	case 30587:
		return true
	case 30501:
		return stage >= 9 && stage <= 13
	case 30590, 30591, 32056, 31979:
		return stage > 0
	}
	return false
}

func (s *play) fighterChoice(cmd, name string) (bool, error) {
	n := s.serviceNPC()
	if n == nil {
		return false, nil
	}
	id := n.data.ID
	var q int32
	switch {
	case name == warriorName && (id == 30010 || id == 30253 && s.journal[401] > 0):
		q = 401
	case name == rogueName && (id == 30379 || id == 30425 && s.journal[403] > 0):
		q = 403
	case name == elfScoutName && elvenNPC(id) == 407 && (id == 30328 || s.journal[407] > 0):
		q = 407
	case name == assassinName && darkNPC(id) == 411 && (id == 30416 || s.journal[411] > 0):
		q = 411
	case name == monkName && s.monkContact(id):
		q = 415
	case name == scavengerName && northernNPC(id) == 417 && (id == 30524 || s.journal[417] > 0):
		q = 417
	case name == elfKnightName && elvenNPC(id) == 406:
		q = 406
	case name == mageName && mageNPC(id) == 408 && (id == 30414 || s.journal[408] > 0):
		q = 408
	case name == oracleName && mageNPC(id) == 409 && (id == 30293 || s.journal[409] > 0):
		q = 409
	case name == darkWizardName && darkMysticNPC(id) == 412 && (id == 30421 || s.journal[412] > 0):
		q = 412
	case name == shillienName && darkMysticNPC(id) == 413 && (id == 30330 || s.journal[413] > 0):
		q = 413
	case name == shamanName && northernNPC(id) == 416 && (id == 30585 || s.journal[416] > 0):
		q = 416
	case name == palusName && darkNPC(id) == 410:
		q = 410
	case name == raiderName && (id == 30570 || id == 31978 && s.journal[414] > 0 || id == 30501 && (s.journal[414] == 3 || s.journal[414] == 4)):
		q = 414
	case name == artisanName && artisanTalk[id][s.journal[418]] != "":
		q = 418
	default:
		return false, nil
	}
	if !s.game.hasFighterPath(q) || n.id != s.target || n != s.pageSource || !s.ownsCharacter() || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	if q == 417 {
		return s.northernDialog(n, "Script")
	}
	return true, s.fighterEvent(q, pathEvent{npc: id, cmd: "Script"}, n)
}

func (s *play) fighterDialog(cmd string) (bool, error) {
	if name := scriptSelection(cmd, s.target); name != "" {
		return s.fighterChoice(cmd, name)
	}
	if cmd != "Script" {
		name, ok := strings.CutPrefix(cmd, "Script ")
		if !ok {
			return false, nil
		}
		script, _, _ := strings.Cut(name, " ")
		switch script {
		case artisanName, shamanName, scavengerName, raiderName, monkName, warriorName, rogueName, elfKnightName, elfScoutName, palusName, assassinName, darkWizardName, shillienName:
		default:
			return false, nil
		}
	}
	n := s.visible[s.target]
	if n == nil || n.data == nil {
		return false, nil
	}
	if s.game.report.OrcPaths && (cmd == "Script" || strings.HasPrefix(cmd, artisanScript) || strings.HasPrefix(cmd, shamanScript) || strings.HasPrefix(cmd, scavengerScript) || strings.HasPrefix(cmd, raiderScript) || strings.HasPrefix(cmd, monkScript)) && n.id == s.target && n == s.pageSource && s.ownsCharacter() && s.serviceNPC() == n && hasBypass(s.page, cmd) {
		if s.game.report.Artisan && (n.data.ID == 30527 || artisanTalk[n.data.ID][s.journal[418]] != "") {
			return true, s.fighterEvent(418, pathEvent{npc: n.data.ID, cmd: cmd}, n)
		}
		if s.game.report.ShamanScavenger {
			if handled, err := s.northernDialog(n, cmd); handled {
				return true, err
			}
		}
		if handled, err := s.orcDialog(n, cmd); handled {
			return true, err
		}
	}
	var q int32
	switch n.data.ID {
	case 30253:
		if s.journal[401] == 0 {
			return false, nil
		}
		q = 401
	case 30010:
		q = 401
	case 30379, 30425:
		q = 403
	default:
		// Arkenia has distinct pages with identical filenames for 411 and 412.
		q = darkMysticNPC(n.data.ID)
		if q == 0 || n.data.ID == 30419 && s.journal[412] == 0 {
			q = darkNPC(n.data.ID)
		}
		if q == 0 {
			q = elvenNPC(n.data.ID)
		}
		if !s.game.hasFighterPath(q) {
			return false, nil
		}
	}
	if n.id != s.target || n != s.pageSource || !s.ownsCharacter() || s.serviceNPC() != n || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	if cmd == "Script" && n.data.ID == 30327 && s.journal[226] > 0 {
		return true, s.showPage(n, fmt.Sprintf(`<html><body><a action="bypass npc_%d_Script %s">%s</a><br><a action="bypass %s">%s</a></body></html>`, n.id, elfKnightName, elfKnightName, healerChoice, strings.TrimPrefix(healerChoice, "Script ")))
	}
	if n.data.ID == 30334 && cmd == elfScoutScript+"talk" {
		cmd = "Script"
	}
	if n.data.ID == 30379 && s.knight != nil && s.journal[402] > 0 {
		if cmd == "Script" {
			if s.page == beziqueMenu {
				return false, nil
			}
			return true, s.showPage(n, beziqueMenu)
		}
		if cmd == rogueScript+"start" && s.page == beziqueMenu {
			cmd = "Script"
		}
	}
	return true, s.fighterEvent(q, pathEvent{npc: n.data.ID, cmd: cmd}, n)
}
