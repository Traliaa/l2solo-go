package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	q402 "l2solo/internal/interlude/quest402"
)

// Test-only CT0 route for Bathis, Levian and Bezique. The live server never
// installs it. Pages must come from the operator's 0.1.27 script directory.
const knightScript = "Script Q00402_PathOfTheHumanKnight "

type route402 struct {
	j      q402.Journal
	saved  q402.Snapshot
	source *npc
	pages  map[string]string
	draw   func() int
}

func knightHunt(id int32) bool { return id == 20775 || id == 20030 || id == 20038 }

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
		return fmt.Errorf("unaccepted quest event %+v", e)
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
	if n.data.ID == 20030 {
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
	case 30417, 30332, 30037, 30379:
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
			switch r.saved.Count(1162) + r.saved.Count(1165) + r.saved.Count(1164) {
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
			coin := map[int32]int32{30332: 1162, 30037: 1165, 30379: 1164}[id]
			mark := 1168 + 2*(coin-1162)
			next, _ := r.saved.Talk(id)
			switch {
			case r.saved.Count(coin) > 0:
				page = 5
			case next != r.saved.State:
				page = 4
				e = q402.Event{Kind: q402.Conversation, NPC: id}
			case r.saved.Count(mark) > 0:
				page = 3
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
		if id == 30417 && (page == 8 || page == 14) || id != 30417 && page == 2 {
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

func loadKnightPages(dir string) (map[string]string, error) {
	pages := map[string]string{}
	for npc, limit := range map[int]int{30417: 15, 30332: 5, 30037: 5, 30379: 5} {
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
