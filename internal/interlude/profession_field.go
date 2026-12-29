package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"time"
)

type fieldSpec struct {
	template *npcData
	duration time.Duration
}

func battleSymbol(id int32) bool { return id >= 454 && id <= 460 }
func selfSymbol(id int32) bool   { return battleSymbol(id) && id != 455 }
func fieldMagic(id int32) bool   { return battleSymbol(id) || id == 1422 || id == 1424 }
func forceRequired(id int32) int32 {
	if battleSymbol(id) || id == 1424 {
		return 2
	}
	return 3
}

func (d skillDefinition) bindField(w *attackSkill, p map[*int32]string) error {
	expected := "13028"
	if d.ID == 1424 {
		expected = "13030"
	}
	target, kind, static, reagent, force := "GROUND", "1", "true", "8876", 5105
	if battleSymbol(d.ID) {
		expected = strconv.Itoa(int(d.ID) - 454 + 13018)
		kind, static, reagent, force = "2", "", "8875", 5104
		if selfSymbol(d.ID) {
			target = "SELF"
			delete(p, &w.reach)
		}
	}
	if d.BlockedOlympiad != "true" || d.Mode != "A1" || d.TargetKind != target || d.MagicKind != kind || d.StaticReuse != static || d.Conditions.Player.Active != fmt.Sprintf("%d,%d", force, forceRequired(d.ID)) || d.Reagent != reagent || d.ReagentCount != "1" || len(d.Effects) != 1 || d.Effects[0].FieldNPC != expected || d.Effects[0].FieldCount != "1" {
		return fmt.Errorf("unexpected effect point skill %d", d.ID)
	}
	delete(p, &w.power)
	p[&w.initial] = d.RawInitial
	p[&w.consumeID] = d.Reagent
	p[&w.consumeCount] = d.ReagentCount
	return nil
}

func loadField(root string, raw string) (*fieldSpec, error) {
	id, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return nil, err
	}
	rows, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs/13000-13099.xml"))
	if err != nil {
		return nil, err
	}
	for _, d := range rows {
		if d.ID != int32(id) || d.Type != "EffectPoint" {
			continue
		}
		for _, p := range d.Params {
			if p.Name == "despawn_time" {
				sec, e := strconv.ParseInt(p.Value, 10, 32)
				if e == nil && sec > 0 {
					return &fieldSpec{d, time.Duration(sec) * time.Second}, nil
				}
				break
			}
		}
	}
	return nil, fmt.Errorf("missing effect point or lifetime for NPC %d", id)
}

func (s *play) beginField(w *attackSkill, center point, hit int32, charged bool) error {
	from := position(s.selected)
	id := s.selected.ObjectID
	if !selfSymbol(w.id) {
		s.selected.Heading = combatHeading(from, center)
	}
	s.pending = []impact{{center: center, spell: w, charged: charged, launch: true, at: s.ready.Add(-400 * time.Millisecond)}}
	return s.send(packet{0x48}.ints(id, id, w.id, w.rank, hit, w.reuse, from.x, from.y, from.z, 0, from.x, from.y, from.z), s.mana())
}

// CT0 Ground includes the caster for SummonNpc even on empty ground.
// SummonNpc schedules despawn but does not execute the template's union_skill.
func (s *play) fieldImpact(h impact, now time.Time) error {
	w := h.spell
	id := s.selected.ObjectID
	if h.launch {
		h.launch = false
		h.at = h.at.Add(400 * time.Millisecond)
		s.pending = append(s.pending, h)
		return s.send(packet{0x76}.ints(id, w.id, w.rank, 1, id))
	}
	s.mp -= w.cost
	if selfSymbol(w.id) {
		h.center = position(s.selected)
	}
	g := s.game
	g.spirits.mu.Lock()
	n := g.spawnTemporaryLocked(w.field.template, h.center, now.Add(w.field.duration))
	n.fieldOwner = id
	g.spirits.mu.Unlock()
	if h.charged {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	if err := s.syncNPCs(); err != nil {
		return err
	}
	return s.send(s.mana())
}
