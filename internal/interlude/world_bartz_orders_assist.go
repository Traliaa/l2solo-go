package interlude

import (
	"strings"
	"time"
)

// AssistCall.chat and PartyTalk.register. Only the leader's own target is
// supported, never an arbitrary name or a client-supplied object ID.
func bartzAssistCommand(text string) string {
	key := strings.ToLower(strings.TrimRight(strings.TrimSpace(text), " !?."))
	switch key {
	case "ассист по мне", "асист по мне", "ассист по пл", "по мне", "по пл", "assist me", "assist pl", "ма по мне":
		return "assist"
	case "стоп ассист", "стоп асист", "стоп assist", "сброс ассиста", "отмена ассиста", "ассист стоп":
		return "cancel"
	case "режим", "режим пати", "план пати", "по кому ассист", "кто ма", "кто ассист", "ассист":
		return "status"
	}
	return ""
}

func (o *bartzCampOrder) modeLine(now time.Time) string {
	switch {
	case o == nil:
		return "Обычная охота."
	case o.assist != nil && now.Before(o.assistUntil):
		if o.pending {
			return "Проверяю цель ПЛ."
		}
		return "Ассист по ПЛ."
	case o.stay:
		return "Фармим у лагеря."
	case now.Before(o.until):
		return "Собираемся у ПЛ."
	default:
		return "Обычная охота."
	}
}

// Keep the camp planted through the complete request lifecycle. Never
// mutate a published order, including on confirmation or manual cancellation.
func (o *bartzCampOrder) withoutAssist() *bartzCampOrder {
	if !o.stay {
		return nil
	}
	return &bartzCampOrder{stay: true, anchor: o.anchor, nextCall: o.nextCall}
}

// Called with Game.mu held. One live hunter speaks only to the requester.
func (g *Game) bartzOrderReplyLocked(r *partyRoster, to *participant, line string) {
	if to.roster() != r || to.mapBot || g.chat[to] == nil {
		return
	}
	for _, a := range r.members {
		if !a.worldHunter || a.roster() != r || g.chat[a] == nil || a.match.Load() != nil {
			continue
		}
		if v := a.view.Load(); v != nil && !v.dead {
			g.partySend(to, packet{0x4a}.ints(a.id, 3).text(a.name).text("[Бот] "+line))
			return
		}
	}
}

// The session that received Say2 owns target and visible. The world loop
// checks the monster and party later, outside Game.mu, before confirming.
func (s *play) bartzPartyCommandLocked(r *partyRoster, text string, now time.Time) {
	cmd := bartzAssistCommand(text)
	g, a := s.game, s.actor
	if cmd == "" {
		g.bartzOrderLocked(r, a, text, now)
		return
	}
	if len(r.members) < 2 || a.roster() != r || g.chat[a] == nil {
		return
	}
	hunter := false
	for _, m := range r.members {
		if m.worldHunter && m.roster() == r {
			hunter = true
			break
		}
	}
	if !hunter {
		return
	}
	notify := !a.mapBot && !now.Before(s.orderReplyAfter)
	if notify {
		s.orderReplyAfter = now.Add(1500 * time.Millisecond)
	}
	reply := func(line string) {
		if notify {
			g.bartzOrderReplyLocked(r, a, line)
		}
	}
	if cmd == "status" {
		reply(r.campOrder.Load().modeLine(now))
		return
	}
	if r.members[0] != a {
		reply("Цель для ассиста задаёт ПЛ.")
		return
	}
	if cmd == "cancel" {
		// The world may concurrently replace a pending call with its
		// confirmation. Retry against that snapshot until cancellation wins.
		for {
			o := r.campOrder.Load()
			if o == nil || o.assist == nil || r.campOrder.CompareAndSwap(o, o.withoutAssist()) {
				break
			}
		}
		reply("Ассист по ПЛ отключён.")
		return
	}
	n := s.visible[s.target]
	if v := a.view.Load(); n == nil || n.data == nil || n.data.Type != "Monster" || n.raid != nil ||
		v == nil || v.dead || v.leaderTarget != n || a.match.Load() != nil {
		reply("Не могу взять цель ПЛ.")
		return
	}
	order := &bartzCampOrder{assist: n, assistUntil: now.Add(15 * time.Second), pending: true, notify: notify}
	if old := r.campOrder.Load(); old != nil && old.stay {
		order.stay, order.anchor, order.nextCall = true, old.anchor, old.nextCall
	}
	r.campOrder.Store(order)
}

func (p *huntingParty) bartzAttackUnderway() bool {
	for _, s := range p.members {
		if s.auto != nil || len(s.pending) != 0 {
			return true
		}
	}
	return false
}

// AssistCall.act plus the CT0 checks shared with ordinary hunting. A look
// alone is not a pull. Active attackers and party defence keep priority.
func (p *huntingParty) canBartzAssist(r *partyRoster, n *npc, now time.Time) bool {
	leader := r.members[0]
	v := leader.view.Load()
	if p.trip != nil || leader.roster() != r || leader.match.Load() != nil || v == nil || v.dead ||
		v.leaderTarget != n || n.data == nil || n.data.Type != "Monster" || n.raid != nil ||
		n.castleGuard || n.castleTower || n.dwarfOwner != 0 || p.response.avoid(n, now) ||
		p.claims[n] != nil && p.claims[n] != p {
		return false
	}
	at := n.location()
	committed := v.assistTarget == n
	for i, s := range p.members {
		from := position(s.selected)
		if !s.worldBot || s.qaPilot || !s.inside || s.actor.roster() != r || s.actor.match.Load() != nil ||
			s.health <= 0 || s.errand != nil || s.visible[n.id] != n || n.data.Level > s.base().level+2 ||
			distance3(from, v.point) > 1800 || distance3(from, at) > 1150 || i == 0 && distance3(from, at) > 900 {
			return false
		}
		if s.actor == leader && s.auto == n {
			committed = true
		}
	}
	n.mu.Lock()
	enemy := n.enemy()
	ok := n.hp > 0 && !n.stone(now) && (committed || enemy == leader) && (enemy == nil || enemy.roster() == r)
	n.mu.Unlock()
	return ok && p.priorityWithin(n, now, 900) > 0
}

func (p *huntingParty) bartzOrderedAssist(now time.Time) *npc {
	s := p.members[0]
	r := s.actor.roster()
	if r == nil || len(r.members) < 2 {
		return nil
	}
	o := r.campOrder.Load()
	if o == nil || o.assist == nil || !s.game.bartzOrdersEnabled() {
		return nil
	}
	ok := now.Before(o.assistUntil) && p.canBartzAssist(r, o.assist, now)
	if o.pending || !ok {
		next := o.withoutAssist()
		if ok {
			confirmed := *o
			confirmed.pending, confirmed.notify = false, false
			next = &confirmed
		}
		if !r.campOrder.CompareAndSwap(o, next) {
			return nil
		}
		if o.pending && o.notify {
			line := "Не могу взять цель ПЛ."
			if ok {
				line = "Принято, ассист по ПЛ."
			}
			s.game.mu.Lock()
			if r.campOrder.Load() == next {
				s.game.bartzOrderReplyLocked(r, r.members[0], line)
			}
			s.game.mu.Unlock()
		}
		o = next
	}
	if ok && s.actor.roster() == r && r.campOrder.Load() == o {
		return o.assist
	}
	return nil
}
