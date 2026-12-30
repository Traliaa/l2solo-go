package interlude

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

func (g *Game) clanAvailabilityEnabled() bool {
	return g.bartzClanEnabled() && os.Getenv("L2SOLO_BARTZ_CLAN_AVAILABILITY") == "1"
}

// Called on the CT0 clan channel under Game.mu. Only the requesting
// character receives advice. A stale connection cannot speak for a relog.
func (s *play) clanSenderLocked(clan int32) bool {
	a, c := s.actor, s.selected
	return a != nil && c != nil && clan > 0 && a.bartzClanID() == clan && !a.mapBot && !a.worldHunter && !s.worldBot && !s.qaPilot && !s.localMapBot &&
		a.id == c.ObjectID && a.name == c.Name && a.owner == s.user && c.OwnerName == s.user && a.here.Load() != nil && s.inbox != nil && s.game.chat[a] == s.inbox
}

func (s *play) clanSpeakerLocked(m *participant, clan int32) bool {
	if m == nil || m.bartzClanID() != clan || m.clan.name != s.actor.clan.name || !m.worldHunter || !m.mapBot || s.game.chat[m] == nil || m.here.Load() == nil || m.match.Load() != nil {
		return false
	}
	v := m.view.Load()
	return v != nil && !v.dead && v.store == nil && v.shop == nil
}

type clanBlock uint8

const (
	clanFree clanBlock = iota
	clanAbsent
	clanDead
	clanShop
	clanInvite
	clanRoom
	clanGuestParty
	clanFull
	clanNotLeader
	clanMixed
	clanLevel
	clanFar
	clanBlockCount
)

var clanBlockLabel = [clanBlockCount]string{
	clanAbsent: "не в мире", clanDead: "нужно воскреснуть", clanShop: "идёт торговля", clanInvite: "есть приглашение",
	clanRoom: "заняты поиском группы", clanGuestParty: "ты уже в группе", clanFull: "группа полная", clanNotLeader: "не лидеры групп",
	clanMixed: "заняты другой группой", clanLevel: "не подходит уровень", clanFar: "слишком далеко",
}

// GuildAvailability.closed/reason. Eligibility and the explanation always
// use the same CT0 guest cap, invite lifetime, level span and local radius.
func clanAvailability(bot, guest *participant, now time.Time, strict bool) (clanBlock, float64) {
	if bot == nil || guest == nil || bot == guest || !bot.worldHunter || !bot.mapBot || guest.mapBot || guest.worldHunter {
		return clanAbsent, 0
	}
	center, at := guest.here.Load(), bot.here.Load()
	if center == nil || at == nil {
		return clanAbsent, 0
	}
	for _, a := range []*participant{guest, bot} {
		v := a.view.Load()
		switch {
		case v == nil:
			return clanAbsent, 0
		case v.dead:
			return clanDead, 0
		case v.store != nil || v.shop != nil || strict && a.deal != nil:
			return clanShop, 0
		case a.invite != nil && now.Before(a.invite.until) || strict && a.invite == nil && a.pendingInvite.Load():
			return clanInvite, 0
		case a.match.Load() != nil || strict && a.inRoom.Load():
			return clanRoom, 0
		}
	}
	if guest.roster() != nil {
		return clanGuestParty, 0
	}
	low, high := center.level, center.level
	if low <= 0 || at.level <= 0 || absDelta(low, at.level) > 5 {
		return clanLevel, 0
	}
	if r := bot.roster(); r != nil {
		if len(r.members) == 0 || r.members[0] != bot {
			return clanNotLeader, 0
		}
		if len(r.members) >= 4 {
			return clanFull, 0
		}
		if strict && r.channelPool {
			return clanMixed, 0
		}
		for i, m := range r.members {
			if m == nil || !m.worldHunter || strict && (!m.mapBot || m.roster() != r || slices.Contains(r.members[:i], m)) {
				return clanMixed, 0
			}
			level := m.matchLevel()
			if level <= 0 {
				return clanAbsent, 0
			}
			low, high = min(low, level), max(high, level)
		}
		if high-low > bartzPartySpan {
			return clanLevel, 0
		}
	}
	d := distance3(center.point, at.point)
	if d > 1250 {
		return clanFar, d
	}
	return clanFree, d
}

func bartzClanAvailable(bot, guest *participant, now time.Time) bool {
	why, _ := clanAvailability(bot, guest, now, true)
	return why == clanFree
}

// GuildAvailability.report without names, coordinates or personal details.
// Membership is collected by the existing online/role pass only.
func clanGathering(candidates []*participant, guest *participant, now time.Time, explain bool) (*participant, string) {
	var counts [clanBlockCount]int
	var helper *participant
	best := 1251.
	for _, bot := range candidates {
		why, d := clanAvailability(bot, guest, now, explain)
		if why != clanFree {
			counts[why]++
			continue
		}
		if helper == nil || d < best || d == best && bot.id < helper.id {
			helper, best = bot, d
		}
	}
	if helper != nil || !explain {
		return helper, ""
	}
	var parts []string
	rest := 0
	for i, count := range counts {
		if count == 0 {
			continue
		}
		if len(parts) >= 2 {
			rest += count
			continue
		}
		label := clanBlockLabel[i]
		if count > 1 {
			label += fmt.Sprintf(" (%d)", count)
		}
		parts = append(parts, label)
	}
	if len(parts) == 0 {
		return nil, "Сейчас на сбор некому прийти."
	}
	if rest > 0 {
		parts = append(parts, fmt.Sprintf("ещё заняты %d", rest))
	}
	return nil, "На сбор пока некому выйти — " + strings.Join(parts, ", ") + "."
}
