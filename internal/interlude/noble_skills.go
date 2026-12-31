// CT0 Player.setNoble, Playable.doDie and the 0.1.27 noble skill tree.
package interlude

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"time"

	"l2solo/internal/storage"
)

func (p *gamePack) loadNobleSkills(root string) error {
	field, err := loadFieldSkills(root)
	if err != nil {
		return err
	}
	var doc struct {
		Skills []struct {
			ID      int32  `xml:"id,attr"`
			Target  string `xml:"targetType"`
			Mode    string `xml:"operateType"`
			Group   string `xml:"abnormalType"`
			Time    string `xml:"abnormalTime"`
			Range   string `xml:"castRange"`
			Escape  string `xml:"effectRange"`
			Hit     string `xml:"hitTime"`
			Reuse   string `xml:"reuseDelay"`
			Initial string `xml:"mpInitialConsume"`
			Cost    string `xml:"mpConsume"`
			Item    string `xml:"itemConsumeId"`
			Count   string `xml:"itemConsumeCount"`
			Effect  struct {
				Name  string `xml:"name,attr"`
				Item  string `xml:"itemId"`
				Count string `xml:"itemCount"`
			} `xml:"effects>effect"`
		} `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data/stats/skills/01300-01399.xml"), &doc); err != nil {
		return err
	}

	for _, id := range []int32{325, 326, 327, 1323, 1324, 1325, 1326, 1327} {
		d := skillDefinition{ID: id, DisplayID: id, DisplayLevel: 1, Attack: field[id], disabled: field[id] == nil}
		for _, v := range doc.Skills {
			if v.ID != id || id != 1323 && id != 1324 {
				continue
			}
			if !d.disabled {
				return fmt.Errorf("duplicate noble skill %d", id)
			}
			w := &attackSkill{id: id, rank: 1}
			fields := map[*int32]string{&w.initial: v.Initial, &w.cost: v.Cost, &w.hit: v.Hit, &w.reuse: v.Reuse, &w.consumeID: v.Item, &w.consumeCount: v.Count}
			var seconds int32
			if id == 1323 {
				if v.Target != "ONE" || v.Item != "3031" || v.Count != "5" || v.Effect.Name != "NoblesseBless" || v.Group != "PRESERVE_ABNORMAL" || v.Mode != "A2" {
					return fmt.Errorf("invalid blessing definition")
				}
				fields[&seconds] = v.Time
				fields[&w.reach] = v.Range
				fields[&w.escape] = v.Escape
			} else if v.Target != "SELF" || v.Item != "1785" || v.Count != "50" || v.Mode != "A1" || v.Effect.Name != "Restoration" || v.Effect.Item != "5592" || v.Effect.Count != "20" {
				return fmt.Errorf("invalid CP summon")
			}
			for dst, raw := range fields {
				value, e := strconv.ParseInt(raw, 10, 32)
				if e != nil || value <= 0 {
					return fmt.Errorf("invalid noble skill %d parameter %q", id, raw)
				}
				*dst = int32(value)
			}
			if id == 1323 {
				w.modifier = &attackModifier{group: v.Group, priority: 1, duration: time.Duration(seconds) * time.Second, factor: 1}
			}
			d.Attack = w
			d.disabled = false
		}
		if (id == 1323 || id == 1324) && d.disabled {
			return fmt.Errorf("missing noble skill %d", id)
		}
		p.nobleSkills = append(p.nobleSkills, d)
	}

	return nil
}

// Creature.beginCast consumes reagents on launch, also for casts later interrupted.
func (s *play) payNobleCast(w *attackSkill, t template) (bool, error) {
	reject := func() (bool, error) { return false, s.send(packet{37}) }
	if !s.ownsCharacter() || s.journal[247] != -1 || s.stall != nil || s.managing || s.fishingSession != nil || s.count(w.consumeID) < w.consumeCount {
		return reject()
	}
	if w.id == 1324 {
		slots := 80
		if t.race == 4 {
			slots = 100
		}
		var weight int64
		for _, v := range s.bag() {
			if v.def.category != 3 {
				slots--
			}
			weight += int64(v.Quantity) * int64(v.def.weight)
		}
		if slots < 10 || weight*100 >= 80*int64(t.maxLoad) {
			return reject()
		}
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		return s.spend(ctx, q, s.findItem(w.consumeID), w.consumeCount)
	})
	if err != nil {
		return false, s.exchangeResult(err)
	}
	return true, s.send(s.bag().list(0))
}

func (s *play) completeCPMagic(h impact) error {
	w := h.spell
	if !s.ownsCharacter() || s.journal[247] != -1 || w.id != 1324 || s.mp < w.cost {
		return s.send(packet{37})
	}
	if err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, 5592, 20) }); err != nil {
		return s.exchangeResult(err)
	}
	s.mp -= w.cost
	if h.shot > 1 {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	return s.send(packet{0x76}.ints(s.actor.id, w.id, 1, 1, s.actor.id), s.mana(), s.bag().list(0), s.info())
}

func (s *play) drinkCP(v *held, now time.Time) error {
	if !s.ownsCharacter() || s.seat == nil || s.seat.olympiad || s.actor.match.Load() != s.seat || now.Before(s.cpPotionReady) {
		return s.send(packet{37})
	}
	t, _, _ := s.attributes()
	capCP := s.recoverableCP(t)
	if s.matchCP >= capCP {
		return s.send(packet{37})
	}
	if err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.spend(ctx, q, v, 1) }); err != nil {
		return s.exchangeResult(err)
	}
	s.matchCP = min(capCP, s.matchCP+200)
	s.cpPotionReady = now.Add(500 * time.Millisecond)
	s.publishPeer()
	return s.send(s.bag().list(0), s.info())
}

// Noble skills belong to the character. Changing slots must not reset their reuse.
func (s *play) saveNobleTimers(ctx context.Context, q *storage.Queries) error {
	var rows []savedSkill
	if s.raidPenalty > 0 {
		rows = append(rows, penaltyRow(s.raidPenalty))
	}
	for _, stamp := range s.liveStamps(time.Now()) {
		if stamp.ID >= 325 && stamp.ID <= 327 || stamp.ID >= 1323 && stamp.ID <= 1327 {
			rows = append(rows, savedSkill{skillStamp: stamp})
		}
	}
	rows = s.appendServitors(rows, time.Now())
	if len(rows) == 0 {
		return nil
	}
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	n, err := q.SaveSkillState(ctx, storage.SaveSkillStateParams{OwnerName: s.user, CharacterID: s.actor.id, Skills: data})
	if err != nil {
		return err
	}
	if n != 1 {
		return errRefused
	}
	return nil
}

func (s *play) recoverableCP(t template) int32 {
	if siegeGuard(s.boosts) {
		return int32(t.cp * .6)
	}
	return int32(t.cp)
}

// Practice CP is independent of persistent field CP. Never lower CP when
// the recoverable cap has fallen below the current amount during a siege.
func (s *play) restoreMatchCP(amount int32) int32 {
	if amount <= 0 || s.health <= 0 || s.seat == nil || s.actor == nil || s.actor.match.Load() != s.seat {
		return 0
	}
	t, _, _ := s.attributes()
	restored := max(0, min(amount, s.recoverableCP(t)-s.matchCP))
	if restored > 0 {
		s.matchCP += restored
		s.publishPeer()
	}
	return restored
}
