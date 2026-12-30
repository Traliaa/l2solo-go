package interlude

import (
	"fmt"
	"time"

	"l2solo/internal/interlude/profession"
)

func greaterHeal(id int32) bool { return id == 1217 || id == 1219 }

func greaterLesson(class int32, v skillLearn) bool {
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	w := v.Def.Attack
	if w == nil || w.id != v.ID || w.rank != v.Level || v.Level < 1 || w.heal <= 0 || w.hot <= 0 || !combatBook(v) {
		return false
	}
	return class == 16 && v.Level <= 33 || (class == 43 || class == 30 && v.ID == 1217) && v.Level <= 29
}

func (d skillDefinition) bindGreater(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("invalid greater heal %d/%d", d.ID, w.rank)
	if w.rank < 1 || w.rank > 33 || d.Ranks != "33" || d.Mode != "A2" || d.MagicKind != "1" || d.Group != "LIFE_FORCE_OTHERS" || d.Priority != "1" || d.Lifetime != "15" || d.Reagent != "" || len(d.Effects) != 2 || d.Effects[0].Name != "HealOverTime" || d.Effects[0].Ticks != 3 || d.Effects[0].Power != "#hotValue" || d.Effects[1].Name != "Heal" || d.Effects[1].Power != "#amount" {
		return bad
	}
	if d.ID == 1219 {
		if d.TargetKind != "PARTY" || d.AreaRange != "1000" {
			return bad
		}
		delete(p, &w.reach)
		p[&w.area] = d.AreaRange
	} else {
		if d.TargetKind != "ONE" || d.RawRange != "600" || d.RawEffectRange != "1100" {
			return bad
		}
		p[&w.escape] = d.RawEffectRange
	}
	delete(p, &w.power)
	p[&w.initial] = d.RawInitial
	d.DisplayLevel = w.rank
	var err error
	w.hot, err = d.scalar(d.Effects[0].Power)
	if err != nil {
		return err
	}
	w.heal, err = d.scalar(d.Effects[1].Power)
	return err
}

func (w *attackSkill) greaterEffect(now time.Time) herbEffect {
	const period = 3 * 666 * time.Millisecond
	const life = 15 * time.Second
	return herbEffect{id: w.id, level: w.rank, group: "LIFE_FORCE_OTHERS", priority: 1, amount: w.hot, duration: life, until: now.Add(life), period: period, next: now.Add(period)}
}

// Caller holds the recipient's inbox lock. Instant heals add up, while
// Greater Heal and Greater Group Heal share one continuous slot.
func (s *play) queueGreater(q *shieldInbox, h impact, amount float64) {
	q.healing += amount
	q.enqueue(h.at, shieldDelivery{herbEffect: h.spell.greaterEffect(h.at), from: s.actor.id, announced: true})
}

func (s *play) greaterTick(now time.Time, h herbEffect) {
	if s.health <= 0 {
		return
	}
	t, _, _ := s.attributes()
	for !now.Before(h.next) && h.next.Before(h.until) {
		s.health = s.recoverHP(t.hp, h.amount*float64(float32(h.period.Milliseconds())/1000))
		h.next = h.next.Add(h.period)
	}
	s.boosts[h.id] = h
}
