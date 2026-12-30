package interlude

import (
	"context"
	"database/sql"
	"time"

	db "l2solo/internal/interlude/profession/professiondb"
)

// The owner is the only writer of pet health. NPCs select a summon by its
// temporary actor and generation, never by the reusable control item.
func (s *play) publishPetTarget(owner *peerView) {
	p := &s.career.pet
	if p.actor == nil || s.pet.id == 0 {
		return
	}
	owner.companion = p.actor
	d := s.pet.template.npc
	level, _ := p.xp.stats(s.pet.template)
	v := peerView{point: s.pet.pos, level: level, con: d.Stats.Con, men: d.Stats.Men, mDef: int32(s.petStats(s.commandTime()).mDef), dead: p.hp <= 0}
	v.farmProtected = s.commandTime().Before(p.effects[4515])
	v.radius = d.Radius.Value
	if old := p.actor.view.Load(); old != nil {
		v.generation = old.generation
		if old.dead && !v.dead {
			v.generation++
		}
		if *old == v {
			return
		}
	}
	p.actor.publishView(&v)
}

func (s *play) tickPetArea(now time.Time) error {
	p := &s.career.pet
	if p.actor == nil || s.petDead() {
		return nil
	}
	_, incoming := p.actor.shields.take()
	changed := false
	for _, d := range incoming {
		if now.Before(p.effects[4515]) {
			continue
		}
		if d.hit != nil {
			if err := s.resolvePetImpact(*d.hit, now); err != nil {
				return err
			}
			if s.petDead() {
				return nil
			}
			changed = true
			continue
		}
		if p.ailments == nil {
			p.ailments = map[string]herbEffect{}
		}
		old := p.ailments[d.group]
		if now.Before(old.until) && (old.priority > d.priority || old.priority == d.priority && old.until.After(d.until)) {
			continue
		}
		p.ailments[d.group] = d.herbEffect
		changed = true
	}
	var gain int32
	var damage float64
	for group, h := range p.ailments {
		if petHealOverTime(h.id) {
			gain += collarTicks(&h, now)
			p.ailments[group] = h
		} else if h.period > 0 && !h.next.IsZero() {
			for !h.next.After(now) && h.next.Before(h.until) {
				if !h.next.Before(p.effects[4515]) {
					damage += h.amount * float64(float32(h.period.Milliseconds())/1000)
				}
				h.next = h.next.Add(h.period)
			}
			p.ailments[group] = h
		}
		if !now.Before(h.until) {
			delete(p.ailments, group)
			changed = true
		}
	}
	p.poisonPart += damage
	if gain > 0 || changed || p.poisonPart >= 1 {
		amount := int32(p.poisonPart)
		if err := s.changePetTx(func(ctx context.Context, tx *sql.Tx, r *petRow) error {
			if r.Hp <= 0 {
				return errRefused
			}
			r.Hp = max(1, r.Hp-amount)
			if gain > 0 {
				level, _ := (petExperience{current: r.Xp}).stats(s.pet.template)
				r.Hp += min(gain, max(0, s.game.petHP(s.pet.template, level)-r.Hp))
			}
			if changed {
				q := db.New(tx)
				if len(p.effects) == 0 {
					if err := q.ClearPetSkills(ctx, r.ControlID); err != nil {
						return err
					}
				} else if err := q.ClearPetArea(ctx, r.ControlID); err != nil {
					return err
				}
				for _, h := range p.ailments {
					if err := q.StorePetArea(ctx, db.StorePetAreaParams{ControlID: r.ControlID, SkillID: h.id, SkillRank: h.level, UntilMs: h.until.UnixMilli()}); err != nil {
						return err
					}
				}
			}
			return nil
		}); err != nil {
			return err
		}
		p.poisonPart -= float64(amount)
		changed = true
	}
	if changed {
		return s.send(s.currentPetInfo())
	}
	return nil
}
