package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"l2solo/internal/gamedata"
)

type gateZones struct{ both, caster []territory }
type partyCall struct {
	source *participant
	roster *partyRoster
	at     point
}

func (p *gamePack) loadGateZones(root string) error {
	var areas gateZones
	var found [3]bool
	for _, f := range []struct{ name, kind string }{{"no_summon_friend", "NoSummonFriendZone"}, {"gm_room", "JailZone"}, {"dummy", "ScriptZone"}} {
		var list struct {
			Enabled bool `xml:"enabled,attr"`
			Zones   []struct {
				territory
				ID    int    `xml:"id,attr"`
				Kind  string `xml:"type,attr"`
				Shape string `xml:"shape,attr"`
			} `xml:"zone"`
		}
		if p.report.JSONFiles > 0 {
			raw, err := os.ReadFile(filepath.Join(root, "extra/zones", f.name+".xml.json"))
			if err != nil {
				return err
			}
			if err = gamedata.DecodeDefinition(raw, &list); err != nil {
				return err
			}
		} else if err := readDataXML(filepath.Join(root, "data/zones", f.name+".xml"), &list); err != nil {
			return err
		}
		if !list.Enabled || len(list.Zones) == 0 {
			return fmt.Errorf("missing active zones %s", f.name)
		}
		for _, z := range list.Zones {
			if f.name == "dummy" && (z.ID < 10501 || z.ID > 10503) {
				continue
			}
			if z.Kind != f.kind || z.Shape != "NPoly" || len(z.Nodes) < 3 || z.Min > z.Max {
				return fmt.Errorf("invalid Gate Chant polygon %s/%d", f.name, z.ID)
			}
			if f.name == "dummy" {
				found[z.ID-10501] = true
				areas.caster = append(areas.caster, z.territory)
			} else {
				areas.both = append(areas.both, z.territory)
			}
		}
	}
	if found != [3]bool{true, true, true} {
		return fmt.Errorf("missing Gate Chant exclusions")
	}
	p.callZones = &areas
	return nil
}
func (g *gateZones) permits(at point, caster bool) bool {
	if g == nil {
		return false
	}
	for _, z := range g.both {
		if z.includes(at) {
			return false
		}
	}
	if caster {
		for _, z := range g.caster {
			if z.includes(at) {
				return false
			}
		}
	}
	return true
}
func (d skillDefinition) bindGate(w *attackSkill, p map[*int32]string) error {
	if w.rank != 1 || d.Mode != "A1" || d.TargetKind != "SELF" || d.MagicKind != "1" || d.Conditions.Player.CallPC != "true" || d.Conditions.Not.Player.ZoneIDs != "10501, 10502, 10503" || d.StaticReuse != "true" || d.RawDelay != "600000" || d.RawHit != "15000" || d.RawCost != "57" || d.RawInitial != "227" || d.Reagent != "8615" || d.ReagentCount != "4" || len(d.Effects) != 1 || d.Effects[0].Name != "CallParty" {
		return fmt.Errorf("unexpected CT0 Gate Chant")
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	w.aura = true
	p[&w.initial], p[&w.consumeID], p[&w.consumeCount] = d.RawInitial, d.Reagent, d.ReagentCount
	return nil
}
func (s *play) gateCaster() bool {
	return s.actor != nil && s.health > 0 && s.actor.match.Load() == nil && s.seat == nil && s.game.callZones.permits(position(s.selected), true)
}

// CallParty uses the party at impact, including members outside known cells.
// Only the destination session may move its character or change its inventory.
func (s *play) callParty() {
	r := s.actor.roster()
	if r == nil || !s.gateCaster() {
		return
	}
	call := &partyCall{s.actor, r, position(s.selected)}
	for _, a := range r.members {
		if a == s.actor {
			continue
		}
		q := &a.shields
		q.mu.Lock()
		q.pending = append(q.pending, shieldDelivery{gate: call})
		q.mu.Unlock()
	}
}
func (a *participant) markOffense(now time.Time) {
	if a == nil {
		return
	}
	until := now.Add(15 * time.Second).UnixNano()
	for old := a.offenseUntil.Load(); old < until; old = a.offenseUntil.Load() {
		if a.offenseUntil.CompareAndSwap(old, until) {
			return
		}
	}
}
func (s *play) acceptsCall(c *partyCall, now time.Time) bool {
	return c.roster != nil && c.source != s.actor && c.source.roster() == c.roster && s.actor.roster() == c.roster && s.health > 0 && s.stall == nil && !s.managing && s.seat == nil && s.actor.match.Load() == nil && !s.controlled(now, true) && s.auto == nil && !now.Before(s.woundedUntil) && now.UnixNano() >= s.actor.offenseUntil.Load() && s.game.callZones.permits(position(s.selected), false) && s.game.callZones.permits(c.at, true)
}
