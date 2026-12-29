package interlude

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"time"
)

func (p *gamePack) addTreeGuards(d *npcData) error {
	if d == nil || d.Type != "Monster" || !d.validateCombat(true) {
		return errors.New("invalid Soul of Tree Guardian")
	}
	p.wing.guards = map[*npc][]*npc{}
	for _, tree := range p.mobiles {
		if !fairyTree(tree.data.ID) {
			continue
		}
		groups := tree.data.Privates
		if len(groups) != 1 || len(groups[0].Members) != 1 || groups[0].Members[0].ID != d.ID || groups[0].Members[0].Count != 3 {
			return errors.New("invalid tree guardians")
		}
		for i, delta := range []xy{{60, 0}, {-60, 40}, {0, -60}} {
			where := tree.point
			where.x += delta.X
			where.y += delta.Y
			if h, ok := p.geo.nearest(where); ok && h.mask != 0 && absDelta(h.z, tree.z) < 50 {
				where.z = h.z
			} else {
				where = tree.point
			}
			hp := int32(float64(float32(d.Stats.HP.Value)) * p.mods.conAt(d.Stats.Con))
			guard := &npc{spawnSlot: fmt.Sprintf("guard/%s/%d", tree.spoilSlot(), i), id: 0x20000000 + int32(p.report.NPCs), point: where, data: d, hp: hp, maxHP: hp, respawn: 220 * time.Second}
			p.wing.guards[tree] = append(p.wing.guards[tree], guard)
			p.mobiles = append(p.mobiles, guard)
			key := cellID(where)
			p.npcs[key] = append(p.npcs[key], guard)
			p.report.NPCs++
			p.report.Monsters++
		}
	}
	return nil
}

// Called after the tree lock is released. Temporary ghosts are published
// with their target already set, under the shared spawn lock.
func (s *play) protectTree(tree *npc, now time.Time, killed bool) {
	if s.game.wing == nil {
		return
	}
	guards := s.game.wing.guards[tree]
	if len(guards) == 0 {
		return
	}
	for _, g := range guards {
		g.mu.Lock()
		alive := g.hp > 0 && !g.resolving
		if alive {
			if g.hate == nil {
				g.hate = map[*participant]int64{}
			}
			g.hate[s.actor]++
		}
		g.mu.Unlock()
		if alive && rand.IntN(100) == 0 {
			s.game.broadcast(nil, g.location(), packet{2}.ints(g.id, 0, 1000000+g.data.ID).text("We must protect the fairy tree!"))
		}
	}
	if !killed {
		return
	}
	w := &s.game.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	for range 20 {
		where := tree.point
		where.x += trialOffset(rand.IntN)
		where.y += trialOffset(rand.IntN)
		if h, ok := s.game.geo.nearest(where); ok && h.mask != 0 && absDelta(h.z, tree.z) < 50 {
			where.z = h.z
		} else {
			where = tree.point
		}
		g := s.game.spawnTemporaryLocked(guards[0].data, where, now.Add(5*time.Minute))
		g.running = true
		g.hate = map[*participant]int64{s.actor: 999}
	}
}
