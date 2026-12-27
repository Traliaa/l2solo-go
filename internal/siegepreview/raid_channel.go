package siegepreview

import (
	"cmp"
	"maps"
	"math"
	"slices"
)

// ClanRaidExpedition keeps a single encounter and stable party boundaries.
const (
	raidPartySize  = 9
	raidMaxMembers = 40
)

type RaidChannel struct {
	Leader   int64
	Order    string
	Target   int64
	Revision int64
}

func (p *RaidPlan) Groups() [][]int64 {
	var groups [][]int64
	for group := range slices.Chunk(p.Members, raidPartySize) {
		groups = append(groups, slices.Clone(group))
	}
	return groups
}

// Command accepts the current leader only. Focus targets are signed combat IDs.
func (p *RaidPlan) Command(sender int64, order string, target int64) bool {
	if sender <= 0 || sender != p.Channel.Leader || len(p.Members) < raidPartySize || p.Members[0] != sender || p.Stage != "fight" {
		return false
	}
	switch order {
	case "focus":
		if target >= 0 {
			return false
		}
	case "auto", "withdraw":
		if target != 0 {
			return false
		}
	default:
		return false
	}
	p.Channel = RaidChannel{sender, order, target, p.Channel.Revision + 1}
	return true
}

func (e *encounter) reinforce(clan int64, id int, core []int64, r RaidReview) ([]int64, RaidReview) {
	return e.reinforceFor(clan, id, core, r, true)
}
func (e *encounter) reinforceFor(clan int64, id int, core []int64, r RaidReview, requirePass bool) ([]int64, RaidReview) {
	switch r.Reason {
	case "raid_damage_below_regeneration", "raid_fight_too_long", "raid_healing_mana":
	default:
		return core, r
	}
	level := e.regions.templates[int64(id)].NPCLevel
	top := level + 8
	if _, epic := e.regions.boss.hours[id]; epic {
		top = 78
	}
	var helpers []*combatant
	for _, c := range e.all {
		if c.clan != clan || !c.member.Bot || !c.present() || requirePass && !hasPass(c, id) || c.member.Level < min(top, level-5) || c.member.Level > top || c.Actor.Busy || c.Wyvern != nil || c.PetPlan != nil && c.PetPlan.Karma > 0 || slices.Contains(core, c.id) {
			continue
		}
		helpers = append(helpers, c)
	}
	damage := func(c *combatant) bool { return c.role() != "tank" && c.role() != "healer" && c.role() != "buffer" }
	strength := func(c *combatant) float64 { return max(c.Attack, c.MAtk) / float64(c.Cooldown) }
	slices.SortFunc(helpers, func(a, b *combatant) int {
		return cmp.Or(prefer(damage(a), damage(b)), cmp.Compare(strength(b), strength(a)), cmp.Compare(a.id, b.id))
	})
	n := min(len(helpers), raidMaxMembers-raidPartySize)
	if n == 0 {
		return core, r
	}
	buffer := func(c *combatant) bool { return c.role() == "buffer" && raidBuffs(c) != 0 }
	for start := 0; start < n; start += raidPartySize {
		end := min(start+raidPartySize, n)
		if end-start < 2 || slices.ContainsFunc(helpers[start:end], buffer) {
			continue
		}
		if j := slices.IndexFunc(helpers[end:], buffer); j >= 0 {
			helpers[end-1], helpers[end+j] = helpers[end+j], helpers[end-1]
		}
	}
	ids := slices.Clone(core)
	for _, c := range helpers[:n] {
		ids = append(ids, c.id)
	}
	return ids, e.review(ids, id)
}

// A zone is attached to the current spawn, including all of its minions.
// Never carry ownership across a respawn. Released damage cannot win later loot.
type RaidZone struct {
	Clan  int64
	Until int64
}

func (e *encounter) releaseZones() {
	for _, slot := range slices.Sorted(maps.Keys(e.world.Guards)) {
		g := e.world.Guards[slot]
		if g.Raid == nil || g.Raid.Zone.Clan == 0 || !g.Unit.Actor.Alive {
			continue
		}
		z := &g.Raid.Zone
		p := e.world.Raids[z.Clan]
		if p != nil && p.Boss == g.Raid.Boss && p.Stage == "fight" && e.inside(p, g.Unit.Actor.Position) {
			z.Until = e.at + 15000
			continue
		}
		if p != nil && p.Boss == g.Raid.Boss && (p.Stage == "awakening" || p.Stage == "passage") && p.Admitted {
			continue
		}
		if e.at >= z.Until {
			e.events = append(e.events, CombatEvent{"raid_release", z.Clan, -g.Post.Slot, 0})
			*z = RaidZone{}
			g.Raid.Damage = nil
			g.Raid.Engaged = false
			if p != nil && p.Boss == g.Raid.Boss && p.Stage == "fight" {
				p.Stage = "withdraw"
				p.Next = e.at + 15000
			}
		}
	}
}
func (e *encounter) inside(p *RaidPlan, center Point) bool {
	for _, id := range p.Members {
		if a := e.byID[id]; a != nil && a.present() && a.raid == p && distance(a.Actor.Position, center) <= 1800 {
			return true
		}
	}
	return false
}

func (e *encounter) zoneAccess(a, b *combatant) bool {
	if a.id < 0 {
		a, b = b, a
	}
	if a.id <= 0 || b.id >= 0 || e.regions == nil {
		return true
	}
	g := e.world.Guards[-b.id]
	if g == nil || g.Raid == nil {
		return true
	}
	leader := e.world.Guards[bossSlot(g.Raid.Boss)]
	if leader == nil || leader.Raid == nil || !leader.Unit.Actor.Alive {
		return false
	}
	if _, ok := highEpics[g.Raid.Boss]; ok && (a.raid == nil || !a.raid.Admitted) {
		return false
	}
	z := leader.Raid.Zone
	if z.Clan == 0 {
		return a.raid == nil || a.raid.Stage == "fight" && a.raid.Boss == g.Raid.Boss
	}
	return a.clan == z.Clan && a.raid != nil && a.raid.Stage == "fight" && a.raid.Boss == g.Raid.Boss
}

// The first assembled expedition enters. A simultaneous arrival is resolved by
// distance to the live boss, then clan ID (stable even after snapshot restore).
func (e *encounter) raidArrival(clan int64) float64 {
	p := e.world.Raids[clan]
	if p == nil || len(p.Members) < raidPartySize {
		return math.Inf(1)
	}
	boss := e.byID[-bossSlot(p.Boss)]
	if boss == nil {
		return math.Inf(1)
	}
	var far float64
	for _, id := range p.Members {
		if a := e.byID[id]; a != nil && a.present() {
			far = max(far, distance(a.Actor.Position, boss.Actor.Position))
		}
	}
	return far
}
