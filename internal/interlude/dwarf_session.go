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
	race                      int32
	noviceAwards              int
	choice                    destinyChoice
	sub                       bool
	bit                       int32
	q, n, stage, class, level int32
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
	if destinyQuest(q) {
		return true
	}
	switch q {
	case 605, 609, 611, 615, 624, 631:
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
	var matches []dwarfQuest
	for _, q := range dwarfQuests {
		if !s.game.dwarves.talks[q.id][n.data.ID] || !dwarfClass(q.id, s.selected.ClassID) || s.journal[q.id] <= 0 && q.start != n.data.ID {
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
	if s.journal[q.id] < 0 {
		return s.showPage(n, s.game.stories["alreadycompleted"])
	}
	x := dwarfStep{q: q.id, n: n.data.ID, action: a, choice: s.choice, bit: n.soulBit}
	if (x.n >= 31027 && x.n <= 31030 || x.n == 31747) && !s.liveDestiny(n) {
		return s.send(packet{37})
	}
	if err := s.runDwarf(&x); err != nil {
		return s.exchangeResult(err)
	}
	if n.dwarfOwner != 0 && x.stage == 18 && (q.id == 225 || q.id == 99 || q.id == 100) {
		s.game.spirits.claim(n, time.Now())
	}
	if x.teleport {
		return nil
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
	if n.dwarfOwner != 0 {
		if s.actor.id != n.dwarfOwner {
			return nil
		}
		_, live := s.game.spirits.claim(n, time.Now())
		if !live {
			return nil
		}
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
	if meatChance(n.data.ID) > 0 && s.journal[631] > 0 {
		return s.runDwarf(&dwarfStep{q: 631, n: n.data.ID, action: "kill"})
	}
	if !dwarfHunt(n.data.ID) && !dwarfQuestMonster(n.data.ID) {
		return nil
	}
	for _, q := range dwarfQuests {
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
		x := dwarfStep{q: q.id, n: n.data.ID, action: "kill", spoiled: spoiled}
		if err := s.runDwarf(&x); err != nil && !errors.Is(err, errRefused) {
			return err
		}
	}
	return nil
}
func (x *dwarfStep) resolve() {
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
	case 103:
		x.craftsman()
	case 106:
		x.forgottenTruth()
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
		case 103:
			remove = id >= 968 && id <= 974 || id == 1107
		case 106:
			remove = id >= 984 && id <= 988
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
	if !s.ownsCharacter() || !dwarfClass(x.q, s.selected.ClassID) {
		return errRefused
	}
	if destinyQuest(x.q) && (s.game.dwarves == nil || !s.game.dwarves.destiny) {
		return errRefused
	}
	dark := darkVillage[x.q].start != 0
	if dark && s.game.darkPages[x.q] == nil {
		return errRefused
	}
	var gain storage.AwardInterludeRow
	id := s.actor.id
	var changed bool
	at := point{140352, -194133, -3146}
	if x.q == 247 {
		at = point{143209, 43968, -3038}
	}
	err := s.exchange(func(ctx context.Context, db *storage.Queries) error {
		c, e := db.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: id})
		if e != nil {
			return e
		}
		if c.ClassID != s.selected.ClassID {
			return errRefused
		}
		x.class = c.ClassID
		if dark {
			x.race = s.game.classes[c.ClassID].race
			if s.activeSlot > 0 {
				x.race = s.game.classes[s.baseClass].race
			}
		}
		x.level = s.game.classes[c.ClassID].atXP(c.Xp).level
		x.first = true
		x.roll = s.pathRoll
		rows, e := db.CharacterQuests(ctx, storage.CharacterQuestsParams{OwnerName: s.user, ObjectID: id})
		if e != nil {
			return e
		}
		for _, row := range rows {
			if dark && darkShotsReceived(row) {
				x.noviceAwards++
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
		} else {
			if dark {
				stock, e = db.LockMarketBag(ctx, id)
			} else {
				stock, e = db.LockDwarfStock(ctx, id)
			}
		}
		if e != nil {
			return e
		}
		x.items = map[int32]int32{}
		x.delta = map[int32]int32{}
		for _, v := range stock {
			if dark && v.EquippedSlot >= 0 {
				continue
			}
			x.items[v.ItemID] += v.Quantity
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
		if dark {
			if slots := x.darkSlots(stock, s.game.defs); slots > len(stock) {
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
			if dark && v.EquippedSlot >= 0 {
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
		if x.stage < 0 {
			gain, e = db.AwardInterlude(ctx, storage.AwardInterludeParams{OwnerName: s.user, ObjectID: id, GainXp: x.xp, GainSp: x.sp})
		}
		return e
	})
	if err != nil {
		return err
	}
	if x.q == 348 && x.spawn != 0 {
		s.spawnArk(x.spawn)
	} else if x.spawn == 31747 {
		s.unicornAt = time.Now().Add(3 * time.Second)
	} else if x.spawn != 0 {
		s.spawnDwarf(x.spawn)
	}
	if !changed {
		return nil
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
	s.journal[x.q] = dwarfCond(x.q, x.stage)
	s.rememberDestiny(x.q, x.stage)
	if dark {
		s.actor.darkRun(x.q, x.stage)
	}
	if x.stage < 0 {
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
	out := []packet{s.bag().list(0), s.journal.list(), s.info()}
	if (x.q == 103 || x.q == 106) && x.stage < 0 {
		for _, item := range []int32{5789, 5790} {
			if x.delta[item] > 0 {
				out = append(out, packet{0xa1}.ints(26), s.shotVoice(gift{id: item}))
			}
		}
		msg := packet{0x2d}.ints(id, 3)
		s.game.broadcast(s.actor, position(s.selected), msg)
		out = append(out, msg)
	}
	if dark && x.action == "kill" {
		out = append(out, darkSound(x.q != 165 && x.q != 169 || x.delta[1031] > 0 || x.q == 165 && x.stage == 2))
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
