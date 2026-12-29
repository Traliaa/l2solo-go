// Q00348 An Arrogant Search: the solo route to the emperor.
package interlude

import (
	"context"
	"time"

	"l2solo/internal/storage"
)

func (x *dwarfStep) hanellin() {
	a, n, k := x.action, x.n, dwarfCond(348, x.stage)
	if a == "kill" || a == "hit" {
		switch {
		case k == 2 && (n == 20657 || n == 20658) && !x.has(4287) && x.roll(10) == 0:
			x.swap(4287)
		case k >= 5 && k < 21:
			switch n {
			case 27182:
				if !x.has(4292) && !x.has(4397) {
					x.stage = 11
					x.swap(4292)
				}
			case 27183:
				if !x.has(4293) && !x.has(4399) {
					x.stage = 15
					x.swap(4293)
				}
			case 27184:
				x.stage = 19
			}
		case k == 24 && x.has(4294) && (n == 20828 || n == 20829):
			gain := int32(60)
			if n == 20829 {
				gain = 70
			}
			if a == "kill" {
				gain *= 10
			}
			points := max(0, x.stage-100000) + gain
			if points > 80000 {
				x.swap(-4294, 4295)
				x.stage = 0
			} else {
				x.stage = 100000 + points
			}
		}
		return
	}
	if a != "talk" {
		if n != 30864 {
			return
		}
		switch {
		case k == 0 && x.level >= 60 && !x.has(4295) && a == "30864-05.htm":
			x.stage = 2
		case k == 2 && a == "30864-09.htm":
			x.swap(-4287)
			x.stage = 4
		case k == 4 && a == "30864-17.htm":
			x.swap(4288, 4289, 4290)
			x.stage = 5
		case k == 22 && a == "30864-36.htm" && x.has(4294):
			x.delta[57] = int32(1+x.roll(2)) * 12000
			x.stage = 24
		}
		return
	}
	if n == 30864 {
		switch {
		case k == 0:
			x.show("02")
			if x.has(4295) {
				x.show("00")
			} else if x.level < 60 {
				x.show("01")
			}
		case k == 2:
			x.show("06")
			if x.has(4287) {
				x.show("07")
			}
		case k == 4:
			x.show("09")
		case k >= 5 && k < 21:
			x.show("24")
			if x.has(4397) || x.has(4398) || x.has(4399) {
				x.show("28")
			}
		case k == 21:
			x.swap(-4397, -4398, -4399)
			x.stage = 22
			x.show("29")
		case k == 22:
			x.show("30")
			if x.has(4294) {
				x.show("31")
			} else if x.count(1831) >= 5 && x.has(1061) {
				x.delta[1831] = -5
				x.swap(-1061, 4294)
				x.show("31")
			}
		case k == 24:
			x.show("38")
		}
		return
	}
	if k < 5 || k >= 21 {
		return
	}
	for _, r := range []struct{ contact, letter, key, relic, ark, mob, step int32 }{
		{30144, 4288, 4291, 4398, 30977, 27184, 17},
		{31001, 4289, 4292, 4397, 30978, 27182, 9},
		{30645, 4290, 4293, 4399, 30979, 27183, 13},
	} {
		if n == r.contact {
			switch {
			case x.has(r.relic):
				x.show("05")
			case x.has(r.letter):
				x.swap(-r.letter)
				x.show("01")
				x.stage = r.step
			case x.has(r.key):
				x.show("04")
			default:
				x.show("03")
			}
			return
		}
		if x.has(r.letter) {
			continue
		}
		if n == 30980 && r.mob == 27184 {
			switch {
			case x.has(r.key) || x.has(r.relic):
				x.show("03")
			case k == 19:
				x.show("02")
				x.swap(r.key)
			default:
				x.show("01")
				x.spawn = r.mob
				x.stage = 18
			}
			return
		}
		if n == r.ark {
			switch {
			case x.has(r.relic):
				x.show("03")
			case x.has(r.key):
				x.swap(-r.key, r.relic)
				x.show("02")
				x.stage = r.step + 3
				if x.has(4397, 4398, 4399) {
					x.stage = 21
				}
			case r.mob == 27184:
				x.show("04")
			default:
				x.show("01")
				x.spawn = r.mob
			}
			return
		}
	}
}
func (s *play) spawnArk(id int32) {
	w := &s.game.spirits
	w.mu.Lock()
	defer w.mu.Unlock()
	now := time.Now()
	for n, end := range w.live {
		if n.dwarfOwner == s.actor.id && n.data.ID == id && now.Before(end) {
			return
		}
	}
	n := s.game.spawnTemporaryLocked(s.game.dwarves.summons[id], position(s.selected), now.Add(10*time.Minute))
	n.dwarfOwner = s.actor.id
}
func (s *play) arkAttack(n *npc, damage int32) (bool, error) {
	angel := n.data.ID == 27184
	if !angel && s.journal[348] != 24 {
		return false, nil
	}
	n.mu.Lock()
	alive := n.hp > 0 && !n.resolving
	flee := angel && n.dwarfOwner == s.actor.id && n.hp-damage < n.maxHP/2
	n.mu.Unlock()
	if !alive || angel && !flee {
		return false, nil
	}
	var until time.Time
	if flee {
		var ok bool
		until, ok = s.game.spirits.claim(n, time.Now())
		if !ok {
			return true, nil
		}
	}
	e := s.runDwarf(&dwarfStep{q: 348, n: n.data.ID, action: "hit"})
	if e != nil && flee {
		s.game.spirits.restore(n, until)
	}
	return flee, e
}

const vortexPage = `<html><body>Angelic Vortex<br><a action="bypass BaiumEnter">Enter with Blooded Fabric</a></body></html>`

func (s *play) enterVortex() error {
	n := s.serviceNPC()
	if !s.ownsCharacter() || s.game.dwarves == nil || !s.game.dwarves.destiny || n == nil || n != s.pageSource || n.data.ID != 31862 || s.page != vortexPage || s.actor.match.Load() != nil {
		return s.send(packet{37})
	}
	var available bool
	for _, boss := range s.game.mobiles {
		if boss.data.ID == 29020 {
			boss.mu.Lock()
			available = boss.hp > 0 && !boss.resolving && len(boss.damage) == 0
			boss.mu.Unlock()
			break
		}
	}
	if !available {
		return s.send(packet{37})
	}
	at := point{114077, 15882, 10078}
	e := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: s.actor.id}); err != nil {
			return err
		}
		if err := s.spend(ctx, q, s.findItem(4295), 1); err != nil {
			return err
		}
		count, err := q.SaveInterludePosition(ctx, storage.SaveInterludePositionParams{OwnerName: s.user, ObjectID: s.actor.id, PosX: at.x, PosY: at.y, PosZ: at.z})
		if err != nil {
			return err
		}
		if count != 1 {
			return errRefused
		}
		return nil
	})
	if e != nil {
		return s.exchangeResult(e)
	}
	s.move = motion{}
	s.target = 0
	s.page = ""
	s.selected.PosX, s.selected.PosY, s.selected.PosZ, s.selected.Heading = at.x, at.y, at.z, 0
	s.actor.here.Store(&presence{at, s.base().level})
	return s.send(s.bag().list(0), packet{0x28}.ints(s.actor.id, at.x, at.y, at.z, 0, 0), s.info())
}
