// Lesser Healing Potion: ItemSkills, HealOverTime, BuffInfo and ExRegenMax.
package interlude

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"l2solo/internal/storage"
)

type potionEffect struct {
	Power                 float64
	Ticks, Seconds, Reuse int32
	next, until, ready    time.Time
}

func (p *potionEffect) load(root string) error {
	var list struct {
		Skills []struct {
			ID      int32  `xml:"id,attr"`
			Seconds string `xml:"abnormalTime"`
			Reuse   string `xml:"reuseDelay"`
			Effect  struct {
				Name  string `xml:"name,attr"`
				Ticks int32  `xml:"ticks,attr"`
				Power string `xml:"power"`
			} `xml:"effects>effect"`
		} `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data", "stats", "skills", "02000-02099.xml"), &list); err != nil {
		return err
	}
	for _, d := range list.Skills {
		if d.ID != 2031 || d.Effect.Name != "HealOverTime" {
			continue
		}
		p.Ticks = d.Effect.Ticks
		if _, err := fmt.Sscan(d.Seconds+" "+d.Reuse+" "+d.Effect.Power, &p.Seconds, &p.Reuse, &p.Power); err != nil {
			return err
		}
		if p.Ticks > 0 && p.Seconds > 0 && p.Reuse > 0 && finitePositive(p.Power) {
			return nil
		}
	}
	return errors.New("invalid lesser healing potion effect")
}
func (p potionEffect) period() time.Duration { return time.Duration(p.Ticks) * 666 * time.Millisecond }
func (s *play) drink(ctx context.Context, item *held, now time.Time) error {
	if s.actor == nil || s.health <= 0 || now.Before(s.potion.ready) {
		return s.send(packet{37})
	}
	if s.writes != nil {
		s.writes.potions = append(s.writes.potions, pendingPotion{s, item, now})
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	c := s.selected
	var n int64
	var err error
	if item.Quantity == 1 {
		n, err = s.game.q.FinishInterludePotion(ctx, storage.FinishInterludePotionParams{OwnerName: s.user, CharacterID: c.ObjectID, ObjectID: item.ObjectID})
	} else {
		n, err = s.game.q.ConsumeInterludePotion(ctx, storage.ConsumeInterludePotionParams{OwnerName: s.user, CharacterID: c.ObjectID, ObjectID: item.ObjectID, Quantity: item.Quantity})
	}
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("potion quantity changed")
	}
	return s.applyPotion(item, now)
}
func (s *play) applyPotion(item *held, now time.Time) error {
	c := s.selected
	p := *item.def.potion
	p.next = now.Add(p.period())
	p.until = now.Add(time.Duration(p.Seconds) * time.Second)
	p.ready = now.Add(time.Duration(p.Reuse) * time.Millisecond)
	s.potion = p
	s.startReuse(2031, 1, now, p.Reuse)
	item.Quantity--
	if item.Quantity == 0 {
		s.bags[c.ObjectID] = slices.DeleteFunc(s.bag(), func(v held) bool { return v.Quantity == 0 })
	}
	return s.send(s.bag().list(0), packet{0x48}.ints(c.ObjectID, c.ObjectID, 2031, 1, 0, p.Reuse, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ), p.regenPacket(), s.info())
}
func (s *play) healOverTime(now time.Time, capHP float64) {
	p := &s.potion
	if p.next.IsZero() {
		return
	}
	for !now.Before(p.next) && p.next.Before(p.until) {
		s.health = min(capHP, s.health+p.Power*float64(float32(p.period().Milliseconds())/1000))
		p.next = p.next.Add(p.period())
	}
	if !now.Before(p.until) {
		p.next = time.Time{}
	}
}

func (p potionEffect) regenPacket() packet {
	return packet{0xfe}.short(1).ints(1, p.Seconds, p.Ticks).doubles(p.Power * 0.9)
}
