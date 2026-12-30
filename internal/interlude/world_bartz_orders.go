package interlude

import (
	"os"
	"strings"
	"time"
)

func (g *Game) bartzOrdersEnabled() bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_ORDERS") == "1"
}

// Bartz PartyCamp.command/step, FOLLOW, STAY and AUTO. The roster owns the
// immutable order so that even a transfer back to the same leader resets it.
type bartzCampOrder struct {
	outing          *bartzOuting
	until, nextCall time.Time
	stay            bool
	anchor          point
	assist          *npc
	assistUntil     time.Time
	pending, notify bool
}

// Game.mu is held by the sender's party chat handler or the owning bot loop.
// Check the sending session at issuance, never a name from a queued message.
func (g *Game) bartzOrderLocked(r *partyRoster, sender *participant, text string, now time.Time) bool {
	if r == nil || len(r.members) < 2 || r.members[0] != sender || sender.roster() != r ||
		g.chat[sender] == nil || sender.match.Load() != nil {
		return false
	}
	if v := sender.view.Load(); v == nil || v.dead {
		return false
	}
	order := &bartzCampOrder{nextCall: now.Add(time.Minute)}
	switch strings.ToLower(strings.TrimRight(strings.TrimSpace(text), " !?.")) {
	case "за мной", "все за мной", "пати за мной", "ко мне", "все ко мне", "сбор у меня", "догоняйте", "идите за мной", "сбор на мне":
		order.until = now.Add(30 * time.Second)
	case "оставайтесь", "оставайтесь тут", "оставайтесь на споте", "стойте на споте", "фармите тут", "фармите", "фармите без меня", "качайтесь без меня", "продолжайте кач", "продолжайте фарм", "остаться на споте":
		order.anchor, order.stay = bartzCampAnchor(r)
		if !order.stay {
			return false
		}
	case "авто", "авторежим", "обычный режим", "я вернулся", "отмена сбора", "снова вместе":
	default:
		return false
	}
	for _, a := range r.members {
		if a.worldHunter && a.roster() == r {
			r.campOrder.Store(order)
			return true
		}
	}
	return false
}

// Run between fights. A stationary bot leader can call stragglers back
// without giving a guest command rights. A player leader must issue a call
// through the regular party channel. Never move a player or use travel NPCs.
func (p *huntingParty) bartzRegroup(now time.Time) (bool, error) {
	g := p.members[0].game
	if !g.bartzOrdersEnabled() || p.trip != nil || p.focus != nil {
		return false, nil
	}
	r := p.members[0].actor.roster()
	if r == nil || len(r.members) < 2 {
		return false, nil
	}
	leader := r.members[0]
	order := r.campOrder.Load()
	if order != nil && (order.stay || order.assist != nil && now.Before(order.assistUntil)) {
		return false, nil
	}
	active := order != nil && now.Before(order.until)
	if !active && order != nil && order.outing != nil {
		if stopped, err := p.endBartzOuting(r, order, now); stopped || err != nil {
			return stopped, err
		}
	}
	if !active && (!leader.mapBot || order != nil && now.Before(order.nextCall)) {
		return false, nil
	}
	v := leader.view.Load()
	if leader.roster() != r || v == nil || v.dead || leader.match.Load() != nil {
		return false, nil
	}
	dest := v.point
	var captain *play
	for _, s := range p.members {
		if !s.worldBot || s.qaPilot || s.actor.roster() != r || !s.partyIdle() ||
			s.auto != nil || s.closingOn != nil || s.actor.match.Load() != nil || s.errand != nil ||
			s.store != nil || s.stall != nil || s.controlled(now, false) {
			return false, nil
		}
		if s.actor == leader {
			captain, dest = s, position(s.selected)
		}
	}
	if leader.mapBot && captain == nil {
		return false, nil
	}
	farthest := 0.
	for _, s := range p.members {
		d := distance3(position(s.selected), dest)
		if active && d > 350 && p.bartzArrival(s, followArrival, dest, now) {
			continue
		}
		farthest = max(farthest, d)
	}
	if farthest <= 350 {
		if active {
			if order.outing != nil {
				if stopped, err := p.endBartzOuting(r, order, now); stopped || err != nil {
					return stopped, err
				}
			}
			r.campOrder.CompareAndSwap(order, &bartzCampOrder{nextCall: order.nextCall})
		}
		return false, nil
	}
	if farthest > 1800 || p.underAttack() || p.playerPull() != nil {
		return false, nil
	}
	if !active {
		if captain == nil || farthest < 480 || len(captain.move.path) != 0 || len(captain.move.remaining) != 0 {
			return false, nil
		}
		g.mu.Lock()
		if r.campOrder.Load() == order && g.bartzOrderLocked(r, leader, "ко мне", now) {
			order = r.campOrder.Load()
			msg := packet{0x4a}.ints(leader.id, 3).text(leader.name).text("[Бот] Ко мне!")
			for _, a := range r.members[1:] {
				g.partySend(a, msg)
			}
		}
		g.mu.Unlock()
		if order == nil || !now.Before(order.until) {
			return false, nil
		}
	}
	for _, s := range p.members {
		if leader.roster() != r || s.actor.roster() != r || r.campOrder.Load() != order {
			return false, nil
		}
		if s == captain || !s.partyReady(now) || len(s.move.path) > 0 || len(s.move.remaining) > 0 || distance3(position(s.selected), dest) <= 350 ||
			p.bartzArrival(s, followArrival, dest, now) {
			continue
		}
		if err := s.walkCourseLeg(dest, now); err != nil {
			return true, err
		}
		if len(s.move.path) > 0 && leader.mapBot && len(p.members) == len(r.members) && bartzOutingEnabled(g) {
			next := order.withFollow(r, s)
			if !r.campOrder.CompareAndSwap(order, next) {
				return false, nil
			}
			order = next
		}
	}
	p.waitingParty = true
	return true, nil
}
