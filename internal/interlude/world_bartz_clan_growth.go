package interlude

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// ClanBudget and ClanFund.keep: savings stay in the leader's own bag.
// Warehouse deposits are never counted towards a leader's upgrade.
type bartzClanGrowth struct {
	next    time.Time
	inviter *participant // Set only while handling one bot's own CT0 acceptance.
}

func (g *Game) bartzClanGrowthEnabled() bool {
	return g != nil && g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_CLAN_GROWTH") == "1"
}

func (s *play) bartzClanAccount() bool {
	if bartzProtected(s) {
		return true
	}
	slot, ok := strings.CutPrefix(s.user, "w1_starter_")
	if !ok {
		return false
	}
	i, err := strconv.Atoi(slot)
	return err == nil && i >= 4 && i <= 3000 && strconv.Itoa(i) == slot
}

func (s *play) bartzClanFunded(rank int32) bool {
	if rank < 0 || rank >= int32(len(clanRaiseCosts)) {
		return false
	}
	c := clanRaiseCosts[rank]
	if s.selected.Sp < c.sp {
		return false
	}
	v := s.findItem(c.item)
	if v == nil || v.CharacterID != s.actor.id || v.ObjectID <= 0 || v.Quantity < c.count {
		return false
	}
	if c.item == 57 && v.Quantity-c.count < max(18000, 700*s.base().level) {
		return false
	}
	return true
}

func (s *play) bartzClanReady(now time.Time) bool {
	return s.bartzClanIdle(now) && s.actor.clan.leader && s.actor.bartzClanID() == s.actor.id && s.bartzClanFunded(s.actor.clan.rank)
}

// Founding and raising a clan share the same CT0 session and safety checks.
func (s *play) bartzClanFree(now time.Time) bool {
	return s.worldBot && !s.qaPilot && !s.localMapBot && s.ownsCharacter() && s.actor.mapBot && s.bartzClanAccount() && s.activeSlot == 0 &&
		s.marketReady(now) && !s.managing && s.store == nil && s.storeMenu == 0 && s.bazaar.visit == nil && s.errand == nil &&
		!s.actor.pendingInvite.Load() && s.mount == 0 && !s.controlled(now, true) && !s.inSiege(s.battlefield) &&
		s.actor.offenseUntil.Load() <= now.UnixNano() && s.approaching == 0 && s.arrival == nil
}

func (s *play) bartzClanIdle(now time.Time) bool {
	if !s.bartzClanFree(now) || len(s.game.nobleSkills) == 0 || s.game.dwarves == nil || !s.game.dwarves.destiny {
		return false
	}
	b := s.base()
	if b.level < 10 || s.health < b.hp*.75 {
		return false
	}
	g, a := s.game, s.actor
	g.mu.Lock()
	defer g.mu.Unlock()
	if !a.worldHunter || g.chat[a] == nil || a.here.Load() == nil || a.deal != nil {
		return false
	}
	if r := a.roster(); r != nil {
		if r.channelPool {
			return false
		}
		for _, m := range r.members {
			if !m.worldHunter || m.match.Load() != nil {
				return false
			}
		}
	}
	return true
}

// No travel or invented clan menu. Visit a visible village master only
// when the ordinary CT0 menu is within reach and the leader is safe.
func (s *play) bartzClanMaster() *npc {
	from := position(s.selected)
	var best *npc
	dist := 251.
	for _, n := range s.visible {
		if n == nil || n.data == nil {
			continue
		}
		if n.monster() {
			n.mu.Lock()
			threatened := n.hp > 0 && n.enemy() == s.actor
			n.mu.Unlock()
			if threatened {
				return nil
			}
			continue
		}
		if subclassTeacher(n) == 0 || s.visible[n.id] != n || n.id <= 0 {
			continue
		}
		at := n.location()
		d := distance3(from, at)
		if d > 250 || d > dist || best != nil && d == dist && n.id >= best.id || !s.game.geo.huntSight(from, at) {
			continue
		}
		best, dist = n, d
	}
	return best
}

// ClanLife.upgrade. The world loop excludes running trips, fights and
// market transfers. Failed checks never consume the party's action.
func (s *play) tryBartzClanGrowth(now time.Time) (bool, error) {
	if s.actor == nil || !s.actor.clan.leader || now.Before(s.clanGrowth.next) || !s.game.bartzClanGrowthEnabled() {
		return false, nil
	}
	s.clanGrowth.next = now.Add(3 * time.Second)
	if !s.bartzClanReady(now) {
		return false, nil
	}
	master := s.bartzClanMaster()
	if master == nil {
		return false, nil
	}
	before := s.actor.clan
	s.clanGrowth.next = now.Add(15 * time.Second)
	cmd := fmt.Sprintf("ClanRaise %d", before.rank)
	if err := s.visitCourse(master, dialog(master.data.ID, cmd), now); err != nil {
		return false, err
	}
	c := s.actor.clan
	if c.id != before.id || !c.leader || c.rank != before.rank+1 {
		return false, nil
	}
	s.clanGrowth.next = now.Add(time.Minute)
	s.publishBartzClanRank(c)
	return true, nil
}

// Publish only the post-commit state. Never write another play's clan
// fields from the bot loop or carry a notification across a clan switch.
func (s *play) publishBartzClanRank(c clanRecord) {
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	for a, in := range g.chat {
		if in != nil && a != s.actor && a.clan.id == c.id && a.clan.name == c.name {
			a.clanUpdate.Store(&c)
		}
	}
}

func (s *play) syncBartzClanRank() error {
	g, a := s.game, s.actor
	g.mu.Lock()
	next := a.clanUpdate.Swap(nil)
	if next == nil || a.clan.id != next.id || a.clan.name != next.name || a.clan.rank >= next.rank || g.chat[a] == nil {
		g.mu.Unlock()
		return nil
	}
	a.clan.rank = next.rank
	g.mu.Unlock()
	if a.mapBot {
		return nil
	}
	if err := s.sendRoster(); err != nil {
		return err
	}
	return s.send(packet{0x4a}.ints(0, 4).text("Clan").text(fmt.Sprintf("[Бот] Клан %s достиг уровня %d.", next.name, next.rank)))
}
