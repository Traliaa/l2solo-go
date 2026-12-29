//go:build localdev && botworldtest

package interlude

import (
	"log/slog"
	"strings"
	"time"

	pop "l2solo/internal/bots/population"
)

// Accept only server-delivered, addressed speech. The sender must still be
// present in the same channel. Never echo player text or store transcripts.
func (p *localPartner) chat(s *play, msg packet) error {
	if len(msg) < 9 || msg[0] != 0x4a || s.health <= 0 || p.memory == nil {
		return nil
	}
	id, channel := int32(le.Uint32(msg[1:])), int32(le.Uint32(msg[5:]))
	if channel != 0 && channel != 3 {
		return nil
	}
	name, rest := readText(msg[9:], 32)
	text, tail := readText(rest, 105)
	words := strings.Fields(text)
	if tail == nil || len(tail) != 0 || len(words) < 2 || !strings.EqualFold(strings.TrimRight(words[0], ",:"), s.selected.Name) {
		return nil
	}
	var sender *participant
	s.game.mu.Lock()
	for a := range s.game.chat {
		if a.id == id && a != s.actor && a.name == name && a.here.Load() != nil {
			sender = a
			break
		}
	}
	s.game.mu.Unlock()
	if sender == nil {
		return nil
	}
	if channel == 3 {
		if r := sender.roster(); r == nil || r != s.actor.roster() {
			return nil
		}
	} else if v := sender.view.Load(); v == nil || distance3(position(s.selected), v.point) > 1250 {
		return nil
	}
	now := s.commandTime()
	rel := p.memory.Snapshot(p.owner, int64(id), now, nil)
	if p.behavior != nil && p.behavior.diagnostics && sender.events.Load() == nil {
		slog.Debug("local bot addressed", "channel", channel, "words", len(words)-1)
	}
	reply := func(i int, ru string) string {
		if p.behavior != nil {
			return p.behavior.say(i)
		}
		return ru
	}
	var answer string
	switch strings.ToLower(strings.TrimRight(strings.Join(words[1:], " "), "!?.,")) {
	case "привет", "здравствуй", "помнишь меня":
		switch {
		case rel.PartyRefusal(false, false) != "":
			answer = reply(0, "Пока держусь в стороне.")
		case rel.Counts["hunted_together"] > 0:
			answer = reply(1, "Привет! Помню, мы вместе охотились.")
		case rel.Counts["party_formed"] > 0:
			answer = reply(2, "Привет! Мы уже были в одной группе.")
		case rel.Known:
			answer = reply(3, "Привет ещё раз!")
		default:
			answer = reply(4, "Привет!")
		}
	case "пати", "в группу", "пойдём охотиться":
		if s.actor.roster() != nil && (p.team == nil || p.team.roster.Leader().ID != p.owner) {
			answer = reply(5, "Я уже в группе.")
		} else if p.recruit(s, now, sender) {
			answer = reply(6, "Приглашение отправлено.")
		} else {
			answer = reply(7, "Сейчас не могу.")
		}
	case "спасибо":
		answer = reply(8, "Всегда пожалуйста!")
	case "статус", "как дела":
		switch {
		case s.picking != 0 || len(s.seen) > 0:
			answer = reply(9, "Собираю добычу.")
		case s.auto != nil || len(s.pending) > 0:
			answer = reply(10, "Сражаюсь.")
		case len(s.move.path) > 0:
			answer = reply(11, "В пути.")
		case p.leader != nil:
			answer = reply(12, "Жду цель лидера.")
		default:
			answer = reply(13, "Ищу монстра.")
		}
	default:
		return nil
	}
	p.record(now, id, "chat")
	return s.process(s.ctx, packet{0x38}.text(answer).ints(channel))
}

// Waiting players and past hunting partners are eligible without a prompt.
// A direct request narrows the candidate pool but never bypasses a veto.
func (p *localPartner) recruit(s *play, now time.Time, requested *participant) bool {
	a, g := s.actor, s.game
	if p.memory == nil || s.health <= 0 || a.pendingInvite.Load() || a.match.Load() != nil {
		return false
	}
	if requested == nil && now.Before(p.nextSearch) {
		return false
	}
	p.nextSearch = now.Add(5 * time.Second)
	self := pop.PartyCandidate{Hunter: pop.Hunter{ID: p.owner, Level: int(s.base().level), Role: "dps"}, Memory: map[int64]pop.Feelings{}}
	var pool pop.Party
	members := map[int64]*participant{}
	g.mu.Lock()
	defer g.mu.Unlock()
	if a.invite != nil || a.room != nil || a.match.Load() != nil {
		return false
	}
	group := pop.Party{self}
	if p.team != nil {
		r := a.roster()
		if r == nil || r.members[0] != a || len(r.members) != len(p.team.roster) {
			return false
		}
		group = append(pop.Party(nil), p.team.roster...)
		for i, b := range group {
			if p.team.members[b.ID].actor.roster() != r {
				return false
			}
			if b.ID == p.owner {
				group[i].Memory = self.Memory
			}
		}
	} else if a.roster() != nil {
		return false
	}
	for m := range g.chat {
		if m == a || requested != nil && m != requested || m.roster() != nil || m.invite != nil || m.room != nil || m.match.Load() != nil || m.here.Load() == nil {
			continue
		}
		v := m.view.Load()
		if v == nil || v.dead || v.shop != nil || distance3(position(s.selected), v.point) > 1250 {
			continue
		}
		id := int64(m.id)
		rel := p.memory.Snapshot(p.owner, id, now, nil)
		if requested == nil && !m.waiting && rel.Counts["hunted_together"] == 0 {
			continue
		}
		if rel.PartyRefusal(false, false) != "" || rel.LastInvite > 0 && now.UnixMilli()-rel.LastInvite < 300000 || rel.AbandonedAt > 0 && now.UnixMilli()-rel.AbandonedAt < 300000 {
			continue
		}
		self.Memory[id] = rel.Feelings
		members[id] = m
		pool = append(pool, pop.PartyCandidate{Hunter: pop.Hunter{ID: id, Level: int(v.level)}})
	}
	picks := (pop.PartyLimits{Maximum: len(group) + 1}).Recruits(group, pool)
	if len(picks) == 0 {
		return false
	}
	guest := members[picks[0].ID]
	if !g.partyRequestLocked(a, packet{0x29}.text(guest.name).ints(3), now) {
		return false
	}
	p.record(now, guest.id, "invite_attempt")
	return true
}
