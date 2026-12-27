// L2Solo a09aef1 Siege/Rules, CastleSiege and BotAssault. See docs/BOT_ASSAULT.md.
package population

import (
	"slices"
)

// SiegeBattle is a single-writer projection. The world supplies validated clans,
// terrain, skill completion and actual damage. IDs are scoped by structure type.
type SiegeBattle struct {
	PendingSeals                                       map[int64]SealCast
	CastSequence                                       uint64
	Castle, Start, End, Owner, OriginalOwner, Takeover int64
	Revision                                           uint64
	Finished                                           bool
	Registrations                                      map[int64]string
	Former                                             map[int64]bool
	Doors, Towers, Flags                               map[int64]SiegeStructure
	Artifacts                                          []SiegeArtifact
	Approaches                                         []AssaultRoute
	Seals                                              map[int64]int64
	LastFallenFlag                                     int64
	Finance                                            CastleFinance
	Orders                                             map[int64]SiegeOrder
	GarrisonUntil                                      int64
}

type SiegeStructure struct {
	HP, MaxHP                    int64
	Group                        string
	Open, Interior, Invulnerable bool
	Position                     SiegePoint
}
type SiegeArtifact struct {
	ID            int64
	RequiredDoors []int64
	Position      SiegePoint
}

func (b *SiegeBattle) Side(id int64) string {
	if id <= 0 || b.Finished {
		return ""
	}
	if b.Owner == id {
		return "defender"
	}
	side := b.Registrations[id]
	if side == "attacker" || b.Former[id] || side == "defender" && b.Owner != b.OriginalOwner {
		return "attacker"
	}
	if side == "defender" {
		return side
	}
	return ""
}

func (b *SiegeBattle) active(at int64) bool { return !b.Finished && at >= b.Start && at < b.End }
func (b *SiegeBattle) breached(group string) bool {
	for _, d := range b.Doors {
		if d.Open && !d.Interior && (d.Group == group || group == "outer" && d.Group == "wall") {
			return true
		}
	}
	return false
}
func (b *SiegeBattle) rival(clan int64) int64 {
	var first int64
	for id, flag := range b.Flags {
		if id != clan && flag.HP > 0 && (first == 0 || id < first) {
			first = id
		}
	}
	return first
}

// SiegeStamp is checked at the point of mutation, not at cast start.
type SiegeStamp struct {
	Castle, Start, Takeover int64
	Revision                uint64
}

func (b *SiegeBattle) Stamp() SiegeStamp {
	return SiegeStamp{b.Castle, b.Start, b.Takeover, b.Revision}
}

type SiegeImpact struct {
	SiegeStamp
	Clan, Target, Damage int64
	Kind                 string
}
type SiegeEffects struct {
	Accepted, OpenBarrier, DismissSummons, Rebuild, Evict, ClearResidence bool
	PreviousOwner, Owner                                                  int64
}

// Hit accepts a confirmed combat hit, never the planning damage estimate.
func (b *SiegeBattle) Hit(hit SiegeImpact, at int64) SiegeEffects {
	var e SiegeEffects
	if hit.SiegeStamp != b.Stamp() || !b.active(at) || hit.Damage <= 0 || hit.Target <= 0 {
		return e
	}
	side := b.Side(hit.Clan)
	if side == "" {
		return e
	}
	var objects map[int64]SiegeStructure
	switch hit.Kind {
	case "door":
		objects = b.Doors
	case "tower":
		objects = b.Towers
	case "flag":
		objects = b.Flags
	default:
		return e
	}
	if hit.Kind == "flag" {
		if hit.Clan == hit.Target || b.Side(hit.Target) != "attacker" {
			return e
		}
	} else if side != "attacker" {
		return e
	}
	obj, ok := objects[hit.Target]
	if !ok || obj.HP <= 0 || obj.Invulnerable || obj.Open {
		return e
	}
	obj.HP = max(0, obj.HP-hit.Damage)
	if obj.HP == 0 {
		switch hit.Kind {
		case "door":
			e.OpenBarrier = true
			e.DismissSummons = !obj.Interior && (obj.Group == "wall" || obj.Group == "outer") && !b.breached("outer")
			obj.Open = true
		case "flag":
			b.LastFallenFlag = hit.Target
		}
	}
	objects[hit.Target] = obj
	b.Revision++
	e.Accepted = true
	return e
}

func (b *SiegeBattle) PlaceCamp(stamp SiegeStamp, s SiegeClan, actor int64, flag SiegeStructure, siteApproved bool, at int64) bool {
	if stamp != b.Stamp() || !b.active(at) || !siteApproved || flag.HP <= 0 || !s.valid() || actor != s.Leader || s.Level < 4 || s.OwnsCastle || b.Side(s.ID) != "attacker" {
		return false
	}
	if _, exists := b.Flags[s.ID]; exists {
		return false
	}
	if b.Flags == nil {
		b.Flags = map[int64]SiegeStructure{}
	}
	b.Flags[s.ID] = flag
	b.Revision++
	return true
}

func (b *SiegeBattle) artifact(id int64) (SiegeArtifact, bool) {
	for _, a := range b.Artifacts {
		if a.ID == id && id > 0 {
			return a, true
		}
	}
	return SiegeArtifact{}, false
}
func (b *SiegeBattle) canSeal(s SiegeClan, actor int64, a SiegeArtifact, pos SiegePoint, visible bool) bool {
	if !s.valid() || actor != s.Leader || s.Level < 4 || s.OwnsCastle || b.Side(s.ID) != "attacker" || !visible || !(pos.distance(a.Position) <= 120) || b.Seals[a.ID] == s.ID || b.rival(s.ID) != 0 || !b.breached("outer") {
		return false
	}
	if len(a.RequiredDoors) > 0 {
		if !slices.ContainsFunc(a.RequiredDoors, func(id int64) bool { return b.Doors[id].Open }) {
			return false
		}
	} else if !b.breached("inner") {
		return false
	}
	route := b.opened()
	if route == nil {
		return false
	}
	for _, id := range route.Towers {
		if tower, ok := b.Towers[id]; !ok || tower.HP > 0 {
			return false
		}
	}
	return true
}

// SealCast survives unrelated damage. The world must confirm completion of
// skill 246 and re-read the living leader's location and line of sight.
type SealCast struct {
	Castle, Start, Takeover, Clan, Leader, Artifact, Due int64
	Sequence                                             uint64
}

func (b *SiegeBattle) BeginSeal(s SiegeClan, actor, id int64, pos SiegePoint, visible bool, at, duration int64) (SealCast, bool) {
	a, ok := b.artifact(id)
	if !ok || !b.active(at) || duration <= 0 || duration >= b.End-at || !b.canSeal(s, actor, a, pos, visible) {
		return SealCast{}, false
	}
	if b.PendingSeals == nil {
		b.PendingSeals = map[int64]SealCast{}
	}
	b.CastSequence++
	cast := SealCast{b.Castle, b.Start, b.Takeover, s.ID, actor, id, at + duration, b.CastSequence}
	b.PendingSeals[s.ID] = cast
	return cast, true
}

func (b *SiegeBattle) CompleteSeal(c SealCast, s SiegeClan, pos SiegePoint, visible, completed bool, at int64) SiegeEffects {
	if pending, ok := b.PendingSeals[c.Clan]; !ok || pending != c || completed && at < c.Due {
		return SiegeEffects{}
	}
	delete(b.PendingSeals, c.Clan)
	a, ok := b.artifact(c.Artifact)
	if !ok || !completed || !b.active(at) || c.Castle != b.Castle || c.Start != b.Start || c.Takeover != b.Takeover || c.Clan != s.ID || !b.canSeal(s, c.Leader, a, pos, visible) {
		return SiegeEffects{}
	}
	if b.Seals == nil {
		b.Seals = map[int64]int64{}
	}
	b.Seals[a.ID] = s.ID
	b.Revision++
	for _, altar := range b.Artifacts {
		if b.Seals[altar.ID] != s.ID {
			return SiegeEffects{Accepted: true}
		}
	}
	return b.capture(s.ID, at)
}

func (b *SiegeBattle) capture(winner, at int64) SiegeEffects {
	old := b.Owner
	if old != 0 {
		if b.Former == nil {
			b.Former = map[int64]bool{}
		}
		b.Former[old] = true
	}
	b.Owner = winner
	b.Takeover++
	b.Finance.Owner = winner
	b.Finance.ManagedBy = 0
	b.Finance.SettleAt = 0
	b.Finance.Battle = true
	clear(b.PendingSeals)
	clear(b.Seals)
	delete(b.Flags, winner)
	b.LastFallenFlag = 0
	for _, objects := range []map[int64]SiegeStructure{b.Doors, b.Towers} {
		for id, obj := range objects {
			obj.Open = false
			obj.HP = obj.MaxHP
			objects[id] = obj
		}
	}
	b.GarrisonUntil = 0
	for id, o := range b.Orders {
		o.Defense = b.Side(id) == "defender"
		if id == winner {
			b.GarrisonUntil = b.End
		}
		b.Orders[id] = o
	}
	contested := old != 0
	for id := range b.Registrations {
		if b.Side(id) == "attacker" {
			contested = true
			break
		}
	}
	if !contested {
		b.finish(at)
	}
	return SiegeEffects{Accepted: true, DismissSummons: true, Rebuild: !b.Finished, Evict: true, ClearResidence: true, PreviousOwner: old, Owner: winner}
}

func (b *SiegeBattle) finish(at int64) {
	b.Finished = true
	b.Finance.Battle = false
	b.GarrisonUntil = 0
	if _, ok := b.Orders[b.Owner]; ok {
		b.GarrisonUntil = at + 10*siegeMinute
	}
	clear(b.Registrations)
	clear(b.Flags)
	clear(b.PendingSeals)
	clear(b.Seals)
	clear(b.Former)
	for id := range b.Orders {
		if id != b.Owner {
			delete(b.Orders, id)
		}
	}
}

func (b *SiegeBattle) Expire(at int64) bool {
	if b.Finished || at < b.End {
		return false
	}
	b.finish(at)
	b.Revision++
	return true
}

// OrderFor converts a displaced garrison to a counterattack. Keep the admitted
// groups and choose engineers in party order rather than re-enlisting by strength.
func (b *SiegeBattle) OrderFor(s SiegeClan, at int64) (SiegeOrder, bool) {
	o, ok := b.Orders[s.ID]
	if !ok || !b.active(at) || !s.valid() || o.Clan != s.ID || o.Castle != b.Castle || o.Start != b.Start || o.End != b.End || o.Leader != s.Leader {
		return SiegeOrder{}, false
	}
	switch b.Side(s.ID) {
	case "defender":
		o.Defense = true
		return o, true
	case "attacker":
		o.Defense = false
	default:
		return SiegeOrder{}, false
	}
	if s.OwnsCastle {
		return SiegeOrder{}, false
	}
	ids := slices.Concat(o.Parties...)
	if !slices.Contains(ids, s.Leader) {
		return SiegeOrder{}, false
	}
	if b.Former[s.ID] && o.Strength == 0 {
		var members []SiegeMember
		o.Engineers = nil
		o.Reserve = nil
		for _, id := range ids {
			i := slices.IndexFunc(s.Members, func(m SiegeMember) bool { return m.ID == id })
			if i < 0 {
				continue
			}
			m := s.Members[i]
			members = append(members, m)
			if len(o.Engineers) < 2 && engineSkill(m.EngineSkill) {
				o.Engineers = append(o.Engineers, id)
			}
		}
		for _, ranged := range []bool{false, true} {
			for _, m := range members {
				if len(o.Reserve) < 2 && m.Ranged == ranged && m.ID != s.Leader && !slices.Contains(o.Engineers, m.ID) && !m.Tank && !m.Healer && !m.CanBuff {
					o.Reserve = append(o.Reserve, m.ID)
				}
			}
		}
	}
	return o.Refresh(s), true
}
