package siegepreview

import (
	"fmt"
	"math"
)

// Separate from Book so generic spell selection never casts a pet skill on a party member.
type companionCatalog struct {
	gear   map[int]petGear
	calls  map[[2]int]call
	pets   map[[2]int]companionStats
	tricks map[[2]int]Skill
}
type call struct {
	Actions            []Skill
	Chance             float64
	Spell              Skill
	Stats              companionStats
	Life, Idle, Active int64
}
type companionStats struct {
	Exp                                               int64
	MDef, Critical                                    float64
	NPCID, Level                                      int
	MaxHP, MaxMP, MaxFeed, FeedNormal, FeedBattle     int64
	MAtk, PAtk, PDef, Run, AtkSpd, CastSpd, AtkRadius float64
}
type companionRow struct {
	SelfID   int
	Template struct{ Distance float64 }
	Time     struct{ HitTime, Reuse, Buff int64 }
	Summon   struct {
		TotalLifeTime, TimeLostIdle, TimeLostActive, ActivationTime int64
		IsCubic                                                     bool
		ActivationChance                                            float64
	}
	Levels []struct {
		Level, NPCID  int
		MP, Reuse, HP int64
		Distance      float64
		Power         float64
	}
}

func (a *Academy) loadCompanions(read func(string, any) error) error {
	var npcs []struct {
		SelfID int
		Stats  companionStats
		Speed  struct{ Run float64 }
		Vitals struct{ MaxHP, MaxMP float64 }
	}
	var gear struct{ Gear map[int]petGear }
	var pets struct{ Rows []companionStats }
	var skills []companionRow
	var phantom struct {
		Rows      []struct{ NPCID, SkillID, Level int }
		Templates []companionRow
	}
	var tricks struct{ Skills []companionRow }
	for _, src := range []struct {
		path string
		dst  any
	}{
		{"Pets/c4-gear.json", &gear}, {"Npcs/Skills/c4_phantom_summons.json", &phantom}, {"Npcs/npcs.json", &npcs}, {"Pets/c4-stats.json", &pets}, {"Skills/Active/active.json", &skills}, {"Pets/c4-skills.json", &tricks},
	} {
		if err := read(src.path, src.dst); err != nil {
			return err
		}
	}
	stats := map[int]companionStats{}
	for _, n := range npcs {
		v := n.Stats
		v.Run = n.Speed.Run
		v.MaxHP = int64(n.Vitals.MaxHP)
		v.MaxMP = int64(n.Vitals.MaxMP)
		stats[n.SelfID] = v
	}
	a.companionCatalog = companionCatalog{gear.Gear, map[[2]int]call{}, map[[2]int]companionStats{}, map[[2]int]Skill{}}
	for _, v := range pets.Rows {
		a.pets[[2]int{v.NPCID, v.Level}] = v
	}
	actions := actionBook(phantom.Templates)
	byNPC := map[int][]Skill{}
	for _, r := range phantom.Rows {
		if s, ok := actions[[2]int{r.SkillID, r.Level}]; ok {
			byNPC[r.NPCID] = append(byNPC[r.NPCID], s)
		}
	}
	for _, r := range append(skills, tricks.Skills...) {
		switch r.SelfID {
		case 10, 22, 33, 67, 278, 1279, 1280, 1281, 1328, 1329, 1330, 1129, 1154, 1334, 1111, 1128, 1225, 1226, 1227, 1228, 1276, 1277, 1278, 1331, 1332, 1333, 1127, 4717, 4718:
		default:
			continue
		}
		for _, l := range r.Levels {
			k := [2]int{r.SelfID, l.Level}
			s := Skill{ID: r.SelfID, Level: l.Level, Power: int64(math.Round(l.Power)), Cost: l.MP, CastMS: r.Time.HitTime, ReuseMS: r.Time.Reuse, Range: r.Template.Distance, Kind: "pet_heal"}
			if l.Reuse > 0 {
				s.ReuseMS = l.Reuse
			}
			if s.ID == 4717 || s.ID == 4718 {
				a.tricks[k] = s
				continue
			}
			if s.ID == 1127 {
				a.calls[k] = call{Spell: s}
				continue
			}
			if r.Summon.IsCubic && l.NPCID >= 1 && l.NPCID <= 8 && r.Summon.TotalLifeTime > 0 {
				s.Kind = "cubic"
				s.Aura = s.ID >= 1328 && s.ID <= 1330
				a.calls[k] = call{Spell: s, Stats: companionStats{NPCID: l.NPCID}, Life: r.Summon.TotalLifeTime, Active: max(1, r.Summon.ActivationTime) * 1000, Chance: r.Summon.ActivationChance}
				continue
			}
			if l.NPCID <= 10 || r.Summon.TotalLifeTime <= 0 {
				continue
			}
			s.Kind = "servitor"
			if s.ID == 1129 || s.ID == 1154 || s.ID == 1334 {
				s.Kind = "corpse"
			}
			// ColdSummonProfile uses the nearest defined rank, then a family fallback.
			v := stats[l.NPCID]
			if v.MaxHP <= 0 {
				best := math.Inf(1)
				for _, other := range r.Levels {
					d := math.Abs(float64(other.Level - l.Level))
					if x := stats[other.NPCID]; x.MaxHP > 0 && d < best {
						v = x
						best = d
					}
				}
			}
			if v.MaxHP <= 0 && (s.ID == 1278 || s.Kind == "corpse") {
				for _, id := range []int{12070, 12366, 12071, 12367} {
					if stats[id].MaxHP > 0 {
						v = stats[id]
						break
					}
				}
			}
			v.NPCID = l.NPCID
			idle := r.Summon.TimeLostIdle
			if idle <= 0 {
				idle = 1000
			}
			active := r.Summon.TimeLostActive
			if active <= 0 {
				active = idle
			}
			a.calls[k] = call{Spell: s, Stats: v, Life: r.Summon.TotalLifeTime, Idle: idle, Active: active, Actions: servitorActions(s.ID, byNPC[l.NPCID], actions)}
		}
	}
	return nil
}

// Pet restores an owned pet at full vitals for a new scenario. Reloads use the saved Companion.
func (a *Academy) Pet(npc, level int, pos Point, at int64) (*Companion, error) {
	v, ok := a.pets[[2]int{npc, level}]
	if !ok || npc == 12621 || level < 1 || level > 80 || v.MaxFeed <= 0 {
		return nil, fmt.Errorf("unknown pet %d level %d", npc, level)
	}
	p := &Companion{Progress: &PetProgress{Exp: v.Exp}, Stats: v, Position: pos, HP: v.MaxHP, MP: v.MaxMP, Feed: v.MaxFeed, Next: at + 10000}
	if npc >= 12780 && npc <= 12782 {
		rank := max(1, level/10+max(0, (level-65)/10))
		for i := range p.Tricks {
			p.Tricks[i] = a.tricks[[2]int{4717 + i, rank}]
		}
		p.CheckHeal = at + 1000
	}
	return p, nil
}
