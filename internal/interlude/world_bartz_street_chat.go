package interlude

import (
	"strings"
	"time"
	"unicode/utf16"
)

// Street.Listener and pump, limited to local, factual answers. CT0
// delivers ordinary public packets to the session before this hook.
type streetInput struct {
	follow  streetTopic
	named   bool
	human   *participant
	channel int32
	market  bool
	at      time.Time
}

func (v *streetWalk) audible(h *participant) bool {
	s := v.walker
	if h == nil || h.mapBot || h.worldHunter || h.owner == s.user || h.match.Load() != nil || h.here.Load() == nil ||
		s.peers[h.id].actor != h || s.actor != v.owner || !s.ownsCharacter() {
		return false
	}
	look := h.view.Load()
	from := position(s.selected)
	desk := &v.world.giranStalls
	l := desk.square.listeners[h]
	return look != nil && !look.dead && v.world.streetTown(look.point) && (l == nil || !l.muted) && !desk.neighbours.muted[h] && neighbourNear(s.game, from, look)
}

func (v *streetWalk) hear(msg packet) bool {
	s := v.walker
	g := s.game
	if !g.bartzChatEnabled() || !v.world.streetEnabled() || v.returning || len(msg) < 9 || msg[0] != 0x4a {
		return false
	}
	ch := int32(le.Uint32(msg[5:]))
	if ch != 0 && ch != 1 && ch != 8 {
		return false
	}
	name, rest := readText(msg[9:], 32)
	text, tail := readText(rest, 105)
	if tail == nil || len(tail) != 0 || strings.ContainsAny(text, "/@.\b<>") || strings.HasPrefix(text, "[Бот]") {
		return false
	}
	first, body, named := strings.Cut(text, ",")
	if named {
		if !strings.EqualFold(strings.TrimSpace(first), s.actor.name) {
			return false
		}
		text = body
	}
	market := false
	key := strings.ToLower(strings.TrimRight(strings.TrimSpace(text), " ?!"))
	switch key {
	case "где рынок", "где лавки", "гиран рынок", "рынок гиран", "рынок гирана":
		market = true
	case "есть кто", "кто живой", "кто тут", "кто жив", "кто здесь", "кто рядом":
	default:
		return v.acceptFollow(int32(le.Uint32(msg[1:])), name, ch, key)
	}
	if v.input != nil {
		return true
	}
	h := s.peers[int32(le.Uint32(msg[1:]))].actor
	if !v.audible(h) || h.name != name {
		return true
	}
	g.mu.Lock()
	valid := g.chat[h] != nil && g.chat[s.actor] == s.inbox && h.deal == nil
	g.mu.Unlock()
	if valid {
		v.input = &streetInput{human: h, channel: ch, market: market, named: named}
	}
	return true
}

func (v *streetWalk) pump(now time.Time) {
	v.expireThread(now)
	q := v.input
	if q == nil {
		return
	}
	desk := &v.world.giranStalls
	s := v.walker
	g := s.game
	if !g.bartzChatEnabled() || v.returning || q.follow == 0 && (now.Before(desk.street.slow) || now.Before(v.spokeUntil)) || now.Before(s.bartzReplyAfter) || !v.audible(q.human) {
		v.input = nil
		return
	}
	if q.at.IsZero() {
		if now.Before(v.ingress) {
			v.input = nil
			return
		}
		v.ingress = now.Add(time.Second)
		q.at = now
		return
	}
	if now.Sub(q.at) < 900*time.Millisecond || now.Before(desk.street.slow) {
		return
	}
	v.input = nil
	if now.Sub(q.at) > 18*time.Second {
		return
	}
	line := "я тут, смотрю витрины."
	if q.market {
		line = "рынок на площади Гирана. Сейчас торгует " + v.merchant.name + "."
	}
	if q.follow != 0 {
		line = v.followLine(q)
		if line == "" {
			return
		}
	} else if v.threadEnabled() && !v.speaker(q, now) {
		return
	}
	text := "[Бот] " + q.human.name + ", " + line
	if len(utf16.Encode([]rune(text))) > 105 {
		return
	}
	msg := packet{0x4a}.ints(s.actor.id, q.channel).text(s.actor.name).text(text)
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.chat[s.actor] == nil || g.chat[q.human] == nil || q.human.deal != nil || s.actor.deal != nil || !g.partySend(q.human, msg) {
		return
	}
	desk.street.slow = now.Add(2400 * time.Millisecond)
	v.spokeUntil = now.Add(60 * time.Second)
	v.remember(q, now)
	for _, peer := range s.peers {
		h := peer.actor
		if h != q.human && v.audible(h) && g.chat[h] != nil {
			g.partySend(h, msg)
		}
	}
}
