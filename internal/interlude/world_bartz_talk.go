package interlude

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"
)

func (g *Game) bartzTalkEnabled() bool {
	return g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_TALK") == "1"
}

// Four successful replies span the six-second duplicate window at 1.5 s
// per reply. Never retain player text or a reference to a past session.
type bartzRecentTopic struct {
	id    int32
	topic string
	until time.Time
}

// Speech and HuntTerms. Keep movement, invitation and leader commands
// outside the question vocabulary.
func bartzTalkTopic(text string) string {
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(text), " !?.")), " "))
	key = strings.ReplaceAll(key, "ё", "е")
	switch key {
	case "где кач", "где качаетесь", "где качаешься", "где охотитесь", "где фармите", "где фармишь", "где вы", "где ты", "какой спот", "где спот":
		return "place"
	case "кого бьем", "кого бьете", "кого бьешь", "кого фармите", "на ком кач", "кто цель", "какая цель", "текущая цель", "цель":
		return "target"
	case "какой лвл мобов", "лвл мобов", "уровень мобов", "какого уровня мобы", "какого лвла мобы", "какие уровни мобов":
		return "levels"
	case "состав", "какой состав", "кто в пати", "сколько вас", "сколько в пати":
		return "group"
	case "кого не хватает", "кто нужен", "кого ищете", "какая роль нужна", "кто нужен в пати":
		return "need"
	case "кто пл", "кто лидер", "кто у вас пл", "кто у вас лидер", "кто ведет", "кто главный":
		return "leader"
	case "почему не берете", "почему не берешь", "почему отказ", "почему нет инвайта", "почему не зовете", "как вступить", "можно в пати", "можно к вам", "есть места", "есть место", "места", "берете в пати", "возьмете", "инв", "инвайт":
		return "join"
	case "как делим дроп", "как делите дроп", "как делим лут", "как делим", "какой лут", "какой дроп", "распределение", "режим лута", "как делите адену":
		return "loot"
	case "как группа", "как пати", "как дела у группы", "состояние группы", "что с пати", "все живы":
		return "state"
	case "когда вернетесь", "когда вернешься", "вернешься", "вернетесь", "когда назад", "когда обратно", "идем обратно", "вернемся на спот":
		return "return"
	case "ку", "хай", "салам", "прив", "здорово", "дарова", "привет", "привет всем", "приветики", "приветствую", "qq", "privet", "hello", "hi":
		return "hello"
	case "бб", "пока", "до встречи", "удачи", "увидимся", "до свидания", "всем пока", "bye", "bb":
		return "bye"
	}
	return bartzResourceTopic(key)
}

// ChatFlow: one named hunter in general chat, one live spokesperson for
// the current party, or the recipient of a whisper. Consume recognized
// questions even on rejection so a second dialogue engine cannot answer.
func (s *play) hearBartzTalk(msg packet, now time.Time) bool {
	if !s.worldBot || s.qaPilot || len(msg) < 9 || msg[0] != 0x4a {
		return false
	}
	channel := le.Uint32(msg[5:])
	if channel != 0 && channel != 2 && channel != 3 {
		return false
	}
	sender, rest := readText(msg[9:], 32)
	text, tail := readText(rest, 105)
	if tail == nil || len(tail) != 0 || strings.HasPrefix(text, "[Бот] ") {
		return false
	}
	name, body, directed := strings.Cut(text, ",")
	if directed {
		if !strings.EqualFold(strings.TrimSpace(name), s.actor.name) {
			return false
		}
		text = body
	} else if channel == 0 {
		return false
	}
	topic := bartzTalkTopic(text)
	if channel == 2 && (topic == "place" || topic == "field_shots") && s.bartzTradeTalkEnabled() {
		return false // direct a stall whisper to TradeTalk before hunt chatter
	}
	if topic == "" {
		return false
	}
	id := int32(le.Uint32(msg[1:]))
	if s.health <= 0 || now.Before(s.bartzReplyAfter) || s.actor.match.Load() != nil {
		return true
	}
	for _, q := range s.bartzRecent {
		if q.id == id && q.topic == topic && now.Before(q.until) {
			return true
		}
	}
	g := s.game
	r := s.actor.roster()
	if channel == 3 && r == nil {
		return true
	}
	// NPC locks must never nest under Game.mu.
	var hunt string
	if topic == "target" || topic == "levels" {
		hunt = s.bartzHuntLine(topic, now)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.chat[s.actor] == nil || !s.actor.worldHunter || s.actor.roster() != r || s.actor.here.Load() == nil {
		return true
	}
	if channel == 3 && !directed {
		var speaker *participant
		for _, a := range r.members {
			if !a.worldHunter || a.roster() != r || g.chat[a] == nil || a.here.Load() == nil || a.match.Load() != nil {
				continue
			}
			if v := a.view.Load(); v != nil && v.dead {
				continue
			}
			speaker = a
			break
		}
		if speaker != s.actor {
			return true
		}
	}
	for a := range g.chat {
		if a.id != id || a.name != sender || a.mapBot || a == s.actor {
			continue
		}
		here := a.here.Load()
		member := r != nil && a.roster() == r
		if here == nil || channel == 3 && !member {
			return true
		}
		closeBy := distance3(here.point, position(s.selected)) <= 1250
		if channel == 0 && !closeBy {
			return true
		}
		line := s.bartzTalkLine(topic, r, a, member, closeBy, hunt, now)
		if line != "" && g.partySend(a, packet{0x4a}.ints(s.actor.id, int32(channel)).text(s.actor.name).text("[Бот] "+line)) {
			s.bartzReplyAfter = now.Add(1500 * time.Millisecond)
			copy(s.bartzRecent[1:], s.bartzRecent[:])
			s.bartzRecent[0] = bartzRecentTopic{id, topic, now.Add(6 * time.Second)}
		}
		break
	}
	return true
}

// HuntTalk uses the speaker's own combat data. Only live ordinary mobs
// in sight count, never a player, raid, shop or arbitrary selected object.
func (s *play) bartzHuntLine(topic string, now time.Time) string {
	live := func(n *npc) bool {
		if n == nil || s.visible[n.id] != n || n.data == nil || n.data.Type != "Monster" || n.raid != nil || n.castleGuard || n.castleTower || n.dwarfOwner != 0 || distance3(position(s.selected), n.location()) > 900 {
			return false
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		return n.hp > 0 && !n.stone(now)
	}
	if topic == "levels" {
		var lo, hi int32
		for _, n := range s.visible {
			if !live(n) || n.data.Level <= 0 {
				continue
			}
			if lo == 0 || n.data.Level < lo {
				lo = n.data.Level
			}
			hi = max(hi, n.data.Level)
		}
		if lo == 0 {
			return "Поблизости мобов не вижу."
		}
		if lo == hi {
			return fmt.Sprintf("Рядом мобы %d уровня.", hi)
		}
		return fmt.Sprintf("Рядом мобы %d–%d уровня.", lo, hi)
	}
	n := s.auto
	if n == nil {
		n = s.closingOn
	}
	if n == nil {
		for _, h := range s.pending {
			if h.target != nil {
				n = h.target
				break
			}
		}
	}
	if !live(n) {
		return "Сейчас нет живой цели."
	}
	name := strings.TrimSpace(n.data.Name)
	if name == "" || len(name) > 80 || strings.IndexFunc(name, func(c rune) bool {
		return !unicode.IsLetter(c) && !unicode.IsDigit(c) && !strings.ContainsRune(" -'", c)
	}) >= 0 {
		return "Сейчас бью моба."
	}
	return "Моя цель — " + name + "."
}
