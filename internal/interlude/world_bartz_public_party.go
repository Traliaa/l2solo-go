package interlude

import (
	"os"
	"slices"
	"strings"
	"time"
)

// PublicParty.role and Population.roleFor, using CT0's parent classes.
func publicPartyRole(class int32, role string) bool {
	c := classFamily(class)
	if c < 0 || c > 57 {
		return false
	}
	tank := c == 4 || c == 5 || c == 6 || c == 19 || c == 20 || c == 32 || c == 33
	heal := c == 15 || c == 16 || c == 29 || c == 30 || c == 42 || c == 43
	buff := c == 17 || c == 50 || c == 51 || c == 52
	damage := !tank && !heal && !buff && c != 21 && c != 34
	switch role {
	case "танк":
		return tank
	case "хил":
		return heal
	case "заливка":
		return c == 30 || c == 43
	case "свс":
		return c == 21
	case "бд":
		return c == 34
	case "бафер":
		return buff
	case "спойлер":
		return c == 54 || c == 55
	case "крафтер":
		return c == 56 || c == 57
	case "маг":
		return damage && bartzMage(c)
	case "дд":
		return damage
	}
	return false
}

func publicPartyIntent(text string) (role string, invite bool) {
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(text), " !.")), " "))
	if want, ok := strings.CutPrefix(key, "инв "); ok && !strings.Contains(want, " ") {
		return want, true
	}
	if want, ok := strings.CutPrefix(strings.TrimSuffix(key, "?"), "ищу пати "); ok && !strings.Contains(want, " ") {
		return want, false
	}
	return "", false
}

type publicPartyRequest struct {
	player *participant
	packet *byte
	role   string
	invite bool
	until  time.Time
}

func (g *Game) publicPartyEnabled() bool {
	return g.bartzChatEnabled() && os.Getenv("L2SOLO_BARTZ_PUBLIC_PARTY") == "1"
}

// Whisper packets normally carry only the character id and name. Bind
// the incoming slice to this exact player before the bot reads its inbox.
func (s *play) queueWhisperLocked(to *participant, text string) bool {
	g, a := s.game, s.actor
	if handled, ok := s.storyWhisperLocked(to, text); handled {
		return ok
	}
	msg := packet{0x4a}.ints(a.id, 2).text(a.name).text(text)
	if to.worldHunter && g.publicPartyEnabled() {
		if role, invite := publicPartyIntent(text); role != "" {
			now := time.Now()
			if !s.ownsCharacter() || a.mapBot || a.worldHunter || s.worldBot || s.qaPilot || s.localMapBot ||
				g.chat[a] != s.inbox || a.here.Load() == nil || to.publicParty != nil && now.Before(to.publicParty.until) || !g.partySend(to, msg) {
				return false
			}
			to.publicParty = &publicPartyRequest{a, &msg[0], role, invite, now.Add(5 * time.Second)}
			return true
		}
	}
	return g.partySend(to, msg)
}

func (s *play) hearPublicParty(msg packet) bool {
	if len(msg) < 9 || msg[0] != 0x4a || le.Uint32(msg[5:]) != 2 || s.actor == nil {
		return false
	}
	b, g := s.actor, s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	q := b.publicParty
	if q == nil || q.packet != &msg[0] {
		return false
	}
	b.publicParty = nil
	now := time.Now()
	h := q.player
	if !g.publicPartyEnabled() || !now.Before(q.until) || now.Before(s.bartzReplyAfter) || !s.ownsCharacter() ||
		!s.worldBot || s.qaPilot || s.localMapBot || !b.worldHunter || !b.mapBot || b.here.Load() == nil ||
		g.chat[b] != s.inbox || g.chat[b] == nil || h == nil || h == b || h.id == b.id || h.id <= 0 || h.mapBot || h.worldHunter ||
		h.here.Load() == nil || g.chat[h] == nil || h.world != b.world || b.world != &g.visibility {
		return true
	}
	// partyRequestLocked resolves by name. Ambiguity must fail closed.
	for peer := range g.chat {
		if peer != h && (peer.id == h.id || strings.EqualFold(peer.name, h.name)) {
			return true
		}
	}
	line := s.publicPartyLineLocked(q, now)
	if g.partySend(h, packet{0x4a}.ints(b.id, 2).text(b.name).text("[Бот] "+line)) {
		s.bartzReplyAfter = now.Add(1500 * time.Millisecond)
	}
	return true
}

const publicPartyBusyLine = "Сейчас не могу собрать пати. Попробуй позже."

// Game.mu protects session identity, trades and invitations throughout
// this check and the ordinary CT0 request. Never accept for the player.
func (s *play) publicPartyLineLocked(q *publicPartyRequest, now time.Time) string {
	g, b, h := s.game, s.actor, q.player
	r, team := b.roster(), h.roster()
	switch {
	case team != nil && team == r:
		return "Мы уже в одной пати."
	case team != nil && (len(team.members) == 0 || team.members[0] != h):
		return "Пусть ваш ПЛ напишет сам."
	case team != nil:
		return "У тебя уже есть группа. Выйди из неё, если хочешь вступить."
	case r != nil && (len(r.members) == 0 || r.members[0] != b):
		return "Я не ПЛ. Напиши лидеру группы."
	case !publicPartyRole(s.selected.ClassID, q.role):
		return "На эту роль я не подхожу."
	case r != nil && len(r.members) >= 9:
		return "В группе уже 9/9."
	case r != nil && r.channelPool || s.publicPartyBusy || !s.marketReady(now) || s.managing || s.store != nil || s.bazaar.visit != nil ||
		s.errand != nil || s.arrival != nil || s.inSiege(s.battlefield) || s.closingSpell != nil || s.approaching != 0:
		return publicPartyBusyLine
	}
	members := []*participant{b}
	if r != nil {
		members = r.members
	}
	level := h.matchLevel()
	if level <= 0 || level >= maximumPlayerLevel {
		return publicPartyBusyLine
	}
	for i, m := range members {
		if m == nil || m.roster() != r || slices.Contains(members[:i], m) || g.chat[m] == nil || m.matchLevel() <= 0 || m.matchLevel() >= maximumPlayerLevel {
			return publicPartyBusyLine
		}
		if absDelta(m.matchLevel(), level) > 9 {
			return "Слишком большая разница уровней для пати."
		}
	}
	for _, m := range append(slices.Clone(members), h) {
		if m == h || m == b {
			g.expireInvite(m, now)
		}
		if m.invite != nil || m.pendingInvite.Load() {
			return "Уже есть активное приглашение."
		}
		v := m.view.Load()
		if v == nil || v.dead || v.store != nil || v.shop != nil || v.seat != nil || m.deal != nil || m.cc != nil || m.looters.Load() != nil ||
			m.match.Load() != nil || m.inRoom.Load() || v.assistTarget != nil && v.assistTarget.raid != nil {
			return publicPartyBusyLine
		}
	}
	at := h.here.Load()
	if at == nil || distance3(position(s.selected), at.point) > 1600 {
		return "Подойди поближе для приглашения."
	}
	if !q.invite {
		return "Подхожу на эту роль. Для приглашения напиши «инв " + q.role + "»."
	}
	if !g.partyRequestLocked(b, packet{0x29}.text(h.name).ints(4), now) {
		return publicPartyBusyLine
	}
	return "Отправил приглашение. Подтверди его в окне группы."
}
