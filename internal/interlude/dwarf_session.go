// Adapted from CT0 dwarf trials and AbstractSagaQuest. See NOTICE.
package interlude

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"l2solo/internal/storage"
)

type dwarfStep struct {
	credit                    *trialKill
	proof                     *clanTrial
	oath                      oathContext
	forest                    forestStatus
	choice                    destinyChoice
	sub                       bool
	bit                       int32
	q, n, stage, class, level int32
	race                      int32
	pavelDone                 bool
	baitCompleted             bool
	formalStage               int32
	noviceAwards              int
	wandEquipped              bool
	repeatAward               bool
	first, spoiled            bool
	action, page              string
	items, delta              map[int32]int32
	xp                        int64
	sp, profession, spawn     int32
	teleport                  bool
	roll                      func(int) int
}

func (x *dwarfStep) count(id int32) int32 { return x.items[id] + x.delta[id] }
func (x *dwarfStep) has(ids ...int32) bool {
	for _, id := range ids {
		if x.count(id) < 1 {
			return false
		}
	}
	return true
}
func (x *dwarfStep) swap(ids ...int32) {
	for _, id := range ids {
		if id < 0 {
			x.delta[-id]--
		} else {
			x.delta[id]++
		}
	}
}
func (x *dwarfStep) clear(ids ...int32) {
	for _, id := range ids {
		x.delta[id] = -x.items[id]
	}
}
func (x *dwarfStep) finish(mark int32, xp int64, sp int32) {
	x.stage = -1
	x.xp = xp
	x.sp = sp
	x.swap(mark)
}
func (x *dwarfStep) start(page string, diamonds int32) {
	x.stage = 1
	if x.first {
		x.page = page
		x.delta[7562] = diamonds
	}
}
func dwarfCond(q, stage int32) int32 {
	if q == 118 {
		return oathCondition(stage)
	}
	if q == 116 && stage == winterPaid {
		return 1
	}
	if q == 115 && stage > 700 && stage <= 731 {
		return 7
	}
	if q == 120 {
		return researchCondition(stage)
	}
	if q == 114 {
		return managerCondition(stage)
	}
	if q == 102 && stage > medicineBase && stage < medicineBase+allMedicines {
		return 5
	}
	if q == 24 {
		return inhabitantsCond(stage)
	}
	if q == 22 {
		switch stage {
		case 908, 909:
			return 9
		case 1011:
			return 10
		}
	}
	if q == 21 {
		switch {
		case stage == 103:
			return 3
		case stage >= 601 && stage <= 606:
			return 6
		}
	}
	if q == 348 && stage >= 100000 && stage <= 180000 {
		return 24
	}
	if q == 234 && stage > 10000 {
		return 10
	}
	if q == 242 && (stage > 400 && stage < 415 || stage > 900 && stage < 915) {
		return stage / 100
	}
	if (q == 609 || q == 615) && stage == 102 {
		return 2
	}
	if stage == 1701 && (q == 99 || q == 100) {
		return 17
	}
	if q == 231 && stage == 101 {
		return 1
	}
	if (q == 99 || q == 100) && stage >= 601 && stage <= 609 {
		return 6
	}
	return stage
}
func dwarfClass(q, c int32) bool {
	if darkVillage[q].start != 0 {
		return true
	}
	if clanProof(q) || northernQuest(q) || destinyQuest(q) {
		return true
	}
	switch q {
	case 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 27, 28, 29, 30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 42, 43, 44, 45, 46, 47, 48, 49, 50, 51, 52, 53, 101, 102, 103, 104, 105, 106, 107, 108, 109, 110, 111, 115, 116, 117, 118, 605, 609, 611, 615, 624, 631:
		// These quests check level and alliance marks, never the player class.
		return true
	case 216, 221:
		return c == 54 || c == 56
	case 225:
		return c == 54
	case 231:
		return c == 56
	case 99:
		return c == 55
	case 100:
		return c == 57
	}
	return false
}
func (s *play) dwarfDialog(cmd string) (bool, error) {
	n := s.serviceNPC()
	if n == nil || !s.ownsCharacter() || n != s.pageSource || !hasBypass(s.page, cmd) {
		return false, nil
	}
	if n.tomb != nil && n.data.ID == 31452 {
		if !s.inTombWith(n, s.commandTime()) {
			return true, s.send(packet{37})
		}
		pages := s.game.dwarves.ghostPages
		switch cmd {
		case "Script":
			if s.journal[620] == 2 {
				return true, s.showPage(n, pages["31452-02.htm"])
			}
			return true, s.showPage(n, pages["31452-01.htm"])
		case "Script Q00620_FourGoblets 31452-05.htm":
			k := "31452-05.htm"
			if s.pathRoll(2) == 0 {
				k = fmt.Sprintf("31452-%02d.htm", 3+s.pathRoll(2))
			}
			return true, s.showPage(n, pages[k])
		case "Script Q00620_FourGoblets EXIT":
			s.pageSource = nil
			s.page = ""
			return true, s.travelTo(point{169590, -90218, -2914}, 0)
		}
		return true, s.send(packet{37})
	}
	if cmd == tombGateCommand && s.game.dwarves.gatePages[n.data.ID] != "" {
		return true, s.openTombGate(n, s.commandTime())
	}
	if pages := s.game.dwarves.managers[n.data.ID]; pages != nil {
		switch cmd {
		case "Script":
			return true, s.showPage(n, pages["quest"])
		case tombEnter:
			return true, s.enterTomb(n, pages)
		}
		return false, nil
	}
	if n.data.ID == 30556 && n != s.game.currentToma(time.Now()) {
		return true, s.send(packet{37})
	}
	if n.dwarfOwner != 0 {
		w := &s.game.spirits
		w.mu.Lock()
		end := w.live[n]
		w.mu.Unlock()
		if n.dwarfOwner != s.actor.id || !time.Now().Before(end) {
			return true, s.send(packet{37})
		}
	}
	sharedArtisan := (n.data.ID == 32052 || n.data.ID == 30298) && s.game.report.OrcPaths && s.game.report.Artisan && artisanTalk[n.data.ID][s.journal[418]] != ""
	if sharedArtisan && cmd == artisanScript+"talk" {
		return true, s.fighterEvent(418, pathEvent{npc: n.data.ID, cmd: "Script"}, n)
	}
	var matches []dwarfQuest
	for _, q := range dwarfQuests {
		if q.id == 114 && n.data.ID == managerNewyear && s.journal[114] != 21 && s.journal[114] != 22 {
			continue
		}
		// Moira must still accept the final novice profession hand-ins.
		if q.id == 113 && n.data.ID == 31979 && s.moiraProfession() {
			continue
		}
		// Do not hide either mandatory Testimony of Trust hand-in at Thifiell.
		if q.id == 106 && n.data.ID == 30358 && (s.journal[217] == 4 || s.journal[217] == 8) {
			continue
		}
		// Gallint must accept Lionel's book before offering Spirit of Mirrors.
		if q.id == 104 && n.data.ID == 30017 && s.journal[405] == 4 && s.game.clericPages != nil && s.count(firstLetter+lionelBook) == 1 {
			continue
		}
		if q.start == n.data.ID && homeQuest(q.id) && s.journal[q.id] == 0 && q.id != 45+s.homeRace(s.selected.ClassID) {
			continue
		}
		completedTruth := q.id == 21 && s.journal[21] < 0 && n.data.ID == 31328
		completedLidia := q.id == 23 && s.journal[23] < 0 && n.data.ID == 31386
		completedForest := q.id == 24 && s.journal[24] < 0 && n.data.ID == 31522
		available := q.id == 501 && n.data.ID == 30757 || completedLidia || completedForest || s.journal[q.id] > 0 || q.start == n.data.ID || completedTruth
		if !available || !s.game.dwarves.talks[q.id][n.data.ID] || !dwarfClass(q.id, s.selected.ClassID) {
			continue
		}
		if cmd == "Script" {
			matches = append(matches, q)
			continue
		}
		prefix := "Script " + q.name + " "
		if strings.HasPrefix(cmd, prefix) {
			return true, s.dwarfTalk(n, q, strings.TrimPrefix(cmd, prefix))
		}
	}
	// Both quests can change inventory on a plain talk. Require an explicit
	// choice while both are available at Bolter.
	if n.data.ID == brunon && s.journal[5] > 0 && s.game.stories["30526-01"] != "" {
		if cmd == "Script "+minersFavor+" talk" {
			return true, s.applyStoryStep(n, 5, s.minersTalk(brunon, s.base().level, ""))
		}
		if len(matches) > 0 {
			matches = append(matches, dwarfQuest{id: 5, name: minersFavor, start: bolter})
		}
	}
	if n.data.ID == bolter && s.game.stories["30554-02"] != "" && s.journal[5] >= 0 {
		if cmd == "Script "+minersFavor+" talk" {
			return true, s.applyStoryStep(n, 5, s.minersTalk(bolter, s.base().level, ""))
		}
		if len(matches) > 0 {
			matches = append(matches, dwarfQuest{id: 5, name: minersFavor, start: bolter})
		}
	}
	if n.data.ID == 30533 && len(matches) > 0 && s.journal[10] >= 0 && s.game.stories[intoWorld+"/30533-01"] != "" {
		matches = append(matches, dwarfQuest{id: 10, name: intoWorld, start: 30533})
	}
	if len(matches) > 0 && cmd == "Script" && n.data.ID == 30091 && s.game.wolf != nil && s.journal[419] >= 2 {
		matches = append(matches, dwarfQuest{id: 419, name: wolfName})
	}
	if len(matches) > 0 && cmd == "Script" && n.data.Type == "Fisherman" && s.game.report.QuestForFishingShot && s.game.fishing.shots.offers(n.data.ID) {
		matches = append(matches, dwarfQuest{id: 426, name: shotQuestName, start: n.data.ID})
	}
	if len(matches) > 0 && cmd == "Script" {
		if sharedArtisan {
			matches = append(matches, dwarfQuest{id: 418, name: artisanName})
		}
		if n.data.ID == 30116 && s.duty != nil && s.journal[212] > 0 {
			matches = append(matches, dwarfQuest{id: 212, name: strings.TrimSpace(strings.TrimPrefix(dutyScript, "Script "))})
		}
		if n.data.ID == 30829 && s.game.wing != nil {
			matches = append(matches, dwarfQuest{id: 420, name: strings.TrimSpace(strings.TrimPrefix(wingScript, "Script "))})
		}
		if n.data.ID == 30334 && s.journal[407] == 2 && s.game.hasFighterPath(407) {
			matches = append(matches, dwarfQuest{id: 407, name: elfScoutName})
		}
		if n.data.ID == 30332 && s.knight != nil && s.knight.saved.Count(1271) > 0 {
			matches = append(matches, dwarfQuest{id: 402, name: strings.TrimSpace(strings.TrimPrefix(knightScript, "Script "))})
		}
	}
	if len(matches) == 1 {
		return true, s.dwarfTalk(n, matches[0], "talk")
	}
	if len(matches) > 1 {
		h := "<html><body>"
		for _, q := range matches {
			h += fmt.Sprintf(`<a action="bypass Script %s talk">%s</a><br>`, q.name, q.name)
		}
		return true, s.showPage(n, h+"</body></html>")
	}
	return false, nil
}
func (s *play) dwarfTalk(n *npc, q dwarfQuest, a string) error {
	if q.id == 503 && n.data.ID == 30765 {
		w := &s.game.spirits
		w.mu.Lock()
		end := w.live[n]
		w.mu.Unlock()
		if !s.commandTime().Before(end) {
			return s.send(packet{37})
		}
	}
	if q.id == 118 && n.data.ID == 30298 {
		if a == "30298-10.html" || a == "sponsor" {
			return s.oathTalk(n, a)
		}
		if a == "talk" && s.actor.clan.id != 0 {
			ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
			defer cancel()
			id, err := s.oathPartner(ctx, s.game.db, true, false)
			if err != nil {
				return err
			}
			if id != 0 {
				return s.oathTalk(n, "sponsor")
			}
		}
	}
	if s.journal[q.id] < 0 {
		if q.id == 119 {
			return s.showPage(n, s.game.dwarves.pages[119]["31453-00b.htm"])
		}
		if q.id == 23 && n.data.ID == 31386 {
			return s.showPage(n, s.game.dwarves.pages[23]["31386-04.htm"])
		}
		if q.id == 24 && n.data.ID == 31522 {
			return s.showPage(n, s.game.dwarves.pages[24]["31522-22.htm"])
		}
		if q.id == 21 && n.data.ID == 31328 {
			return s.showPage(n, s.game.dwarves.pages[21]["31328-06.htm"])
		}
		return s.showPage(n, s.game.stories["alreadycompleted"])
	}
	x := dwarfStep{q: q.id, n: n.data.ID, action: a, choice: s.choice, bit: n.soulBit}
	if (x.n >= 31027 && x.n <= 31030 || x.n == 31747) && !s.liveDestiny(n) {
		return s.send(packet{37})
	}
	var err error
	if q.id == 23 && (x.n == 31523 || x.n == 31524) || q.id == 22 && (x.n == 31334 || x.n == 31527 || x.n == 31528) {
		err = s.forestDialog(n, &x)
	} else if clanProof(q.id) {
		err = s.trialStep(&x, n)
	} else if q.id == 118 {
		err = s.oathStep(&x, n)
	} else {
		err = s.runDwarf(&x)
	}
	if err != nil {
		return s.exchangeResult(err)
	}
	if n.dwarfOwner != 0 && x.stage == 18 && (q.id == 225 || q.id == 99 || q.id == 100) {
		s.game.spirits.claim(n, time.Now())
	}
	if x.teleport {
		return nil
	}
	// The detector changes hands on plain talk. Java returns no HTML here.
	if q.id == 114 && x.n == managerStone && x.action == "talk" && dwarfCond(114, x.stage) == 18 && x.page == "" {
		s.page = ""
		return nil
	}
	if q.id == 120 {
		if err := s.researchEffect(n, x.page); err != nil {
			return err
		}
	}
	if q.id == 32 && x.page == "30094-13.htm" {
		if err := s.send(packet{0x98}.ints(0).text("ItemSound.quest_middle").zero(24)); err != nil {
			return err
		}
	}
	h := s.game.dwarves.pages[q.id][x.page]
	if destinyQuest(q.id) {
		s.choice = x.choice
		if x.n == 31747 && x.stage == 11 {
			s.game.spirits.claim(n, time.Now())
		}
		if x.q == 234 && strings.Contains(h, "%weaponname%") {
			name := fmt.Sprint(x.choice.weapon)
			if s.game.catalog != nil {
				if item, ok := s.game.catalog.Lookup(x.choice.weapon); ok {
					name = item.Name
				}
			}
			h = strings.ReplaceAll(h, "%weaponname%", name)
		}
	}
	if h == "" {
		h = s.game.stories["noquest"]
	}
	return s.showPage(n, h)
}
func (s *play) dwarfKill(n *npc, spoiled bool) error {
	return s.dwarfKillAt(n, spoiled, time.Now())
}

func (s *play) dwarfKillAt(n *npc, spoiled bool, now time.Time) error {
	if s.game.dwarves != nil && s.game.dwarves.pages[503] != nil {
		if id := n.data.ID; id >= 27178 && id <= 27180 {
			s.game.spirits.claim(n, s.commandTime())
		}
		if r, ok := ambitionDrops[n.data.ID]; ok {
			if err := s.ambitionKill(n, r); err != nil {
				return err
			}
		}
	}
	if s.game.dwarves != nil && s.game.dwarves.pages[501] != nil && s.journal[501] > 0 && (allianceHerb(n.data.ID) != 0 || n.data.ID >= 27173 && n.data.ID <= 27177) {
		if err := s.trialStep(&dwarfStep{q: 501, n: n.data.ID, action: "kill"}, n); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	if n.dwarfOwner != 0 {
		if s.actor.id != n.dwarfOwner {
			return nil
		}
		_, live := s.game.spirits.claim(n, time.Now())
		if !live {
			return nil
		}
	}
	if n.tomb == nil && relicMob(n.data.ID) && s.game.dwarves != nil && s.game.dwarves.pages[619] != nil {
		if err := s.relicKill(n); err != nil {
			return err
		}
	}
	if s.game.dwarves != nil && s.game.dwarves.pages[118] != nil && ((s.journal[118] == 1 || s.journal[118] == 2 && s.count(8062) < 10) && n.data.ID >= 20919 && n.data.ID <= 20921 || (s.journal[118] == 7 || s.journal[118] == 8 && s.count(8063) < 8) && n.data.ID == 20927) {
		if err := s.oathStep(&dwarfStep{q: 118, n: n.data.ID, action: "kill"}, n); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	if (n.data.ID == 22023 || n.data.ID == 22024) && s.game.dwarves != nil && s.game.dwarves.pages[117] != nil {
		if err := s.oceanKill(n); err != nil {
			return err
		}
	}
	if drop, ok := elrokianDrops[n.data.ID]; ok && s.game.dwarves != nil && s.game.dwarves.pages[111] != nil {
		if err := s.elrokianKill(n, drop); err != nil {
			return err
		}
	}
	if item := sepulcherGoblet(n.data.ID); n.tomb == nil && item != 0 && s.game.dwarves != nil && s.game.dwarves.pages[620] != nil {
		return s.awardGoblets(item)
	}
	if q := villageKills[n.data.ID]; q == 103 && s.game.darkPages[103] == nil && s.game.dwarves != nil && s.game.dwarves.pages[103] != nil {
		if err := s.craftsmanKill(n); err != nil {
			return err
		}
	} else if q == 107 && (s.journal[q] == 2 || s.journal[q] == 4 || s.journal[q] == 6) ||
		q == 108 && (s.journal[q] == 5 || s.journal[q] == 11) && distance3(position(s.selected), n.location()) <= float64(1500+s.actor.questRadius+int(n.data.Radius.Value)) ||
		q == 105 && (s.journal[q] == 1 || s.journal[q] == 3) ||
		q == 106 && s.game.darkPages[106] == nil && s.journal[q] == 2 && distance3(position(s.selected), n.location()) <= float64(1500+s.actor.questRadius+int(n.data.Radius.Value)) ||
		q == 104 && s.journal[q] > 0 || (q == 101 || q == 102) && s.journal[q] == 2 {
		if err := s.runDwarf(&dwarfStep{q: q, n: n.data.ID, action: "kill"}); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	if q := familyHunt(n.data.ID); q != 0 && s.journal[q] == 2 {
		if err := s.runDwarf(&dwarfStep{q: q, n: n.data.ID, action: "kill"}); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	if err := s.gludioKill(n); err != nil {
		return err
	}
	if drop, ok := formalHunts[n.data.ID]; ok && s.game.dwarves.pages[drop.quest] != nil {
		c := s.questRecipient(func(a *participant) *sealRun { return a.formal[drop.quest-34].Load() })
		if c.run != nil && !c.run.ready.Load() && s.pathRoll(2) == 0 {
			if err := s.collectQuest(c, drop.quest, drop.item, drop.stage, drop.limit); err != nil {
				return err
			}
		}
	}
	if n.data.ID == 20135 && s.game.dwarves.pages[32] != nil {
		return s.collectQuest(s.herbRecipient(n), 32, 7166, 3, 20)
	}
	for i := range baitRoutes {
		r := &baitRoutes[i]
		if n.data.ID == r.monster && s.game.dwarves.pages[r.prerequisite] != nil {
			return s.baitKill(r)
		}
	}
	if n.data.ID == managerGolem {
		if n.dwarfOwner == s.actor.id && s.journal[114] == 10 {
			return s.runDwarf(&dwarfStep{q: 114, n: managerGolem, action: "kill"})
		}
		return nil
	}
	if n.data.ID == 27218 {
		if n != s.hidingNPC || s.journal[25] != 7 {
			return nil
		}
		if err := s.runDwarf(&dwarfStep{q: 25, n: 27218, action: "kill"}); err != nil {
			return err
		}
		if s.journal[25] == 8 {
			s.forestSpeech(n, 25, 1)
		}
		return nil
	}
	if s.game.dwarves.destiny {
		if err := s.destinyKill(n); err != nil {
			return err
		}
	}
	if n.data.Type == "FeedableBeast" && n.respawn == 0 {
		s.game.spirits.claim(n, time.Now())
		if s.career != nil {
			s.removeCareerNPC(n)
		}
	}
	if meatChance(n.data.ID) > 0 {
		return s.farmKill(n)
	}
	if totemMob(n.data.ID) && s.journal[24] == 9 {
		return s.runDwarf(&dwarfStep{q: 24, n: n.data.ID, action: "kill"})
	}
	if skullMob(n.data.ID) && s.journal[22] == 4 && distance3(position(s.selected), n.location()) <= 1500 {
		return s.runDwarf(&dwarfStep{q: 22, n: n.data.ID, action: "kill"})
	}
	if !dwarfHunt(n.data.ID) && !dwarfQuestMonster(n.data.ID) {
		return nil
	}
	for _, q := range dwarfQuests {
		if q.id >= 11 && q.id <= 25 || q.id >= 31 && q.id <= 39 || familyRoutes[q.id] != nil || homeQuest(q.id) || northernQuest(q.id) || villageOrIsland(q.id) || baitFor(q.id) != nil {
			continue
		}
		if destinyQuest(q.id) || s.journal[q.id] <= 0 || !dwarfClass(q.id, s.selected.ClassID) {
			continue
		}
		if supplyMob(n.data.ID) != (q.id >= 600) || q.id == 609 || q.id == 615 || ((q.id == 605 || q.id == 611) && s.journal[q.id] != 1) {
			continue
		}
		// Do not charge a second set of marks while the Archon is alive.
		if d, ok := dwarfSagas[q.id]; ok && n.data.ID >= 21646 && n.data.ID <= 21651 && s.count(d.items[3]) >= 700 {
			for _, mob := range s.game.temporaryNPCs(time.Now()) {
				if mob.dwarfOwner == s.actor.id && mob.data.ID == d.mobs[1] {
					return nil
				}
			}
		}
		if warsmithTrial(q.id) {
			s.queueTrialKill(n, int(q.id), now, 0, 0, spoiled)
			continue
		}
		x := dwarfStep{q: q.id, n: n.data.ID, action: "kill", spoiled: spoiled}
		if err := s.runDwarf(&x); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	return nil
}
func (x *dwarfStep) fullBag() bool {
	return clanProof(x.q) || darkVillage[x.q].start != 0 || formalSteps[x.q] != nil || x.q == 38 || x.q == 39 || familyRoutes[x.q] != nil || homeQuest(x.q) || northernQuest(x.q) || villageOrIsland(x.q)
}
func (x *dwarfStep) resolve() {
	if x.q == 503 {
		x.ambition()
		return
	}
	if x.q == 501 {
		x.allianceProof()
		return
	}
	if x.action == "abort" {
		// These parts consume a unique invitation at start. The preceding
		// non-repeatable quest cannot issue a replacement after cancellation.
		if letter := soulLetter(x.q); letter != 0 && x.stage > 0 && !x.has(letter) {
			x.swap(letter)
		}
		x.stage = 0
		return
	}
	if destinyQuest(x.q) {
		x.destiny()
		return
	}
	if x.action != "kill" && x.action != "talk" {
		x.page = x.action
	}
	switch x.q {
	case 165, 166, 167, 168, 169, 170:
		x.darkErrand()
	case 3:
		x.sealTalk()
	case 8:
		x.adventureBegins()
	case 619:
		x.relicsOfEmpire()
	case 620:
		x.fourGoblets()
	case 119:
		x.lastPrince()
	case 120:
		x.pavelResearch()
	case 121:
		x.pavelGiant()
	case 114:
		x.oldManager()
	case 112, 113:
		x.northernDelivery()
	case 101:
		x.solidarity()
	case 102:
		x.spores()
	case 103:
		x.craftsman()
	case 104:
		x.mirrors()
	case 107:
		x.merciless()
	case 108:
		x.diamondFuss()
	case 109:
		x.searchNest()
	case 110:
		x.primevalIsle()
	case 115:
		x.otherTruth()
	case 116:
		x.winterGoods()
	case 117:
		x.oceanStars()
	case 118:
		x.leadAndBeLed()
	case 111:
		x.huntersProof()
	case 105:
		x.skirmish()
	case 106:
		x.forgottenTruth()
	case 15:
		x.sweetWhispers()
	case 16:
		x.comingDarkness()
	case 17:
		x.lightAndDarkness()
	case 18:
		x.goldenRam()
	case 19:
		x.pastureland()
	case 20:
		x.bringUpWithLove()
	case 21:
		x.hiddenTruth()
	case 23:
		x.lidia()
	case 33, 34, 35, 36, 37:
		x.formal()
	case 45, 46, 47, 48, 49:
		x.home(x.race)
	case 42, 43, 44:
		x.family(familyRoutes[x.q])
	case 38:
		x.dragonFangs()
	case 39:
		x.redEyedInvaders()
	case 31:
		x.swamp()
	case 32:
		x.obviousLie()
	case 27, 28, 29, 30, 50, 51, 52, 53:
		x.baitQuest(baitFor(x.q))
	case 25:
		x.hidingTruth()
	case 24:
		x.inhabitants()
	case 22:
		x.tragedy()
	case 13, 14:
		x.deliver(deliveries[x.q])
	case 11, 12:
		x.meeting(meetings[x.q])
	case 605, 611:
		x.alliance()
	case 609, 615:
		x.wisdom()
	case 631:
		x.farmMeat()
	case 624:
		x.ingredients()
	case 216:
		x.guild()
	case 221:
		x.prosperity()
	case 225:
		x.searcher()
	case 231:
		x.maestroTest()
	case 99, 100:
		x.saga()
	}
	if x.q >= 200 && x.q < 600 && x.page != "" && !strings.HasSuffix(x.page, ".htm") {
		x.page = fmt.Sprintf("%d-%s.htm", x.n, x.page)
	}
}
func (x *dwarfStep) cleanup() {
	for id := range x.items {
		var remove bool
		switch x.q {
		case 165:
			remove = id == 1160
		case 166:
			remove = id >= 1088 && id <= 1091
		case 167:
			remove = id == 1076 || id == 1106
		case 168:
			remove = id >= 1153 && id <= 1157
		case 169:
			remove = id == 1030 || id == 1031
		case 170:
			remove = id == 1046
		case 3:
			remove = id >= 1081 && id <= 1083
		case 8:
			remove = id == 7573
		case 503:
			remove = id >= 3839 && id <= 3847 || id >= 3866 && id <= 3869
		case 501:
			remove = id >= 3832 && id <= 3837 || id == 3872 || id == 3873
		case 108:
			remove = id >= 1559 && id <= 1571
		case 107:
			remove = id >= 1553 && id <= 1558
		case 109:
			remove = id == 8083
		case 110:
			remove = id == 8777
		case 115:
			remove = id >= 8079 && id <= 8082
		case 116:
			remove = id == 8098
		case 117:
			remove = id == 8495 || id == 8488
		case 118:
			remove = id == 8062 || id == 8063
		case 111:
			remove = id >= 8768 && id <= 8773
		case 619:
			remove = id == 7254
		case 620:
			remove = id >= 7255 && id <= 7259 || id == 7261
		case 119:
			remove = id == 7262
		case 120:
			remove = id >= 8058 && id <= 8060 || id >= 8290 && id <= 8292
		case 114:
			remove = id == 8090 || id == 8091 || id >= 8287 && id <= 8289
		case 113:
			remove = id == 8086
		case 103:
			remove = id >= 968 && id <= 974 || id == 1107
		case 105:
			remove = id >= 1836 && id <= 1845
		case 106:
			remove = id >= 984 && id <= 988
		case 104:
			remove = id == 748 || id >= 1135 && id <= 1137
		case 101:
			remove = id >= 739 && id <= 742 || id == 796 || id == 937
		case 102:
			remove = id == 746 || id >= 964 && id <= 966 || id >= 1130 && id <= 1134
		case 16:
			remove = id == sealCrystal
		case 17:
			remove = id == saintBlood
		case 18:
			remove = id == supplyBox
		case 19:
			remove = id == youngMeat
		case 20:
			remove = id == jewelOfInnocence
		case 21:
			remove = id == 7140
		case 23:
			remove = id == 7063 || id == 7064 || id == 7149 || id == 7150
		case 35:
			remove = id == 7162
		case 36:
			remove = id == 7163
		case 34:
			remove = id == 7528 || id == 7161
		case 37:
			remove = id == 7159 || id == 7160 || id == 7164
		case 31:
			remove = id == 7252
		case 38:
			remove = id >= 7173 && id <= 7177
		case 39:
			remove = id >= 7178 && id <= 7181
		case 42, 43, 44:
			r := familyRoutes[x.q]
			remove = id == r.mapID || id == r.piece
		case 45, 46, 47, 48, 49:
			remove = id >= 7563 && id <= 7568
		case 32:
			remove = id == 7165 || id == 7166
		case 27, 28, 29, 30:
			remove = id == baitFor(x.q).parcel
		case 50, 51, 52, 53:
			remove = id == baitFor(x.q).material
		case 25:
			remove = id >= 7155 && id <= 7158
		case 24:
			remove = id == 7065 || id == 7148 || id >= 7151 && id <= 7154
		case 22:
			// Innocentin's letter (7143) is not a registered quest item in Java.
			remove = id >= 7141 && id <= 7147 && id != 7143
		case 13, 14:
			remove = id == deliveries[x.q].item
		case 11, 12:
			remove = id == meetings[x.q].box
		case 348:
			remove = id >= 4287 && id <= 4294 || id >= 4397 && id <= 4399
		case 234:
			remove = id == 4665 || id == 4673
		case 235:
			remove = id == 5905 || id >= 6318 && id <= 6322
		case 373:
			remove = id == 5904 || id == 6317
		case 241:
			remove = id >= 7587 && id <= 7589 || id >= 7597 && id <= 7599
		case 242:
			remove = id == 7590 || id == 7595 || id == 7596
		case 246:
			remove = id >= 7591 && id <= 7594
		case 631:
			remove = id == 7546
		case 605, 611:
			remove = id == routeFor(x.q).badge
		case 609, 615:
			remove = id == routeFor(x.q).totem
		case 624:
			remove = id >= 7202 && id <= 7204
		case 216:
			remove = id >= 3120 && id <= 3139 || id == 3024 || id == 3025
		case 221:
			remove = id >= 3239 && id <= 3275 || id == 3428
		case 225:
			remove = id >= 2784 && id <= 2808
		case 231:
			remove = id >= 2864 && id <= 2866 || id >= 2868 && id <= 2878 || id == 2916
		case 99, 100:
			remove = sagaOwned(x.q, id)
		}
		if remove {
			x.clear(id)
		}
	}
}
func (s *play) runDwarf(x *dwarfStep) error {
	if clanProof(x.q) {
		return s.trialStep(x, nil)
	}
	return s.runDwarfWith(x, s.exchange)
}

func (s *play) runDwarfCredit(c *trialKill) error {
	if c == nil || !warsmithTrial(int32(c.quest)) || !warsmithHunt(c.mob) {
		return nil
	}
	x := dwarfStep{credit: c, q: int32(c.quest), n: c.mob, action: "kill", spoiled: c.spoiled}
	err := s.runDwarfWith(&x, s.exchange)
	if errors.Is(err, errRefused) {
		return nil
	}
	return err
}

func (s *play) runDwarfWith(x *dwarfStep, exchange func(func(context.Context, *storage.Queries) error) error) error {
	// The statue grants its symbol four seconds after a potentially lethal cast.
	pendingSymbol := x.q == 501 && (x.action == "symbol" || x.action == "sacrifice") && s.trial.due > 0 && s.inside && s.selected != nil && s.actor != nil && s.actor.id == s.selected.ObjectID && s.actor.owner == s.user && s.selected.OwnerName == s.user
	// Only a settled trial kill may still count after the killer dies.
	if c := x.credit; c != nil {
		if !warsmithTrial(x.q) || x.action != "kill" || c.quest != int(x.q) || c.mob != x.n || !c.valid(s) || s.journal[x.q] != c.stage {
			return errRefused
		}
	} else if !pendingSymbol && !s.ownsCharacter() {
		return errRefused
	}
	if !dwarfClass(x.q, s.selected.ClassID) {
		return errRefused
	}
	if destinyQuest(x.q) && (s.game.dwarves == nil || !s.game.dwarves.destiny) {
		return errRefused
	}
	dark := s.game.darkPages[x.q] != nil
	if !dark && darkVillage[x.q].start != 0 && (!villageWeapon(x.q) || s.game.dwarves == nil || s.game.dwarves.pages[x.q] == nil) {
		return errRefused
	}
	var gain storage.AwardInterludeRow
	id := s.actor.id
	var changed, removedWeapon bool
	at := point{140352, -194133, -3146}
	if x.q == 247 {
		at = point{143209, 43968, -3038}
	}
	err := exchange(func(ctx context.Context, db *storage.Queries) error {
		c, e := db.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: id})
		if e != nil {
			return e
		}
		if c.ClassID != s.selected.ClassID {
			return errRefused
		}
		x.class = c.ClassID
		base := s.game.classes[c.ClassID].atXP(c.Xp)
		x.level, x.race = base.level, s.homeRace(c.ClassID)
		x.first = true
		x.roll = s.pathRoll
		rows, e := db.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: id})
		if e != nil {
			return e
		}
		for _, row := range rows {
			if (dark || villageWeapon(x.q)) && darkShotsReceived(row) {
				x.noviceAwards++
			}
			if x.q == 118 && row.QuestID == 123 {
				x.oath.other = row.Stage
			}
			if (x.q == 114 && row.QuestID == 121) || (x.q == 120 && row.QuestID == 114) {
				x.pavelDone = row.Stage == -1
			}
			if row.QuestID == 37 {
				x.formalStage = row.Stage
			}
			if r := baitFor(x.q); r != nil && row.QuestID == r.prerequisite {
				x.baitCompleted = row.Stage == -1
			}
			if x.q >= 22 && x.q <= 25 && row.QuestID == x.q-1 {
				x.forest.prequel = row.Stage == -1
			}
			// CT0 records the diamond bonus per character and level band,
			// including cancelled trials and the alternative level-39 path.
			if warsmithTrial(x.q) && band(int(row.QuestID)) == band(int(x.q)) {
				x.first = false
			}
			if row.QuestID == x.q {
				x.first = false
				x.stage = row.Stage
			}
		}
		prev := x.stage
		if prev < 0 || dwarfCond(x.q, prev) != s.journal[x.q] || prev == 0 && (x.action == "kill" || x.action == "abort") {
			return errRefused
		}
		var stock []storage.InterludeItem
		if destinyQuest(x.q) {
			stock, e = db.LockDestinyStock(ctx, id)
			if e != nil {
				return e
			}
			if x.q >= 241 && x.q <= 247 {
				slots, err := db.ClassSlots(ctx, id)
				if err != nil {
					return err
				}
				for _, slot := range slots {
					if slot.Active && slot.Slot > 0 && slot.Slot == s.activeSlot {
						x.sub = true
					}
				}
			}
			if x.q == 234 && (x.action == "stab" || x.action == "abort") {
				if x.action == "stab" && (prev != 7 || x.n != 29020) {
					return errRefused
				}
				removed, e := db.TakePipetteKnife(ctx, id)
				if e != nil {
					return e
				}
				if x.action == "stab" && removed != 1 {
					return errRefused
				}
			}
		} else if x.fullBag() {
			stock, e = db.LockMarketBag(ctx, id)
		} else {
			stock, e = db.LockDwarfStock(ctx, id)
		}
		if e != nil {
			return e
		}
		x.items = map[int32]int32{}
		x.delta = map[int32]int32{}
		for _, v := range stock {
			if !x.fullBag() || v.EquippedSlot < 0 {
				x.items[v.ItemID] += v.Quantity
			}
		}
		// Java takeItem unequips a weapon handed to the manager. Prefer a
		// loose copy and only touch the right hand when no other copy exists.
		equipped := -1
		if r := familyRoutes[x.q]; r != nil && prev == 1 && x.items[r.weapon] == 0 {
			for i, v := range stock {
				if v.ItemID == r.weapon && v.EquippedSlot == 7 && v.Quantity == 1 {
					equipped = i
					x.items[r.weapon] = 1
					break
				}
			}
		}
		if x.q == 104 {
			equipped = x.mirrorEquipment(stock)
		}
		x.resolve()
		if x.stage == prev && len(x.delta) == 0 && !x.teleport {
			if x.action == "stab" {
				return errRefused
			}
			return nil
		}
		if x.stage <= 0 {
			x.cleanup()
		}
		if equipped >= 0 && x.delta[stock[equipped].ItemID] < 0 {
			n, err := db.ClearInterludeSlot(ctx, storage.ClearInterludeSlotParams{OwnerName: s.user, CharacterID: id, EquippedSlot: 7})
			if err != nil {
				return err
			}
			if n != 1 {
				return errRefused
			}
			stock[equipped].EquippedSlot = -1
			removedWeapon = true
		}
		if x.fullBag() {
			slots := x.formalSlots(stock, s.game.defs)
			if slots > len(stock) {
				if err := s.actor.checkQuestSlots(ctx, db, slots); err != nil {
					return err
				}
			}
		}
		changed = true
		var count int64
		if prev == 0 {
			if x.stage != 1 && (x.q != 348 || x.stage != 2) {
				return errRefused
			}
			count, e = db.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: x.q})
			if e == nil && count == 1 && x.stage != 1 {
				count, e = db.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: x.q, PreviousStage: 1, NextStage: x.stage})
			}
		} else {
			count, e = db.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{OwnerName: s.user, ObjectID: id, QuestID: x.q, PreviousStage: prev, NextStage: x.stage})
		}
		if e != nil {
			return e
		}
		if count != 1 {
			return errRefused
		}
		for _, v := range stock {
			if x.fullBag() && v.EquippedSlot >= 0 {
				continue
			}
			if x.delta[v.ItemID] < 0 {
				amount := min(v.Quantity, -x.delta[v.ItemID])
				if e = s.spend(ctx, db, &held{InterludeItem: v}, amount); e != nil {
					return e
				}
				x.delta[v.ItemID] += amount
			}
		}
		for item, d := range x.delta {
			if d < 0 {
				return errRefused
			}
			// Rings and Gallint's wands have separate object IDs.
			for d > 1 && (x.q == 25 && item == 905 || x.q == 104 && item == 748) {
				if e = s.give(ctx, db, item, 1); e != nil {
					return e
				}
				d--
			}
			if d > 0 {
				if e = s.give(ctx, db, item, d); e != nil {
					return e
				}
			}
		}
		if x.teleport {
			count, e = db.SaveInterludePosition(ctx, storage.SaveInterludePositionParams{OwnerName: s.user, ObjectID: id, PosX: at.x, PosY: at.y, PosZ: at.z})
			if e != nil {
				return e
			}
			if count != 1 {
				return errRefused
			}
		}
		if x.profession != 0 {
			count, e = db.PromoteFighter(ctx, storage.PromoteFighterParams{OwnerName: s.user, ObjectID: id, PreviousClass: x.class, NextClass: x.profession, MinXp: s.game.experience.ToLevel[76]})
			if e != nil {
				return e
			}
			if count != 1 {
				return errRefused
			}
		}
		if x.stage < 0 || x.repeatAward {
			gain, e = db.AwardInterlude(ctx, storage.AwardInterludeParams{OwnerName: s.user, ObjectID: id, GainXp: x.xp, GainSp: x.sp})
		}
		return e
	})
	if err != nil {
		return err
	}
	if x.q == 115 && changed && x.spawn == 32019 {
		s.game.suspiciousMan(x.stage, time.Now())
	}
	if x.q == 114 && (x.spawn == managerGolem || x.action == "abort") {
		s.managerGuardian(x)
	} else if x.q == 25 && x.spawn != 0 {
		s.spawnHiding(x.spawn)
	} else if x.q == 348 && x.spawn != 0 {
		s.spawnArk(x.spawn)
	} else if x.spawn == 31747 {
		s.unicornAt = time.Now().Add(3 * time.Second)
	} else if x.spawn != 0 {
		if x.q == 21 {
			s.startGuide(x.spawn, time.Now())
		} else {
			s.spawnDwarf(x.spawn)
		}
	}
	if !changed {
		return nil
	}
	if x.q == 25 && x.stage != 7 && x.stage != 12 {
		s.endHiding()
	}
	if x.q == 23 && x.stage != 7 {
		s.digUntil = time.Time{}
	}
	if x.q == 21 && x.stage != 3 && x.stage != 103 && x.stage != 4 && x.stage != 2 {
		s.endGuide()
	}
	if x.q == 231 {
		s.maestroAccepted = x.stage == 101
	}
	if x.q == 609 || x.q == 615 {
		s.wisdomAlert = 0
		if x.stage == 102 {
			s.wisdomAlert = x.q
		}
	}
	if x.q == 100 {
		s.sagaAlly = x.stage == 1701
	}
	if warsmithTrial(x.q) && x.first && x.stage == 1 && s.career != nil && s.career.paid != nil {
		s.career.paid[band(int(x.q))] = true
	}
	if warsmithTrial(x.q) && (x.action == "abort" || s.journal[x.q] != dwarfCond(x.q, x.stage)) {
		s.cancelTrialKills(int(x.q))
	}
	s.journal[x.q] = dwarfCond(x.q, x.stage)
	if x.q == 631 {
		s.publishMeatQuest()
	}
	s.rememberDestiny(x.q, x.stage)
	if dark {
		s.actor.darkRun(x.q, x.stage)
	} else {
		s.actor.rememberCollection(x.q, x.stage)
	}
	if x.stage < 0 || x.repeatAward {
		s.actor.publishAward(gain)
		s.selected.Xp, s.selected.Sp = gain.Xp, gain.Sp
	}
	if x.profession != 0 {
		s.selected.ClassID = x.profession
		s.game.mu.Lock()
		s.actor.profession = x.profession
		s.game.mu.Unlock()
		s.publishPeer()
	}
	if removedWeapon {
		s.fishCharged = false
		if err := s.resetWeaponShots(); err != nil {
			return err
		}
		s.clampGear()
		s.publishPeer()
	}
	out := []packet{s.bag().list(0), s.journal.list(), s.info()}
	if x.q == 165 && x.first && x.stage == 1 && x.action == "30348-03.htm" {
		out = append(out, packet{0x98}.ints(0).text("ItemSound.quest_accept").zero(24))
	}
	if x.q == 111 && x.stage == 7 && x.action == "32116-003.htm" {
		out = append(out, packet{0x98}.ints(0).text("EtcSound.elcroki_song_full").zero(24))
	}
	if villageWeapon(x.q) && x.stage < 0 {
		if x.delta[5789] > 0 || x.delta[5790] > 0 {
			shots := int32(5789)
			if x.delta[5790] > 0 {
				shots = 5790
			}
			out = append(out, packet{0xa1}.ints(26), s.shotVoice(gift{id: shots}))
		}
		msg := packet{0x2d}.ints(id, 3)
		s.game.broadcast(s.actor, position(s.selected), msg)
		out = append(out, msg)
	}
	if x.q == 118 && x.action == "kill" {
		sound := "ItemSound.quest_itemget"
		if x.stage == 2 || oathCondition(x.stage) == 8 {
			sound = "ItemSound.quest_middle"
		}
		out = append(out, packet{0x98}.ints(0).text(sound).zero(24))
	}
	if dark && x.action == "kill" {
		out = append(out, darkSound(x.q != 165 && x.q != 169 || x.delta[1031] > 0 || x.q == 165 && x.stage == 2))
	} else if (familyRoutes[x.q] != nil || villageWeapon(x.q)) && x.action == "kill" && (x.q != 108 || x.stage != 5 || x.count(1564) >= 10 || x.count(1565) >= 10) {
		sound := "ItemSound.quest_itemget"
		if x.stage == 3 || x.q == 105 || x.q == 106 || x.q == 107 || x.q == 108 && (x.stage == 6 || x.stage == 12) {
			sound = "ItemSound.quest_middle"
		}
		out = append(out, packet{0x98}.ints(0).text(sound).zero(24))
	}
	if x.profession != 0 || x.q == 247 && x.stage == -1 {
		out = append(out, s.base().skillList())
	}
	if x.teleport {
		c := s.selected
		c.PosX, c.PosY, c.PosZ, c.Heading = at.x, at.y, at.z, 0
		s.move = motion{}
		s.target, s.picking, s.approaching = 0, 0, 0
		s.closingOn, s.closingSpell = nil, nil
		s.page = ""
		s.actor.here.Store(&presence{at, x.level})
		if x.q != 247 {
			s.bugbears = time.Now().Add(5 * time.Second)
		}
		out = append(out, s.teleportPacket(id, at), s.info())
	}
	return s.send(out...)
}
