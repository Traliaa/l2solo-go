package interlude

import (
	"fmt"
	"strings"
	"time"
)

// Per sender, on the ordinary Say2 path. Five accepted replies at a
// two-second cadence cover the full ten-second topic window.
type bartzClanQuestions struct {
	clan   int32
	next   time.Time
	recent [5]bartzRecentTopic
}

func bartzClanTopic(text string) string {
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(text), " !?.")), " "))
	switch strings.ReplaceAll(key, "ё", "е") {
	case "ку", "привет", "привет клан", "ку клан", "всем привет", "привет всем":
		return "hello"
	case "спс", "спасибо":
		return "thanks"
	case "клан", "клан инфо", "состав", "состав клана", "кто онлайн", "сколько нас онлайн", "кто в сети", "кто в клане":
		return "online"
	case "кто кл", "кто лидер", "кто наш кл", "кто лидер клана", "кл онлайн":
		return "leader"
	case "роли", "кто по ролям", "кто на хиле", "есть хил", "есть танк":
		return "roles"
	case "где вы", "где сбор", "где собираемся", "где качаетесь", "где ты":
		return "meeting"
	case "го кач", "го пати", "лфп", "нужна пати", "возьмите в пати":
		return "party"
	case "помогите", "нужна помощь", "кто поможет", "хелп", "сос", "помощь":
		return "aid"
	case "сколько на ап", "что на ап", "как поднять клан", "как апнуть клан":
		return "raise"
	case "уровень клана", "какой уровень клана", "развитие клана", "ап клана":
		return "rank"
	case "клан помощь", "команды клана":
		return "help"
	}
	return ""
}

type bartzClanGroup struct {
	online, front, damage, support int
	leader, speaker, helper        *participant
}

// GuildAid: show the actual requirements of clanMaster, never spend SP,
// currency or quest items in response to a chat message.
func bartzClanRaise(rank int32) string {
	if rank < 0 || rank >= int32(len(clanRaiseCosts)) {
		return "Дальше повысить уровень клана здесь нельзя."
	}
	cost := clanRaiseCosts[rank]
	item := fmt.Sprintf("%d адены", cost.count)
	if cost.item != 57 {
		item = fmt.Sprintf("предмет №%d", cost.item)
	}
	return fmt.Sprintf("Для уровня %d лидеру нужны %d SP и %s.", rank+1, cost.sp, item)
}

// ClanLife.present and ClanChat.register. Select only from the actual
// online clan on this server. Game.mu protects clan records and chat.
// No clan-wide reply fan-out and no stale delayed advice after a switch.
func (s *play) bartzClanChatLocked(text string, now time.Time) {
	a, g := s.actor, s.game
	clan := a.bartzClanID()
	here := a.here.Load()
	if clan == 0 || a.mapBot || here == nil || g.chat[a] == nil {
		return
	}
	name, body, directed := strings.Cut(text, ",")
	if directed {
		text = body
		name = strings.TrimSpace(name)
	}
	topic := bartzClanTopic(text)
	if topic == "" || !g.bartzClanEnabled() && topic != "raise" && topic != "rank" {
		return
	}
	q := &s.clanQuestions
	if q.clan != clan {
		*q = bartzClanQuestions{clan: clan}
	}
	if now.Before(q.next) {
		return
	}
	for _, r := range q.recent {
		if r.topic == topic && now.Before(r.until) {
			return
		}
	}
	var group bartzClanGroup
	best := 1251.
	for m, in := range g.chat {
		if in == nil || m.clan.id != clan || m.clan.name != a.clan.name || m.bartzClanID() != clan {
			continue
		}
		pos := m.here.Load()
		if pos == nil {
			continue
		}
		group.online++
		if m.clan.leader {
			group.leader = m
		}
		switch classFamily(m.matchClass()) {
		case 0, 4, 5, 6, 18, 19, 20, 31, 32, 33, 44, 53:
			group.front++
		case 15, 16, 17, 29, 30, 42, 43, 50, 51, 52:
			group.support++
		default:
			group.damage++
		}
		if !m.worldHunter || !m.mapBot || m.match.Load() != nil || directed && !strings.EqualFold(name, m.name) {
			continue
		}
		v := m.view.Load()
		if v == nil || v.dead || v.store != nil || v.shop != nil {
			continue
		}
		current := group.speaker
		if current == nil || m.clan.leader || !current.clan.leader && m.id < current.id {
			group.speaker = m
		}
		if topic != "aid" && topic != "party" {
			continue
		}
		d := distance3(here.point, pos.point)
		if d > 1250 || d > best || d == best && m.id > group.helper.id || !bartzClanAvailable(m, a, now) {
			continue
		}
		group.helper, best = m, d
	}
	if group.speaker == nil {
		return
	}
	if group.helper != nil {
		group.speaker = group.helper
	}
	line := s.bartzClanLine(topic, group, now)
	if line == "" {
		return
	}
	if g.notifyLocked(a, packet{0x4a}.ints(group.speaker.id, 4).text(group.speaker.name).text("[Бот] "+line)) {
		q.next = now.Add(2 * time.Second)
		copy(q.recent[1:], q.recent[:])
		q.recent[0] = bartzRecentTopic{topic: topic, until: now.Add(10 * time.Second)}
	}
}

// Match the local invitation distance and guest cap. Do not recruit on
// behalf of a human leader or replace members of an existing party.
func bartzClanAvailable(bot, guest *participant, now time.Time) bool {
	if guest.roster() != nil || guest.match.Load() != nil || guest.invite != nil && now.Before(guest.invite.until) || bot.invite != nil && now.Before(bot.invite.until) {
		return false
	}
	if v := guest.view.Load(); v == nil || v.dead || v.store != nil || v.shop != nil {
		return false
	}
	level := guest.matchLevel()
	if level <= 0 || bot.matchLevel() <= 0 || absDelta(level, bot.matchLevel()) > 5 {
		return false
	}
	if r := bot.roster(); r != nil {
		if len(r.members) == 0 || len(r.members) >= 4 || r.members[0] != bot {
			return false
		}
		low, high := level, level
		for _, m := range r.members {
			l := m.matchLevel()
			if !m.worldHunter || l <= 0 {
				return false
			}
			low, high = min(low, l), max(high, l)
		}
		if high-low > bartzPartySpan {
			return false
		}
	}
	return true
}

func (s *play) bartzClanLine(topic string, c bartzClanGroup, now time.Time) string {
	switch topic {
	case "hello":
		return "Привет, соклан!"
	case "thanks":
		return "Обращайся!"
	case "help":
		return "Спроси «кто онлайн», «кто КЛ», «роли», «где сбор», «сколько на ап» или «го кач»."
	case "online":
		return fmt.Sprintf("В клане онлайн %d.", c.online)
	case "leader":
		if c.leader == nil {
			return "Лидера клана сейчас нет в игре."
		}
		if c.leader == c.speaker {
			return "Я лидер клана."
		}
		return "Лидер клана — " + c.leader.name + "."
	case "roles":
		return fmt.Sprintf("В сети по классам: передняя линия — %d, урон — %d, поддержка — %d.", c.front, c.damage, c.support)
	case "rank":
		if c.leader != nil {
			return fmt.Sprintf("Уровень клана %d. ", c.leader.clan.rank) + bartzClanRaise(c.leader.clan.rank)
		}
		return "Лидера клана сейчас нет в игре."
	case "raise":
		if c.leader != nil {
			return bartzClanRaise(c.leader.clan.rank)
		}
		return "Уточни условия повышения у лидера, когда он войдёт."
	case "meeting":
		if pos := c.speaker.here.Load(); pos != nil {
			region := s.game.restart.grid[xy{(pos.x >> 15) + 20, (pos.y >> 15) + 18}]
			for _, town := range gmTowns {
				if region != "" && town.region == region {
					return "Я в районе «" + town.label + "». Для совместной охоты напиши «го кач»."
				}
			}
		}
		return "Не знаю названия района. Для совместной охоты напиши «го кач»."
	case "party", "aid":
		if s.actor.roster() != nil {
			return "Ты уже в группе. Обратись за помощью в пати."
		}
		if c.helper == nil {
			return "Рядом нет свободного лидера подходящего уровня."
		}
		if topic == "aid" {
			return "Я рядом, могу взять в пати. Напиши «го кач» в клановый чат."
		}
		if s.game.partyRequestLocked(c.helper, packet{0x29}.text(s.actor.name).ints(3), now) {
			return "Отправил приглашение в группу."
		}
		return "Не получилось отправить приглашение."
	}
	return ""
}
