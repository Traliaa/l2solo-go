package siegepreview

import (
	"math"
	"strings"
)

const raidDelay = 5 * 60 * 60 * 1000

func bossSlot(id int) int64 { return 1<<42 + int64(id) }

type raidPack struct {
	BossID, MinionID, Min, Max int
	RespawnMS, RespawnJitterMS int64
	Coords, Offsets            []spawnPoint
	Ambient, Passive, Healer   bool
}
type bossData struct {
	sites  map[int][]Point
	packs  map[int][]raidPack
	skills map[int][]Skill
	hours  map[int][2]int
	lair   Point
	zone   *polygon
}

func (p spawnPoint) point() Point { return Point{X: p.LocX, Y: p.LocY, Z: p.LocZ} }

func (r *RegionIndex) loadRaids(read func(string, any) error, rows []npcTemplate) error {
	var grand struct {
		NPCs          []npcTemplate
		Minions       []raidPack
		Locations     map[int][]spawnPoint
		RespawnHours  map[int][2]int
		AmbientSpawns []struct {
			SelfID int
			Coords []spawnPoint
		}
		OrfenLair      spawnPoint
		OrfenZone      [][2]float64
		SkillRows      []npcRank
		SkillTemplates []npcSpell
	}
	if err := read("RaidBoss/c4_grand_bosses", &grand); err != nil {
		return err
	}
	var packs []raidPack
	if err := read("Npcs/Minions/c4_raid_bosses", &packs); err != nil {
		return err
	}
	b := bossData{sites: map[int][]Point{}, packs: map[int][]raidPack{}, skills: map[int][]Skill{}, hours: grand.RespawnHours, lair: grand.OrfenLair.point()}
	var vertices []spawnPoint
	for _, v := range grand.OrfenZone {
		vertices = append(vertices, spawnPoint{LocX: v[0], LocY: v[1]})
	}
	b.zone = territory(vertices)
	ids := map[int]bool{}
	for i := range packs {
		packs[i].RespawnMS = 300000
	}
	for _, g := range append(packs, grand.Minions...) {
		if g.Ambient {
			for _, s := range grand.AmbientSpawns {
				if s.SelfID == g.MinionID {
					g.Coords = append(g.Coords, s.Coords...)
				}
			}
		}
		b.packs[g.BossID] = append(b.packs[g.BossID], g)
		ids[g.MinionID] = true
	}
	for id, where := range grand.Locations {
		r.byID[id] = nil
		for _, p := range where {
			r.byID[id] = append(r.byID[id], site{id, bossSlot(id), p.point(), raidDelay})
		}
	}
	scale := func(v float64) float64 {
		if v <= 0 {
			return v
		}
		return max(1, math.Round(.75*v))
	}
	for _, row := range append(rows, grand.NPCs...) {
		id := int(row.SelfID)
		boss := row.Template.RaidBoss || row.Template.IsRaidBoss
		if !boss && !ids[id] {
			continue
		}
		row.Stats.PAtk = scale(row.Stats.PAtk)
		row.Stats.PDef = scale(row.Stats.PDef)
		row.Stats.MDef = scale(row.Stats.MDef)
		row.Vitals.MaxHP = scale(row.Vitals.MaxHP)
		u, ok := npcFighters([]npcTemplate{row})[int64(id)]
		if !ok {
			continue
		}
		u.LethalImmune = boss
		u.MAtk = scale(row.Stats.MAtk)
		u.MP = int64(row.Vitals.MaxMP)
		u.MaxMP = u.MP
		r.templates[int64(id)] = u
		r.profiles[id] = behavior{raid: boss}
		if boss {
			b.sites[id] = nil
			for _, x := range r.byID[id] {
				b.sites[id] = append(b.sites[id], x.pos)
			}
			if len(b.sites[id]) == 0 {
				delete(b.sites, id)
			}
		}
	}
	for _, source := range []string{"c4_raid_bosses", "c4_low_level_raid_bosses", "c4_raid_boss_minions"} {
		var ranks []npcRank
		var templates []npcSpell
		if err := read("Npcs/Skills/"+source, &ranks); err != nil {
			return err
		}
		if err := read("Npcs/Skills/"+source+"_templates", &templates); err != nil {
			return err
		}
		b.learn(ranks, templates)
	}
	b.learn(grand.SkillRows, grand.SkillTemplates)
	r.boss = b
	return nil
}

type npcRank struct{ NPCID, SkillID, Level int }
type npcSpell struct {
	SelfID   int
	Template struct {
		Name     string
		Passive  bool
		Distance float64
	}
	Time   struct{ HitTime, Reuse, Buff float64 }
	Levels []struct {
		Level int
		Power float64
		MP    float64
	}
}

func (b bossData) learn(rows []npcRank, templates []npcSpell) {
	book := map[[2]int]Skill{}
	for _, v := range templates {
		if v.Template.Passive {
			continue
		}
		for _, l := range v.Levels {
			s := Skill{ID: v.SelfID, Level: l.Level, Range: v.Template.Distance, Power: int64(l.Power), Cost: int64(l.MP), CastMS: int64(v.Time.HitTime), ReuseMS: int64(v.Time.Reuse), Duration: int64(v.Time.Buff)}
			switch {
			case strings.Contains(v.Template.Name, "Heal"):
				s.Kind = "heal"
			case s.ID == 4197:
				s.Kind = "control"
				s.Effect = "root"
			case s.ID == 4063 || s.ID == 4064:
				s.Kind = "control"
				s.Effect = "paralyze"
			case s.ID == 4017 || s.ID == 4067 || strings.HasPrefix(v.Template.Name, "BOSS ") && s.ID != 4176:
				s.Kind = "damage"
			default:
				continue
			}
			book[[2]int{s.ID, s.Level}] = s
		}
	}
	for _, row := range rows {
		if s, ok := book[[2]int{row.SkillID, row.Level}]; ok {
			b.skills[row.NPCID] = append(b.skills[row.NPCID], s)
		}
	}
}
func (b bossData) delay(id int, roll float64) int64 {
	h, ok := b.hours[id]
	if !ok {
		return raidDelay
	}
	return int64(h[0]-h[1]+int(min(.999999999, roll)*float64(2*h[1]+1))) * 3600000
}
