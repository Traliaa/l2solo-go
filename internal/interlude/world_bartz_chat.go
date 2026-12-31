package interlude

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func (g *Game) bartzChatEnabled() bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_CHAT") == "1"
}

// Apply consent to the actual Say2 sender, never to an ID from a delayed
// chat packet. Revocation is synchronous even when a chat inbox is full.
func (s *play) storyWhisperLocked(to *participant, text string) (handled, ok bool) {
	g, h := s.game, s.actor
	if to == nil || !to.worldHunter || !to.mapBot || !g.storyEnabled() {
		return false, false
	}
	var reply string
	var pref storyConsent
	if h != nil && h.standing != nil {
		pref = h.standing.story
	}
	revoke := false
	switch strings.ToLower(strings.Join(strings.Fields(text), " ")) {
	case "разрешаю анонимные рассказы о моей помощи":
		if !pref.share && pref.shareFrom != 0 {
			pref.shareFrom = storySequence.Load() + 1
		}
		pref.share = true
		reply = "Рассказы разрешены до выхода. Для отмены напиши «запрещаю рассказы о моей помощи»."
	case "запрещаю рассказы о моей помощи":
		pref.share = false
		pref.shareFrom = storySequence.Load() + 1
		revoke = true
		reply = "Рассказы о твоей помощи запрещены."
	case "хочу слушать рассказы о помощи":
		if !pref.listen && pref.listenFrom != 0 {
			pref.listenFrom = storySequence.Load() + 1
		}
		pref.listen = true
		reply = "Слушаешь до выхода. Для отмены напиши «не хочу слушать рассказы о помощи»."
	case "не хочу слушать рассказы о помощи":
		pref.listen = false
		pref.listenFrom = storySequence.Load() + 1
		revoke = true
		reply = "Больше не показываю рассказы о помощи."
	default:
		return false, false
	}
	if h == nil || h.mapBot || h.worldHunter || s.qaPilot || s.localMapBot || s.worldBot || h.owner == "" || h.owner != s.user || h.owner == to.owner || g.chat[h] != s.inbox || s.inbox == nil || h.here.Load() == nil || g.chat[to] == nil || to.here.Load() == nil || !s.ownsSessionCharacter() {
		return true, false
	}
	if !g.partySend(h, packet{0x4a}.ints(to.id, 2).text(to.name).text("[Бот] "+reply)) && !revoke {
		return true, false
	}
	if h.standing == nil {
		h.standing = &bartzStanding{}
	}
	h.standing.story = pref
	return true, true
}

// Bartz Dialogue.nick, limited to second professions available in CT0.
var bartzJobNames = map[int32]string{
	2: "глад", 3: "ВЛ", 5: "пал", 6: "ДА", 8: "ТХ", 9: "хавк",
	12: "сорк", 13: "некр", 14: "кот", 16: "биш", 17: "ПП",
	20: "ТК", 21: "СВС", 23: "ПВ", 24: "сырок", 27: "ММ", 28: "конь", 30: "ЕЕ",
	33: "ШК", 34: "БД", 36: "АВ", 37: "ФР", 40: "СХ", 41: "ФС", 43: "ШЕ",
	46: "дестр", 48: "тир", 51: "овер", 52: "варк", 55: "спойл", 57: "крафтер",
}

// Dialogue.reply uses only a closed list of local intents. Commands affecting
// the game, e.g. requesting an invitation, remain owned by trioChat.
func (s *play) bartzLine(text string) string {
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(text, " !?.")), " "))
	key = strings.ReplaceAll(key, "ё", "е")
	group := s.actor.roster()
	busy := s.auto != nil || s.closingOn != nil || len(s.pending) > 0
	switch key {
	case "команды", "помощь", "что умеешь", "хелп":
		return "Спроси про лвл, состав или кач. Для приглашения напиши лидеру «Имя, пати»."
	case "ку", "хай", "салам", "прив", "здорово", "дарова", "привет":
		if busy {
			return "Ку, на мобах, сек."
		}
		if group != nil {
			return "Ку, я с паком."
		}
		return "Ку, как кач?"
	case "лвл", "уровень", "профа", "класс", "кто ты", "какой лвл":
		level := s.base().level
		if job := bartzJobNames[classFamily(s.selected.ClassID)]; job != "" {
			return fmt.Sprintf("%d лвл, %s.", level, job)
		}
		return fmt.Sprintf("%d лвл.", level)
	case "состав", "места", "есть места", "кто нужен", "сколько вас":
		if group == nil {
			return "Пока без пати."
		}
		if len(group.members) >= 4 {
			return "Мест для гостей сейчас нет."
		}
		return fmt.Sprintf("В пати нас %d. За инвайтом к лидеру.", len(group.members))
	case "кач", "как кач", "план", "планы", "что делаешь", "куда идем", "занят", "как дела":
		if busy {
			return "Сейчас в бою, сек."
		}
		if s.store != nil || s.stall != nil {
			return "Сижу на трейде."
		}
		if group != nil {
			return "Качаюсь с паком."
		}
		return "Пока соло."
	case "спс", "спасибо":
		return "Удачного дропа!"
	}
	return ""
}

// The bot's world loop owns its cooldown. Unlike SoloBots.chat's per-pair
// clock, one shared limit per bot also bounds a burst from many speakers.
func (s *play) bartzReply(q botQuestion, id int32, sender string, private bool) bool {
	if private && s.squarePreference(q, id, sender) {
		return true
	}
	if s.bartzStandingReply(q, id, sender, private) {
		return true
	}
	if private && s.bartzTradeTalkEnabled() && s.bartzTradeReply(q, id, sender) {
		return true
	}
	if private && (s.bartzPlaceReply(q, id, sender) || s.bartzNearbyReply(q, id, sender) || s.bartzTermsReply(q, id, sender) ||
		s.bartzPactReply(q, id, sender) || s.bartzReferralReply(q, id, sender) || s.bartzClanInterestReply(q, id, sender)) {
		return true
	}
	line := s.bartzLine(q.text)
	if line == "" {
		return false
	}
	if q.at.Before(s.bartzReplyAfter) {
		return true
	}
	g := s.game
	g.mu.Lock()
	for actor := range g.chat {
		if actor.id == id && actor.name == sender && !actor.mapBot && actor != q.bot {
			q.player = actor
			break
		}
	}
	if private {
		if q.player != nil && g.chat[q.bot] != nil && q.player.here.Load() != nil &&
			g.partySend(q.player, packet{0x4a}.ints(q.bot.id, 2).text(q.bot.name).text("[Бот] "+line)) {
			s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
		}
		g.mu.Unlock()
		return true
	}
	g.mu.Unlock()
	if q.player != nil && q.deliver(g, line) {
		s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
	}
	return true
}
