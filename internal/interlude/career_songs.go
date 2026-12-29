package interlude

import (
	"fmt"
	"time"
)

func song(id int32) bool { return id == 349 || id >= 363 && id <= 366 }
func (d skillDefinition) bindSong(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("unexpected CT0 song %d", d.ID)
	if d.MagicKind != "3" || d.Mode != "A2" || d.Ranks != "1" || w.rank != 1 || d.TargetKind != "PARTY" || d.AreaRange != "1000" || d.Lifetime != "120" || d.Priority != "1" || d.Reagent != "" || len(d.Effects) != 1 || d.RawCost != "60" {
		return bad
	}
	group, ops, kind, name := "SONG_OF_RENEWAL", "mReuse0.7pReuse0.7magicalMpConsumeRate0.95physicalMpConsumeRate0.95", "", "Buff"
	switch d.ID {
	case 363:
		group, ops = "SONG_OF_MEDITATION", "regMp1.2magicalMpConsumeRate0.9"
	case 364:
		group, ops = "SONG_OF_CHAMPION", "pReuse0.7physicalMpConsumeRate0.8"
	case 365:
		group, ops, kind = "DANCE_OF_SIREN", "mCritRate2", "DUAL"
	case 366:
		group, ops, kind, name = "DANCE_OF_SHADOW", "runSpd0.5", "DUAL", "SilentMove"
	}
	var got string
	for _, m := range d.Effects[0].Mul {
		got += m.Stat + m.Raw
	}
	if got != ops || d.Group != group || d.Conditions.Using.Kind != kind || d.Effects[0].Name != name {
		return bad
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	w.aura = true
	w.modifier = &attackModifier{duration: 120 * time.Second, group: group, priority: 1, factor: 1}
	p[&w.area] = d.AreaRange
	return nil
}

// Dance cost is independent of magic and physical MP rates in CreatureStat.
func (t template) songDefinition(d skillDefinition) skillDefinition {
	if d.Attack == nil {
		return d
	}
	w := *d.Attack
	for id := range t.boosts {
		if song(id) {
			w.cost += (d.Attack.cost + 1) / 2
		}
	}
	if t.pass.rhythm > 0 {
		w.cost = int32(float64(w.cost) * t.pass.rhythm)
	}
	d.Attack = &w
	return d
}
func (t template) songRates(d skillDefinition) (float64, float64) {
	if d.MagicKind == "2" || d.MagicKind == "3" {
		return 1, 1
	}
	cost, reuse := 1., 1.
	if t.boosts[349].id == 349 {
		cost *= .95
		reuse *= .7
	}
	if d.MagicKind == "1" {
		if t.boosts[363].id == 363 {
			cost *= .9
		}
	} else if t.boosts[364].id == 364 {
		cost *= .8
		reuse *= .7
	}
	if d.StaticReuse == "true" {
		reuse = 1
	}
	return cost, reuse
}

func (s *play) castSong(now time.Time, t template, w *attackSkill) error {
	if s.actor == nil || t.pSpeed <= 0 || s.mount != 0 || w.id >= 365 && t.pass.weapon != "DUAL" {
		return s.send(packet{37})
	}
	hit := max(500, int32(float64(w.hit)*300/float64(t.pSpeed)))
	reuse := int32(float32(w.reuse) * (333 / float32(t.pSpeed)))
	s.startReuse(w.id, w.rank, now, reuse)
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	s.pending = []impact{{spell: w, launch: true, at: s.ready.Add(-400 * time.Millisecond)}}
	p, id := position(s.selected), s.actor.id
	return s.send(packet{0x48}.ints(id, id, w.id, w.rank, hit, reuse, p.x, p.y, p.z, 0, p.x, p.y, p.z))
}
