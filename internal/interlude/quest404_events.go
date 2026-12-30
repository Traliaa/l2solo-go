// Adapted from CT0 0.1.27 Q00404_PathOfTheHumanWizard. See NOTICE.
package interlude

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"
	"unicode/utf8"

	q404 "l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

const wizardQuest = "Q00404_PathOfTheHumanWizard"
const wizardScript = "Script " + wizardQuest + " "

func (p *gamePack) loadWizardQuest(root string) error {
	dir := os.Getenv("CT0_QUEST404_DIR")
	if dir == "" {
		dir = filepath.Join(root, "data", "scripts", "quests", wizardQuest)
		if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
			return nil
		}
	}
	if p.geo == nil || p.stories["noquest"] == "" {
		return errors.New("missing terrain or quest HTML")
	}
	if err := p.enableWizard(root); err != nil {
		return err
	}
	if err := p.loadLevian(root); err != nil {
		return err
	}
	for id := int32(q404.FirstItem); id <= q404.Proof; id++ {
		d := p.defs[id]
		if d.category != 3 || !d.stackable || !d.noSale || d.slot != -1 {
			return fmt.Errorf("invalid item %d", id)
		}
	}
	needed := map[int32]bool{30037: false, 30391: false, 30409: false, 30410: false, 30411: false, 30412: false, 30413: false, 20359: true, 27030: true, 20021: true}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			mob, ok := needed[id]
			if !ok {
				continue
			}
			if mob != n.monster() || id == 30037 && !isLevian(n) || !mob && id != 30037 && !hasBypass(n.data.pages[0], "Script") {
				return fmt.Errorf("invalid NPC or menu %d", id)
			}
			delete(needed, id)
		}
	}
	if len(needed) > 0 {
		return fmt.Errorf("missing spawns %v", needed)
	}
	pages := map[string]string{}
	for _, id := range []int{30391, 30409, 30410, 30411, 30412, 30413} {
		suffixes := []string{"01", "02", "03", "04"}
		if id == 30391 {
			suffixes = append(suffixes, "02a", "05", "06", "08")
		}
		for _, suffix := range suffixes {
			name := fmt.Sprintf("%d-%s.htm", id, suffix)
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return err
			}
			if len(data) == 0 || len(data) > 16384 || !utf8.Valid(data) || len(packet{}.text(string(data)))+9 > 16384 {
				return fmt.Errorf("invalid page %s", name)
			}
			pages[name] = string(data)
		}
	}
	for from, to := range map[string]string{"30391-04": "30391-08", "30410-01": "30410-02", "30410-02": "30410-03"} {
		if !hasBypass(pages[from+".htm"], wizardScript+to+".htm") {
			return fmt.Errorf("missing action on %s", from)
		}
	}
	p.wizardPages = pages
	p.report.WizardQuest = true
	return nil
}

func (s *play) ownsCharacter() bool {
	return s.health > 0 && s.ownsSessionCharacter()
}

func (s *play) ownsSessionCharacter() bool {
	return s.inside && s.selected != nil && s.actor != nil && s.actor.id == s.selected.ObjectID && s.actor.owner == s.user && s.selected.OwnerName == s.user
}

func (s *play) applyWizard(e q404.Event) error {
	if !s.ownsCharacter() || s.selected.ClassID != 10 && e.Kind != q404.Abandon {
		return errRefused
	}
	state := q404.State{Stage: s.journal[404]}
	for i := range state.Items {
		state.Items[i] = s.count(int32(q404.FirstItem + i))
	}
	e.Class, e.Level = 10, s.base().level
	next, reward := state.Advance(e)
	if next == state {
		return errRefused
	}
	ctx, cancel := context.WithTimeout(s.questContext(s.ctx), 5*time.Second)
	defer cancel()
	key := characterKey{s.user, s.selected.ObjectID}
	ok, err := key.applyWizard(ctx, s.game.db, state, e, s.game.experience.ToLevel[19])
	if err != nil {
		return err
	}
	if !ok {
		return errRefused
	}
	return s.syncPathQuest(ctx, 404, next.Stage, reward.XP > 0, e.Kind == q404.Abandon, e.Kind == q404.Kill && next.Stage == state.Stage)
}

func (s *play) syncPathQuest(ctx context.Context, id, stage int32, finish, abort, item bool) error {
	key := characterKey{s.user, s.selected.ObjectID}
	previous := s.journal[id]
	s.journal[id] = stage
	s.page = ""
	if err := s.loadBags(ctx); err != nil {
		return err
	}
	if finish {
		var row storage.AwardInterludeRow
		if err := s.game.db.QueryRowContext(ctx, "SELECT xp,sp FROM interlude_characters WHERE object_id=$1 AND owner_name=$2", key.id, key.owner).Scan(&row.Xp, &row.Sp); err != nil {
			return err
		}
		s.actor.publishAward(row)
		s.selected.Xp, s.selected.Sp = row.Xp, row.Sp
	}
	out := []packet{s.bag().list(0), s.journal.list(), s.info()}
	sound := "middle"
	switch {
	case abort:
		return s.send(out...)
	case finish:
		sound = "finish"
		out = append(out, packet{0x2d}.ints(key.id, 3))
	case previous == 0:
		sound = "accept"
	case item:
		sound = "itemget"
	}
	return s.send(append(out, packet{0x98}.ints(0).text("ItemSound.quest_"+sound).zero(24))...)
}

func (s *play) abandonWizard() error {
	err := s.applyWizard(q404.Event{Kind: q404.Abandon})
	if errors.Is(err, errRefused) {
		return s.send(packet{37})
	}
	return err
}

func (s *play) wizardKill(id int32) error {
	if !q404.Hunt(s.journal[404], id) {
		return nil
	}
	draw := s.wizardRoll
	if draw == nil {
		draw = func() int { return rand.IntN(10) }
	}
	err := s.applyWizard(q404.Event{Kind: q404.Kill, NPC: id, Roll: draw()})
	if errors.Is(err, errRefused) {
		return nil
	}
	return err
}

func (s *play) wizardDialog(cmd string) (bool, error) {
	n := s.visible[s.target]
	if n == nil || n.data == nil {
		return false, nil
	}
	id := n.data.ID
	if id != 30391 && (id < 30409 || id > 30413) {
		return false, nil
	}
	if n.id != s.target || s.pageSource != n || !s.ownsCharacter() || s.serviceNPC() != n || !hasBypass(s.page, cmd) {
		return true, s.send(packet{37})
	}
	// Only a displayed ScriptLink choice means onTalk. Keep explicit
	// events separate, especially Parina's acceptance and turn-in.
	if scriptSelection(cmd, s.target) == wizardQuest {
		if id != 30391 && s.journal[404] <= 0 {
			return true, s.send(packet{37})
		}
		cmd = "Script"
	}
	stage := s.journal[404]
	page := ""
	var kind q404.Kind
	switch cmd {
	case wizardScript + "30391-08.htm":
		if id == 30391 && stage == 0 {
			page, kind = "08", q404.Confirm
		}
	case wizardScript + "30410-02.htm":
		if id == 30410 && stage == 5 {
			page = "02"
		}
	case wizardScript + "30410-03.htm":
		if id == 30410 && stage == 5 {
			page, kind = "03", q404.Confirm
		}
	case "Script":
		switch id {
		case 30391:
			switch {
			case stage == 13:
				page, kind = "06", q404.Talk
			case stage > 0:
				page = "05"
			case s.selected.ClassID == 11:
				page = "02a"
			case s.selected.ClassID != 10:
				page = "01"
			case s.base().level < 19:
				page = "02"
			case s.count(q404.Proof) > 0:
				page = "03"
			default:
				page = "04"
			}
		case 30410:
			if stage == 5 {
				page = "01"
			} else if stage > 5 {
				page = "04"
			}
		default:
			start := map[int32]int32{30411: 1, 30412: 4, 30413: 7, 30409: 10}[id]
			switch {
			case stage == start:
				page, kind = "01", q404.Talk
			case stage == start+1:
				page = "02"
			case stage == start+2:
				page, kind = "03", q404.Talk
			case stage > start+2:
				page = "04"
			}
		}
	}
	if page == "" {
		return true, s.showPage(n, s.game.stories["noquest"])
	}
	if kind != 0 {
		err := s.applyWizard(q404.Event{Kind: kind, NPC: id})
		if errors.Is(err, errRefused) {
			return true, s.send(packet{37})
		}
		if err != nil {
			return true, err
		}
	}
	return true, s.showPage(n, s.game.wizardPages[fmt.Sprintf("%d-%s.htm", id, page)])
}
