package interlude

import (
	"os"
	"slices"
	"strings"
	"time"
	"weak"
)

const banterFlag = "L2SOLO_BARTZ_BANTER"

type bartzBanter struct {
	after time.Time
	reply *banterTurn
}
type banterTurn struct {
	group   weak.Pointer[partyRoster]
	due     time.Time
	speaker int32
	topic   string
}

func (w *worldTrio) banterEnabled() bool {
	return !w.qa && w.g != nil && w.g.server.ID == 1 && os.Getenv(banterFlag) == "1" && bartzMemoryEnabled()
}

// Banter.Voice. CT0 has no HF5 personality record on a live play.
// Keep a stable voice per hunter and recalculate caution on each turn.
func (s *play) banterLine(topic string, answer bool) string {
	role := fieldRole(s)
	seed := uint32(s.actor.id) * 2654435761
	careful := role == 2 || seed%3 == 2 || float64(s.mp) < s.base().mp*.34
	line := "Как вам такой темп?"
	switch {
	case !answer && topic == "rest":
		line = "Тяжёлый бой вышел. Передохнём?"
	case !answer && topic == "team":
		line = "Уже сыгрались, как по-твоему?"
	case !answer && role == 0:
		line = "Так и тянуть по одному?"
	case !answer && role == 2:
		line = "По мане успеваем?"
	case answer && topic == "rest" && careful:
		line = "Да, минутка на восстановление не помешает."
	case answer && topic == "rest":
		line = "Я бы не спешил со следующим."
	case answer && topic == "team" && role == 2:
		line = "Да, так лечить куда проще."
	case answer && topic == "team":
		line = "Мне нравится, ещё бы вместе побегали."
	case answer && role == 2:
		line = "Мне удобнее лечить, когда берём по одному."
	case answer && careful:
		line = "Я за короткие бои с передышками."
	case answer && role == 0:
		line = "Мне проще держать одного."
	case answer:
		line = "По мне, самое то. Успеваю бить."
	}
	switch {
	case seed%100 < 35:
		return strings.ToLower(line)
	case seed%100 > 74 && strings.HasSuffix(line, "."):
		return strings.TrimSuffix(line, ".") + ")"
	}
	return line
}

// Only the one present human guest receives the CT0 party frames.
// Never send generated text back through commands or bot inboxes.
func (w *worldTrio) sendBanter(p *huntingParty, r *partyRoster, s *play, line string, now time.Time) bool {
	if !w.banterEnabled() || r == nil || p.trip != nil || len(p.members) < 2 || len(p.members) > 3 || len(r.members) != len(p.members)+1 || r.channelPool || r.campOrder.Load() != nil {
		return false
	}
	g := w.g
	g.mu.Lock()
	defer g.mu.Unlock()
	var guest *participant
	for _, a := range r.members {
		if a == nil || a.roster() != r || g.chat[a] == nil || a.here.Load() == nil || a.match.Load() != nil || a.cc != nil || a.deal != nil {
			return false
		}
		if !a.mapBot {
			if guest != nil || a.worldHunter {
				return false
			}
			guest = a
		}
	}
	if guest == nil {
		return false
	}
	here := guest.here.Load()
	if here == nil {
		return false
	}
	for i, m := range p.members {
		if m.game != g || !m.worldBot || m.qaPilot || m.localMapBot || !m.ownsSessionCharacter() || !m.actor.mapBot || !m.actor.worldHunter || !slices.Contains(r.members, m.actor) || slices.Contains(p.members[:i], m) || m.health <= 0 || now.Before(m.bartzReplyAfter) || now.Before(m.trioReplyAfter) || now.Before(m.orderReplyAfter) || distance3(position(m.selected), here.point) > 1250 {
			return false
		}
	}
	return g.partySend(guest, packet{0x4a}.ints(s.actor.id, 3).text(s.actor.name).text("[Бот] "+line))
}

func (w *worldTrio) startBanter(p *huntingParty, r *bartzPullRecord, gained [3]bool, now time.Time) {
	if !w.banterEnabled() || r.outcome.kills != 1 || r.outcome.died || r.outcome.timeout || r.outcome.shared < 1 {
		return
	}
	for i, s := range p.members {
		if !gained[i] || now.Before(s.banter.after) {
			return
		}
	}
	a, b := p.members[0], p.members[1]
	if len(p.members) == 3 && fieldRole(p.members[2]) == 2 {
		b = p.members[2]
	}
	stat := w.memory[bartzPair{a.actor.id, b.actor.id}]
	topic := "pace"
	switch {
	case r.outcome.danger || r.outcome.onHealer || r.outcome.reward() < 0:
		topic = "rest"
	case stat.n >= 2 && w.memory.score(a.actor.id, b.actor.id) >= 3 || w.rumorTeam(r.banterRoster, a.actor, now):
		topic = "team"
	}
	if !w.sendBanter(p, r.banterRoster, a, a.banterLine(topic, false), now) {
		return
	}
	for _, s := range p.members {
		s.banter = bartzBanter{after: now.Add(3 * time.Minute)}
	}
	a.banter.reply = &banterTurn{weak.Make(r.banterRoster), now.Add(2 * time.Second), b.actor.id, topic}
}

func (w *worldTrio) finishBanter(p *huntingParty, now time.Time) {
	a := p.members[0]
	turn := a.banter.reply
	r := turn.group.Value()
	if !w.banterEnabled() || r == nil || a.actor.roster() != r || p.trip != nil || now.After(turn.due.Add(4*time.Second)) {
		a.banter.reply = nil
		return
	}
	if now.Before(turn.due) {
		return
	}
	a.banter.reply = nil
	if w.rumorNetEnabled() && len(p.members) == 3 && turn.topic != "rest" {
		turn.speaker = w.rumorResponder(p, r, turn.speaker, now)
	}
	for _, b := range p.members[1:] {
		if b.actor.id == turn.speaker {
			w.sendBanter(p, r, b, b.banterLine(turn.topic, true), now)
			return
		}
	}
}
