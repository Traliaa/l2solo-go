package interlude

import (
	"os"
	"strings"
	"time"
	"weak"
)

// HuntPact.recall is session-local in CT0. Keep one event, no player
// messages or durable IDs. Game.mu guards all reads and transitions.
type bartzPact struct {
	human     weak.Pointer[participant]
	request   weak.Pointer[invitation]
	until     time.Time
	area, job string
	joined    bool
}

func (g *Game) bartzPactEnabled() bool {
	return g != nil && g.bartzChatEnabled() && os.Getenv("L2SOLO_BARTZ_PACT") == "1"
}

// Only called after a successful 0x39 delivery and publication of both
// ends of the ordinary party invitation. The actual inviter remembers it.
func (g *Game) beginBartzPactLocked(i *invitation, now time.Time) {
	b, h := i.leader, i.guest
	if !g.bartzPactEnabled() || !b.mapBot || !b.worldHunter || h.mapBot || h.worldHunter ||
		b.id <= 0 || h.id <= 0 || b.id == h.id || h.here.Load() == nil || g.chat[b] == nil || g.chat[h] == nil {
		return
	}
	at := b.here.Load()
	if at == nil {
		return
	}
	// Match HuntMeet's 90-second window. The actual pending state uses
	// CT0's shorter invitation deadline, even before its next cleanup tick.
	p := &bartzPact{human: weak.Make(h), request: weak.Make(i), until: now.Add(90 * time.Second)}
	if v := b.view.Load(); v != nil {
		p.job = bartzJobNames[classFamily(v.class)]
	}
	if region := g.restart.grid[xy{(at.x >> 15) + 20, (at.y >> 15) + 18}]; region != "" {
		for _, town := range gmTowns {
			if town.region == region {
				p.area = town.label
				break
			}
		}
	}
	b.pact = p
}

// A 0x2a acceptance alone is insufficient: the party could have filled
// or the inviter left. Confirm the exact original request after admission.
func (p *bartzPact) joinLocked(i *invitation, r *partyRoster) {
	if p.request.Value() == i && p.human.Value() == i.guest && r.members[0] == i.leader &&
		i.leader.roster() == r && i.guest.roster() == r {
		p.joined = true
	}
}

func (p *bartzPact) recallLocked(b, h *participant, now time.Time) string {
	if p == nil || p.human.Value() != h || !now.Before(p.until) {
		return "Мы ещё не договаривались."
	}
	line := "Сбор отменили. Вместе в пати не попали."
	if p.joined {
		line = "Мы были в одной пати."
	} else if i := p.request.Value(); i != nil && b.invite == i && h.invite == i && now.Before(i.until) {
		line = "Я отправил приглашение в пати. Жду ответа."
	}
	if p.area != "" {
		line += " Район сбора — " + p.area + "."
	}
	if p.job != "" {
		line += " Моя роль — " + p.job + "."
	}
	return line
}

func (s *play) bartzPactReply(q botQuestion, id int32, sender string) bool {
	g := s.game
	if !g.bartzPactEnabled() || q.group != nil {
		return false
	}
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(q.text), " !?.")), " "))
	switch strings.ReplaceAll(key, "ё", "е") {
	case "что мы решили", "о чем договорились", "где договаривались", "помнишь наш кач", "где мы качались":
	default:
		return false
	}
	b := s.actor
	if q.bot != b || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() || !b.mapBot || q.at.Before(s.bartzReplyAfter) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !b.worldHunter || g.chat[b] == nil || g.chat[b] != s.inbox || b.here.Load() == nil || id <= 0 || id == b.id {
		return true
	}
	var h *participant
	for a := range g.chat {
		if a.id == id && a.name == sender && !a.mapBot && !a.worldHunter && a.here.Load() != nil {
			if h != nil {
				return true
			}
			h = a
		}
	}
	if h == nil || q.player != nil && q.player != h {
		return true
	}
	line := b.pact.recallLocked(b, h, q.at)
	if g.partySend(h, packet{0x4a}.ints(b.id, 2).text(b.name).text("[Бот] "+line)) {
		s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
	}
	return true
}
