package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"l2solo/internal/storage"
)

type summonSpec struct {
	Base, Previous, SP                                                     int32
	XP                                                                     int64
	Rates                                                                  [5]int32
	ID, Rank, MPConsume, ConsumeItemInterval, CastRange, EffectRange       int32
	Siege, Corpse                                                          bool
	HitTime, ReuseDelay, MPInitialConsume, ItemConsumeCount, ItemConsumeID int32
	NPCID, ConsumeItemID, ConsumeItemCount, LifeTime                       int32
	template                                                               petTemplate
}

func (p *gamePack) bindServitors(root string, m *castleMap) error {
	if p.catalog == nil {
		return fmt.Errorf("missing verified pet gear catalog")
	}
	if err := p.loadPetGear(root); err != nil {
		return err
	}
	if len(m.Summons) != 860 || len(m.Powers) != 646 || len(m.NoCannon) != 1 {
		return fmt.Errorf("incomplete servitor catalog")
	}
	m.powerIndex = map[[2]int32]*companionPower{}
	for _, commands := range m.Powers {
		for _, w := range commands {
			if w == nil || w.ID <= 0 || w.Rank <= 0 || w.HitTime <= 0 || w.MPConsume < 0 || w.MPInitialConsume < 0 || w.HPConsume < 0 {
				return fmt.Errorf("invalid companion power")
			}
			m.powerIndex[[2]int32{w.ID, w.Rank}] = w
		}
	}
	for id, owner := range map[int32]int32{4079: 13, 4230: 299, 5110: 448, 5111: 448} {
		w := m.Artillery[id]
		if w == nil || w.Owner != owner || w.CastRange <= 0 || w.EffectRange < w.CastRange || w.HitTime <= 0 || w.Power <= 0 || w.ReuseDelay <= 0 || owner == 448 && (len(w.Doors) != 4 || w.ItemConsumeID != 8872 || w.ItemConsumeCount <= 0 || w.AffectRange <= 0) {
			return fmt.Errorf("invalid siege shot %d", id)
		}
	}
	ids := make([]int32, 0, len(m.Summons))
	for _, v := range m.Summons {
		ids = append(ids, v.NPCID)
	}
	defs, err := destinyDefs(root, ids...)
	if err != nil {
		return err
	}
	m.bySkill = map[[2]int32]*summonSpec{}
	load := func(id int32) error {
		if _, ok := p.defs[id]; ok || id == 0 {
			return nil
		}
		item, e := p.readItem(root, id)
		if e == nil {
			p.defs[id] = item
		}
		return e
	}
	if e := load(6622); e != nil {
		return e
	}
	if e := load(8872); e != nil {
		return e
	}
	if e := load(6387); e != nil {
		return e
	}
	for i := range m.Summons {
		w := &m.Summons[i]
		d := defs[w.NPCID]
		a := d.Stats
		key := [2]int32{w.ID, w.Rank}
		if m.bySkill[key] != nil || w.ID <= 0 || w.Rank <= 0 || w.LifeTime <= 0 || w.HitTime <= 0 || w.ItemConsumeCount <= 0 || w.ItemConsumeID <= 0 || w.ConsumeItemCount < 0 || w.ConsumeItemCount > 0 && w.ConsumeItemID <= 0 || w.MPConsume < 0 || w.MPInitialConsume < 0 || a.HP.Value <= 0 || a.Attack.Speed <= 0 || w.Siege != (w.ID == 13 || w.ID == 299 || w.ID == 448) {
			return fmt.Errorf("invalid summon %v NPC %d", key, d.ID)
		}
		w.template = petTemplate{npc: d, stats: map[string]int32{"org_hp": int32(a.HP.Value * p.mods.conAt(a.Con)), "org_mp": int32(d.maxMonsterMP(p.mods)), "org_pattack": int32(a.Attack.Power), "org_pdefend": int32(a.Defence.Physical), "org_mattack": int32(a.Attack.Magic), "org_mdefend": int32(a.Defence.Magic), "max_meal": w.LifeTime * 1000}}

		w.template.summon = w
		if w.Rank >= 101 {
			base := m.bySkill[[2]int32{w.ID, w.Base}]
			previous := w.Rank - 1
			if w.Rank == 101 {
				previous = w.Base
			}
			if w.Rank > 130 || w.SP <= 0 || w.XP <= 0 || base == nil || w.Base >= 101 || w.Previous != previous || m.bySkill[[2]int32{w.ID, previous}] == nil {
				return fmt.Errorf("bad enchant rank %v", key)
			}
			for _, rate := range w.Rates {
				if rate < 0 || rate > 100 {
					return fmt.Errorf("bad summon rate %v", key)
				}
			}
		}
		m.bySkill[key] = w
		for _, item := range []int32{w.ItemConsumeID, w.ConsumeItemID} {
			if e := load(item); e != nil {
				return e
			}
		}
	}
	for class, t := range p.classes {
		for _, v := range m.Lessons[class] {
			if !v.NPC || v.Auto || v.Cost <= 0 || v.Required <= 0 || m.bySkill[[2]int32{v.ID, v.Level}] == nil {
				return fmt.Errorf("bad summon lesson %d/%d class %d", v.ID, v.Level, class)
			}
			for _, b := range v.Books {
				if e := load(b.ID); e != nil {
					return e
				}
			}
			v.Def = skillDefinition{ID: v.ID, DisplayID: v.ID, DisplayLevel: v.Level}
			found := false
			for i, old := range t.training {
				if old.ID == v.ID && old.Level == v.Level {
					t.training[i] = v
					found = true
					break
				}
			}
			if !found {
				t.training = append(t.training, v)
			}
		}
		p.classes[class] = t
	}
	return nil
}
func (w *summonSpec) interval() time.Duration {
	if w.ConsumeItemInterval > 0 {
		return time.Duration(w.ConsumeItemInterval) * time.Second
	}
	if w.Siege {
		return time.Minute
	}
	return 4 * time.Minute
}
func (s *play) summonBody(n *npc, now time.Time, reach int32, consume bool) bool {
	return s.consumeBodyAt(n, position(s.selected), now, reach, consume)
}
func (s *play) consumeBodyAt(n *npc, src point, now time.Time, reach int32, consume bool) bool {
	return s.consumeSameBody(n, src, now, reach, consume, time.Time{})
}
func (s *play) consumeSameBody(n *npc, src point, now time.Time, reach int32, consume bool, revive time.Time) bool {
	if n == nil || s.visible[n.id] != n || n.data == nil || n.data.Type != "Monster" || n.raid != nil || s.game.geo == nil {
		return false
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	if !revive.IsZero() && !n.revive.Equal(revive) || n.hp != 0 || n.spoil != nil && n.spoil.busy || n.consumedBody || n.resolving || !now.Before(n.revive) || distance3(src, n.location()) > float64(reach) || !s.game.geo.canSeeTarget(src, n.location()) {
		return false
	}
	if consume {
		if token := n.corpseToken; token != "" {
			n.resolving = true
			n.mu.Unlock()
			ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
			changed, err := s.game.q.ConsumeSpoilBody(ctx, token)
			cancel()
			n.mu.Lock()
			if n.corpseToken != token {
				return false
			}
			n.resolving = false
			if err != nil || changed != 1 {
				return false
			}
		}
		n.consumedBody = true
		n.spoil = nil
	}
	return true
}
func (s *play) canSummonServitor(f *NobleField, w *summonSpec) bool {
	if !s.ownsCharacter() || s.health <= 0 || s.game.gludio == nil || s.mount != 0 || s.pet.id != 0 || s.sitting || s.stall != nil || s.actor.match.Load() != nil {
		return false
	}
	if !w.Siege {
		return true
	}
	if f == nil || s.battlefield != f || f.retired.Load() || !f.castle.Attackers[s.actor.clan.id] {
		return false
	}
	p := position(s.selected)
	return insideAreas(s.game.gludio.Hall)(p.x, p.y, p.z)
}
func (s *play) summonServitor(now time.Time, w *summonSpec) error {
	f := s.battlefield
	fail := func() error { return s.send(packet{37}) }
	if !s.canSummonServitor(f, w) || len(s.pending) != 0 || now.Before(s.ready) || now.Before(s.skillReuse[w.ID]) {
		return fail()
	}
	body := s.visible[s.target]
	if w.Corpse && !s.summonBody(body, now, w.CastRange, false) {
		return fail()
	}
	if s.mp < w.MPInitialConsume+w.MPConsume || s.count(w.ItemConsumeID) < w.ItemConsumeCount {
		return fail()
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	var check storage.GludioSummonerParams
	if w.Siege {
		check = storage.GludioSummonerParams{Member: s.actor.id, StartAt: f.start, Phase: f.phase}
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if w.Siege {
			if _, e := q.GludioSummoner(ctx, check); e != nil {
				return e
			}
		}
		return s.spend(ctx, q, s.findItem(w.ItemConsumeID), w.ItemConsumeCount)
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	s.mp -= w.MPInitialConsume
	s.ready = now.Add(time.Duration(w.HitTime) * time.Millisecond)
	s.startReuse(w.ID, w.Rank, now, w.ReuseDelay)
	s.pending = []impact{{at: s.ready, support: func(at time.Time) error {
		if !s.canSummonServitor(f, w) || s.mp < w.MPConsume || w.Siege && !at.Before(f.start.Add(2*time.Hour)) {
			return fail()
		}
		if w.Siege {
			ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
			defer cancel()
			if _, e := s.game.q.GludioSummoner(ctx, check); errors.Is(e, sql.ErrNoRows) {
				return fail()
			} else if e != nil {
				return e
			}
			if f.retired.Load() {
				return fail()
			}
		}
		if w.Corpse && !s.summonBody(body, at, w.EffectRange, true) {
			return fail()
		}
		s.mp -= w.MPConsume
		if e := s.send(s.mana(), packet{0x76}.ints(s.actor.id, w.ID, w.Rank, 1, s.actor.id)); e != nil {
			return e
		}
		return s.spawnCompanion(&w.template, 0, at)
	}}}
	p := position(s.selected)
	return s.send(s.bag().list(0), s.mana(), packet{0x48}.ints(s.actor.id, s.actor.id, w.ID, w.Rank, w.HitTime, w.ReuseDelay, p.x, p.y, p.z, 0, p.x, p.y, p.z))
}

func (s *play) maintainServitor(now time.Time) error {
	c := &s.companion
	if !s.pet.servitor() {
		return nil
	}
	if !now.Before(c.expires) || !s.ownsCharacter() {
		return s.dismissPet()
	}
	if now.Before(c.upkeep) {
		return nil
	}
	w := s.pet.template.summon
	if w.ConsumeItemCount == 0 {
		return nil
	}
	count := int32(1 + now.Sub(c.upkeep)/w.interval())
	paid := min(count, s.count(w.ConsumeItemID)/w.ConsumeItemCount)
	if paid == 0 {
		return s.dismissPet()
	}
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		return s.spend(ctx, q, s.findItem(w.ConsumeItemID), paid*w.ConsumeItemCount)
	})
	if errors.Is(err, errRefused) {
		return s.dismissPet()
	}
	if err != nil {
		return err
	}
	c.upkeep = c.upkeep.Add(time.Duration(count) * w.interval())
	if err := s.send(s.bag().list(0)); err != nil {
		return err
	}
	if paid < count {
		return s.dismissPet()
	}
	return nil
}
