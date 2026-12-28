// Adapted from CT0 0.1.27 Q00418_PathOfTheArtisan. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	artisanName      = "Q00418_PathOfTheArtisan"
	artisanScript    = "Script " + artisanName + " "
	blacksmithScript = "Script DwarfBlacksmithChange1"
)

var artisanPath = fighterStep{parent: 53, class: 56, level: 20, coupon: 8869, tree: "1stClass/Artisan.xml", proofs: []int32{1635}, low: 8}

func artisanRat(id int32) bool { return id == 20389 || id == 20390 }

var artisanTalk = map[int32]map[int32]string{
	30527: {0: "01", 1: "07", 2: "08", 3: "09", 8: "09a"},
	30317: {3: "01", 4: "08", 7: "09"},
	30298: {4: "01", 5: "04", 6: "05", 7: "07"},
	32052: {8: "01", 9: "06a", 11: "07"},
	31963: {9: "01", 10: "04", 11: "06a", 12: "08"},
	30531: {10: "01"},
	31956: {12: "01"},
}

// The first page in each chain opens on talk. Each subsequent page must
// be linked from its predecessor in the private pack.
var artisanChains = []struct {
	id, stage int32
	pages     string
}{
	{30527, 0, "01 05 06"}, {30527, 2, "08 08a"}, {30527, 2, "08 08b"},
	{30317, 3, "01 02 03 04"}, {30317, 3, "01 05 06 07"},
	{30298, 4, "01 02 03"}, {30298, 6, "05 06"},
	{30317, 7, "09 10"}, {30317, 7, "09 11 12"},
	{32052, 8, "01 02 02a 04 05 06"}, {32052, 8, "01 03 04 05 06"},
	{31963, 9, "01 02 03"}, {31963, 9, "01 02 05"}, {31963, 9, "01 06 07"}, {31963, 9, "01 06 09 10"},
	{30531, 10, "01 02 03 04 05"}, {32052, 11, "07 08 09 10 11"}, {31956, 12, "01 02 03 04"},
}

func artisanFile(id int32, page string) string { return fmt.Sprintf("%d-%s.htm", id, page) }

func (p *gamePack) loadArtisan(root string) error {
	if p.report.JSONFiles == 0 {
		return nil
	}
	dir := filepath.Join(root, "data", "scripts")
	base := filepath.Join(dir, "quests", artisanName)
	_, a := os.Stat(base)
	_, b := os.Stat(filepath.Join(dir, "village_master", "DwarfBlacksmithChange1"))
	if errors.Is(a, os.ErrNotExist) && errors.Is(b, os.ErrNotExist) {
		return nil
	}
	if !p.report.ShamanScavenger {
		return errors.New("artisan requires dwarf and orc paths")
	}
	pages := map[string]string{}
	for id, stages := range artisanTalk {
		for _, page := range stages {
			pages[artisanFile(id, page)] = ""
		}
	}
	for _, page := range []string{"02", "02a", "03", "04"} {
		pages[artisanFile(30527, page)] = ""
	}
	for _, chain := range artisanChains {
		for _, page := range strings.Fields(chain.pages) {
			pages[artisanFile(chain.id, page)] = ""
		}
	}
	for file := range pages {
		h, err := pathHTML(filepath.Join(base, file))
		if err != nil {
			return err
		}
		pages[file] = h
	}
	for _, chain := range artisanChains {
		prev := ""
		for _, page := range strings.Fields(chain.pages) {
			file := artisanFile(chain.id, page)
			if prev != "" && !hasBypass(pages[prev], artisanScript+file) {
				return fmt.Errorf("missing artisan link %s to %s", prev, file)
			}
			prev = file
		}
	}
	p.orcPages[418] = pages
	p.report.Artisan = true
	return nil
}

func (p *gamePack) enableArtisan(root string) error {
	dir := filepath.Join(root, "data")
	masters := []int32{30499, 30504, 30595, 32093}
	if err := p.loadDwarfMasters(dir, blacksmithScript, 56, masters); err != nil {
		return err
	}
	folders := map[int32]string{30531: "", 32052: "", 31963: "merchant", 30298: "trainer", 30317: "trainer", 30527: "trainer", 31956: "warehouse"}
	for _, id := range masters {
		folders[id] = "villagemaster"
	}
	seen := map[int32]bool{}
	for _, group := range p.npcs {
		for _, n := range group {
			id := n.data.ID
			folder, ok := folders[id]
			if !ok {
				continue
			}
			if folder != "" {
				if err := n.data.loadPagesFrom(dir, folder); err != nil {
					return err
				}
			}
			cmd := "Script"
			if folder == "villagemaster" {
				cmd = blacksmithScript
			}
			if !hasBypass(n.data.pages[0], cmd) {
				return fmt.Errorf("missing artisan menu %d", id)
			}
			seen[id] = true
		}
	}
	if len(seen) != len(folders) {
		return fmt.Errorf("incomplete artisan spawns %v", seen)
	}
	return nil
}

func (s fighterState) artisan(e pathEvent, class, level int32) (fighterState, string) {
	if e.cmd == "Script" {
		return s, artisanTalk[e.npc][s.stage]
	}
	if e.cmd == pathKill {
		if class != 53 || e.roll < 0 {
			return s, ""
		}
		switch {
		case s.stage == 1 && s.items[0] == 1:
			if e.npc == 20389 && e.roll < 7 && s.items[3] < 10 {
				s.items[3]++
			}
			if e.npc == 20390 && e.roll < 5 && s.items[4] < 2 {
				s.items[4]++
			}
			if s.items[3] == 10 && s.items[4] == 2 {
				s.stage = 2
			}
		case s.stage == 5 && s.items[6] == 1 && e.npc == 20017 && e.roll < 2:
			s.stage, s.items[7] = 6, 1
		}
		return s, ""
	}
	page := ""
	for _, chain := range artisanChains {
		if chain.id != e.npc || chain.stage != s.stage {
			continue
		}
		for _, target := range strings.Fields(chain.pages)[1:] {
			if e.cmd == artisanScript+artisanFile(e.npc, target) {
				page = target
				break
			}
		}
	}
	if page == "" {
		return s, ""
	}
	if s.stage == 0 {
		switch {
		case class == 56:
			return s, "02a"
		case class != 53:
			return s, "02"
		case level < 19:
			return s, "03"
		case s.items[9] != 0:
			return s, "04"
		}
		if page == "06" {
			s.stage, s.items[0] = 1, 1
		}
		return s, page
	}
	if class != 53 || s.items[9] != 0 {
		return s, ""
	}
	switch e.cmd {
	case artisanScript + "30527-08a.htm", artisanScript + "30527-08b.htm":
		if s.items[0] != 1 || s.items[3] != 10 || s.items[4] != 2 {
			return s, ""
		}
		s.items[0], s.items[3], s.items[4] = 0, 0, 0
		s.stage = 8
		if page == "08a" {
			s.stage, s.items[1] = 3, 1
		}
	case artisanScript + "30317-04.htm", artisanScript + "30317-07.htm":
		if s.items[1] != 1 {
			return s, ""
		}
		s.stage, s.items[5] = 4, 1
	case artisanScript + "30298-03.htm":
		if s.items[5] != 1 {
			return s, ""
		}
		s.stage, s.items[5], s.items[6] = 5, 0, 1
	case artisanScript + "30298-06.htm":
		if s.items[6] != 1 || s.items[7] != 1 {
			return s, ""
		}
		s.stage, s.items[6], s.items[7], s.items[2], s.items[8] = 7, 0, 0, 1, 1
	case artisanScript + "32052-06.htm":
		s.stage = 9
	// CT0 links directly to 03 (Lockirin referral). 04 is only reachable on a repeat visit.
	case artisanScript + "31963-03.htm":
		s.stage = 10
	case artisanScript + "31963-05.htm":
		s.stage = 11
	case artisanScript + "31963-07.htm":
		s.stage = 12
	case artisanScript + "30317-10.htm", artisanScript + "30317-12.htm", artisanScript + "30531-05.htm", artisanScript + "32052-11.htm", artisanScript + "31963-10.htm", artisanScript + "31956-04.htm":
		if s.stage == 7 && (s.items[1] != 1 || s.items[2] != 1 || s.items[8] != 1) {
			return s, ""
		}
		s = fighterState{items: pathItems{9: 1}}
	}
	return s, page
}
