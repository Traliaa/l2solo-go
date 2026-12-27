package siegepreview

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"slices"

	p "l2solo/internal/bots/population"
)

type GuardPost struct {
	Slot, Template int64
	Spawn          Point
	RespawnMS      int64
}
type Guard struct {
	Raid            *RaidUnit `json:",omitempty"`
	Roam            *Roaming  `json:",omitempty"`
	Wild            bool      `json:",omitempty"`
	Post            GuardPost
	Tower, ReturnAt int64
	Unit            Fighter
}

// HireGuards uses the world's admission of a paid garrison. An unowned
// castle needs no contract. Never debit the treasury in the bot planner.
func (w *World) HireGuards(r io.Reader, paid bool) error {
	if w.Battle.Finished || w.Battle.Takeover != 0 || w.Battle.Owner != 0 && !paid || len(w.Guards) > 0 {
		return errors.New("garrison unavailable")
	}
	var rows []npcTemplate
	if err := json.NewDecoder(r).Decode(&rows); err != nil {
		return err
	}
	templates := npcFighters(rows)
	guards := map[int64]*Guard{}
	for _, post := range w.Layout.Posts {
		u, ok := templates[post.Template]
		if !ok || guards[post.Slot] != nil {
			return errors.New("missing guard template or duplicate slot")
		}
		u.Actor = p.AssaultActor{Position: post.Spawn, Alive: true, OnField: true}
		var nearest int64
		best := math.Inf(1)
		for id, t := range w.Battle.Towers {
			d := distance(post.Spawn, t.Position)
			if d < best || d == best && id < nearest {
				nearest = id
				best = d
			}
		}
		if nearest == 0 {
			return errors.New("guard without life tower")
		}
		guards[post.Slot] = &Guard{Post: post, Tower: nearest, Unit: u}
	}
	w.Guards = guards
	w.Combined = true
	return nil
}

func (w *World) recoverGuards(at int64) {
	for _, g := range w.Guards {
		if g.Wild || g.Unit.Actor.Alive || g.ReturnAt == 0 || g.ReturnAt > at || w.Battle.Towers[g.Tower].HP == 0 {
			continue
		}
		g.Unit.Consumed = false
		g.Unit.Oriented = false
		g.Unit.Magic = Magic{MDef: g.Unit.MDef, NPCLevel: g.Unit.NPCLevel}
		g.Unit.Actor = p.AssaultActor{Position: g.Post.Spawn, Alive: true, OnField: true}
		g.Unit.Vitals = Vitals{MaxHP: g.Unit.MaxHP, HP: g.Unit.MaxHP, Defence: g.Unit.Defence}
		g.Unit.ReadyAt = at
		g.ReturnAt = 0
	}
}

// The post type follows BotDefense.defensePost. Resolve it to the
// corresponding point on the active route instead of crossing closed gates.
func (w *World) post(c *combatant) Point {
	b := &w.Battle
	if len(b.Approaches) == 0 {
		return c.Actor.Position
	}
	r := b.Approaches[0]
	for _, a := range b.Approaches {
		if b.Doors[a.Door].Open {
			r = a
			break
		}
	}
	f := p.SiegeField{OuterOpen: w.breached()}
	inner := r.Inside
	var crystal Point
	for _, step := range r.Steps {
		if step.Phase == "inner" {
			inner = step.Anchor
			f.InnerGate = true
		}
	}
	for _, id := range r.Towers {
		if t := b.Towers[id]; t.HP > 0 {
			crystal = t.Position
			f.LiveTower = true
			break
		}
	}
	for _, a := range b.Artifacts {
		f.Halls = append(f.Halls, a.ID)
		if b.Seals[a.ID] == 0 {
			f.Unsealed = append(f.Unsealed, a.ID)
		}
		exposed := slices.ContainsFunc(a.RequiredDoors, func(id int64) bool { return b.Doors[id].Open })
		if len(a.RequiredDoors) == 0 {
			for _, d := range b.Doors {
				if d.Group == "inner" && d.Open && !d.Interior {
					exposed = true
				}
			}
		}
		if exposed {
			f.Exposed = append(f.Exposed, a.ID)
		}
	}
	post := f.DefensePost(c.group, c.groups, c.member.Ranged)
	switch post.Kind {
	case "inner_gate":
		return inner
	case "crystal":
		return crystal
	case "artifact":
		for _, step := range r.Steps {
			if step.Artifact == post.Artifact && step.Phase == "seal_hall" {
				return step.Anchor
			}
		}
		for _, a := range b.Artifacts {
			if a.ID == post.Artifact {
				return a.Position
			}
		}
	}
	return r.Inside
}

type npcTemplate struct {
	Template struct {
		Level             int
		Kind              string
		IsRaidBoss        bool
		Hostile, RaidBoss bool
		Title             string
	}
	Rewards struct{ Exp, SP float64 }
	Base    struct{ Dex float64 }
	SelfID  int64
	Stats   struct{ PAtk, MAtk, PDef, MDef, AtkRadius, AtkSpd, Accur, PAtkRnd float64 }
	Vitals  struct {
		MaxHP, MaxMP, RevHP float64
		CorpseTime          int64
	}
	Speed struct{ Walk, Run float64 }
	Clan  struct {
		ClanName   string
		HelpRadius float64
	}
}

func npcFighters(rows []npcTemplate) map[int64]Fighter {
	templates := map[int64]Fighter{}
	for _, row := range rows {
		st := row.Stats
		if st.AtkSpd <= 0 || st.PAtk <= 0 || st.PDef <= 0 || st.AtkRadius <= 0 || row.Vitals.MaxHP <= 0 {
			continue
		}
		hp := int64(math.Ceil(row.Vitals.MaxHP))
		templates[row.SelfID] = Fighter{
			RewardXP: row.Rewards.Exp, RewardSP: row.Rewards.SP, NPCType: row.Template.Kind, CorpseMS: row.Vitals.CorpseTime,
			LethalImmune: row.Template.IsRaidBoss || row.Template.Kind == "Boss" || row.Template.Kind == "Door" || row.Template.Kind == "SiegeFlag",
			NPCDex:       int(row.Base.Dex), NPCAccuracy: st.Accur, NPCSpread: st.PAtkRnd,
			Magic:  Magic{MDef: st.MDef, NPCLevel: row.Template.Level},
			Vitals: Vitals{HP: hp, MaxHP: hp, Defence: st.PDef},
			Attack: st.PAtk, Reach: st.AtkRadius, Speed: row.Speed.Run, Cooldown: max(1, int64(500000/st.AtkSpd)),
		}
	}
	return templates
}
