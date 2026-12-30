package interlude

import (
	"os"
	"slices"
)

// Keep eligibility with the roll, since both manual pickup and automatic
// delivery can happen after the boss dies and the command channel closes.
// The map is immutable. Each turn is protected by its roster's cursor lock.
type bartzRaidLoot struct {
	turns   map[*partyRoster]*int
	channel *channelView
}

// A whole party can disappear on a population change or world shutdown.
// In that case there is no next party tick to detach it from the spawn.
func (w *worldTrio) releaseDepartingRaidLoot(leaving []*play) {
	if len(leaving) == 0 {
		return
	}
	gone := make(map[*play]bool, len(leaving))
	for _, s := range leaving {
		gone[s] = true
	}
	for _, p := range w.parties {
		r := &p.raid
		if r.loot == nil || r.boss == nil {
			continue
		}
		for _, s := range p.members {
			if gone[s] {
				r.boss.raid.loot.CompareAndSwap(r.loot, nil)
				break
			}
		}
	}
}

func openRaidLoot(b *npc, teams []*huntingParty) {
	if os.Getenv("L2SOLO_BARTZ_RAID_LOOT") != "1" {
		return
	}
	l := &bartzRaidLoot{turns: make(map[*partyRoster]*int)}
	for _, p := range teams {
		r := &p.raid
		if r.boss != b || len(p.members) != 3 || r.roster == nil || len(r.roster.members) != 3 {
			return
		}
		for _, s := range p.members {
			if !r.member(s) {
				return
			}
		}
		if r.mass != nil {
			l.channel = r.mass.view
		}
		l.turns[r.roster] = new(int)
	}
	if b.raid.loot.CompareAndSwap(nil, l) {
		for _, p := range teams {
			p.raid.loot = l
		}
	}
}

func (n *npc) bartzLootSnapshot(owner int32) *bartzRaidLoot {
	l := n.raid.loot.Load()
	if l == nil || n != n.raid.boss && !slices.Contains(n.raid.guards, n) {
		return nil
	}
	// splitRated and raidClaim.owner have already decided who may pick up
	// this roll. Never extend those rights, including to other channel teams.
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.rights.channel != nil && (l.channel == nil || n.rights.channel != l.channel.channel) {
		return nil
	}
	paid := false
	for a, damage := range n.damage {
		if damage > 0 {
			if a == nil || !a.mapBot || l.turns[a.roster()] == nil {
				return nil
			}
			paid = true
		}
	}
	if !paid {
		return nil
	}
	found := owner == 0
	for r := range l.turns {
		for _, a := range r.members {
			if !a.mapBot || a.roster() != r || a.looters.Load() != l.channel {
				return nil
			}
			found = found || a.id == owner
		}
	}
	if !found {
		return nil
	}
	return l
}

// Select CT0 ByTurn only for this pile. Leave normal party mode, cursor,
// adena split, slot checks, durable consumption and spoiler rewards intact.
func (s *play) raidAllocation(r *partyRoster, drop *pile, spoil bool) (int32, *int) {
	if !spoil && drop != nil && drop.raidLoot != nil && drop.item != 57 &&
		s.worldBot && !s.qaPilot && s.game.server.ID == 1 && s.actor.roster() == r &&
		(drop.owner == 0 || r.contains(drop.owner)) && os.Getenv("L2SOLO_BARTZ_RAID_LOOT") == "1" {
		if turn := drop.raidLoot.turns[r]; turn != nil {
			for _, a := range r.members {
				if !a.mapBot || a.roster() != r {
					return r.mode, &r.cursor.index
				}
			}
			return 3, turn
		}
	}
	return r.mode, &r.cursor.index
}
