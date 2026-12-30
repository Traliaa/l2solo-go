package interlude

import (
	"fmt"
	"time"
)

// Called with Game.mu held. Do not echo sender content or disclose human
// members' names, exact coordinates, individual health or inventories.
func (s *play) bartzTalkLine(topic string, r *partyRoster, a *participant, member, near bool, hunt string, now time.Time) string {
	switch topic {
	case "hello":
		return s.bartzLine("ку")
	case "bye":
		return "Пока, удачного кача!"
	case "join":
		return s.bartzJoinLine(r, a, now)
	case "place", "levels", "target":
		if !near && !member {
			return "Про спот расскажу на месте."
		}
		if topic != "place" {
			return hunt
		}
		p := position(s.selected)
		region := s.game.restart.grid[xy{(p.x >> 15) + 20, (p.y >> 15) + 18}]
		for _, town := range gmTowns {
			if region != "" && town.region == region {
				return "Сейчас я в районе города «" + town.label + "»."
			}
		}
		return "Не знаю названия этого района."
	case "return":
		if !member && !near {
			return "Планы обсуждаем на месте."
		}
		if s.errand != nil {
			if s.errand.HeadingBack {
				return "Возвращаюсь на спот."
			}
			if s.errand.Shop == 0 {
				return "После продажи вернусь на спот."
			}
			return "Закуплюсь и вернусь на спот."
		}
		if r != nil && member {
			if order := r.campOrder.Load(); order != nil && (order.stay || now.Before(order.until)) {
				return order.modeLine(now)
			}
		}
		return "Пока обратного пути не планировал."
	case "field_buff", "field_mp", "field_shots":
		if member {
			return s.bartzResourceLine(topic)
		}
		return ""
	}
	if r == nil || len(r.members) == 0 {
		return "Пока без пати."
	}
	switch topic {
	case "leader":
		leader := r.members[0]
		if leader == s.actor {
			return "Я веду группу."
		}
		if leader.worldHunter && (near || member) {
			return "Наш ПЛ — " + leader.name + "."
		}
		if !leader.mapBot {
			return "Группу ведёт игрок."
		}
		return "Я не лидер."
	case "group", "need":
		var front, damage, support int
		for _, m := range r.members {
			// Class-level estimates only. Never read a different play's learned skills.
			switch classFamily(m.matchClass()) {
			case 0, 4, 5, 6, 18, 19, 20, 31, 32, 33, 44, 53:
				front++
			case 15, 16, 17, 29, 30, 42, 43, 50, 51, 52:
				support++
			default:
				damage++
			}
		}
		if topic == "group" {
			return fmt.Sprintf("В пати нас %d. Передняя линия — %d, урон — %d, поддержка — %d.", len(r.members), front, damage, support)
		}
		switch {
		case len(r.members) >= 4:
			return "Мест для гостей сейчас нет."
		case support == 0:
			return "Не хватает поддержки."
		case front == 0:
			return "Нужен боец на переднюю линию."
		case damage == 0:
			return "Нужен боец для урона."
		default:
			return "Основные роли уже заняты."
		}
	case "loot":
		modes := [...]string{"Дроп получает поднявший.", "Дроп случайно, спойл спойлеру.", "Дроп и спойл случайно.", "Дроп по очереди, спойл спойлеру.", "Дроп и спойл по очереди."}
		if r.mode < 0 || r.mode >= int32(len(modes)) {
			return "Режим дропа неизвестен."
		}
		return modes[r.mode] + " Адену делим между участниками рядом."
	case "state":
		if !member {
			return "Состояние группы обсуждаем в пати."
		}
		return s.bartzGroupState(r, now)
	}
	return ""
}

func (s *play) bartzGroupState(r *partyRoster, now time.Time) string {
	injured, moving, unknown := false, false, false
	for _, m := range r.members {
		v := m.view.Load()
		if v == nil {
			unknown = true
			continue
		}
		if v.dead {
			return "Не все живы."
		}
		injured = injured || v.maxHP > 0 && int64(v.hp)*5 < int64(v.maxHP)*2
		moving = moving || v.moving
	}
	switch {
	case injured:
		return "Группе нужно лечение."
	case s.auto != nil || s.closingOn != nil || len(s.pending) > 0:
		return "Я в бою."
	case moving:
		return "Группа в движении."
	case unknown:
		return "Не вижу всю группу."
	default:
		return "Все живы. " + r.campOrder.Load().modeLine(now)
	}
}

// Explain the current trioChat/partyRequestLocked checks. Like PartyInvite,
// this is advisory. Only the original general chat command sends an invite.
func (s *play) bartzJoinLine(r *partyRoster, a *participant, now time.Time) string {
	if team := a.roster(); team != nil {
		if team == r {
			return "Ты уже с нами."
		}
		return "Ты уже в другой группе."
	}
	lead := s.actor
	if r != nil && len(r.members) > 0 {
		lead = r.members[0]
		if !lead.worldHunter {
			return "Попроси приглашение у лидера группы."
		}
		if len(r.members) >= 4 {
			return "Мест для гостей сейчас нет."
		}
	}
	v := a.view.Load()
	if v == nil || v.dead || a.match.Load() != nil {
		return "Сейчас ты не можешь вступить."
	}
	p := lead.here.Load()
	lv := lead.view.Load()
	if p == nil || s.game.chat[lead] == nil || lv != nil && lv.dead {
		return "Лидер сейчас недоступен."
	}
	if distance3(v.point, p.point) > 1250 {
		return "Подойди поближе к лидеру."
	}
	if i := a.invite; i != nil && now.Before(i.until) {
		if i.leader == lead && i.guest == a && i.kind == 0 {
			return "Приглашение уже отправлено."
		}
		return "У тебя уже есть активное приглашение."
	}
	if i := lead.invite; i != nil && now.Before(i.until) {
		return "Лидер ждёт ответа на приглашение."
	}
	return "Для приглашения напиши в общий чат «" + lead.name + ", пати»."
}
