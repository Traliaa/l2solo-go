package interlude

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	q402 "l2solo/internal/interlude/quest402"
)

// Adapted from the supplied CT0 0.1.27 Q00402_PathOfTheHumanKnight. See NOTICE.
const knightName = "Q00402_PathOfTheHumanKnight"
const knightScript = "Script " + knightName + " "

var errKnightRejected = errors.New("quest 402 transition rejected")

type knightKill struct {
	due time.Time
	mob int32
}

type route402 struct {
	pending []knightKill
	j       q402.Journal
	saved   q402.Snapshot
	source  *npc
	pages   map[string]string
	draw    func() int
}

func knightHunt(id int32) bool {
	switch id {
	case 20103, 20106, 20108, 20404, 27024, 20775, 20030, 20024, 20027, 20043, 20050, 20038:
		return true
	}
	return false
}

func (r *route402) promoted(class int32) {
	r.pending = nil
	r.source = nil
	r.saved.Class = class
	// Mirror the consumed Sword of Ritual only after the transfer commits.
	// A Warrior or Rogue may still have an unfinished knight commission.
	if class == 4 {
		r.saved.State = q402.State{}
	}
}

func (r *route402) opened(n *npc, page int) {
	r.source = nil
	if page == 0 {
		r.source = n
	}
}
func (r *route402) owns(s *play) bool {
	return s.health > 0 && r.sameSession(s)
}

// Attackable.doDie schedules the credit at death. Q00402.onKill checks
// the active quest and mark, even if the killer has since died.
func (r *route402) sameSession(s *play) bool {
	return s.inside && s.knight == r && s.user == r.j.Owner &&
		s.actor != nil && s.actor.owner == s.user && s.actor.id == r.j.Character &&
		s.selected != nil && s.selected.OwnerName == s.user && s.selected.ObjectID == r.j.Character
}
func (r *route402) apply(s *play, e q402.Event) error {
	ctx, cancel := context.WithTimeout(s.questContext(s.ctx), 5*time.Second)
	defer cancel()
	ok, err := r.j.Apply(ctx, s.game.db, r.saved.State, e)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %+v", errKnightRejected, e)
	}
	r.saved, err = r.j.Load(ctx, s.game.db)
	if err != nil {
		return err
	}
	if err = s.loadBags(ctx); err != nil {
		return err
	}
	s.selected.Xp, s.selected.Sp = r.saved.XP, r.saved.SP
	s.journal[402] = int32(r.saved.Count(q402.Esquire))
	out := []packet{s.bag().list(0), s.journal.list(), s.info()}
	sound := "middle"
	switch {
	case e.Kind == q402.Abandon:
		r.pending = nil
		return s.send(out...)
	case r.saved.Count(q402.Proof) > 0:
		r.pending = nil
		out = append(out, packet{0x2d}.ints(s.selected.ObjectID, 3))
		sound = "finish"
	case e.NPC == q402.Vasper:
		sound = "accept"
	case e.Kind == q402.Defeat:
		sound = "itemget"
		if r.saved.Kill(e.NPC, 0) == r.saved.State || e.NPC == 27024 && r.saved.Count(1171) >= 10 {
			sound = "middle"
		}
	}
	return s.send(append(out, packet{0x98}.ints(0).text("ItemSound.quest_"+sound).zero(24))...)
}

// The session loop serializes delayed kill events with dialogs and aborts.
func (s *play) knightTick(now time.Time) error {
	for len(s.pathKills) > 0 {
		q, e, ok := s.nextKnightPath(now)
		if !ok {
			break
		}
		if err := s.applyPathEvent(q, e, nil); err != nil {
			return err
		}
	}
	r := s.knight
	if r == nil {
		return nil
	}
	for len(r.pending) > 0 && !now.Before(r.pending[0].due) {
		event := r.pending[0]
		r.pending = r.pending[1:]
		if r.sameSession(s) {
			if err := r.kill(s, event.mob); err != nil {
				return err
			}
		}
	}
	return nil
}

func (r *route402) kill(s *play, id int32) error {
	e := q402.Event{Kind: q402.Defeat, NPC: id}
	switch id {
	case 20103, 20106, 20108:
		if r.saved.Count(1176) == 0 || r.saved.Count(1177) >= 20 {
			return nil
		}
		e.Roll = r.draw()
	case 20404:
		if r.saved.Count(1178) == 0 || r.saved.Count(1179) >= 10 {
			return nil
		}
		e.Roll = r.draw()
	case 27024:
		if r.saved.Count(1170) == 0 || r.saved.Count(1171) >= 12 {
			return nil
		}
		e.Roll = r.draw()
	case 20030, 20024, 20027:
		if r.saved.Count(1174) == 0 || r.saved.Count(1175) >= 20 {
			return nil
		}
		e.Roll = r.draw()
	}
	if r.saved.Kill(e.NPC, e.Roll) == r.saved.State {
		return nil
	}
	return r.apply(s, e)
}
func (r *route402) dialog(s *play, cmd string) (bool, error) {
	n := s.serviceNPC()
	selected := scriptSelection(cmd, s.target) == knightName
	if n == nil || !selected && cmd != "Script" && !strings.HasPrefix(cmd, knightScript) {
		return false, nil
	}
	id := n.data.ID
	switch id {
	case 30417, 30039, 30031, 30289, 30332, 30037, 30379, 30653:
	default:
		return false, nil
	}
	refuse := func() (bool, error) { return true, s.send(packet{37}) }
	if !r.owns(s) || !s.ownsCharacter() || n.id != s.target || n != s.pageSource || n != r.source || !hasBypass(s.page, cmd) {
		return refuse()
	}
	var page int
	var e q402.Event
	if selected || id == 30332 && cmd == knightScript+"talk" {
		cmd = "Script"
	}
	if cmd == "Script" {
		if id == 30653 && r.saved.Count(q402.Esquire) > 0 {
			return true, s.showPage(n, r.pages["30653-01.htm"])
		}
		if id == 30417 {
			coins := 0
			for coin := int32(1162); coin <= 1167; coin++ {
				coins += r.saved.Count(coin)
			}
			switch coins {
			case 6:
				page = 12
				e = q402.Event{Kind: q402.Conversation, NPC: id}
			case 4, 5:
				page = 11
			case 3:
				page = 10
			default:
				if r.saved.Count(1271) > 0 {
					page = 9
				} else {
					page = 1
				}
			}
		} else {
			if r.saved.Count(1271) == 0 {
				return false, nil
			}
			coin := map[int32]int32{30039: 1166, 30031: 1167, 30289: 1163, 30332: 1162, 30037: 1165, 30379: 1164}[id]
			mark := 1168 + 2*(coin-1162)
			accept := knightAcceptPage(id)
			next, _ := r.saved.Talk(id)
			switch {
			case r.saved.Count(coin) > 0:
				page = accept + 3
			case next != r.saved.State:
				page = accept + 2
				e = q402.Event{Kind: q402.Conversation, NPC: id}
			case r.saved.Count(mark) > 0:
				page = accept + 1
			default:
				page = 1
			}
		}
	} else {
		name := strings.TrimPrefix(cmd, knightScript)
		if _, ok := r.pages[name]; !ok {
			return refuse()
		}
		if _, err := fmt.Sscanf(name, fmt.Sprintf("%d-%%d.htm", id), &page); err != nil || name != fmt.Sprintf("%d-%02d.htm", id, page) {
			return refuse()
		}
		if id == 30417 && page == 5 {
			switch {
			case s.selected.ClassID == 4:
				return true, s.showPage(n, r.pages["30417-02a.htm"])
			case s.selected.ClassID != 0:
				page = 3
			case s.selected.Xp < r.j.Level19XP:
				page = 2
			case r.saved.Count(q402.Proof) > 0:
				page = 4
			}
		}
		if id == 30417 && (page == 8 || page == 13 || page == 14) || id != 30417 && page == knightAcceptPage(id) {
			e = q402.Event{Kind: q402.Choice, NPC: id, Page: page}
		}
	}
	html := r.pages[fmt.Sprintf("%d-%02d.htm", id, page)]
	if html == "" {
		return refuse()
	}
	if e.Kind != 0 {
		if err := r.apply(s, e); err != nil {
			if errors.Is(err, errKnightRejected) {
				s.page = ""
				return refuse()
			}
			return true, err
		}
	}
	return true, s.showPage(n, html)
}

func knightAcceptPage(id int32) int {
	if id == 30289 {
		return 3
	}
	return 2
}

func loadKnightPages(dir string) (map[string]string, error) {
	pages := map[string]string{}
	read := func(name string) error {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if len(b) == 0 || len(b) > 16384 || !utf8.Valid(b) || len(packet{}.text(string(b)))+9 > 16384 {
			return fmt.Errorf("invalid quest 402 page %s", name)
		}
		pages[name] = string(b)
		return nil
	}
	for npc, limit := range map[int]int{30653: 1, 30417: 15, 30039: 5, 30031: 5, 30289: 6, 30332: 5, 30037: 5, 30379: 5} {
		for i := 1; i <= limit; i++ {
			if err := read(fmt.Sprintf("%d-%02d.htm", npc, i)); err != nil {
				return nil, err
			}
		}
	}
	if err := read("30417-02a.htm"); err != nil {
		return nil, err
	}
	return pages, nil
}

func (p *gamePack) checkKnightWorld(root string) error {
	if p.geo == nil || len(p.fighters) == 0 {
		return errors.New("quest 402 requires geodata and fighter progression")
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			d := n.data
			if seen[d.ID] {
				continue
			}
			switch d.ID {
			case 30031, 30037, 30289:
				if d.Type != "VillageMasterPriest" {
					return fmt.Errorf("quest 402: wrong priest %d", d.ID)
				}
				if err := d.loadPagesFrom(filepath.Join(root, "data"), "villagemaster"); err != nil {
					return err
				}
			}
			seen[d.ID] = true
			switch d.ID {
			case 30653, 30417, 30039, 30031, 30289, 30332, 30037, 30379:
				if !hasBypass(d.pages[0], "Script") {
					return fmt.Errorf("quest 402: missing menu %d", d.ID)
				}
			}
		}
	}
	for _, id := range []int32{30653, 30417, 30039, 30031, 30289, 30332, 30037, 30379, 20775, 27024, 20038, 20043, 20050, 20030, 20027, 20024, 20103, 20106, 20108, 20404} {
		if !seen[id] {
			return fmt.Errorf("quest 402: missing spawn %d", id)
		}
	}
	p.report.KnightQuest = true
	return nil
}

func (s *play) resumeKnight(ctx context.Context) error {
	s.knight = nil
	s.journal[402] = 0
	if s.game.knightPages == nil {
		return nil
	}
	c := s.selected
	j := q402.Journal{Owner: s.user, Character: c.ObjectID, Level19XP: s.game.experience.ToLevel[19]}
	saved := q402.Snapshot{Class: c.ClassID, XP: c.Xp, SP: c.Sp}
	if c.ClassID == 0 || c.ClassID == 1 || c.ClassID == 7 {
		ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		var err error
		saved, err = j.Load(ctx, s.game.db)
		if err != nil {
			return err
		}
	}
	s.journal[402] = int32(saved.Count(q402.Esquire))
	s.knight = &route402{j: j, saved: saved, pages: s.game.knightPages, draw: func() int { return rand.IntN(10) }}
	return nil
}
func (s *play) abandonKnight() error {
	if !s.knight.owns(s) {
		return s.send(packet{37})
	}
	s.page = ""
	err := s.knight.apply(s, q402.Event{Kind: q402.Abandon})
	if errors.Is(err, errKnightRejected) {
		return s.send(packet{37})
	}
	return err
}
