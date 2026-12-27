package siegepreview

// Selected encounter abilities, with the preview's shared cast and effect engine.
var highSpells = map[int][]raidRule{
	12211: {
		{ID: 4106, Kind: "damageEffect", Power: 11000, Area: "aura", Radius: 1100, Cast: 6000, Effect: "stun", Chance: 80, Duration: 9000},
		{ID: 4108, Kind: "effect", Magic: true, Area: "area", Range: 600, Radius: 400, Cast: 2300, Effect: "fear", Chance: 80, Duration: 30000},
		{ID: 4111, Kind: "effect", Magic: true, Area: "area", Range: 1000, Radius: 700, Cast: 3200, Effect: "paralyze", Chance: 10, Duration: 120000},
		{ID: 4112, Kind: "damage", Power: 22000, Area: "aura", Radius: 100, Cast: 2200},
	},
	12372: {
		{ID: 4128, Kind: "damage", Power: 14000, Area: "aura", Radius: 600, Cast: 2300},
		{ID: 4129, Kind: "damage", Power: 4000, Area: "aura", Radius: 250, Cast: 1500},
		{ID: 4130, Kind: "damage", Magic: true, Power: 367, Area: "area", Range: 900, Radius: 300, Cast: 6000},
		{ID: 4131, Kind: "effect", Magic: true, Area: "area", Range: 900, Radius: 150, Cast: 3600, Effect: "paralyze", Chance: 80, Duration: 30000},
	},
	12374: {
		{ID: 4218, Kind: "damage", Power: 100, Magic: true, Area: "aura", Radius: 600, Cast: 2000},
		{ID: 4219, Kind: "effect", Magic: true, Range: 800, Cast: 2000, Effect: "root", Chance: 95, Duration: 30000},
		{ID: 4220, Kind: "damage", Power: 7224, Range: 80, Cast: 2100},
	},
	12899: {
		{ID: 4681, Kind: "damage", Power: 23397, Area: "aura", Radius: 250, Cast: 1000},
		{ID: 4683, Kind: "damageEffect", Power: 499, Magic: true, Area: "aura", Radius: 1200, Cast: 3000, Effect: "burn", Chance: 100, Duration: 9000, Period: 3000, Tick: 216},
		{ID: 4685, Kind: "damage", Power: 37224, Area: "aura", Radius: 1000, Cast: 3000},
		{ID: 4688, Kind: "damageEffect", Power: 21423, Area: "aura", Radius: 250, Cast: 3000, Effect: "stun", Chance: 80, Duration: 9000},
		{ID: 4689, Kind: "effect", Magic: true, Area: "area", Range: 1000, Radius: 1000, Cast: 3000, Effect: "fear", Chance: 80, Duration: 30000},
		{ID: 4690, Kind: "damage", Power: 834, Magic: true, Area: "aura", Radius: 300, Cast: 8000},
	},
}

func (e *encounter) highPulse(c *combatant, g *Guard) {
	r := g.Raid
	if !r.Engaged || r.Zone.Clan == 0 {
		return
	}
	if r.PulseAt <= e.at {
		heal := int64(e.regions.boss.regen[r.Boss] * 3)
		if r.Boss == 12374 && (e.world.Night || e.at%gameDayMS < gameDayMS/4) {
			heal *= 2
		}
		if r.Boss == 12899 {
			heal *= 1 + (c.MaxHP-c.HP)*4/c.MaxHP
		}
		c.HP = min(c.MaxHP, c.HP+heal)
		r.PulseAt = e.at + 3000
	}
	if r.Boss != 12374 || r.WarpAt > e.at || c.disabled() || c.Casting != nil {
		return
	}
	r.WarpAt = e.at + 30000
	if p := e.world.Raids[r.Zone.Clan]; p != nil && p.Stage == "fight" {
		for _, id := range p.Members {
			a := e.byID[id]
			if a != nil && a.present() && distance(c.Actor.Position, a.Actor.Position) > 600 && distance(g.Post.Spawn, a.Actor.Position) < 1800 {
				if pos, ok := e.regionalFloor(a.Actor.Position); ok {
					e.relocate(c, pos, "zaken_warp", 4222)
					return
				}
			}
		}
	}
}
