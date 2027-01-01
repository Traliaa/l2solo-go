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
	// Kadesh has an immediate callback, but another viewer may refresh
	// the spawn registry while the killing hit is still being committed.
	n.trialSummon = delayedTrial(id) || id == 224 && template == 27090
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
	s.cancelTrialKills(id)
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

// A different player can kill the shared monster without running the
// owner's quest callbacks. Do not change careerOwns: the owner's own
// killing blow is credited after HP reaches zero.
func (s *play) pruneZeruel(now time.Time) bool {
	c := s.career
	// The body is already gone, but the attack flag and encounter belong
	// to this kill until the callback has consumed them.
	for _, pending := range s.trialKills {
		if pending.quest == 229 && pending.mob == 27101 && pending.valid(s) {
			return true
		}
	}
	live, dead := false, false
	for n, id := range c.objects {
		if id != 229 || n.data.ID != 27101 {
			continue
		}
		n.mu.Lock()
		pending := n.resolving && !n.killUncertain
		alive := n.hp > 0
		n.mu.Unlock()
		if pending || alive && s.careerOwns(n, id, now) {
			live = true
			continue
		}
		dead = dead || !alive
		s.removeCareerNPC(n)
	}
	// Java despawns at 299s but releases Evert at 300s. A confirmed
	// death can release him earlier, even when another player killed it.
	if !live && !dead && now.Before(c.timers[careerTimer{229, "zeruel_cleanup"}].due) {
		return false
	}
	if !live {
		delete(c.worlds[229], "_drevanulPrinceZeruel")
		delete(c.worlds[229], "_swordOfBinding")
		delete(c.timers, careerTimer{229, "zeruel_cleanup"})
	}
	return live
}

func (s *play) pruneCareerSpawns(now time.Time) bool {
	trial := s.journal[229] == 4 || s.journal[229] == 9
	busy := trial && s.pruneZeruel(now)
	for n, id := range s.career.objects {
		if trial && id == 229 && n.data.ID == 27101 {
			continue
		}
		if !s.careerOwns(n, id, now) {
			s.removeCareerNPC(n)
		}
	}
	return busy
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
	zeruelBusy := s.pruneCareerSpawns(now)
	if err := s.tickFarm(now); err != nil {
		return err
	}
	if err := s.scriptFights(now); err != nil {
		return err
	}
	for key, t := range c.timers {
		if now.Before(t.due) || zeruelBusy && key == (careerTimer{229, "zeruel_cleanup"}) {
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

// Logout removes private summons, but the original conversations consume
// their inputs before the encounter. Restore only the pending encounter.
func (s *play) restoreTrialEncounter(id, npcID int, p pr.Progress, now time.Time) {
	var template int
	var pos point
	var end time.Time
	switch {
	case id == 219 && npcID == 30476 && p.Stage == 10:
		template, pos = 30613, position(s.selected)
	case id == 229 && npcID == 30630 && p.Stage == 4 && p.Bag[3323] > 0:
		if s.pruneZeruel(now) {
			return
		}
		template, pos, end = 27101, point{70381, 109638, -3726}, now.Add(120*time.Second)
	default:
		return
	}
	for n, quest := range s.career.objects {
		if quest == id && int(n.data.ID) == template && s.careerOwns(n, id, now) {
			return
		}
	}
	s.spawnCareer(id, template, pos, end)
}
