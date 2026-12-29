package siegepreview

import (
	"errors"
	"math"
	"slices"

	p "l2solo/internal/bots/population"
)

type Terrain interface {
	Bind(CastleMap, *p.SiegeBattle) Surface
}
type Surface interface {
	p.SiegeTerrain
	Sight(Point, Point, int64) bool
	Damage(attack, power, defence float64) int64
}

type Fighter struct {
	NextScan     int64           `json:",omitempty"`
	Bag          *RaidBag        `json:",omitempty"`
	PetPlan      *PetPlan        `json:",omitempty"`
	Wyvern       *Wyvern         `json:",omitempty"`
	CrystalsB    int             `json:",omitempty"`
	PetScrolls   int             `json:",omitempty"`
	MountFood    map[int]int     `json:",omitempty"`
	RewardXP     float64         `json:",omitempty"`
	RewardSP     float64         `json:",omitempty"`
	PetHits      map[int64]int64 `json:",omitempty"`
	CursedBones  int             `json:",omitempty"`
	NPCType      string          `json:",omitempty"`
	CorpseMS     int64           `json:",omitempty"`
	Consumed     bool            `json:",omitempty"`
	Remembered   int64           `json:",omitempty"`
	RememberedAt int64           `json:",omitempty"`
	Cubics       []Cubic         `json:",omitempty"`
	Companion    *Companion      `json:",omitempty"`
	Calls        []call          `json:",omitempty"`
	PainRank     int             `json:",omitempty"`
	LethalImmune bool
	Temperament  *Temperament
	Escape       Escape
	Footwork
	Combo                           Combo
	MEN, PoleBonus                  int
	NPCDex                          int
	Physical                        *Physical
	Heading, NPCAccuracy, NPCSpread float64
	Oriented                        bool
	Magic
	Vitals
	Actor                                           p.AssaultActor
	Attack, Reach, Speed, EngineAttack, EngineReach float64
	Cooldown, ReadyAt                               int64
	SummonCost, SummonStock                         int
}
type Squad struct {
	RaidStore    *RaidStore `json:",omitempty"`
	Clan         p.SiegeClan
	Units        map[int64]*Fighter
	Progress     p.AssaultProgress
	Camp         Point
	CampApproved bool
	CampHP       int64
	CampSupplies int
	LastTick     int64
}
type World struct {
	EpicEntrances             map[int][]Point     `json:",omitempty"`
	RaidOffers                []RaidOffer         `json:",omitempty"`
	Unclaimed                 []RaidDrop          `json:",omitempty"`
	Raids                     map[int64]*RaidPlan `json:",omitempty"`
	WildlifeSeed              uint32              `json:",omitempty"`
	Sleeping                  map[int64]*Guard    `json:",omitempty"`
	PetStops                  map[int]Point
	Night                     bool
	SpellSeed                 uint32
	Guards                    map[int64]*Guard
	Combined                  bool
	Layout                    CastleMap
	Battle                    p.SiegeBattle
	Squads                    map[int64]*Squad
	At, SealDuration          int64
	TowerDefence, FlagDefence float64
}
type Report struct {
	AI                AIStats
	Navigation        NavigationStats
	Combat            []CombatEvent
	Phase             string
	Applied, Deferred []p.AssaultCommand
	Effects           []p.SiegeEffects
}

func distance(a, b Point) float64 { return math.Hypot(math.Hypot(a.X-b.X, a.Y-b.Y), a.Z-b.Z) }
func advance(g Surface, from, to Point, budget float64) (Point, bool) {
	if budget <= 0 {
		return from, false
	}
	if !g.Straight(from, to) {
		next, ok := g.Next(from, to, 54000)
		if !ok {
			return from, false
		}
		to = next
	}
	d := distance(from, to)
	if d == 0 {
		return from, false
	}
	// A projected 3D step can land on another floor or exceed the movement
	// budget on stairs. Shorten it and recheck the actual terrain segment.
	for step := min(d, budget); step >= 1; step -= 8 {
		k := step / d
		dest := Point{X: from.X + k*(to.X-from.X), Y: from.Y + k*(to.Y-from.Y), Z: from.Z + k*(to.Z-from.Z)}
		q, ok := g.Floor(from, dest)
		if ok && q != from && distance(from, q) <= budget+1 {
			return q, true
		}
	}
	return from, false
}
func (w *World) Step(id, at int64, terrain Terrain) (Report, error) {
	var report Report
	b := &w.Battle
	if terrain == nil || w.Layout.ID != b.Castle || at < b.Start || at < w.At || b.Finished {
		return report, ErrConflict
	}
	if b.Expire(at) {
		w.At = at
		report.Phase = "finished"
		return report, nil
	}
	// Zero advances every admitted clan and NPC in one database version.
	if id == 0 {
		return w.round(at, terrain)
	}
	if w.Combined {
		return report, errors.New("combined siege requires a world tick")
	}
	return w.assault(id, at, terrain, nil)
}
func (w *World) assault(id, at int64, terrain Terrain, used map[int64]bool) (Report, error) {
	var report Report
	b := &w.Battle
	s := w.Squads[id]
	if s == nil || s.Clan.ID != id || at <= s.LastTick {
		return report, ErrConflict
	}
	order, ok := b.OrderFor(s.Clan, at)
	if !ok || order.Defense {
		return report, errors.New("no active assault order")
	}
	geo := terrain.Bind(w.Layout, b)
	elapsed := min(int64(1000), at-max(b.Start, s.LastTick))
	w.At = at
	s.LastTick = at
	if cast, exists := b.PendingSeals[id]; exists {
		u := s.Units[cast.Leader]
		var pos Point
		if u != nil {
			pos = u.Actor.Position
		}
		visible := false
		for _, alt := range b.Artifacts {
			if alt.ID == cast.Artifact {
				visible = geo.Visible(pos, alt.Position)
			}
		}
		active := u != nil && u.Actor.Alive && u.Actor.OnField && u.Actor.CastingSeal == cast.Artifact && visible
		if !active || at >= cast.Due {
			effect := b.CompleteSeal(cast, s.Clan, pos, visible, active, at)
			if u != nil {
				u.Actor.CastingSeal = 0
			}
			if effect.Accepted {
				report.Phase = "sealed"
				report.Effects = append(report.Effects, effect)
				if effect.Owner > 0 {
					w.takeover(effect.Owner)
					report.Phase = "captured"
				}
				return report, nil
			}
		}
	}
	frame := p.AssaultFrame{At: at, Camp: s.Camp, CanPlace: s.CampApproved && s.CampSupplies >= 300 && s.CampHP > 0, Actors: make(map[int64]p.AssaultActor, len(s.Units)), Terrain: geo}
	for actor, u := range s.Units {
		a := u.Actor
		a.Inside = w.Layout.Inside(a.Position)
		if used[actor] || u.ReadyAt > at || u.Wyvern != nil {
			a.Busy = true
		}
		if u.Companion != nil || u.SummonCost <= 0 || u.SummonStock < u.SummonCost {
			a.ReadySummon = 0
		}
		frame.Actors[actor] = a
	}
	plan := s.Progress.Plan(b, order, s.Clan, frame)
	report.Phase = plan.Phase
	if plan.Dismiss {
		dismiss(s)
	}
	if plan.Phase == "withdraw" {
		delete(b.Orders, id)
		delete(b.Registrations, id)
		delete(b.Flags, id)
		delete(b.Former, id)
		delete(b.PendingSeals, id)
		b.Revision++
		return report, nil
	}
	acted := map[int64]bool{}
	for _, c := range plan.Commands {
		if c.Action == "wait" || acted[c.Actor] || used[c.Actor] {
			continue
		}
		acted[c.Actor] = true
		if w.apply(s, c, geo, at, elapsed, &report) {
			report.Applied = append(report.Applied, c)
		} else {
			report.Deferred = append(report.Deferred, c)
		}
	}
	return report, nil
}

func dismiss(s *Squad) {
	for _, u := range s.Units {
		u.Actor.GolemSkill = 0
		u.Actor.Summoning = 0
	}
}
func (w *World) takeover(owner int64) {
	clear(w.Guards)
	for id, s := range w.Squads {
		s.Clan.OwnsCastle = id == owner
		dismiss(s)
		for _, u := range s.Units {
			u.Casting = nil
			u.Raising = 0
			u.RaiseDue = 0
			u.Focus = 0
			u.Aggressor = 0
			u.Actor.BeingRaised = false
			u.Actor.CastingSeal = 0
			u.Actor.Last = nil
			u.Actor.RetryAt = 0
			if id != owner && w.Layout.Inside(u.Actor.Position) {
				u.Actor.OnField = false
				if flag := w.Battle.Flags[id]; flag.HP > 0 {
					u.Actor.Position = flag.Position
					u.Actor.OnField = true
				}
			}
		}
	}
}

func (w *World) apply(s *Squad, c p.AssaultCommand, g Surface, at, elapsed int64, report *Report) bool {
	b := &w.Battle
	u := s.Units[c.Actor]
	if u == nil || u.Wyvern != nil || !u.Actor.Alive || !u.Actor.OnField || u.Actor.Busy || at < u.ReadyAt || u.Actor.CastingSeal != 0 {
		return false
	}
	a := &u.Actor
	if !g.Straight(a.Position, a.Position) {
		return false
	}

	switch c.Action {
	case "move", "march_golem", "cover", "guard":
		from := &a.Position
		if c.Action == "march_golem" {
			if a.GolemSkill == 0 {
				return false
			}
			from = &a.Golem
		}
		if c.Action == "cover" || c.Action == "guard" {
			if distance(*from, c.To) < 90 {
				return true
			}
		}
		speed := u.Speed
		if c.Action != "march_golem" && u.riding() {
			for _, m := range s.Clan.Members {
				if m.ID == c.Actor {
					_, speed = u.rideStats(m.Level)
					break
				}
			}
		}
		q, ok := advance(g, *from, c.To, speed*float64(elapsed)/1000)
		if c.Action != "march_golem" && u.rooted() || !ok || !w.Layout.onField(q) || w.Layout.Inside(q) && !w.Layout.Inside(*from) && !w.breached() {
			return false
		}
		*from = q
		if u.riding() {
			u.Companion.Position = u.Actor.Position
		}
		if c.Action == "move" {
			a.Last = &c.To
			a.RetryAt = c.RetryAt
		}
		return true
	case "headquarters":
		if !s.CampApproved || s.CampSupplies < 300 || w.Layout.Inside(a.Position) || distance(a.Position, s.Camp) > 38 {
			return false
		}
		flag := p.SiegeStructure{HP: s.CampHP, MaxHP: s.CampHP, Position: a.Position}
		if !b.PlaceCamp(b.Stamp(), s.Clan, c.Actor, flag, true, at) {
			return false
		}
		s.CampSupplies -= 300
		return true
	case "summon":
		if u.Companion != nil || a.GolemSkill != 0 || a.ReadySummon != c.Skill || !slices.Contains([]int{13, 299}, c.Skill) || u.SummonCost <= 0 || u.SummonStock < u.SummonCost {
			return false
		}
		if !slices.ContainsFunc(s.Clan.Members, func(m p.SiegeMember) bool { return m.ID == c.Actor && m.EngineSkill == c.Skill }) {
			return false
		}
		u.SummonStock -= u.SummonCost
		a.GolemSkill = c.Skill
		a.Golem = a.Position
		return true
	case "seal":
		for _, alt := range b.Artifacts {
			if alt.ID == c.Target {
				_, ok := b.BeginSeal(s.Clan, c.Actor, c.Target, a.Position, g.Visible(a.Position, alt.Position), at, w.SealDuration)
				if ok {
					a.CastingSeal = c.Target
				}
				return ok
			}
		}
	case "hit_door", "golem_hit", "hit_tower", "attack_flag":
		return w.strike(s, u, c, g, at, report)
	}
	return false
}

func (w *World) breached() bool {
	for _, d := range w.Battle.Doors {
		if d.Open && !d.Interior && (d.Group == "outer" || d.Group == "wall") {
			return true
		}
	}
	return false
}
func (w *World) strike(s *Squad, u *Fighter, c p.AssaultCommand, g Surface, at int64, report *Report) bool {
	b := &w.Battle
	origin, attack, reach := u.Actor.Position, u.Attack, u.Reach
	kind := "door"
	doorID := c.Target
	target, ok := b.Doors[c.Target]
	var defence float64
	switch c.Action {
	case "hit_tower":
		kind = "tower"
		doorID = 0
		target, ok = b.Towers[c.Target]
		defence = w.TowerDefence
	case "attack_flag":
		kind = "flag"
		doorID = 0
		target, ok = b.Flags[c.Target]
		defence = w.FlagDefence
	default:
		for _, gate := range w.Layout.Gates {
			if gate.ID == c.Target {
				defence = gate.Defence
			}
		}
		if c.Action == "golem_hit" {
			valid := u.Actor.GolemSkill == 13 && c.Skill == 1000 || u.Actor.GolemSkill == 299 && c.Skill == 41
			if !valid {
				return false
			}
			origin, attack, reach = u.Actor.Golem, u.EngineAttack, u.EngineReach
		} else if c.Skill != 0 {
			return false
		}
	}
	if !ok || u.Cooldown <= 0 || attack <= 0 || defence <= 0 || reach <= 0 || distance(origin, target.Position) > reach || !g.Sight(origin, target.Position, doorID) {
		return false
	}
	damage := g.Damage(attack, 0, defence)
	effect := b.Hit(p.SiegeImpact{SiegeStamp: b.Stamp(), Clan: s.Clan.ID, Kind: kind, Target: c.Target, Damage: damage}, at)
	if !effect.Accepted {
		return false
	}
	u.ReadyAt = at + u.Cooldown
	if effect.DismissSummons {
		for _, sq := range w.Squads {
			dismiss(sq)
		}
	}
	report.Effects = append(report.Effects, effect)
	return true
}
