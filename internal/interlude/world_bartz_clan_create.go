package interlude

import (
	"os"
	"slices"
	"time"
)

// ClanLife.names is finite. CT0's unique index on lower(name) arbitrates
// collisions, including offline clans and concurrent player requests.
var bartzClanNames = [...]string{
	"IronOath", "Moonfall", "LongShot", "RaidUnion", "LastStand", "GreyFox", "DeepVault", "StormCall",
	"DawnSeekers", "Ember", "FreeRoad", "NorthernWind", "NightWatch", "Vanguard", "WhiteRaven", "WildHunt",
}

// The owning world loop advances the name and party cursors. There is only
// one attempt for the entire world per interval, irrespective of population.
type bartzClanCreate struct {
	next       time.Time
	name, turn int
}

func (c *bartzClanCreate) advance(now time.Time, created bool) {
	c.name = (c.name + 1) % len(bartzClanNames)
	if created {
		c.next = now.Add(time.Minute)
	} else if c.name == 0 {
		// Avoid repeatedly visiting the master when all names are occupied.
		c.next = now.Add(30 * time.Minute)
	} else {
		c.next = now.Add(15 * time.Second)
	}
}

// ClanLife.foundNext prefers the established team's leader. Use the actual
// three-member CT0 party and require every member to be an idle world bot.
// Only the leader is enrolled. Party members retain their own clan state.
func (w *worldTrio) bartzClanFounder(p *huntingParty, now time.Time) *play {
	return w.bartzClanParty(p, now, true)
}

func (w *worldTrio) bartzClanParty(p *huntingParty, now time.Time, founding bool) *play {
	if p == nil || len(p.members) != 3 || p.trip != nil || p.focus != nil || p.raid.boss != nil || p.raid.mass != nil ||
		p.raid.travel != nil || p.raid.plan != nil || p.resting || p.waitingParty || w.peerTrade.busy(p) || w.giranTravelBusy(p) {
		return nil
	}
	first := p.members[0]
	if first == nil || first.actor == nil {
		return nil
	}
	r := first.actor.roster()
	if r == nil || len(r.members) != 3 || r.channelPool || r.campOrder.Load() != nil {
		return nil
	}
	var lead *play
	for i, s := range p.members {
		if s == nil || s.game != w.g || s.actor == nil || !s.worldBot || s.actor.roster() != r || !slices.Contains(r.members, s.actor) ||
			founding && (s.actor.clan.id != 0 || s.actor.clan.leader) || s.actor.inRoom.Load() || s.actor.looters.Load() != nil || !s.bartzClanFree(now) {
			return nil
		}
		for _, prev := range p.members[:i] {
			if prev.actor == s.actor {
				return nil
			}
		}
		if r.members[0] == s.actor {
			lead = s
		}
	}
	if lead == nil || founding && !lead.bartzClanIdle(now) || !founding && (!lead.actor.clan.leader || lead.actor.bartzClanID() != lead.actor.id) ||
		p.scattered() || p.underAttack() {
		return nil
	}
	w.g.mu.Lock()
	defer w.g.mu.Unlock()
	for _, s := range p.members {
		a := s.actor
		if !a.worldHunter || w.g.chat[a] == nil || a.here.Load() == nil || a.roster() != r || a.deal != nil || a.cc != nil || now.Before(a.clanInvite.until) {
			return nil
		}
	}
	return lead
}

// Use the normal teacher's page, edit field and bypass. ClanCreate $cl is
// a parameterized form; the submitted text is not a literal menu link.
func (s *play) bartzSubmitClan(n *npc, name string, now time.Time) (submitted bool, err error) {
	if n == nil || n.data == nil || !clanName.MatchString(name) {
		return false, nil
	}
	if err = s.visitCourse(n, dialog(n.data.ID), now); err != nil {
		return false, err
	}
	if s.target != n.id || s.pageSource != n || !hasBypass(s.page, "ClanCreate $cl") {
		return false, nil
	}
	if err = s.process(s.ctx, packet{0x21}.text("ClanCreate "+name)); err != nil {
		return false, err
	}
	// clanMaster consumes the page before FoundClan + Enlist. A refused
	// transaction sends ActionFailed without terminating the world loop.
	return s.page == "", nil
}

func (w *worldTrio) tryBartzClanCreate(now time.Time) (*huntingParty, error) {
	c := &w.clanCreate
	if w.qa || w.g == nil || w.g.server.ID != 1 || len(w.parties) == 0 || now.Before(c.next) || os.Getenv("L2SOLO_BARTZ_CLAN_CREATE") != "1" {
		return nil, nil
	}
	c.next = now.Add(5 * time.Second)
	for i := range w.parties {
		index := (c.turn + i) % len(w.parties)
		p := w.parties[index]
		s := w.bartzClanFounder(p, now)
		if s == nil {
			continue
		}
		n := s.bartzClanMaster()
		if n == nil {
			continue
		}
		c.turn = (index + 1) % len(w.parties)
		name := bartzClanNames[c.name]
		sent, err := s.bartzSubmitClan(n, name, now)
		if err != nil || !sent {
			return nil, err
		}
		if s.actor.clan.id == 0 {
			// Distinguish stale membership from a name conflict. A pre-existing
			// membership must not be reported as a successful creation.
			if err = s.resumeClan(); err != nil {
				return nil, err
			}
			if s.actor.clan.id != 0 {
				s.publishPeer()
				return nil, nil
			}
			c.advance(now, false)
			return nil, nil
		}
		if !s.actor.clan.leader || s.actor.clan.id != s.actor.id || s.actor.clan.name != name {
			return nil, nil
		}
		c.advance(now, true)
		s.clanGrowth.next = now.Add(time.Minute)
		return p, nil
	}
	return nil, nil
}
