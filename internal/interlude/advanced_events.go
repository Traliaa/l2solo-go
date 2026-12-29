package interlude

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

type advancedDeath struct {
	due             time.Time
	npc             int32
	zeruel, binding bool
}

func (g *Game) summonZeruel(evert bool, now time.Time) {
	w := &g.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	if !evert {
		g.spawnTemporaryLocked(g.advanced.zeruel, point{70381, 109638, -3726}, now.Add(120*time.Second))
		return
	}
	if now.Before(w.unlock) {
		return
	}
	w.evert = g.spawnTemporaryLocked(g.advanced.zeruel, point{13395, 169807, -3708}, now.Add(299*time.Second))
	w.unlock = now.Add(300 * time.Second)
}

func (s *play) advancedHit(n *npc, now time.Time, dead bool) error {
	k := advancedDeath{due: now.Add(2500 * time.Millisecond), npc: n.data.ID}
	quest := advancedMob(k.npc)
	if quest == 0 || !s.duty.owns(s) {
		return nil
	}
	stage := s.journal[quest]
	if k.npc == 27101 {
		w := &s.game.spirits
		w.mu.Lock()
		end, ok := w.live[n]
		if !ok || !now.Before(end) {
			w.mu.Unlock()
			return nil
		}
		if w.evert == n {
			if dead && stage == 9 {
				k.zeruel = true
				k.binding = s.dutyHand() == 3029
				w.evert = nil
				w.unlock = time.Time{}
				delete(w.live, n)
			}
			w.mu.Unlock()
			if !k.zeruel {
				return nil
			}
		} else {
			if stage != 4 || n.orimHit {
				w.mu.Unlock()
				return nil
			}
			n.orimHit = true
			w.mu.Unlock()
			_, err := s.applyWitch(witchEvent{npc: 27101, attack: true, activeZeruel: true})
			w.mu.Lock()
			if err != nil {
				n.orimHit = false
			} else if _, ok := w.live[n]; ok {
				w.live[n] = now.Add(time.Second)
			}
			w.mu.Unlock()
			return s.advancedUpdate(err)
		}
	}
	if dead && (stage > 0 || k.npc == 20580 && s.journal[214] == 11) {
		s.duty.advanced = append(s.duty.advanced, k)
	}
	return nil
}
func (s *play) advancedKill(k advancedDeath) error {
	var err error
	if advancedMob(k.npc) == 229 && s.journal[229] > 0 {
		e := witchEvent{npc: k.npc, kill: true, activeZeruel: k.zeruel, bindingHit: k.binding}
		if k.npc >= 20577 && k.npc <= 20582 || k.npc == 20601 || k.npc == 20602 {
			e.roll = s.duty.draw(10)
		}
		_, err = s.applyWitch(e)
		if err = s.advancedUpdate(err); err != nil {
			return err
		}
	}
	// Leto Lizardman Warrior is registered by both trials.
	if (advancedMob(k.npc) == 214 || k.npc == 20580) && s.journal[214] > 0 {
		e := scholarEvent{npc: k.npc, kill: true}
		if k.npc == 20554 {
			e.percentile = s.duty.draw(100)
		} else if s.journal[214] == 11 || s.journal[214] == 16 {
			e.coin = s.duty.draw(2) == 0
		}
		_, err = s.applyAdvanced(214, e)
		return s.advancedUpdate(err)
	}
	return nil
}
func (s *play) advancedUpdate(err error) error {
	if errors.Is(err, errRefused) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.send(s.bag().list(0), s.journal.list(), s.info())
}

func (s *play) advancedDialog(cmd string) (bool, error) {
	n := s.serviceNPC()
	if n == nil || !s.duty.owns(s) || !s.ownsCharacter() {
		return false, nil
	}
	id := n.data.ID
	q := advancedQuest(id)
	if q == 0 {
		return false, nil
	}
	name := witchName
	if q == 214 {
		name = scholarName
	}
	prefix := "Script " + name + " "
	stage := s.journal[q]
	if cmd == "Script" {
		if stage <= 0 && id != 30461 && id != 30630 || id == 30417 && stage != 6 || id == 30610 && stage != 19 && stage != 30 && s.journal[420] > 0 {
			return false, nil
		}
	} else if !strings.HasPrefix(cmd, prefix) {
		return false, nil
	}
	reject := func() (bool, error) { return true, s.send(packet{37}) }
	if s.pageSource != n || !hasBypass(s.page, cmd) {
		return reject()
	}
	if stage < 0 {
		return true, s.showPage(n, s.game.stories["alreadycompleted"])
	}
	head := fmt.Sprintf("%d-", id)
	pages := s.game.advanced.pages
	key := ""
	if cmd != "Script" {
		f := strings.TrimPrefix(cmd, prefix)
		if !strings.HasPrefix(f, head) || pages[f] == "" {
			return reject()
		}
		key = strings.TrimSuffix(strings.TrimPrefix(f, head), ".htm")
	}
	var e advancedEvent = witchEvent{npc: id, choice: key}
	if q == 214 {
		e = scholarEvent{npc: id, choice: key}
	}
	r, err := s.applyAdvanced(q, e)
	if err != nil && !errors.Is(err, errRefused) {
		return true, err
	}
	if err == nil {
		if r.spawn == 27101 {
			s.game.summonZeruel(r.stage == 9, time.Now())
		}
		if err = s.advancedUpdate(nil); err != nil {
			return true, err
		}
		if r.page != "" {
			key = r.page
		}
	} else if key == "" {
		key = s.advancedPage(id, stage)
		if id == 30633 && stage == 9 {
			s.game.summonZeruel(true, time.Now())
		}
	} else if !advancedNavigation(head + key + ".htm") {
		s.page = ""
		return reject()
	}
	if key == "" {
		return true, s.showPage(n, s.game.stories["noquest"])
	}
	return true, s.showPage(n, pages[head+key+".htm"])
}

// Only links which do not exchange items may advance on an unchanged journal.
func advancedNavigation(name string) bool {
	switch name {
	case "30630-04.htm", "30630-06.htm", "30630-07.htm", "30630-12.htm", "30630-13.htm", "30630-20.htm", "30630-21.htm",
		"30098-02.htm", "30110-02.htm", "30417-02.htm", "30103-02.htm", "30103-03.htm", "30111-02.htm", "30111-03.htm", "30111-04.htm", "30111-08.htm", "30111-14.htm", "30115-02.htm", "30316-03.htm", "30608-07.htm", "30609-02.htm", "30609-03.htm", "30609-04.htm", "30609-08.htm", "30609-13.htm", "30610-02.htm", "30610-03.htm", "30610-04.htm", "30610-05.htm", "30610-06.htm", "30610-07.htm", "30610-08.htm", "30610-09.htm", "30610-13.htm", "30611-02.htm", "30611-03.htm", "30611-06.htm", "30612-03.htm":
		return true
	}
	return false
}

// Entry pages for conversations which do not themselves exchange items.
func (s *play) advancedPage(id, c int32) string {
	has := func(item int32) bool { return s.count(item) > 0 }
	class := s.selected.ClassID
	if c == 0 {
		if id == 30630 {
			if class != 4 && class != 11 && class != 32 {
				return "01"
			}
			if s.base().level < 39 {
				return "02"
			}
			if class == 11 {
				return "03"
			}
			return "05"
		}
		if id == 30461 {
			if class != 11 && class != 26 && class != 39 {
				return "01"
			}
			if s.base().level < 35 {
				return "02"
			}
			return "03"
		}
		return ""
	}
	switch id {
	case 30631, 30632:
		if has(3314) || has(3319) {
			return "01"
		}
	case 30630:
		return map[int32]string{1: "09", 2: "10", 3: "11", 4: "14", 5: "15", 6: "17", 7: "18", 8: "18", 9: "18", 10: "19"}[c]
	case 30098:
		if c == 1 {
			return "01"
		}
		if c == 2 {
			return "04"
		}
		return "05"
	case 30110:
		if has(3317) {
			return "06"
		}
		if has(3310) {
			return "04"
		}
		if c == 2 {
			return "01"
		}
		if c == 6 && !has(3332) {
			return "07"
		}
		if has(3332) {
			return "09"
		}
		if c > 6 {
			return "10"
		}
	case 30476:
		if has(3318) {
			return "03"
		}
		if c == 2 {
			return "01"
		}
		if c > 3 {
			return "04"
		}
	case 30063:
		if has(3319) {
			return "04"
		}
		if has(3314) {
			return "03"
		}
		if c == 2 {
			return "01"
		}
		if c > 2 {
			return "05"
		}
	case 30314:
		if has(3315) {
			return "03"
		}
		if has(3316) || has(3322) {
			return "04"
		}
		if c == 2 {
			return "01"
		}
	case 30435:
		if has(3315) {
			return "01"
		}
		if has(3316) {
			return "03"
		}
		if has(3322) {
			return "04"
		}
		if c > 3 {
			return "05"
		}
	case 30417:
		if has(3327) || has(3328) {
			return "04"
		}
		if c == 6 {
			return "01"
		}
		if c > 6 {
			return "06"
		}
	case 30188:
		if has(3328) {
			return "02"
		}
		if has(3330) {
			return "04"
		}
		if c > 6 {
			return "05"
		}
	case 30633:
		if c == 7 || c == 8 {
			return "01"
		}
		if c == 9 {
			return "02"
		}
		if c == 10 {
			return "03"
		}
	case 30461:
		if c < 14 {
			return "05"
		}
		if c < 18 {
			return "07"
		}
		if c == 18 {
			if has(2678) {
				return "11"
			}
			return "08"
		}
		return "13"
	case 30070:
		if c == 1 {
			return "01"
		}
		if c < 13 {
			return "03"
		}
		if c == 14 {
			return "05"
		}
		return "06"
	case 30608:
		if c > 18 {
			return "17"
		}
		if c > 13 {
			return "16"
		}
		return map[int32]string{2: "01", 3: "03", 5: "05", 6: "06", 7: "09", 9: "11", 11: "12", 12: "13", 13: "15"}[c]
	case 30071:
		if c > 3 && c < 9 {
			return "02"
		}
		if c == 9 {
			return "03"
		}
		if c == 10 || c == 11 {
			return "05"
		}
		if c == 12 {
			return "06"
		}
		if c > 12 {
			return "07"
		}
	case 30609:
		if c > 7 && c < 13 {
			return "10"
		}
		if c >= 13 && c < 19 {
			return "11"
		}
		if c > 21 {
			return "15"
		}
		return map[int32]string{5: "01", 6: "06", 7: "07", 21: "12"}[c]
	case 30115:
		if c > 18 {
			return "07"
		}
		return map[int32]string{15: "01", 16: "04", 18: "06"}[c]
	case 30610:
		if c > 19 && c < 30 {
			return "11"
		}
		return map[int32]string{19: "01", 30: "12", 31: "15"}[c]
	case 30111:
		if c > 24 && c < 31 {
			if has(2706) && has(2707) && has(2708) && has(2709) {
				return "13"
			}
			return "12"
		}
		return map[int32]string{20: "01", 21: "06", 22: "07", 23: "10", 24: "11", 31: "15"}[c]
	case 30230:
		if c > 24 {
			return "04"
		}
		return map[int32]string{23: "01", 24: "03"}[c]
	case 30316:
		if c > 25 {
			return "05"
		}
		return map[int32]string{24: "01", 25: "04"}[c]
	case 30611:
		if c == 25 {
			return "01"
		}
		if c > 25 {
			return "05"
		}
	case 30103:
		if has(2705) {
			if has(2707) {
				return "07"
			}
			if has(2710) {
				return "05"
			}
			return "01"
		}
	case 30458:
		if c == 26 || c == 27 {
			return "02"
		}
		if c == 28 || c == 29 {
			return "03"
		}
		if c == 30 {
			return "04"
		}
	case 30612:
		if (c == 26 || c == 27) && has(2711) {
			if has(2706) && has(2707) && has(2708) {
				return "02"
			}
			return "01"
		}
		return map[int32]string{28: "05", 29: "06", 30: "08"}[c]
	}
	return ""
}
