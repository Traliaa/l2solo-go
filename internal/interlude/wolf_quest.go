// Adapted from CT0 0.1.27 Q00419_GetAPet. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"math/bits"
	"strings"
	"time"

	"l2solo/internal/storage"
)

// Only condition 1 is visible to CT0. Persist hunt, visit mask (2..9)
// and quiz in the same journal row as the inventory transaction.
// Quiz bits: 0..13 questions already drawn, 14..17 current index, 18 any error.
const (
	wolfQuiz  = 1 << 19
	wolfWrong = 1 << 18
	wolfDrawn = (1 << 14) - 1
)

type wolfState struct {
	stage int32
	items [11]int32 // lover list, five hunting lists, five trophies
}
type wolfEvent struct {
	npc    int32
	action string
	draw   int
}

func wolfQuestion(stage int32) int32 { return (stage >> 14) & 15 }
func validWolfStage(stage int32) bool {
	if stage < wolfQuiz {
		return stage >= 0 && stage <= 9
	}
	return stage < 2*wolfQuiz && stage&wolfDrawn&(1<<wolfQuestion(stage)) != 0 && bits.OnesCount32(uint32(stage&wolfDrawn)) <= 10
}

func (w wolfState) advance(e wolfEvent, race, level int32, pack *wolfPack) (wolfState, int32) {
	if race < 0 || race > 4 || !validWolfStage(w.stage) {
		return w, 0
	}
	if e.action == pathAbort && w.stage > 0 {
		return wolfState{}, 0
	}
	if e.action == pathKill {
		// CT0's onKill uses the race list but never rolls the second DROPLIST value.
		if r, ok := wolfHunts[e.npc]; ok && r == race && w.stage == 1 && w.items[1+race] == 1 && w.items[6+race] < 50 {
			w.items[6+race]++
		}
		return w, 0
	}
	if e.npc != 30731 {
		if w.stage < 2 || w.stage > 9 || w.items[0] != 1 {
			return w, 0
		}
		var bit, last int32
		switch e.npc {
		case 30256:
			bit, last = 1, 3
		case 30072:
			bit, last = 2, 2
		case 30091:
			bit, last = 4, 2
		default:
			return w, 0
		}
		switch e.action {
		case "Script":
			return w, 1
		case wolfFile(e.npc, last):
			w.stage = 2 + ((w.stage - 2) | bit)
			return w, last
		case "30256-02.htm":
			if e.npc == 30256 {
				return w, 2
			}
		}
		return w, 0
	}
	if e.action == "Script" {
		switch w.stage {
		case 0:
			if level < 15 {
				return w, 1
			}
			return w, 2
		case 1:
			switch n := w.items[6+race]; {
			case n == 0:
				return w, 9
			case n < 50:
				return w, 10
			default:
				return w, 11
			}
		case 9:
			return w, 13
		default:
			if w.stage >= wolfQuiz {
				return w, 20 + wolfQuestion(w.stage)
			}
			return w, 16
		}
	}
	switch {
	case w.stage == 0 && level >= 15 && e.action == "30731-03.htm":
		return w, 3
	case w.stage == 0 && level >= 15 && e.action == "task" && w.items == [11]int32{}:
		w.stage, w.items[1+race] = 1, 1
		return w, 4 + race
	case w.stage == 1 && e.action == "30731-12.htm" && w.items[1+race] == 1 && w.items[6+race] == 50:
		w = wolfState{stage: 2, items: [11]int32{1}}
		return w, 12
	case w.stage == 9 && w.items[0] == 1 && e.action == "test":
		return w.ask(wolfQuiz, e.draw)
	case w.stage >= wolfQuiz && w.items[0] == 1:
		q := wolfQuestion(w.stage)
		var answer int32
		for i := int32(1); i <= 5; i++ {
			if e.action == wolfAnswer(q, i) {
				answer = i
				break
			}
		}
		if answer == 0 {
			return w, 0
		}
		flags := w.stage & (wolfWrong | wolfDrawn | wolfQuiz)
		if pack.correct[q] != answer {
			flags |= wolfWrong
		}
		if bits.OnesCount32(uint32(flags&wolfDrawn)) == 10 {
			if flags&wolfWrong != 0 {
				w.stage = 2
				return w, 14
			}
			return wolfState{}, 15
		}
		return w.ask(flags, e.draw)
	}
	return w, 0
}
func wolfAnswer(q, i int32) string { return fmt.Sprintf("answer %d %d", q, i) }

func (w wolfState) ask(flags int32, draw int) (wolfState, int32) {
	for i := int32(0); i < 14; i++ {
		if flags&(1<<i) != 0 {
			continue
		}
		if draw == 0 {
			w.stage = flags | (1 << i) | (i << 14)
			return w, 20 + i
		}
		draw--
	}
	return w, 0
}

func (s *play) wolfState() wolfState {
	w := wolfState{stage: s.journal[419]}
	for _, v := range s.bag() {
		if v.ItemID >= 3417 && v.ItemID <= 3427 {
			w.items[v.ItemID-3417] = v.Quantity
		}
	}
	return w
}
func (c characterKey) applyWolf(ctx context.Context, db *sql.DB, p *gamePack, before wolfState, e wolfEvent) (bool, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var saved wolfState
	var class, sp int32
	var xp int64
	if err = c.lockPath(ctx, tx, 419, 3417, &saved.stage, saved.items[:], &class, &xp, &sp, nil, nil); err != nil {
		return false, err
	}
	t, ok := p.classes[class]
	if !ok || saved != before {
		return false, nil
	}
	var level int32
	if xp >= p.experience.ToLevel[15] {
		level = 15
	}
	after, page := saved.advance(e, t.race, level, p.wolf)
	if after == saved {
		return false, nil
	}
	if page == 15 {
		_, err = storage.New(tx).StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: c.owner, ObjectID: c.id, TemplateID: collarID, Amount: 1})
		if err != nil {
			return false, err
		}
	}
	return c.commitPath(ctx, tx, 419, 3417, saved.stage, after.stage, saved.items[:], after.items[:], 0, 0)
}

func (s *play) wolfDialog(cmd string) (bool, error) {
	if cmd != "Script" && !strings.HasPrefix(cmd, wolfScript) {
		return false, nil
	}
	n := s.visible[s.target]
	if n == nil || n.data == nil || wolfMenus[n.data.ID] == "" || cmd == "Script" && n.data.ID != 30731 && s.journal[419] < 2 {
		return false, nil
	}
	if n != s.pageSource || s.serviceNPC() != n || n.id != s.target || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	action := strings.TrimPrefix(cmd, wolfScript)
	if n.data.ID == 30091 && action == "talk" && s.journal[419] >= 2 {
		action = "Script"
	}
	return true, s.wolfEvent(n, wolfEvent{npc: n.data.ID, action: action})
}

func (s *play) wolfEvent(n *npc, e wolfEvent) error {
	if !s.ownsCharacter() {
		return s.send(packet{37})
	}
	before := s.wolfState()
	if e.action == "test" || strings.HasPrefix(e.action, "answer ") {
		remaining := 14
		if before.stage >= wolfQuiz {
			remaining -= bits.OnesCount32(uint32(before.stage & wolfDrawn))
		}
		e.draw = s.pathRoll(remaining)
	}
	t := s.base()
	after, page := before.advance(e, t.race, t.level, s.game.wolf)
	if before != after {
		ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
		defer cancel()
		key := characterKey{s.user, s.selected.ObjectID}
		ok, err := key.applyWolf(ctx, s.game.db, &s.game.gamePack, before, e)
		if err != nil {
			return err
		}
		if !ok {
			return s.send(packet{37})
		}
		if before.items != after.items || after.stage == 9 || after.stage == 0 {
			if err = s.syncPathQuest(ctx, 419, after.stage, page == 15, e.action == pathAbort, e.action == pathKill && after.items[6+t.race] < 50); err != nil {
				return err
			}
		} else {
			s.journal[419] = after.stage
		}
	}
	if n == nil {
		return nil
	}
	if page == 0 {
		return s.send(packet{37})
	}
	return s.showPage(n, s.game.wolf.pages[wolfFile(e.npc, page)])
}
