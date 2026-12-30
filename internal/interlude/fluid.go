// Adapted from CT0 Q00426_QuestForFishingShot. See NOTICE.
package interlude

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"l2solo/internal/gamedata"
)

const sweetFluid = 7586
const shotQuestName = "Q00426_QuestForFishingShot"
const shotScript = "Script " + shotQuestName + " "

type shotQuest struct {
	pages    map[string]string
	exchange fishExchange
}

func (r fluidRule) amount(roll int) int32 {
	// Java getRandom(1000) <= chance, including zero.
	if roll <= r.chance {
		return r.base + 1
	}
	return r.base
}

func (p *gamePack) loadShotQuest(root string) error {
	dir := filepath.Join(root, "data/scripts/quests", shotQuestName)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	} else if err != nil {
		return err
	}
	q := &shotQuest{pages: map[string]string{}}
	for i := 1; i <= 48; i++ {
		if i == 2 {
			continue
		}
		name := fmt.Sprintf("%02d.htm", i)
		html, err := pathHTML(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		q.pages[name] = html
	}
	raw, err := os.ReadFile(filepath.Join(root, "extra/multisell/426.xml.json"))
	if err != nil {
		return err
	}
	if err = gamedata.DecodeDefinition(raw, &q.exchange); err != nil {
		return err
	}
	if len(q.exchange.Rows) != 6 || !hasBypass(q.pages["01.htm"], shotScript+"03.htm") || !hasBypass(q.pages["05.htm"], "npc_%objectId%_multisell 426") {
		return fmt.Errorf("invalid quest 426 exchange or dialog")
	}
	if err = p.buildFishList(root, &q.exchange, 426); err != nil {
		return err
	}
	found := false
	for _, group := range p.npcs {
		for _, n := range group {
			if n.data.Type == "Fisherman" && q.offers(n.data.ID) && hasBypass(n.data.pages[0], "Script") {
				found = true
			}
		}
	}
	if !found {
		return fmt.Errorf("no spawned quest 426 fisherman with quest menu")
	}
	d := p.defs[sweetFluid]
	d.noSale = true
	p.defs[sweetFluid] = d
	p.fishing.shots = q
	p.report.QuestForFishingShot = true
	return nil
}

// The exchange XML also lists 31616, but the Java quest only registers these 22 NPCs.
func (q *shotQuest) offers(id int32) bool {
	return (id >= 31562 && id <= 31579 || id == 31696 || id == 31697 || id == 31989 || id == 32007) && slices.Contains(q.exchange.NPCs, id)
}

func (s *play) shotTalk(n *npc, cmd string) error {
	q := s.game.fishing.shots
	if !s.ownsCharacter() || n != s.pageSource || n != s.serviceNPC() || !q.offers(n.data.ID) || !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	name := strings.TrimPrefix(cmd, shotScript)
	active := s.journal[426] == 1
	switch name {
	case "Script", "talk":
		name = "01.htm"
		if active {
			name = "04.htm"
			if s.count(sweetFluid) > 0 {
				name = "05.htm"
			}
		}
	case "03.htm":
		if active {
			return s.send(packet{37})
		}
		if err := s.updateFluid(1, 0); err != nil {
			return err
		}
	case "08.htm":
		if !active {
			return s.send(packet{37})
		}
		if err := s.updateFluid(0, 0); err != nil {
			return err
		}
	default:
		if !active || q.pages[name] == "" {
			return s.send(packet{37})
		}
	}
	return s.showPage(n, q.pages[name])
}

func (s *play) updateFluid(next, gain int32) error {
	if !s.ownsCharacter() {
		return s.send(packet{37})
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
	if err = c.lockPath(ctx, tx, 426, sweetFluid, &stage, before, &class, &xp, &sp, nil, nil); err != nil {
		return err
	}
	if stage != s.journal[426] || before[0] > math.MaxInt32-gain {
		return s.send(packet{37})
	}
	amount := before[0] + gain
	if next == 0 {
		amount = 0
	}
	if _, err = c.commitPath(ctx, tx, 426, sweetFluid, stage, next, before, []int32{amount}, 0, 0); err != nil {
		return err
	}
	return s.syncPathQuest(ctx, 426, next, false, next == 0, gain > 0)
}
