// Human Mystic paths from CT0 ElfHumanWizardChange1.java. See NOTICE.
package interlude

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"l2solo/internal/interlude/quest404"
	"l2solo/internal/storage"
)

const levianScript = "Script ElfHumanWizardChange1"

func isLevian(n *npc) bool {
	return n != nil && n.data != nil && n.data.ID == 30037 && n.data.Type == "VillageMasterPriest"
}

func (p *gamePack) loadLevian(root string) error {
	dir := filepath.Join(root, "data")
	// VillageMasterPriest inherits the VillageMaster HTML directory.
	master := npcData{ID: 30037, Type: "VillageMaster"}
	if err := master.loadPages(dir); err != nil {
		return err
	}
	pages := map[int]string{0: master.pages[0]}
	if !strings.Contains(pages[0], `"bypass `+levianScript+`"`) {
		return fmt.Errorf("missing Levian menu link")
	}
	ids := []int{1, 2, 3, 4, 15, 18, 19, 20, 21}
	if p.clericPages != nil {
		ids = append(ids, 5, 6, 7, 22, 23, 24, 25)
	}
	for _, id := range ids {
		file := filepath.Join(dir, "scripts", "village_master", "ElfHumanWizardChange1", fmt.Sprintf("30037-%02d.htm", id))
		raw, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if len(raw) == 0 || len(raw) > 16384 || !utf8.Valid(raw) || len(packet{}.text(string(raw)))+9 > 16384 {
			return fmt.Errorf("invalid Levian page %d", id)
		}
		pages[id] = string(raw)
	}
	p.levian = pages
	return nil
}

func (s *play) levianMenu(cmd string) error {
	n := s.visible[s.target]
	if n == nil || n != s.pageSource || s.serviceNPC() != n || !s.ownsCharacter() {
		return s.send(packet{37})
	}
	if !isLevian(n) || n.id != s.target || distance3(position(s.selected), n.location()) > 250 ||
		(!strings.Contains(s.page, `"bypass `+cmd+`"`) && !strings.Contains(s.page, `"bypass -h `+cmd+`"`)) {
		return s.send(packet{37})
	}
	page := 0
	if s.selected.ClassID != 10 {
		// Only Human Mystic is supported. A Human Fighter gets the mismatch page.
		if s.selected.ClassID != 0 || cmd != levianScript {
			return s.send(packet{37})
		}
		page = 15
	} else {
		switch cmd {
		case levianScript, levianScript + " 30037-01.htm":
			page = 1
		case levianScript + " 30037-02.htm":
			page = 2
		case levianScript + " 30037-03.htm":
			page = 3
		case levianScript + " 30037-04.htm":
			page = 4
		case levianScript + " 30037-05.htm":
			page = 5
		case levianScript + " 30037-06.htm":
			page = 6
		case levianScript + " 30037-07.htm":
			page = 7
		case levianScript + " 11", levianScript + " 15":
			class, proofID, offset := int32(11), int32(quest404.Proof), 0
			if cmd == levianScript+" 15" {
				if !s.game.report.ClericQuest {
					return s.send(packet{37})
				}
				class, proofID, offset = 15, markOfFate, 4
			}
			proof := s.count(proofID) > 0
			switch {
			case s.base().level < 20 && proof:
				page = 18 + offset
			case s.base().level < 20:
				page = 19 + offset
			case !proof:
				page = 21 + offset
			default:
				return s.promoteMystic(n, class, 20+offset)
			}
		default:
			return s.send(packet{37})
		}
	}
	return s.showPage(n, s.game.levian[page])
}

// The conditional update serializes competing requests for this character.
// Failures in either inventory operation roll back the class update as well.
func (s *play) promoteMystic(n *npc, class int32, success int) error {
	if class == 11 && s.journal[404] != 0 || class == 15 && s.journal[405] != 0 || s.game.classes[class].class != class || s.game.levian[success] == "" || s.game.db == nil {
		return s.send(packet{37})
	}
	id := s.selected.ObjectID
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		changed, e := q.PromoteHumanMystic(ctx, storage.PromoteHumanMysticParams{ObjectID: id, OwnerName: s.user, Profession: class, MinXp: s.game.experience.ToLevel[20]})
		if e != nil {
			return e
		}
		if changed != 1 {
			return errRefused
		}
		removed, e := q.ConsumeMysticProof(ctx, storage.ConsumeMysticProofParams{ObjectID: id, OwnerName: s.user})
		if e != nil {
			return e
		}
		if removed != 1 {
			return errRefused
		}
		return s.give(ctx, q, 8869, 15)
	})
	if errors.Is(err, errRefused) {
		return s.send(packet{37})
	}
	if err != nil {
		return err
	}
	s.selected.ClassID = class
	if s.actor != nil {
		s.game.mu.Lock()
		s.actor.profession = class
		s.game.mu.Unlock()
	}
	s.npcMenu = npcMenu{}
	s.page = ""
	if err = s.send(s.info(), s.bag().list(0), s.base().skillList()); err != nil {
		return err
	}
	return s.showPage(n, s.game.levian[success])
}
