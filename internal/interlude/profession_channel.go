package interlude

import (
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"time"
)

func groundMagic(id int32) bool {
	return fieldMagic(id) && !selfSymbol(id) || id == 1419 || id == 1420 || id == 1421 || id == 1423
}
func partyForce(id int32) bool  { return id == 426 || id == 427 }
func forceEffect(id int32) bool { return id == 5104 || id == 5105 }

type forceSpec struct {
	id          int32
	group, stat string
}

func forceFor(id int32) forceSpec {
	if id == 426 {
		return forceSpec{5104, "PHYSICAL_STANCE", "pAtk"}
	}
	return forceSpec{5105, "MAGICAL_STANCE", "mAtk"}
}
func channelMagic(id int32) bool { return partyForce(id) || groundMagic(id) && !fieldMagic(id) }

// Both force effects are separate buffs, never teachable skills.
func validateForce(root string, skill int32) error {
	spec := forceFor(skill)
	var batch struct {
		Skills []skillDefinition `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data/stats/skills/05100-05199.xml"), &batch); err != nil {
		return err
	}
	for _, d := range batch.Skills {
		if d.ID != spec.id || d.Group != spec.group || d.Mode != "A2" || d.TargetKind != "SELF" || d.MagicKind != "2" || d.RawMagic != "77" || d.Ranks != "3" || d.Lifetime != "15" || d.Priority != "#abnormalLevels" || len(d.Effects) != 1 || d.Effects[0].Name != "Buff" || len(d.Effects[0].Mul) != 1 {
			continue
		}
		m := d.Effects[0].Mul[0]
		if m.Stat == spec.stat && m.Raw == "#"+spec.stat && len(d.Tables) == 2 && d.Tables[0].Name == d.Priority && d.Tables[0].Values == "1 2 3" && d.Tables[1].Name == m.Raw && d.Tables[1].Values == "1.05 1.10 1.15" {
			return nil
		}
	}
	return fmt.Errorf("invalid channel effect %d", spec.id)
}
func (d skillDefinition) bindChannel(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("invalid CT0 channel %d", d.ID)
	if w.rank != 1 || d.RawHit != "15000" || d.ChannelDelay != "" || len(d.Effects) != 0 {
		return bad
	}
	p[&w.pulse] = d.ChannelCost
	if partyForce(d.ID) {
		if d.Mode != "CA5" || d.TargetKind != "PARTY_NOTME" || d.MagicKind != "2" || d.ChannelID != fmt.Sprint(forceFor(d.ID).id) || d.RawRange != "400" || d.RawDelay != "30000" || d.ChannelPeriod != "" || d.ChannelCost != "15" || d.RawCost != "" || d.RawInitial != "" || d.RawEffectRange != "600" {
			return bad
		}
		delete(p, &w.cost)
		delete(p, &w.power)
		p[&w.escape] = d.RawEffectRange
		return nil
	}
	if d.Mode != "CA1" || d.TargetKind != "GROUND" || d.MagicKind != "1" || d.ChannelID != fmt.Sprint(d.ID) || d.ChannelPeriod != "2" || d.ChannelCost != "80" || d.StaticReuse != "true" || d.RawEffectRange != "" || d.Reagent != "8876" || d.ReagentCount != "1" || d.Conditions.Player.Active != "5105,3" || len(d.ChannelEffects) != 1 || d.ChannelEffects[0].Name != "MagicalDamage" || d.Element != map[int32]string{1419: "0", 1420: "2", 1421: "1", 1423: "5"}[d.ID] {
		return bad
	}
	w.element = int32(d.Element[0] - '0')
	p[&w.elementPower] = d.ElementPower
	p[&w.consumeID] = d.Reagent
	p[&w.consumeCount] = d.ReagentCount
	p[&w.area] = d.AreaRange
	p[&w.initial] = d.RawInitial
	return nil
}

type spellChannel struct {
	w       *attackSkill
	end     time.Time
	center  point
	initial []*npc
	paid    bool
}

func (s *play) groundTargets(center point, w *attackSkill, now time.Time) []*npc {
	var out []*npc
	for _, n := range s.visible {
		if n == nil || !n.monster() || n.castleTower || n.castleGuard && !s.guardHostile(n) || n.dwarfOwner != 0 && n.dwarfOwner != s.actor.id {
			continue
		}
		to := n.location()
		if distance2(center, to) < float64(w.area) && s.game.geo.canSeeTarget(position(s.selected), to) && n.health(now, 0) > 0 {
			out = append(out, n)
		}
	}
	return out
}

func (s *play) beginChannel(now time.Time, w *attackSkill, center point) error {
	from := position(s.selected)
	s.startReuse(w.id, w.rank, now, w.reuse)
	s.ready = now.Add(time.Duration(w.hit) * time.Millisecond)
	s.mp -= w.initial
	ch := &spellChannel{w: w, end: s.ready, center: center}
	if groundMagic(w.id) {
		ch.initial = s.groundTargets(center, w, now)
		s.selected.Heading = combatHeading(from, center)
	}
	s.pending = []impact{{channel: ch, spell: w, at: now.Add(2 * time.Second)}}
	id := s.selected.ObjectID
	return s.send(packet{0x48}.ints(id, id, w.id, w.rank, w.hit, w.reuse, from.x, from.y, from.z, 0, from.x, from.y, from.z), s.mana())
}

// Count distinct paid channels in immutable party snapshots. Recipients
// serialize upgrades in their own inbox, never write another player's boosts.
func (s *play) pulseForce(w *attackSkill, at time.Time) error {
	r := s.actor.party.Load()
	if r == nil {
		return nil
	}
	from := position(s.selected)
	radius := s.game.classes[s.selected.ClassID].radius[s.selected.Sex]
	for _, peer := range r.members {
		if peer == s.actor {
			continue
		}
		v := peer.view.Load()
		if !v.selectable(from) || distance3(from, v.point) > float64(w.escape)+radius+v.radius || !s.game.geo.canSeeTarget(from, v.point) {
			continue
		}
		rank := int32(1)
		for _, other := range r.members {
			if other == peer || other == s.actor {
				continue
			}
			u := other.view.Load()
			if u != nil && !u.dead && u.forceID == w.id && at.UnixNano() < u.forceEnd && distance3(u.point, v.point) <= 1500+u.radius+v.radius {
				rank++
			}
		}
		rank = min(rank, 3)
		q := &peer.shields
		q.mu.Lock()
		if current := peer.view.Load(); current != nil && !current.dead && current.generation == v.generation && current.point == v.point && peer.party.Load() == r {
			b := forceBuff(w.id, rank)
			b.until = at.Add(b.duration)
			q.enqueue(at, shieldDelivery{herbEffect: b, from: s.actor.id})
		}
		q.mu.Unlock()
		if err := s.send(packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, peer.id)); err != nil {
			return err
		}
	}
	return nil
}

func forceBuff(skill, rank int32) herbEffect {
	spec := forceFor(skill)
	return herbEffect{id: spec.id, level: rank, priority: rank, magicLevel: 77, group: spec.group, stat: spec.stat, amount: [3]float64{1.05, 1.10, 1.15}[rank-1], duration: 15 * time.Second}
}
func (s *play) channelTick(h impact) error {
	ch, at := h.channel, h.at
	w := ch.w
	abort := func() error { s.ready = at; return s.send(packet{0x49}.ints(s.selected.ObjectID), s.mana()) }
	if s.health <= 0 || s.game.geo == nil || s.actor == nil {
		return abort()
	}
	if !at.Before(ch.end.Add(-400 * time.Millisecond)) {
		if partyForce(w.id) {
			return s.send(s.mana())
		}
		if len(ch.initial) == 0 || s.mp < w.cost {
			return abort()
		}
		_, shot := s.magicCharge(w.hit)
		return s.elementImpact(impact{spell: w, launch: true, at: at, targets: ch.initial, shot: shot, charged: shot > 1}, at, rand.IntN)
	}
	if s.mp < w.pulse {
		return abort()
	}
	s.mp -= w.pulse
	ch.paid = true
	if partyForce(w.id) {
		if err := s.pulseForce(w, at); err != nil {
			return err
		}
	} else {
		// Skill defaults effectRange to -1. SkillChannelizer uses that
		// value plus both collision radii, not affectRange or castRange.
		radius := int32(s.game.classes[s.selected.ClassID].radius[s.selected.Sex])
		for _, n := range s.groundTargets(ch.center, w, at) {
			if distance3(position(s.selected), n.location()) > float64(radius+int32(n.data.Radius.Value)-1) {
				continue
			}
			tick := *w
			tick.cost = 0
			_, shot := s.magicCharge(w.hit)
			if err := s.send(packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, n.id)); err != nil {
				return err
			}
			if err := s.elementImpact(impact{spell: &tick, targets: []*npc{n}, shot: shot, charged: shot > 1}, at, rand.IntN); err != nil {
				return err
			}
		}
	}
	h.at = at.Add(2 * time.Second)
	launch := ch.end
	if !partyForce(w.id) {
		launch = launch.Add(-400 * time.Millisecond)
	}
	if h.at.After(launch) {
		h.at = launch
	}
	s.pending = append(s.pending, h)
	return s.send(s.mana())
}
