// Adapted from CT0 0.1.27 Q00405_PathOfTheCleric. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	clericQuest  = "Q00405_PathOfTheCleric"
	clericAccept = "Script " + clericQuest + " 30022-05.htm"
	clericAbort  = "abort"
	clericKill   = "kill"
	firstLetter  = 1191
	markOfFate   = 1201
)

// Index in the contiguous 1191..1201 block of quest items.
const (
	orderOne = iota
	orderTwo
	lionelBook
	vivyanBook
	simplonBooks
	pragaBook
	gallintCertificate
	motherPendant
	motherNecklace
	lionelCovenant
	fate
)

type clericState struct {
	stage int32
	items [markOfFate - firstLetter + 1]int32
}

func clericMob(id int32) bool { return id == 20026 || id == 20029 }
func clericNPC(id int32) bool {
	switch id {
	case 30022, 30030, 30253, 30333, 30408, 30017:
		return true
	}
	return false
}

func (s clericState) advance(id int32, cmd string, class, level int32) (clericState, string) {
	i := &s.items
	if s.stage == 0 {
		if id != 30022 {
			return s, ""
		}
		if cmd == clericAccept && class == 10 && level >= 19 && i[fate] == 0 {
			s.stage = 1
			i[orderOne] = 1
			return s, "05"
		}
		if cmd != "Script" {
			return s, ""
		}
		switch {
		case class == 15:
			return s, "02a"
		case class != 10:
			return s, "02"
		case level < 19:
			return s, "03"
		case i[fate] != 0:
			return s, "04"
		default:
			return s, "01"
		}
	}
	if class != 10 && cmd != clericAbort || i[fate] != 0 {
		return s, ""
	}
	if cmd == clericAbort {
		return clericState{}, ""
	}
	if cmd == clericKill && clericMob(id) && s.stage == 1 && i[motherNecklace] == 1 && i[motherPendant] == 0 {
		i[motherPendant] = 1
		return s, ""
	}
	if cmd != "Script" {
		return s, ""
	}
	switch id {
	case 30022:
		switch s.stage {
		case 1:
			return s, "06"
		case 2:
			if i[orderOne] != 1 || i[simplonBooks] != 3 || i[pragaBook] != 1 || i[vivyanBook] != 1 {
				return s, ""
			}
			s = clericState{stage: 3}
			s.items[orderTwo] = 1
			return s, "08"
		case 3, 4, 5:
			return s, "07"
		case 6:
			if i[orderTwo] != 1 || i[lionelCovenant] != 1 {
				return s, ""
			}
			s = clericState{}
			s.items[fate] = 1
			return s, "09"
		}
	case 30253:
		if s.stage == 1 && i[simplonBooks] == 0 {
			i[simplonBooks] = 3
			return s, "01"
		}
		return s, "02"
	case 30333:
		if s.stage > 1 {
			return s, "04"
		}
		if i[pragaBook] == 0 && i[motherNecklace] == 0 && i[simplonBooks] == 3 {
			i[motherNecklace] = 1
			return s, "01"
		}
		if i[motherPendant] == 0 {
			return s, "02"
		}
		if i[motherNecklace] == 1 && i[pragaBook] == 0 {
			i[motherNecklace], i[motherPendant], i[pragaBook] = 0, 0, 1
			if i[vivyanBook] == 1 {
				s.stage = 2
			}
			return s, "03"
		}
	case 30030:
		if s.stage > 1 || i[vivyanBook] > 0 {
			return s, "02"
		}
		if i[simplonBooks] == 3 {
			i[vivyanBook] = 1
			if i[pragaBook] == 1 {
				s.stage = 2
			}
			return s, "01"
		}
	case 30408:
		switch s.stage {
		case 1, 2:
			return s, "02"
		case 3:
			s.stage = 4
			i[lionelBook] = 1
			return s, "01"
		case 4:
			return s, "03"
		case 5:
			if i[gallintCertificate] != 1 {
				return s, ""
			}
			i[gallintCertificate], i[lionelCovenant] = 0, 1
			s.stage = 6
			return s, "04"
		case 6:
			return s, "05"
		}
	case 30017:
		if s.stage == 4 && i[lionelBook] == 1 {
			i[lionelBook], i[gallintCertificate] = 0, 1
			s.stage = 5
			return s, "01"
		}
		if s.stage > 4 {
			return s, "02"
		}
	}
	return s, ""
}

func (c characterKey) applyCleric(ctx context.Context, db *sql.DB, before clericState, id int32, cmd string, minXP int64) (bool, error) {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var saved clericState
	var class, sp int32
	var xp int64
	if err = c.lockPath(ctx, tx, 405, firstLetter, &saved.stage, saved.items[:], &class, &xp, &sp, nil, nil); err != nil {
		return false, err
	}
	level := int32(0)
	if xp >= minXP {
		level = 19
	}
	after, _ := saved.advance(id, cmd, class, level)
	if saved != before || before == after {
		return false, nil
	}
	xp, sp = 0, 0
	if after.items[fate] == 1 {
		xp, sp = 3200, 5610
	}
	return c.commitPath(ctx, tx, 405, firstLetter, before.stage, after.stage, before.items[:], after.items[:], xp, sp)
}

func (s *play) clericEvent(id int32, cmd string, n *npc) error {
	if !s.ownsCharacter() {
		return s.send(packet{37})
	}
	before := clericState{stage: s.journal[405]}
	for k := range before.items {
		before.items[k] = s.count(int32(firstLetter + k))
	}
	after, page := before.advance(id, cmd, s.selected.ClassID, s.base().level)
	if before != after {
		ctx, cancel := context.WithTimeout(s.questContext(s.ctx), 5*time.Second)
		defer cancel()
		key := characterKey{s.user, s.selected.ObjectID}
		ok, err := key.applyCleric(ctx, s.game.db, before, id, cmd, s.game.experience.ToLevel[19])
		if err != nil {
			return err
		}
		if !ok {
			return s.send(packet{37})
		}
		if err = s.syncPathQuest(ctx, 405, after.stage, after.items[fate] == 1, cmd == clericAbort, before.stage == after.stage && cmd != clericKill); err != nil {
			return err
		}
	}
	if cmd == clericKill {
		return nil
	}
	if n == nil {
		return s.send(packet{37})
	}
	if page == "" {
		return s.showPage(n, s.game.stories["noquest"])
	}
	return s.showPage(n, s.game.clericPages[fmt.Sprintf("%d-%s", id, page)])
}

func (p *gamePack) loadClericPages(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts", "quests", clericQuest)
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	pages := map[string]string{}
	read := func(key, path string) error {
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if len(b) == 0 || len(b) > 16384 || !utf8.Valid(b) || len(packet{}.text(string(b)))+9 > 16384 {
			return fmt.Errorf("invalid HTML %s", key)
		}
		pages[key] = string(b)
		return nil
	}
	for id, count := range map[int]int{30022: 9, 30030: 2, 30253: 2, 30333: 4, 30408: 5, 30017: 2} {
		for i := 1; i <= count; i++ {
			key := fmt.Sprintf("%d-%02d", id, i)
			if err := read(key, filepath.Join(dir, key+".htm")); err != nil {
				return err
			}
		}
	}
	if err := read("30022-02a", filepath.Join(dir, "30022-02a.htm")); err != nil {
		return err
	}
	if !strings.Contains(pages["30022-01"], `"bypass `+clericAccept+`"`) {
		return errors.New("missing acceptance")
	}
	for _, key := range []string{"30022", "30030"} {
		if err := read(key, filepath.Join(root, "data", "scripts", "ai", "others", "HealerTrainer", key+".html")); err != nil {
			return err
		}
	}
	p.clericPages = pages
	return nil
}

func (p *gamePack) enableCleric(root string) error {
	if !p.report.WizardQuest || p.report.JSONFiles == 0 || p.levian[24] == "" {
		return errors.New("requires shared Mystic JSON pack and Levian")
	}
	if !strings.Contains(p.levian[1], `"bypass `+levianScript+` 30037-05.htm"`) || !strings.Contains(p.levian[5], `"bypass -h `+levianScript+` 15"`) {
		return errors.New("missing Levian class choice")
	}
	t, err := p.mysticTemplate(root, "Cleric", 15)
	if err != nil {
		return err
	}
	if t == nil {
		return errors.New("missing class 15")
	}
	for id := int32(firstLetter); id <= markOfFate; id++ {
		d, e := p.readItem(root, id)
		if e != nil {
			return e
		}
		if d.category != 3 || !d.stackable || !d.noSale || d.slot != -1 {
			return fmt.Errorf("invalid item %d", id)
		}
		p.defs[id] = d
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			if !clericNPC(id) && !clericMob(id) {
				continue
			}
			if id == 30022 || id == 30030 {
				n.data.pages[0] = p.clericPages[fmt.Sprint(id)]
			}
			if n.monster() != clericMob(id) || !n.monster() && !strings.Contains(n.data.pages[0], `"bypass Script"`) {
				return fmt.Errorf("invalid NPC %d", id)
			}
			seen[id] = true
		}
	}
	if len(seen) != 8 {
		return fmt.Errorf("incomplete spawns %v", seen)
	}
	p.classes[15] = *t
	p.report.ClericQuest = true
	return nil
}
