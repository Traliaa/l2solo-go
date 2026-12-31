package interlude

import (
	"cmp"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"weak"
)

const standingFlag = "L2SOLO_BARTZ_STANDING"

// Protected by Game.mu. For hunters, links aliases the existing Witness
// book. A player's optional snapshot contains direct aid only.
type bartzStanding struct {
	story      storyConsent
	aidRequest aidReturnRequest
	saved      *aidSnapshot
	tales      []*rumorTale
	links      map[weak.Pointer[participant]]officerLink
	after      time.Time
}

func (g *Game) standingEnabled() bool {
	return g.witnessEnabled() && g.bartzChatEnabled() && os.Getenv(standingFlag) == "1"
}

func standingAttitude(score int) string {
	switch {
	case score < 0:
		return "Пока осторожничаю"
	case score < 5:
		return "Пока присматриваюсь"
	case score < 14:
		return "Норм сыгрались"
	case score < 32:
		return "Доверяю тебе"
	default:
		return "За тебя поручусь"
	}
}

func (b *participant) standingHelpLocked(h *participant, now time.Time) (int, int) {
	if h.standing != nil && h.standing.saved != nil {
		l := h.standing.saved.link(h, b.id, now)
		return l.value(now), l.aids
	}
	if b.standing == nil {
		return 0, 0
	}
	l := b.standing.links[weak.Make(h)]
	if l.aids <= 0 || l.help.IsZero() || l.help != l.last || now.Before(l.help) {
		return 0, 0
	}
	return l.value(now), l.aids
}

func (g *Game) standingFriendsLocked(h *participant, now time.Time) string {
	type friend struct {
		id    int32
		name  string
		score int
	}
	var list []friend
	for b, inbox := range g.chat {
		if inbox == nil || !b.worldHunter || !b.mapBot || b.here.Load() == nil || b.id <= 0 || b.name == "" {
			continue
		}
		if score, _ := b.standingHelpLocked(h, now); score > 0 {
			list = append(list, friend{b.id, b.name, score})
		}
	}
	if len(list) == 0 {
		return "Пока никто не поручится. Помоги в бою лечением или маной."
	}
	slices.SortFunc(list, func(a, b friend) int {
		if a.score != b.score {
			return cmp.Compare(b.score, a.score)
		}
		return cmp.Compare(a.id, b.id)
	})
	line := "Помнят: "
	sep := ""
	for _, f := range list[:min(5, len(list))] {
		next := line + sep + f.name
		if len(utf16.Encode([]rune("[Бот] "+next))) > 105 {
			break
		}
		line, sep = next, ", "
	}
	if sep == "" {
		return "Твою помощь помнят."
	}
	return line
}

func (s *play) bartzStandingReply(q botQuestion, id int32, sender string, private bool) bool {
	g := s.game
	if !g.standingEnabled() {
		return false
	}
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(q.text, " !?.")), " "))
	friends := false
	switch key {
	case "доверие", "помнишь меня":
	case "моя репутация", "репутация у ботов", "мои друзья":
		friends = true
	default:
		return false
	}
	b := s.actor
	if !private || q.group != nil || b == nil || q.bot != b || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() || id <= 0 || id == b.id || q.at.Before(s.bartzReplyAfter) || q.at.Before(s.trioReplyAfter) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !b.mapBot || !b.worldHunter || b.here.Load() == nil || s.inbox == nil || g.chat[b] != s.inbox {
		return true
	}
	var h *participant
	for a := range g.chat {
		if a.id == id {
			if h != nil || a.name != sender || a.mapBot || a.worldHunter || a.owner == "" || a.owner == b.owner || a.here.Load() == nil || g.chat[a] == nil || q.player != nil && q.player != a {
				return true
			}
			h = a
		}
	}
	if h == nil || h.standing != nil && q.at.Before(h.standing.after) {
		return true
	}
	line := "Пока не помню твоей помощи в этой сессии."
	if friends {
		line = g.standingFriendsLocked(h, q.at)
	} else if score, n := b.standingHelpLocked(h, q.at); n > 0 {
		line = fmt.Sprintf("%s (%d). Случаев помощи: %d.", standingAttitude(score), score, n)
	}
	if g.partySend(h, packet{0x4a}.ints(b.id, 2).text(b.name).text("[Бот] "+line)) {
		if h.standing == nil {
			h.standing = &bartzStanding{}
		}
		h.standing.after = q.at.Add(3 * time.Second)
		s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
	}
	return true
}
