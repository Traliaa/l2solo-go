package interlude

import (
	"fmt"
	"math"
	"strings"
	"sync/atomic"
	"time"

	"l2solo/internal/interlude/profession"
)

func supportLesson(class int32, v skillLearn) bool {
	if v.Def.ID != v.ID || v.Def.DisplayLevel != v.Level || v.Level < 1 || v.Auto || !v.NPC || v.Cost <= 0 || !combatBook(v) {
		return false
	}
	if class >= 88 {
		class = int32(profession.Parent(int(class)))
	}
	parent := int32(profession.Parent(int(class)))
	for _, c := range []int32{class, parent} {
		if firstCombatSkill(c, v.ID, v.Level) || firstBoonRank(c, v.ID, v.Level) {
			return true
		}
	}
	switch v.ID {
	case 1105, 1229:
		return (class == 52 || class == 51 && v.ID == 1105) && v.Level >= 5 && v.Level <= 18
	case 1251:
		return class == 52 && v.Level <= 2
	case 1045:
		return class == 17 && v.Level <= 6
	case 1268:
		return class == 43 && v.Level >= 2 && v.Level <= 4
	case 1016:
		return v.Level >= 3 && (class == 16 && v.Level <= 9 || class == 30 && v.Level <= 7)
	case 1126:
		return (class == 14 || class == 28 || class == 41) && v.Level >= 7 && v.Level <= 34
	case 1040, 1068:
		return v.Level == 3 && (class == 17 || class == 30 || class == 43)
	}
	return false
}

func (d *skillDefinition) bindPlayerRevival() error {
	bad := fmt.Errorf("unexpected Resurrection rank %d", d.DisplayLevel)
	if d.ID != 1016 || d.Mode != "A1" || d.MagicKind != "1" || d.TargetKind != "PC_BODY" || d.Ranks != "9" || d.DisplayLevel < 1 || d.DisplayLevel > 9 || len(d.Effects) != 1 || d.Effects[0].Name != "Resurrection" || d.Effects[0].Power != "#power" || d.Reagent != "" || d.HPConsume != "" || d.RawRange != "400" || d.RawEffectRange != "900" {
		return bad
	}
	for dest, raw := range map[*int32]string{&d.Cost: d.RawCost, &d.Initial: d.RawInitial, &d.Hit: d.RawHit, &d.Delay: d.RawDelay} {
		n, err := d.scalar(raw)
		if err != nil || n != math.Trunc(n) || n > math.MaxInt32 {
			return bad
		}
		*dest = int32(n)
	}
	// Rank one restores life without any experience recovery. scalar rejects zero.
	for _, table := range d.Tables {
		if table.Name == "#power" && strings.Join(strings.Fields(table.Values), " ") == "0 20 30 40 50 55 60 65 70" {
			d.Bonus = 0
			if d.DisplayLevel > 1 {
				power, err := d.scalar("#power")
				if err != nil {
					return err
				}
				d.Bonus = power
			}
			return nil
		}
	}
	return bad
}

func (s *play) selectableBody(a *participant, v *peerView) bool {
	if v == nil || !v.dead || v.blessing || s.worldBot || s.actor == nil || a == nil || a.mapBot || s.actor == a || a.world != &s.game.visibility || s.actor.world != a.world || v.siegeBlocksRaise || s.actor.match.Load() != nil || a.match.Load() != nil || s.actor.field.Load() != nil || a.field.Load() != nil {
		return false
	}
	known := false
	for _, d := range s.base().skills {
		if d.ID == 1016 && d.TargetKind == "PC_BODY" && !d.disabled {
			known = true
			break
		}
	}
	if !known {
		return false
	}
	from := position(s.selected)
	return nearCell(cellID(from), cellID(v.point)) && absDelta(from.z, v.z) <= 3000
}

// CT0 ConfirmDlg and DlgAnswer carry a requester ID. A new manual
// request must not consume an answer to a disconnected healer's dialog.
var revivalRequest atomic.Uint32

// Reserve zero for legacy party offers. Use the existing final CT0 DWORD
// in both directions. Never accept zero in place of a generated ID.
func nextRevivalRequest() uint32 {
	for {
		if id := revivalRequest.Add(1) & 0x7fffffff; id != 0 {
			return id
		}
	}
}

func (s *play) castPlayerRevival(now time.Time, t template, d skillDefinition) error {
	peer := s.peers[s.target]
	a := peer.actor
	reach, ok := supportRank(d)
	if s.sitting || s.controlled(now, false) || s.stall != nil || s.managing || t.fishingRod || t.mSpeed <= 0 || s.game.geo == nil || !ok || d.TargetKind != "PC_BODY" || peer.view == nil || !s.selectableBody(a, peer.view) || len(s.pending) != 0 || now.Before(s.ready) || now.Before(s.skillReuse[d.ID]) || s.mp < d.Initial || s.mp-d.Initial < d.Cost {
		return s.send(packet{37})
	}
	o := &partyRaise{caster: s.actor, request: nextRevivalRequest(), generation: peer.view.generation}
	previous := a.raise.Load()
	if previous != nil && now.Before(previous.until) && (previous.caster == nil || previous.caster.view.Load() != nil) {
		return s.send(packet{37})
	}
	valid := func(start bool) bool {
		v := a.view.Load()
		from := position(s.selected)
		if v == nil {
			return false
		}
		radius := t.radius[s.selected.Sex]
		if start {
			if distance2(from, v.point) >= float64(reach)+radius+v.radius {
				return false
			}
		} else if distance3(from, v.point) >= 900+radius {
			return false
		}
		return s.inside && s.actor == o.caster && s.health > 0 && s.mp >= d.Cost && s.peers[a.id].actor == a && a.raise.Load() == previous && s.selectableBody(a, v) && o.valid(a) && v.point == peer.view.point && s.game.geo.canSeeTarget(from, v.point)
	}
	if !valid(true) {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	if len(s.move.path) > 0 {
		if err := s.send(s.stopMoving()); err != nil {
			return err
		}
	}
	hit, shot := s.magicCharge(int32(float64(d.Hit) * 333 / float64(t.mSpeed)))
	reuse := int32(float64(d.Delay) * 333 / float64(t.mSpeed) * s.powerStat(4703, "mReuse", 1))
	s.startReuse(d.ID, d.DisplayLevel, now, reuse)
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	s.mp -= d.Initial
	s.pending = []impact{{at: s.ready, heal: &d, support: func(at time.Time) error {
		if s.target != a.id || !valid(false) {
			return s.send(packet{0x49}.ints(o.caster.id))
		}
		o.until = at.Add(time.Minute)
		a.shields.mu.Lock()
		delivered := o.valid(a) && a.raise.CompareAndSwap(previous, o)
		a.shields.mu.Unlock()
		if !delivered {
			return s.send(packet{0x49}.ints(o.caster.id))
		}
		s.mp -= d.Cost
		if shot > 1 {
			if err := s.reload(2); err != nil {
				return err
			}
		}
		return s.send(s.mana())
	}}}
	c, to := s.selected, peer.view.point
	return s.send(packet{0x48}.ints(s.actor.id, a.id, d.ID, d.DisplayLevel, hit, reuse, c.PosX, c.PosY, c.PosZ, 0, to.x, to.y, to.z), packet{0x76}.ints(s.actor.id, d.ID, d.DisplayLevel, 1, a.id), s.mana())
}
