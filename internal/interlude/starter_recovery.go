package interlude

import (
	"errors"
	"l2solo/internal/gamedata"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// DamageZone applies to players only. The stock CT0 pack has one enabled
// damage polygon. Never enable the disabled Tully workshop automatically.
type damageArea struct {
	territory
	hp     float64
	period time.Duration
}

func (p *gamePack) loadDamageZone(root string) error {
	var list struct {
		Enabled bool `xml:"enabled,attr"`
		Zones   []struct {
			territory
			Name  string `xml:"name,attr"`
			Stats []struct {
				Name  string `xml:"name,attr"`
				Value string `xml:"val,attr"`
			} `xml:"stat"`
		} `xml:"zone"`
	}
	if p.report.JSONFiles > 0 {
		raw, err := os.ReadFile(filepath.Join(root, "extra/zones/damage.xml.json"))
		if err != nil {
			return err
		}
		if err = gamedata.DecodeDefinition(raw, &list); err != nil {
			return err
		}
	} else if err := readDataXML(filepath.Join(root, "data/zones/damage.xml"), &list); err != nil {
		return err
	}
	for _, z := range list.Zones {
		if z.Name != "cruma_boss_damage_zone" {
			continue
		}
		area := &damageArea{territory: z.territory}
		for _, s := range z.Stats {
			if s.Name == "default_enabled" && s.Value == "false" {
				return nil
			}
			n, e := strconv.Atoi(s.Value)
			if e != nil {
				return e
			}
			switch s.Name {
			case "dmgHPSec":
				area.hp = float64(n)
			case "reuse":
				area.period = time.Duration(n) * time.Millisecond
			}
		}
		if !list.Enabled || len(z.Nodes) < 3 || area.period <= 0 || area.hp <= 0 {
			return errors.New("invalid Cruma damage zone")
		}
		p.damageArea = area
		return nil
	}
	return errors.New("missing Cruma damage zone")
}
func (s *play) zoneTick(now time.Time) error {
	a := s.game.damageArea
	if a == nil {
		return nil
	}
	pos := position(s.selected)
	if pos.z < a.Min || pos.z > a.Max || !a.contains(pos.x, pos.y) {
		s.zoneNext = time.Time{}
		return nil
	}
	if s.zoneNext.IsZero() {
		s.zoneNext = now.Add(10 * time.Millisecond)
	}
	if now.Before(s.zoneNext) {
		return nil
	}
	s.zoneNext = now.Add(a.period)
	amount := a.hp
	for _, d := range s.learned {
		if d.ID == 295 {
			amount *= 1 - d.Bonus/100
		}
	}
	return s.send(s.takeDamageAt(amount, now)...)
}
func (s *play) deathPacket() packet {
	var hq int32
	if _, ok := s.hqSpawn(); ok {
		hq = 1
	}
	return packet{6}.ints(s.selected.ObjectID, 1, 0, 0, hq, 0, 0)
}

func (s *play) takeDamageAt(amount float64, now time.Time) []packet {
	if s.health <= 0 {
		return nil
	}
	if s.invincible(now) {
		return nil
	}
	if amount > 0 {
		delete(s.boosts, 441)
	}
	if amount > 0 && s.battlefield != nil {
		s.woundedUntil = now.Add(15 * time.Second)
	}
	s.health = max(0, s.health-amount)
	out := []packet{s.vitals()}
	if s.health == 0 {
		if s.mount == 12621 {
			s.landMount()
		}
		s.mount = 0
		s.actor.here.Store(nil)
		s.picking = 0
		s.auto = nil
		s.autoNext = time.Time{}
		s.pending = nil
		s.cry = nil
		s.stances = nil
		offer, preserve := s.revivalBlessing(now)
		if bless, ok := s.boosts[1323]; preserve || ok && now.Before(bless.until) {
			s.preservedOnDeath = true
			delete(s.boosts, 1323)
			s.expireBoosts(now)
			out = append(out, s.effects(now))
		} else {
			s.boosts = nil
			s.potion.next = time.Time{}
		}
		s.move.path = nil
		s.move.remaining = nil
		s.sitting = false
		s.relax = nil
		s.zoneNext = time.Time{}
		out = append(out, s.deathPacket())
		if offer != nil {
			out = append(out, offer)
		}
	}
	return out
}
func (s *play) rest(now time.Time, d *skillDefinition) error {
	if s.health <= 0 || len(s.pending) > 0 || now.Before(s.ready) || len(s.move.path) > 0 || len(s.move.remaining) > 0 {
		return s.send(packet{37})
	}
	if d != nil && s.relax != nil {
		s.relax = nil
		return s.send(s.info())
	}
	if d != nil && s.mp < d.Cost {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	if d != nil {
		s.mp -= d.Cost
		s.relax = d
		s.relaxTick = now.Add(d.Period)
		s.sitting = true
	} else {
		s.sitting = !s.sitting
		s.relax = nil
	}
	c := s.selected
	mode := int32(1)
	if s.sitting {
		mode = 0
	}
	msg := packet{0x2f}.ints(c.ObjectID, mode, c.PosX, c.PosY, c.PosZ)
	s.game.broadcast(s.actor, position(c), msg)
	return s.send(msg, s.mana())
}
func (s *play) relaxBonus(now time.Time, hp float64) float64 {
	if s.relax == nil || !s.sitting {
		return 0
	}
	d := s.relax
	for !now.Before(s.relaxTick) {
		cost := d.Drain * float64(float32(d.Period.Milliseconds())/1000)
		if s.health+1 > hp || float64(s.mp)+s.mpPart < cost {
			s.relax = nil
			return 0
		}
		s.setMana(float64(s.mp) + s.mpPart - cost)
		s.relaxTick = s.relaxTick.Add(d.Period)
	}
	return d.Bonus
}
