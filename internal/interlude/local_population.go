//go:build localdev && botworldtest

package interlude

import (
	"context"
	"errors"
	"slices"
	"time"

	pop "l2solo/internal/bots/population"
)

// Offline candidates have neither a play nor a reservation. Only selected
// accounts enter the world via enterMember's normal fixture checks.
type localCandidate struct {
	pop.Hunter
	user   string
	at     point
	memory *pop.SocialMemory
}
type localPopulation struct {
	candidates []localCandidate
	excluded   map[int64]time.Time
	retry      time.Time
}

// BotRoles.ROLE_CLASSES (C4), limited to jobs supported by this combat loop.
func huntingJob(class int) string {
	switch class {
	case 4, 5, 6, 19, 20, 32, 33, 90, 91, 99, 106:
		return "tank"
	case 15, 16, 29, 30, 42, 43, 97, 105, 112:
		return "healer"
	case 0, 1, 2, 3, 7, 8, 18, 23, 31, 35, 36, 44, 45, 46, 47, 48, 53, 54, 55, 56, 57, 88, 89, 92, 93, 101, 108, 113, 114, 117, 118:
		return "dps"
	}
	return ""
}
func (l *localPopulation) refresh(ctx context.Context, g *Game, active map[int32]*play) error {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var local bool
	if err := g.db.QueryRowContext(ctx, `SELECT inet_server_addr()='127.0.0.1'::inet AND inet_server_port()<>5432 AND EXISTS(SELECT 1 FROM public.player_accounts WHERE disabled AND password_hash='fixture' AND username LIKE 'localbot%')`).Scan(&local); err != nil {
		return err
	}
	if !local {
		return errors.New("population needs an isolated local fixture")
	}
	if err := ensureLocalMemory(ctx, g.db); err != nil {
		return err
	}
	// Keep active hunters' growing social histories out of the reserve.
	// plan reads the current companions' live memories. A non-nil empty
	// array is required on initial entry (ALL(NULL) rejects every row).
	ids := make([]int32, 0, len(active))
	for id := range active {
		ids = append(ids, id)
	}
	rows, err := g.db.QueryContext(ctx, `SELECT c.object_id,c.owner_name,c.class_id,c.xp,c.pos_x,c.pos_y,c.pos_z,r.state,coalesce(t.skill_level,0)
 FROM public.interlude_characters c JOIN public.player_accounts a ON a.username=c.owner_name
 JOIN public.interlude_bags bag ON bag.character_id=c.object_id
 LEFT JOIN public.local_bot_relations r ON r.bot=c.object_id
 LEFT JOIN public.interlude_training t ON t.character_id=c.object_id AND t.skill_id=1011
 WHERE a.disabled AND a.password_hash='fixture' AND a.username LIKE 'localbot%'
 AND c.object_id <> ALL($1::integer[])
 AND NOT EXISTS(SELECT 1 FROM public.interlude_characters x WHERE x.owner_name=c.owner_name AND x.object_id<>c.object_id)
 ORDER BY c.object_id`, ids)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	var pool []localCandidate
	for rows.Next() {
		var c localCandidate
		var xp int64
		var data []byte
		var trained int32
		if err = rows.Scan(&c.ID, &c.user, &c.ClassID, &xp, &c.at.x, &c.at.y, &c.at.z, &data, &trained); err != nil {
			return err
		}
		tpl, ok := g.classes[int32(c.ClassID)]
		c.Role = huntingJob(c.ClassID)
		if !ok || c.Role == "" {
			continue
		}
		c.Level = int(tpl.atXP(xp).level)
		if c.Role == "healer" {
			// Mirror resumeTraining: a database row alone does not grant Heal.
			if trained > 0 && g.teachers != nil {
				for _, lesson := range tpl.training {
					if lesson.ID == 1011 && lesson.Def.ID == 1011 && lesson.Level == trained {
						tpl.skills = []skillDefinition{lesson.Def}
						break
					}
				}
			}
			if resolvedHeal(tpl) == nil {
				continue
			}
		}
		if data != nil {
			c.memory, err = pop.LoadSocialMemory(c.ID, data)
			if err != nil {
				return err
			}
		}
		pool = append(pool, c)
	}
	if err = rows.Err(); err != nil {
		return err
	}
	l.candidates = pool
	if l.excluded == nil {
		l.excluded = map[int64]time.Time{}
	}
	return nil
}

// Sparse, bidirectional bonds only against current companions. Never build
// a population-sized square relationship matrix.
type localPlan struct {
	members  pop.Party
	at       point
	memories map[int64]*pop.SocialMemory
	busy     map[string]bool
}

func (w *localWorld) plan(p *botParty) *localPlan {
	plan := &localPlan{memories: map[int64]*pop.SocialMemory{}, busy: map[string]bool{}}
	g := w.game
	g.mu.Lock()
	for user, active := range g.active {
		if active {
			plan.busy[user] = true
		}
	}
	for user := range g.pending {
		plan.busy[user] = true
	}
	g.mu.Unlock()
	var r *partyRoster
	for i, b := range p.roster {
		s := p.members[b.ID]
		if i == 0 {
			plan.at = position(s.selected)
			r = s.actor.roster()
		}
		b.Level = int(s.base().level)
		p.roster[i].Level = b.Level
		plan.members = append(plan.members, b)
		plan.memories[b.ID] = w.squad[s].memory
	}
	if r != nil {
		for _, a := range r.members {
			if p.members[int64(a.id)] != nil {
				continue
			}
			if v := a.view.Load(); v != nil {
				plan.members = append(plan.members, pop.PartyCandidate{Hunter: pop.Hunter{ID: int64(a.id), Level: int(v.level), Role: "dps"}})
			}
		}
	}
	return plan
}
func (pool *localPopulation) pickMember(plan *localPlan, role string, now time.Time) *localCandidate {
	group := slices.Clone(plan.members)
	for i := range group {
		group[i].Memory = map[int64]pop.Feelings{}
	}
	leader := group.Leader()
	var options pop.Party
	byID := map[int64]*localCandidate{}
	for i := range pool.candidates {
		c := &pool.candidates[i]
		if c.Role != role || c.Level < leader.Level-4 || c.Level > leader.Level+4 || plan.busy[c.user] || now.Before(pool.excluded[c.ID]) || distance3(plan.at, c.at) > 1250 {
			continue
		}
		option := pop.PartyCandidate{Hunter: c.Hunter}
		veto := false
		for j, m := range group {
			if c.memory != nil {
				rel := c.memory.Snapshot(c.ID, m.ID, now, nil)
				if rel.PartyRefusal(false, false) != "" {
					veto = true
					break
				}
				if rel.Known {
					if option.Memory == nil {
						option.Memory = map[int64]pop.Feelings{}
					}
					option.Memory[m.ID] = rel.Feelings
				}
			}
			if memory := plan.memories[m.ID]; memory != nil {
				rel := memory.Snapshot(m.ID, c.ID, now, nil)
				if rel.PartyRefusal(false, false) != "" {
					veto = true
					break
				}
				if rel.Known {
					group[j].Memory[c.ID] = rel.Feelings
				}
			}
		}
		if !veto {
			options = append(options, option)
			byID[c.ID] = c
		}
	}
	picks := (pop.PartyLimits{Maximum: len(group) + 1}).Recruits(group, options)
	if len(picks) == 0 {
		return nil
	}
	return byID[picks[0].ID]
}

func (w *localWorld) fillParty(ctx context.Context, p *botParty, now time.Time) error {
	if b := w.behavior; b != nil && (!b.parties || b.reserve.remaining < 3-len(p.roster)) {
		return nil
	}
	base := w.plan(p)
	// Do not open partial sessions if the first available tank is isolated.
	var chosen []*localCandidate
	for i := range w.population.candidates {
		plan := *base
		plan.members = slices.Clone(base.members)
		chosen = nil
		if len(p.roster) == 0 {
			anchor := &w.population.candidates[i]
			if anchor.Role != "tank" || plan.busy[anchor.user] || now.Before(w.population.excluded[anchor.ID]) {
				continue
			}
			plan.at = anchor.at
			plan.members = append(plan.members, pop.PartyCandidate{Hunter: anchor.Hunter})
			plan.memories[anchor.ID] = anchor.memory
			chosen = append(chosen, anchor)
		}
		for _, role := range []string{"tank", "healer", "dps"} {
			if slices.ContainsFunc(plan.members, func(b pop.PartyCandidate) bool { _, bot := plan.memories[b.ID]; return bot && b.Role == role }) {
				continue
			}
			c := w.population.pickMember(&plan, role, now)
			if c == nil {
				break
			}
			plan.members = append(plan.members, pop.PartyCandidate{Hunter: c.Hunter})
			plan.memories[c.ID] = c.memory
			chosen = append(chosen, c)
		}
		if len(chosen)+len(p.roster) == 3 || len(p.roster) > 0 {
			break
		}
	}
	if len(chosen)+len(p.roster) != 3 {
		return nil
	}
	if w.behavior != nil {
		w.behavior.reserve.remaining -= len(chosen)
	}
	for _, c := range chosen {
		role := c.Role
		if err := w.enterMember(ctx, p, c.user, role); err != nil {
			return err
		}
		b := p.roster[len(p.roster)-1]
		if b.ID != c.ID || b.ClassID != c.ClassID || b.Level != c.Level {
			return errors.New("local candidate changed during selection")
		}
	}
	return nil
}

// Reconcile at pulse boundaries, before sight or combat captures a session.
// Dead characters stay in the group for revival.
func (w *localWorld) replaceMembers(ctx context.Context, now time.Time) error {
	l := w.population

	for i := range w.parties {
		p := &w.parties[i]
		for j := len(p.roster) - 1; j >= 0; j-- {
			b := p.roster[j]
			s := p.members[b.ID]
			if s.inside && s.actor != nil && s.actor.here.Load() != nil && (s.actor.roster() != nil || !p.live) {
				continue
			}
			if err := w.closeMember(ctx, s, now); err != nil {
				return err
			}
			delete(w.squad, s)
			delete(w.owners, int32(b.ID))
			delete(p.members, b.ID)
			delete(p.assembling, b.ID)
			w.owned = slices.DeleteFunc(w.owned, func(other *play) bool { return s == other })
			p.roster = slices.Delete(p.roster, j, j+1)
			l.excluded[b.ID] = now.Add(5 * time.Minute)
			p.fighters = nil
			p.focus = nil
			p.camp = nil
			p.anchor = 0
			l.retry = time.Time{}
		}
	}
	if w.behavior != nil && (!w.behavior.parties || w.behavior.reserve.remaining <= 0) {
		return nil
	}
	if now.Before(l.retry) {
		return nil
	}
	refreshed := false
	for i := range w.parties {
		p := &w.parties[i]
		if len(p.roster) == 3 {
			continue
		}
		// CT0 promotes the next member on disconnect. Never exercise
		// a human leader's authority, even when a replacement is ready.
		if len(p.roster) > 0 {
			r := p.members[p.roster[0].ID].actor.roster()
			if r != nil && p.members[int64(r.members[0].id)] == nil {
				continue
			}
		}
		if !refreshed {
			if err := l.refresh(ctx, w.game, w.owners); err != nil {
				return err
			}
			w.filterReserve(now)
			refreshed = true
		}
		if err := w.fillParty(ctx, p, now); err != nil {
			return err
		}
		if len(p.roster) < 3 {
			l.retry = now.Add(5 * time.Second)
			continue
		}
		if err := w.formSquad(p, now); err != nil {
			return err
		}
	}
	return nil
}
