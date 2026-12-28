package interlude

import (
	"fmt"
	"math/rand/v2"
	"strings"
	"time"
)

// Toma is shared by the world. Rotate lazily on sight updates rather than
// starting a timer goroutine for every world created by a test or a session.
func (g *Game) currentToma(now time.Time) *npc {
	w := &g.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.toma == nil || !now.Before(w.tomaUntil) {
		locations := [3]point{{151680, -174891, -1782}, {154153, -220105, -3402}, {178834, -184336, -355}}
		k := rand.IntN(len(locations))
		w.next++
		w.toma = &npc{id: 0x28000000 + w.next, point: locations[k], data: g.tomaData, hp: 1, maxHP: 1}
		if k == 2 {
			w.toma.heading = 41400
		}
		w.tomaUntil = now.Add(30 * time.Minute)
	}
	return w.toma
}
func (g *Game) temporaryNPCs(now time.Time) []*npc {
	list := g.spirits.snapshot(now)
	if g.wing != nil {
		list = append(list, g.currentMimyu(nil))
	}
	if g.tomaData != nil {
		list = append(list, g.currentToma(now))
	}
	return list
}
func (s *play) pathRoll(limit int) int {
	if s.pathDraw != nil {
		return s.pathDraw(limit)
	}
	return rand.IntN(limit)
}
func (s *play) northernDialog(n *npc, cmd string) (bool, error) {
	id := n.data.ID
	q := northernNPC(id)
	if q == 0 || id == 31979 && s.selected.ClassID != 49 && s.selected.ClassID != 50 {
		return false, nil
	}
	if id == 30556 && s.game.currentToma(time.Now()) != n {
		return true, s.send(packet{37})
	}
	e := pathEvent{npc: id, cmd: cmd}
	switch cmd {
	case scavengerScript + "30519_1", scavengerScript + "30519_2":
		e.roll = s.pathRoll(3)
	case scavengerScript + "30519-11.htm":
		e.roll = s.pathRoll(2)
	}
	return true, s.fighterEvent(q, e, n)
}

func (s *play) northernKill(n *npc, spoiled bool) error {
	e := pathEvent{npc: n.data.ID, cmd: pathKill}
	var q int32
	switch e.npc {
	case 20389, 20390, 20017:
		requiredStage := int32(1)
		if e.npc == 20017 {
			requiredStage = 5
		}
		if !s.game.report.Artisan || s.selected.ClassID != 53 || s.journal[418] != requiredStage {
			return nil
		}
		q = 418
		e.roll = s.pathRoll(10)
	case 20038, 20043, 20335, 20415, 20478, 20479, 27056, 27319:
		if s.selected.ClassID != 49 || s.journal[416] <= 0 {
			return nil
		}
		q = 416
		if (e.npc == 20038 || e.npc == 20043) && s.journal[q] == 9 {
			e.roll = s.pathRoll(10)
		}
	case 20777, 27058, 20403, 20508:
		if s.selected.ClassID != 53 || s.journal[417] <= 0 || e.npc != 20777 && !spoiled {
			return nil
		}
		q = 417
		if e.npc == 20777 && s.journal[q] == 5 && s.pathCounters[1] > 20 || s.journal[q] == 7 && (e.npc == 20403 || e.npc == 20508) {
			e.roll = s.pathRoll(100)
		}
	default:
		return nil
	}
	return s.fighterEvent(q, e, n)
}
func (s *play) northernEffects(n *npc, e pathEvent, before, after fighterState) error {
	var summon int32
	var ttl time.Duration
	switch {
	case (e.npc == 20038 || e.npc == 20043) && before.items[13] > 0 && after.items[13] == 0:
		summon, ttl = 27056, 2*time.Minute
	case e.npc == 20777 && before.counter > 20 && after.counter == 0:
		summon, ttl = 27058, 5*time.Minute
	case e.npc == 27319 && (after.stage == 15 || after.stage == 17) && s.pathRoll(3) < 2:
		text := "My dear friend of " + s.selected.Name + ", who has gone on ahead of me!"
		if after.stage == 17 {
			text = "Listen to Tejakar Gandi, young Oroka! The spirit of the slain leopard is calling you, " + s.selected.Name + "!"
		}
		msg := packet{2}.ints(n.id, 0, 1000000+e.npc).text(text)
		s.game.broadcast(s.actor, n.location(), msg)
		return s.send(msg)
	default:
		return nil
	}
	g := s.game
	pos := n.location()
	g.spirits.mu.Lock()
	g.spawnTemporaryLocked(g.pathSummons[summon], pos, time.Now().Add(ttl))
	g.spirits.mu.Unlock()
	if summon == 27056 {
		if err := s.send(packet{0x98}.ints(0).text("ItemSound.quest_before_battle").zero(24)); err != nil {
			return err
		}
	}
	return s.syncNPCs()
}

func (s *play) dwarfTransfer(cmd, script string, q int32, step fighterStep) error {
	n := s.serviceNPC()
	if n == nil || n != s.pageSource || n.id != s.target || !s.ownsCharacter() || !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	pages := s.game.warehouseMasters[n.data.ID]
	if pages == nil || !hasBypass(n.data.pages[0], script) {
		return s.send(packet{37})
	}
	show := func(page int) error { return s.showPage(n, pages[fmt.Sprintf("%d-%02d.htm", n.data.ID, page)]) }
	if cmd == script {
		if s.selected.ClassID == 53 || s.selected.ClassID == step.class {
			return show(1)
		}
		return show(5)
	}
	if cmd != fmt.Sprintf("%s %d", script, step.class) {
		return s.showPage(n, pages[strings.TrimPrefix(cmd, script+" ")])
	}
	proof := s.count(step.proofs[0]) == 1
	switch {
	case s.selected.ClassID == step.class:
		return show(6)
	case s.selected.ClassID != 53:
		return s.send(packet{37})
	case s.base().level < 20 && proof:
		return show(8)
	case s.base().level < 20:
		return show(9)
	case !proof:
		return show(11)
	case s.journal[q] != 0:
		return s.send(packet{37})
	}
	if err := s.promoteFighter(step); err != nil {
		return s.exchangeResult(err)
	}
	return show(10)
}
