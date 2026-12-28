package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	q402 "l2solo/internal/interlude/quest402"
)

// Test-only CT0 route for Bathis, Levian, Raymond, Biotin, Gilbert and Bezique. The live server never
// installs it. Pages must come from the operator's 0.1.27 script directory.
const knightScript = "Script Q00402_PathOfTheHumanKnight "

var errKnightRejected = errors.New("quest 402 transition rejected")

type route402 struct {
	j      q402.Journal
	saved  q402.Snapshot
	source *npc
	pages  map[string]string
	draw   func() int
}

func gilbertSpider(id int32) bool { return id == 20103 || id == 20106 || id == 20108 }

func knightHunt(id int32) bool {
	return gilbertSpider(id) || id == 20404 || id == 27024 || id == 20775 || id == 20030 || id == 20038
}

func (r *route402) opened(n *npc, page int) {
	r.source = nil
	if page == 0 {
		r.source = n
	}
}
func (r *route402) owns(s *play) bool {
	return s.inside && s.knight == r && s.actor != nil && s.health > 0 && s.user == r.j.Owner && s.actor.owner == s.user && s.selected != nil && s.actor.id == r.j.Character && s.selected.ObjectID == r.j.Character
}
func (r *route402) apply(s *play, e q402.Event) error {
	ok, err := r.j.Apply(s.ctx, s.game.db, r.saved.State, e)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%w: %+v", errKnightRejected, e)
	}
	r.saved, err = r.j.Load(s.ctx, s.game.db)
	if err != nil {
		return err
	}
	if err = s.loadBags(s.ctx); err != nil {
		return err
	}
	s.selected.Xp, s.selected.Sp = r.saved.XP, r.saved.SP
	return s.send(s.bag().list(0), s.info())
}
func (r *route402) kill(s *play, n *npc) error {
	if !r.owns(s) || n == nil || s.visible[n.id] != n || !n.monster() || !knightHunt(n.data.ID) {
		return nil
	}
	e := q402.Event{Kind: q402.Defeat, NPC: n.data.ID}
	switch n.data.ID {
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
	case 20030:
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
	if n == nil || cmd != "Script" && !strings.HasPrefix(cmd, knightScript) {
		return false, nil
	}
	id := n.data.ID
	switch id {
	case 30417, 30039, 30031, 30289, 30332, 30037, 30379:
	default:
		return false, nil
	}
	refuse := func() (bool, error) { return true, s.send(packet{37}) }
	if !r.owns(s) || n != r.source || !strings.Contains(s.page, `"bypass `+cmd+`"`) {
		return refuse()
	}
	var page int
	var e q402.Event
	if cmd == "Script" {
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
				return refuse()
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
			case r.saved.Class != 0:
				return refuse() // harness only covers Human Fighter
			case r.saved.XP < r.j.Level19XP:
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

func loadKnightPages(dir string, jobs []knightJob) (map[string]string, error) {
	pages := map[string]string{}
	limits := map[int32]int{30417: 15}
	for _, job := range jobs {
		limits[job.id] = knightAcceptPage(job.id) + 3
	}
	for npc, limit := range limits {
		for i := 1; i <= limit; i++ {
			name := fmt.Sprintf("%d-%02d.htm", npc, i)
			b, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			if len(b) == 0 || len(b) > 16384 || !utf8.Valid(b) {
				return nil, fmt.Errorf("invalid page %s", name)
			}
			pages[name] = string(b)
		}
	}
	return pages, nil
}
