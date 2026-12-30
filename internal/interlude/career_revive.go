package interlude

import (
	"context"
	"errors"
	"math"
	"path/filepath"
	"sync/atomic"
	"time"

	"l2solo/internal/storage"
)

const wolfScroll = 6387
const revivePrompt = 1510

// Verify the supported CT0 static skill before exposing its item to the lab.
func (p *gamePack) loadWolfScroll(root string) error {
	d := p.defs[wolfScroll]
	if !d.stackable || d.handler != "ItemSkills" || d.shotSkill != 2179 || d.shotLevel != 1 {
		return errors.New("invalid pet resurrection scroll")
	}
	var rows struct {
		Skills []struct {
			ID          int32  `xml:"id,attr"`
			Target      string `xml:"targetType"`
			Magic       string `xml:"isMagic"`
			Reach       string `xml:"castRange"`
			EffectRange string `xml:"effectRange"`
			Hit         string `xml:"hitTime"`
			Item        string `xml:"itemConsumeId"`
			Count       string `xml:"itemConsumeCount"`
			Effects     []struct {
				Name  string `xml:"name,attr"`
				Power string `xml:"power"`
			} `xml:"effects>effect"`
		} `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data/stats/skills/02100-02199.xml"), &rows); err != nil {
		return err
	}
	for _, r := range rows.Skills {
		if r.ID == 2179 && r.Target == "PC_BODY" && r.Magic == "2" &&
			r.Reach == "400" && r.EffectRange == "600" && r.Hit == "15000" &&
			r.Item == "6387" && r.Count == "1" && len(r.Effects) == 1 &&
			r.Effects[0].Name == "Resurrection" && r.Effects[0].Power == "100" {
			return nil
		}
	}
	return errors.New("unsupported pet resurrection skill 2179")
}

// A body is published once per death and session. A caster can propose a
// resurrection but only the owner changes HP, XP, inventory or the deadline.
type wolfBody struct {
	view  petView
	until time.Time
	maxHP int32
	offer atomic.Pointer[wolfRequest]
}
type wolfRequest struct{ name string }

func (s *play) bindWolfBody() {
	p := &s.career.pet
	p.body = &wolfBody{view: s.pet, until: p.until, maxHP: p.maxHP}
}

type wolfTarget struct {
	owner *participant
	body  *wolfBody
}
type wolfRevival struct {
	wolfTarget
	scroll   int32
	due      time.Time
	launched bool
}

func (s *play) deadWolf(id int32) wolfTarget {
	if s.career == nil || id == 0 || s.visible[id] != nil || s.peers[id].actor != nil {
		return wolfTarget{}
	}
	if s.pet.id == id && s.petDead() && s.duelControlItem() != nil {
		return wolfTarget{s.actor, s.career.pet.body}
	}
	for _, peer := range s.peers {
		if peer.view != nil && peer.view.pet.id == id && peer.view.petDead {
			return wolfTarget{peer.actor, peer.view.wolf}
		}
	}
	return wolfTarget{}
}

func (t wolfTarget) valid(s *play, now time.Time) bool {
	if t.body == nil || t.owner == nil || !s.ownsCharacter() || now.UnixMilli() > t.body.until.UnixMilli() || !nearCell(cellID(position(s.selected)), cellID(t.body.view.pos)) {
		return false
	}
	if t.owner == s.actor {
		return s.career.pet.body == t.body && s.petDead() && s.duelControlItem() != nil
	}
	v := t.owner.view.Load()
	return s.peers[t.owner.id].actor == t.owner && v != nil && v.wolf == t.body && v.petDead
}

func (s *play) startWolfRevival(v *held, now time.Time) error {
	t := s.deadWolf(s.target)
	if !t.valid(s, now) {
		return s.send(packet{0x64}.ints(144, 0), packet{37})
	}
	if t.body.offer.Load() != nil {
		return s.send(packet{0x64}.ints(1513, 0))
	}
	r := &s.career.revival
	if r.body != nil || s.sitting || now.Before(s.ready) {
		return s.send(packet{37})
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	*r = wolfRevival{wolfTarget: t, scroll: v.ObjectID}
	to := t.body.view.pos
	if distance2(position(s.selected), to) >= s.wolfReach(t.body) {
		if move := s.approach(to, math.Nextafter(s.wolfReach(t.body), 0), true, now); move != nil {
			return s.send(move)
		}
		return s.cancelWolfRevival()
	}
	return s.beginWolfCast(now)
}
func (s *play) wolfReach(b *wolfBody) float64 {
	return float64(400 + int(s.base().radius[0]) + int(b.view.template.npc.Radius.Value))
}
func (s *play) beginWolfCast(now time.Time) error {
	r := &s.career.revival
	c, v := s.selected, s.findItem(wolfScroll)
	pet := r.body.view
	to := pet.pos
	if v == nil || v.ObjectID != r.scroll || s.target != pet.id || s.sitting || len(s.pending) != 0 || s.controlled(now, false) || distance2(position(c), to) >= s.wolfReach(r.body) || !s.game.geo.canSeeTarget(position(c), to) {
		return s.cancelWolfRevival()
	}
	if len(s.move.path) != 0 || len(s.move.remaining) != 0 {
		if err := s.send(s.stopMoving()); err != nil {
			return err
		}
	}
	if err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.spend(ctx, q, v, 1) }); err != nil {
		*r = wolfRevival{}
		return s.exchangeResult(err)
	}
	r.due = now.Add(15 * time.Second)
	return s.send(s.bag().list(0),
		packet{0x48}.ints(c.ObjectID, pet.id, 2179, 1, 15000, 0, c.PosX, c.PosY, c.PosZ, 0, to.x, to.y, to.z),
		packet{0x76}.ints(c.ObjectID, 2179, 1, 1, pet.id))
}
func (s *play) cancelWolfRevival() error {
	if s.career == nil || s.career.revival.body == nil {
		return nil
	}
	walking := s.career.revival.due.IsZero()
	s.career.revival = wolfRevival{}
	if walking {
		return s.send(s.stopMoving(), packet{37})
	}
	return s.send(packet{0x49}.ints(s.selected.ObjectID))
}

func (s *play) tickWolfRevival(now time.Time) error {
	r := &s.career.revival
	if r.body != nil {
		if err := s.progressWolfCast(r, now); err != nil {
			return err
		}
	}
	p := &s.career.pet
	if p.body != nil && !p.offered {
		if offer := p.body.offer.Load(); offer != nil {
			p.offered = true
			p.reviveRequest = nextRevivalRequest()
			return s.send(packet{0xed}.ints(revivePrompt, 1, 0).text(offer.name).ints(0, int32(p.reviveRequest)))
		}
	}
	return nil
}
func (s *play) progressWolfCast(r *wolfRevival, now time.Time) error {
	if !r.valid(s, now) {
		return s.cancelWolfRevival()
	}
	if r.due.IsZero() {
		if r.body.offer.Load() != nil || s.target != r.body.view.id || s.controlled(now, true) {
			return s.cancelWolfRevival()
		}
		if len(s.move.path) > 0 || len(s.move.remaining) > 0 {
			return nil
		}
		return s.beginWolfCast(now)
	}
	if !r.launched {
		if now.Before(r.due.Add(-400 * time.Millisecond)) {
			return nil
		}
		from, to := position(s.selected), r.body.view.pos
		if distance3(from, to) >= float64(600+int(s.base().radius[0])) || !s.game.geo.canSeeTarget(from, to) {
			return s.cancelWolfRevival()
		}
		r.launched = true
	}
	if now.Before(r.due) {
		return nil
	}
	offered := r.body.offer.CompareAndSwap(nil, &wolfRequest{name: s.selected.Name})
	*r = wolfRevival{}
	if !offered {
		return s.send(packet{0x64}.ints(1513, 0))
	}
	return nil
}

func (s *play) answerWolfRevival(b []byte, now time.Time) error {
	if len(b) != 13 {
		return errPacket
	}
	p := &s.career.pet
	if le.Uint32(b[1:]) != revivePrompt || p.reviveRequest == 0 || le.Uint32(b[9:]) != p.reviveRequest || !p.offered || !s.petDead() || !s.ownsCharacter() || s.duelControlItem() == nil || now.UnixMilli() > p.until.UnixMilli() {
		return nil
	}
	p.offered = false
	if le.Uint32(b[5:]) != 1 {
		p.body.offer.Store(nil)
		return nil
	}
	if err := s.changePet(func(r *petRow) error {
		if r.Hp != 0 || r.UntilMs < now.UnixMilli() {
			return errRefused
		}
		x := petExperience{r.Xp, r.BeforeXp}
		x.restore(100)
		level, _ := x.stats(s.pet.template)
		r.Xp, r.BeforeXp = x.current, 0
		r.Hp = int32(float64(s.game.petHP(s.pet.template, level)) * 0.65)
		r.UntilMs = 0
		return nil
	}); err != nil {
		return err
	}
	p.body = nil
	p.until = time.Time{}
	p.feedAt = now.Add(10 * time.Second)
	s.publishPeer()
	return s.send(packet{7}.ints(s.pet.id), packet{14}.ints(s.pet.id, 2, 9, p.hp, 10, p.maxHP), s.wolfStatus())
}
