// CT0 EilhalderVonHellmann and Dorian. See NOTICE.
package interlude

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"time"
)

func (p *gamePack) loadHellmann(root string, d *dwarfPack) error {
	defs, err := destinyDefs(root, 25328, 25332)
	if err != nil {
		return err
	}
	var resist bowResistanceTable
	ids := []int32{25328}
	for _, list := range defs[25328].Privates {
		for _, m := range list.Members {
			ids = append(ids, m.ID)
		}
	}
	for _, id := range ids {
		mob := defs[id]
		if mob == nil {
			return fmt.Errorf("missing Hellmann guard %d", id)
		}
		if err := resist.apply(filepath.Join(root, "data"), mob); err != nil {
			return err
		}
		mob.armed, err = p.monsterArmed(root, mob.Equipment.RightHand)
		if err != nil {
			return err
		}
		for _, group := range mob.Groups {
			for _, item := range group.Items {
				if _, ok := p.defs[item.ID]; !ok {
					def, err := p.readItem(root, item.ID)
					if err != nil {
						return err
					}
					p.defs[item.ID] = def
				}
			}
		}
	}
	// The SQL raid spawn is disabled. Eilhalder appears at night at the
	// scripted location with full HP/MP and his template's Privates.
	r, err := p.addRaid(raidSpawn{id: 25328, x: 59090, y: -42188, z: -3003, delay: 4 * 3600, hp: 1<<31 - 1, mp: 1<<31 - 1}, defs, rand.Int32N)
	if err != nil {
		return err
	}
	d.hellmann = r
	r.boss.forestPeriod = "night"
	var dorian bool
	for _, n := range r.guards {
		n.forestPeriod = "night"
		dorian = dorian || n.data.ID == 25332
	}
	if !dorian {
		return fmt.Errorf("missing night Dorian")
	}
	for _, n := range p.mobiles {
		if totemMob(n.data.ID) {
			return nil
		}
	}
	return fmt.Errorf("missing totem monsters")
}

func (s *play) lidiaTick(now time.Time) error {
	if !s.digUntil.IsZero() && !now.Before(s.digUntil) {
		x := dwarfStep{q: 23, n: 31523, action: "tomb_digger"}
		if err := s.runDwarf(&x); err != nil {
			return err
		}
		s.digUntil = time.Time{}
		if n := s.serviceNPC(); n != nil && n.data.ID == 31523 && s.pageSource == n && x.page != "" {
			return s.showPage(n, s.game.dwarves.pages[23][x.page])
		}
	}
	if s.journal[24] != 3 || gameMinutes(s.game.reference, now) >= 360 || s.health <= 0 {
		return nil
	}
	for _, n := range s.visible {
		if n.data.ID != 25332 {
			continue
		}
		radius := n.data.AI.AggroRange
		if radius <= 0 {
			radius = 1500
		}
		if distance3(position(s.selected), n.location()) > float64(radius) || n.health(now, 0) <= 0 {
			continue
		}
		if err := s.runDwarf(&dwarfStep{q: 24, n: 25332, action: "see"}); err != nil {
			return err
		}
		if s.journal[24] == 4 {
			s.forestSpeech(n, 24, 0)
		}
		break
	}
	return nil
}

// Eilhalder is summoned at nightfall. At dawn an ongoing fight postpones
// despawn in 30-second increments. Refresh the entire party next night.
func (r *raidParty) hellmannCycle(reference, now time.Time, night bool) {
	const day = 4 * time.Hour
	cycle := reference.Add(now.Sub(reference) / day * day).UnixMilli()
	if night {
		if r.nightStart.Load() == cycle {
			return
		}
		b := r.boss
		b.mu.Lock()
		defer b.mu.Unlock()
		if r.nightStart.Load() >= cycle || b.resolving {
			return
		}
		if r.nightStart.Load() != 0 && (r.dawnCheck.Load() == 0 || b.enemy() == nil) {
			b.hp = 0
			r.hideUntil(now)
		}
		r.nightStart.Store(cycle)
		r.dawnCheck.Store(now.UnixMilli())
		return
	}
	next := r.dawnCheck.Load()
	if next == 0 || next > now.UnixMilli() {
		return
	}
	b := r.boss
	b.mu.Lock()
	defer b.mu.Unlock()
	if r.dawnCheck.Load() != next {
		return
	}
	if b.resolving || b.hp > 0 && b.enemy() != nil {
		r.dawnCheck.Store(now.Add(30 * time.Second).UnixMilli())
	} else {
		r.dawnCheck.Store(0)
	}
}
