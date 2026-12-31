package interlude

import (
	"fmt"
	"time"
)

// XML order here matches devices 18196..18199, not their speech strings.
func (d *dwarfPack) loadTombEffects(root string) error {
	var doc struct {
		Zones []struct {
			Name  string `xml:"name,attr"`
			Min   int32  `xml:"minZ,attr"`
			Max   int32  `xml:"maxZ,attr"`
			Stats []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:"val,attr"`
			} `xml:"stat"`
			Nodes []struct {
				X int32 `xml:"X,attr"`
				Y int32 `xml:"Y,attr"`
			} `xml:"node"`
		} `xml:"zone"`
	}
	if err := readExtraDefinition(root, "zones/effect.xml", &doc); err != nil {
		return err
	}
	for hall, prefix := range []string{"conquerors", "lords", "savants", "magistrates"} {
		for i, suffix := range []string{"weakness", "pddown", "poison", "nonheal"} {
			name := prefix + "_" + suffix
			z := &d.tombEffects[hall][i]
			for _, v := range doc.Zones {
				if v.Name != name {
					continue
				}
				attrs := map[string]string{}
				for _, stat := range v.Stats {
					attrs[stat.Name] = stat.Value
				}
				if attrs["skillIdLvl"] != [4]string{"4146-3;", "4145-3;", "4148-9;", "4624-9;"}[i] || attrs["chance"] != "70" || attrs["reuse"] != "5000" || attrs["default_enabled"] != "false" || len(z.Nodes) != 0 {
					return fmt.Errorf("invalid tomb effect %s", name)
				}
				z.Min, z.Max = v.Min, v.Max
				for _, p := range v.Nodes {
					z.Nodes = append(z.Nodes, xy{p.X, p.Y})
				}
			}
			if len(z.Nodes) < 3 || z.Min >= z.Max {
				return fmt.Errorf("missing tomb effect %s", name)
			}
		}
	}
	return nil
}

// Skill 4148/9 has five CT0 ticks per pulse and 66 damage per second.
const tombPoisonPeriod = 5 * 666 * time.Millisecond

type tombAffliction struct {
	next, poison time.Time
	until        [4]time.Time
}

func (a *tombAffliction) poisonDue(now time.Time) bool {
	if a.poison.IsZero() || now.Before(a.poison) || a.poison.After(a.until[2]) {
		return false
	}
	a.poison = a.poison.Add(tombPoisonPeriod)
	return true
}

func (s *play) tombAuras(r *tombRoom, now time.Time) error {
	a := &s.tombAffliction
	changed := false
	if s.health <= 0 {
		*a = tombAffliction{}
		return nil
	}
	for a.poisonDue(now) {
		if !s.invincible(now) && s.health > 1 {
			s.health = max(1, s.health-66*float64(float32(tombPoisonPeriod.Milliseconds())/1000))
			changed = true
		}
	}
	for i, end := range a.until {
		if !end.IsZero() && !now.Before(end) {
			a.until[i] = time.Time{}
			changed = true
			if i == 2 {
				a.poison = time.Time{}
			}
		}
	}
	if r != nil && !now.Before(a.next) {
		r.mu.Lock()
		w := r.state.Late
		r.mu.Unlock()
		if w.Started[4] != 0 {
			a.next = now.Add(5 * time.Second)
			for slot, v := range s.game.dwarves.waves[r.hall][4] {
				i := v.ID - 18196
				if i < 0 || i > 3 || w.Dead[4]&(1<<slot) != 0 || !a.until[i].IsZero() || !s.game.dwarves.tombEffects[r.hall][i].includes(position(s.selected)) || s.pathRoll(100) >= 70 {
					continue
				}
				a.until[i] = a.next
				if i == 2 {
					a.poison = now.Add(tombPoisonPeriod)
				}
				changed = true
			}
		}
	}
	if changed {
		return s.send(s.info(), s.vitals())
	}
	return nil
}
