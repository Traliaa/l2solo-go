package interlude

import (
	"strings"
	"time"

	pr "l2solo/internal/interlude/profession"
)

func (s *play) spawnCareer(id, template int, pos point, end time.Time) *npc {
	w := &s.game.spirits
	w.mu.Lock()
	n := s.game.spawnTemporaryLocked(s.game.careers.summons[template], pos, end)
	w.mu.Unlock()
	s.career.objects[n] = id
	return n
}
func (s *play) careerOwns(n *npc, id int, now time.Time) bool {
	if s.career.objects[n] != id {
		return false
	}
	w := &s.game.spirits
	w.mu.Lock()
	end, ok := w.live[n]
	w.mu.Unlock()
	return ok && (end.IsZero() || end.After(now))
}
func (s *play) removeCareerNPC(n *npc) {
	if _, ok := s.career.objects[n]; !ok {
		return
	}
	w := &s.game.spirits
	w.mu.Lock()
	delete(w.live, n)
	w.mu.Unlock()
	for attacker, f := range s.career.fights {
		if attacker == n || f.target == n {
			s.clearFight(attacker)
		}
	}
	if b := s.career.trained; b != nil && b.n == n {
		s.career.trained = nil
		n.mu.Lock()
		n.hp = 0
		n.mu.Unlock()
	}
	delete(s.career.farmMorph, n)
	delete(s.career.objects, n)
	delete(s.career.flags, n)
}
func (s *play) clearCareer(id int) {
	for n, quest := range s.career.objects {
		if id == 0 || quest == id {
			s.removeCareerNPC(n)
		}
	}
	for k := range s.career.timers {
		if id == 0 || k.quest == id {
			delete(s.career.timers, k)
		}
	}
	if id == 230 || id == 0 {
		s.game.duels.forget(s.actor)
	}
	if id == 230 {
		s.career.attack = duelAttack{}
	}
	if id >= 70 && id <= 98 {
		s.career.saga = pr.Trial{}
	}
	delete(s.career.worlds, id)
	delete(s.career.dialogs, id)
}
func (s *play) careerTick(now time.Time) error {
	c := s.career
	if c == nil {
		return nil
	}
	if s.journal[230] > 0 {
		s.game.duels.mu.Lock()
		s.game.duels.syncOwner(s)
		s.game.duels.mu.Unlock()
	}
	if err := s.syncPetReward(); err != nil {
		return err
	}
	if err := s.wolfDecay(now); err != nil {
		return err
	}
	if err := s.tickWolfRevival(now); err != nil {
		return err
	}
	if err := s.tickPetArea(now); err != nil {
		return err
	}
	if err := s.petFeedTick(now); err != nil {
		return err
	}
	if err := s.duelTick(now); err != nil {
		return err
	}
	for n, id := range c.objects {
		if !s.careerOwns(n, id, now) {
			s.removeCareerNPC(n)
		}
	}
	if err := s.tickFarm(now); err != nil {
		return err
	}
	if err := s.scriptFights(now); err != nil {
		return err
	}
	for key, t := range c.timers {
		if now.Before(t.due) {
			continue
		}
		delete(c.timers, key)
		if s.journal[key.quest] <= 0 {
			continue
		}
		if t.repeat > 0 {
			t.due = now.Add(t.repeat)
			c.timers[key] = t
		}
		if err := s.careerTrial(key.quest, t.source, pr.Request{Kind: "timer", Action: key.name}, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *play) careerEffects(id int, n *npc, r pr.Transition, now time.Time) {
	c := s.career
	for _, fx := range r.Effects {
		a := fx.Args
		switch fx.Name {
		case "npc.setScriptValue":
			c.flags[n] = a[0].(int)
		case "startQuestTimer":
			dur := time.Duration(a[1].(int)) * time.Millisecond
			t := careerDeadline{due: now.Add(dur), source: n}
			if a[4] == true {
				t.repeat = dur
			}
			c.timers[careerTimer{id, a[0].(string)}] = t
		case "cancelQuestTimer":
			delete(c.timers, careerTimer{id, a[0].(string)})
		case "npc.doDie":
			if id == 230 && n.data.ID >= 27102 && n.data.ID <= 27107 {
				if c.attack.target == n {
					c.attack.target = nil
					c.attack.hit = time.Time{}
				}
				// This opponent is a fixed spawn. Death by script grants no kill credit.
				n.mu.Lock()
				if !n.resolving && n.hp > 0 {
					n.hp = 0
					if n.respawn > 0 {
						n.revive = now.Add(n.respawn)
					}
				}
				n.mu.Unlock()
			} else {
				s.removeCareerNPC(n)
			}
		case "npc.deleteMe", "npc.decayMe":
			s.removeCareerNPC(n)
		case "addSpawn", "checkSpawn":
			template := a[0].(int)
			pos := position(s.selected)
			count, ttl, offset := 1, 300000, true
			if fx.Name == "checkSpawn" {
				count = a[1].(int)
				for other, quest := range c.objects {
					if quest == id && int(other.data.ID) == template && s.careerOwns(other, id, now) && nearCell(cellID(pos), cellID(other.location())) {
						count--
					}
				}
			} else if len(a) == 4 {
				if a[1] != "player" {
					pos = n.location()
				}
				ttl = a[3].(int)
				offset = a[2] == true
			} else {
				pos = point{int32(a[1].(int)), int32(a[2].(int)), int32(a[3].(int))}
				ttl = a[6].(int)
				offset = a[5] == true
			}
			var until time.Time
			if ttl > 0 {
				until = now.Add(time.Duration(ttl) * time.Millisecond)
			}
			for range count {
				here := pos
				if offset {
					here.x += trialOffset(s.pathRoll)
					here.y += trialOffset(s.pathRoll)
				}
				created := s.spawnCareer(id, template, here, until)
				if id == 227 && template == 27129 {
					for pilgrim, quest := range c.objects {
						if quest == id && pilgrim.data.ID == 30732 && s.careerOwns(pilgrim, id, now) {
							s.startFight(created, pilgrim, now)
							break
						}
					}
				}
			}
		default:
			if field, ok := strings.CutSuffix(fx.Name, ".deleteMe"); ok {
				template, _ := c.worlds[id][field].(int)
				for other, quest := range c.objects {
					if quest == id && int(other.data.ID) == template {
						s.removeCareerNPC(other)
					}
				}
			}
		}
	}
	if r.Stage < 0 {
		s.clearCareer(id)
	}
}
