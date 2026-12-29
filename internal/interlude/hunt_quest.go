// Adapted from CT0 quests 431, 432, 601 and 602. See NOTICE.
package interlude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"l2solo/internal/storage"
)

type huntQuest struct {
	id, npc, level, item, limit int32
	name                        string
	start, finish               string
	targets                     map[int32]int
	pages                       map[string]string
}

func (p *gamePack) loadHunts(root string) error {
	for _, q := range []*huntQuest{
		{id: 431, npc: 31042, level: 38, item: 7540, limit: 50, name: "Q00431_WeddingMarch", start: "02", finish: "05", targets: map[int32]int{20786: 50, 20787: 50}},
		{id: 432, npc: 31043, level: 31, item: 7541, limit: 50, name: "Q00432_BirthdayPartySong", start: "02", finish: "06", targets: map[int32]int{21103: 50}},
		{id: 601, npc: 31683, level: 71, item: 7188, limit: 100, name: "Q00601_WatchingEyes", start: "03", finish: "07", targets: map[int32]int{21306: 50, 21308: 50, 21309: 50, 21310: 50, 21311: 50}},
		{id: 602, npc: 31683, level: 68, item: 7189, limit: 100, name: "Q00602_ShadowOfLight", start: "02", finish: "05", targets: map[int32]int{21299: 45, 21304: 50}},
	} {
		dir := filepath.Join(root, "data/scripts/quests", q.name)
		if _, err := os.Stat(dir); os.IsNotExist(err) {
			continue
		} else if err != nil {
			return err
		}
		q.pages = map[string]string{}
		names := []string{"01", "02", "03", "04", "05", "06"}
		extra := "00"
		switch q.id {
		case 601:
			extra = "07"
		case 602:
			extra = "02a"
		}
		for _, key := range append(names, extra) {
			html, err := pathHTML(filepath.Join(dir, q.file(key)))
			if err != nil {
				return err
			}
			q.pages[key] = html
		}
		if !hasBypass(q.pages["01"], q.link(q.start)) || !hasBypass(q.pages[q.talk(2, q.limit)], q.link(q.finish)) {
			return fmt.Errorf("invalid hunt links %d", q.id)
		}
		ids := []int32{q.item}
		if q.id >= 601 {
			ids = append(ids, 6699, 6698, 6700)
		} else {
			ids = append(ids, q.reward(0).item)
		}
		for _, id := range ids {
			d, err := p.readItem(root, id)
			if err != nil {
				return err
			}
			if !d.stackable {
				return fmt.Errorf("nonstackable hunt item %d", id)
			}
			if id == q.item {
				d.noSale = true
			}
			p.defs[id] = d
		}
		if p.hunts == nil {
			p.hunts = map[int32]*huntQuest{}
		}
		p.hunts[q.id] = q
		p.report.HuntQuests++
	}
	return nil
}
func (p *gamePack) huntFor(id int32) *huntQuest {
	switch id {
	case 20786, 20787:
		return p.hunts[431]
	case 21103:
		return p.hunts[432]
	case 21306, 21308, 21309, 21310, 21311:
		return p.hunts[601]
	case 21299, 21304:
		return p.hunts[602]
	}
	return nil
}
func (p *gamePack) checkHunts() error {
	if len(p.hunts) == 0 {
		return nil
	}
	seen := map[int32]bool{}
	for _, cell := range p.npcs {
		for _, n := range cell {
			if n.monster() || hasBypass(n.data.pages[0], "Script") {
				seen[n.data.ID] = true
			}
		}
	}
	for _, q := range p.hunts {
		if !seen[q.npc] {
			return fmt.Errorf("missing hunt NPC %d", q.npc)
		}
		for id := range q.targets {
			if !seen[id] || p.huntFor(id) != q {
				return fmt.Errorf("missing hunt monster %d", id)
			}
		}
	}
	return nil
}

func (q *huntQuest) file(key string) string { return fmt.Sprintf("%d-%s.htm", q.npc, key) }
func (q *huntQuest) link(key string) string { return "Script " + q.name + " " + q.file(key) }
func (q *huntQuest) talk(stage, count int32) string {
	if stage == 0 {
		return "01"
	}
	switch q.id {
	case 431:
		if stage == 1 {
			return "02"
		}
		if count < 50 {
			return "03"
		}
	case 432:
		if count < 50 {
			return "03"
		}
	case 601:
		if stage == 2 {
			return "06"
		}
		if count > 0 {
			return "05"
		}
		return "04"
	case 602:
		if stage == 1 {
			return "03"
		}
	}
	return "04"
}

func (s *play) huntDialog(cmd string) (bool, error) {
	n := s.visible[s.target]
	if n == nil || n.data == nil {
		return false, nil
	}
	var choices []*huntQuest
	for _, id := range [...]int32{431, 432, 601, 602} {
		q := s.game.hunts[id]
		if q != nil && q.npc == n.data.ID && (cmd == "Script" || strings.HasPrefix(cmd, "Script "+q.name+" ")) {
			choices = append(choices, q)
		}
	}
	if len(choices) == 0 {
		return false, nil
	}
	if n != s.serviceNPC() || n != s.pageSource || !s.ownsCharacter() || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	// Kantabilon handles both Wedding March and the first Noblesse trial.
	if cmd == "Script" && n.data.ID == 31042 && s.journal[241] > 0 && s.game.dwarves != nil && s.game.dwarves.talks[241][n.data.ID] {
		for _, d := range dwarfQuests {
			if d.id == 241 && dwarfClass(d.id, s.selected.ClassID) {
				return true, s.showPage(n, fmt.Sprintf(`<html><body><a action="bypass Script %s talk">%s</a><br><a action="bypass %s">Wedding March</a></body></html>`, d.name, d.name, choices[0].link("01")))
			}
		}
	}
	if len(choices) > 1 {
		menu := "<html><body>Eye of Argos:<br>"
		for _, q := range choices {
			title := "Watching Eyes"
			if q.id == 602 {
				title = "Shadow of Light"
			}
			menu += fmt.Sprintf(`<a action="bypass %s">%s</a><br>`, q.link("01"), title)
		}
		return true, s.showPage(n, menu+"</body></html>")
	}
	q := choices[0]
	stage := s.journal[q.id]
	page := q.talk(stage, s.count(q.item))
	switch cmd {
	case "Script", q.link("01"):
		if stage == 0 && q.id < 600 && s.base().level < q.level {
			page = "00"
		}
	case q.link(q.start):
		if stage != 0 {
			return true, s.send(packet{37})
		}
		page = q.start
		if s.base().level < q.level {
			page = "02"
			if q.id == 602 {
				page = "02a"
			}
		} else if err := s.changeHunt(q, huntStart); err != nil {
			return true, err
		}
	case q.link(q.finish):
		if stage != 2 || s.count(q.item) != q.limit {
			return true, s.send(packet{37})
		}
		if err := s.changeHunt(q, huntFinish); err != nil {
			if errors.Is(err, errRefused) {
				return true, s.send(packet{37})
			}
			return true, err
		}
		page = q.finish
		if q.id == 432 {
			page = "05"
		}
	default:
		return true, s.send(packet{37})
	}
	return true, s.showPage(n, q.pages[page])
}

type huntEvent int

const (
	huntStart huntEvent = iota
	huntDrop
	huntFinish
	huntCancel
)

type huntReward struct {
	item, amount, adena int32
	xp                  int64
	sp                  int32
}

func (q *huntQuest) reward(roll int) huntReward {
	switch q.id {
	case 431:
		return huntReward{item: 7062, amount: 25}
	case 432:
		return huntReward{item: 7061, amount: 25}
	}
	i := 0
	for _, threshold := range []int{20, 40, 50} {
		if roll >= threshold {
			i++
		}
	}
	if q.id == 601 {
		// Only the three item branches grant XP/SP in the Java script.
		return [...]huntReward{{6699, 5, 90000, 120000, 10000}, {6698, 5, 80000, 120000, 10000}, {6700, 5, 40000, 120000, 10000}, {adena: 230000}}[i]
	}
	return [...]huntReward{{6699, 3, 40000, 120000, 20000}, {6698, 3, 60000, 110000, 15000}, {6700, 3, 40000, 150000, 10000}, {0, 0, 100000, 140000, 11250}}[i]
}

func (s *play) changeHunt(q *huntQuest, event huntEvent) error {
	if !s.ownsCharacter() {
		return errRefused
	}
	ctx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	c := characterKey{s.user, s.actor.id}
	var stage, class, sp int32
	var xp int64
	before := []int32{0}
	if err = c.lockPath(ctx, tx, q.id, q.item, &stage, before, &class, &xp, &sp, nil, nil); err != nil {
		return err
	}
	if stage != s.journal[q.id] {
		return errRefused
	}
	next, count := stage, before[0]
	var reward huntReward
	switch event {
	case huntStart:
		if stage != 0 || count != 0 || s.game.classes[class].atXP(xp).level < q.level {
			return errRefused
		}
		next = 1
	case huntDrop:
		if stage != 1 || count >= q.limit {
			return errRefused
		}
		count++
		if count == q.limit {
			next = 2
		}
	case huntFinish:
		if stage != 2 || count != q.limit {
			return errRefused
		}
		roll := 0
		if q.id >= 601 {
			roll = s.pathRoll(100)
		}
		reward = q.reward(roll)
		db := storage.New(tx)
		if reward.item != 0 {
			if err = s.give(ctx, db, reward.item, reward.amount); err != nil {
				return err
			}
		}
		if reward.adena != 0 {
			if err = s.give(ctx, db, 57, reward.adena); err != nil {
				return err
			}
		}
		next, count = 0, 0
	case huntCancel:
		if stage == 0 {
			return errRefused
		}
		next, count = 0, 0
	default:
		return errRefused
	}
	if reward.xp > 0 || reward.sp > 0 {
		ctx = s.questContext(ctx)
	}
	if _, err = c.commitPath(ctx, tx, q.id, q.item, stage, next, before, []int32{count}, reward.xp, reward.sp); err != nil {
		return err
	}
	return s.syncPathQuest(ctx, q.id, next, event == huntFinish, event == huntCancel, event == huntDrop && next == 1)
}
