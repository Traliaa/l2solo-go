package siegepreview

// C4 IDs from the Lisvus revision pinned by L2Solo's grand boss generator.
// Keep this supplement separate from the three imported low-level epics.
type highEpic struct {
	site, gate  Point
	pass, level int
	wait        int64
	hours       [2]int
	jewel, slot int
	md, mp      float64
}

var highEpics = map[int]highEpic{
	12211: {Point{X: 185708, Y: 114298, Z: -8221}, Point{X: 154695, Y: 121097, Z: -3752}, 3865, 50, 1800000, [2]int{264, 72}, 6656, 1, 71, 31},
	12372: {Point{X: 115213, Y: 16623, Z: 10080}, Point{X: 112624, Y: 14032, Z: 10072}, 4295, 60, 30000, [2]int{168, 48}, 6658, 4, 48, 21},
	12374: {Point{X: 55275, Y: 218880, Z: -3217}, Point{X: 52423, Y: 219103, Z: -3209}, 0, 0, 0, [2]int{60, 20}, 6659, 1, 71, 31},
	12899: {Point{X: 213389, Y: -115026, Z: -1636}, Point{X: 183664, Y: -114944, Z: -3336}, 7267, 60, 1800000, [2]int{264, 72}, 6657, 3, 95, 42},
}

func highTemplates() []npcTemplate {
	var rows []npcTemplate
	for _, v := range []struct {
		id, level                                            int
		hp, mp, regen, attack, defense, magic, resist, speed float64
	}{
		{12211, 79, 13090000, 22197, 2380, 13308, 8064, 28099, 1641, 301},
		{12372, 75, 790857, 3347, 668.78, 6559, 6282, 4378, 4601, 194},
		{12374, 60, 858518, 1975, 799.68, 7273, 2951, 19762, 1197, 275},
		{12899, 85, 16660000, 22197, 2856, 14375, 7999, 36620, 1999, 486},
		{12373, 74, 444857, 3274, 0, 1564, 8326, 5772, 6100, 150},
		{12376, 58, 2888, 0, 0, 779, 383, 0, 383, 150},
		{12377, 59, 2970, 0, 0, 818, 395, 0, 395, 150},
		{12544, 60, 3054, 0, 0, 750, 405, 0, 405, 150},
		{12545, 57, 2806, 0, 0, 649, 373, 0, 373, 150},
	} {
		var n npcTemplate
		n.SelfID = int64(v.id)
		n.Template.Level = v.level
		n.Template.Kind = "Monster"
		if _, ok := highEpics[v.id]; ok {
			n.Template.Kind = "Boss"
			n.Template.IsRaidBoss = true
		}
		n.Vitals.MaxHP, n.Vitals.MaxMP, n.Vitals.RevHP = v.hp, v.mp, v.regen
		n.Stats.PAtk, n.Stats.PDef, n.Stats.MAtk, n.Stats.MDef = v.attack, v.defense, v.magic, v.resist
		n.Stats.AtkSpd, n.Stats.AtkRadius, n.Speed.Run = 333, 40, v.speed
		n.Base.Dex = 73
		rows = append(rows, n)
	}
	return rows
}

func (r *RegionIndex) addHighEpics(b *bossData) {
	for id, h := range highEpics {
		b.hours[id] = h.hours
		b.sites[id] = []Point{h.site}
		r.byID[id] = []site{{id, bossSlot(id), h.site, raidDelay}}
		u := r.templates[int64(id)]
		u.Resist = map[string]float64{"stun": .1, "sleep": .1, "root": .1, "paralyze": .1, "derangement": 0, "confusion": 0}
		if id == 12372 {
			u.Resist["stun"] = 0
		}
		r.templates[int64(id)] = u
		b.items[h.jewel] = raidGear{Kind: "Armor.Jewel", Rank: "s", Slot: h.slot, Stats: equipmentStats{MDef: h.md, MaxMP: h.mp}}
		b.loot[id] = []dropGroup{{100, []materialDrop{{h.jewel, 1, 1, 100}}}}
		for _, a := range highSpells[id] {
			b.skills[id] = append(b.skills[id], Skill{ID: a.ID, Level: 1, Kind: "raid_spell", Physical: !a.Magic, Power: a.Power, Effect: a.Effect, Range: a.Range, Radius: a.Radius, Aura: a.Area == "aura", CastMS: a.Cast, ReuseMS: 10000, Duration: a.Duration, BaseChance: a.Chance})
		}
	}
	b.packs[12372] = []raidPack{{MinionID: 12373, Min: 5, Max: 5}}
	for _, id := range []int{12376, 12377, 12544, 12545} {
		b.packs[12374] = append(b.packs[12374], raidPack{MinionID: id, Min: 1, Max: 1})
	}
}

const gameDayMS = 14400000

func hasPass(c *combatant, id int) bool {
	h := highEpics[id]
	return h.pass == 0 || c.member.Level >= h.level && c.Bag != nil && c.Bag.Items[h.pass] > 0
}

// Reserve the chamber only after the entire channel has arrived. Admission,
// item consumption and the awakening clock survive snapshots together.
func (e *encounter) highEntry(clan int64, p *RaidPlan, boss *combatant, h highEpic) bool {
	if p.Stage == "passage" {
		return e.forgePassage(clan, p, boss, h)
	}
	if p.Stage == "withdraw" || p.Admitted && p.Stage != "awakening" {
		return false
	}
	if !p.Admitted {
		if p.Calendar != nil {
			s := p.Calendar
			if s.SearchUntil == 0 {
				s.SearchUntil = max(s.SpawnAt, e.at) + 15*60000
				if _, ok := e.geo.(QuestNavigator); ok && h.pass != 0 {
					s.SearchUntil += 45 * 60000
				}
			}
			if e.at >= s.SearchUntil {
				p.Stage = "failed"
				p.Review.Reason = "epic_search_timeout"
				return true
			}
		}
		if !e.supply(p) {
			return true
		}
		ready := boss != nil && boss.present()
		p.Stage = "approach"
		for _, id := range p.Members {
			c := e.byID[id]
			if c == nil || c.raid != p || !c.present() || c.disabled() || c.Actor.Busy || e.used[id] {
				ready = false
				continue
			}
			e.used[id] = true
			if !hasPass(c, p.Boss) {
				p.Review.Reason = "raid_access_item"
				ready = false
			}
			if !e.questNear(c, h.gate, 200) {
				ready = false
				if !e.questTravel(c, h.gate, 0, 160, "epic_gate") {
					p.Review.Reason = "epic_gate_path"
				}
			}
		}
		if !ready || p.Boss == 12374 && e.at%gameDayMS >= 300000 {
			return true
		}
		z := &e.world.Guards[-boss.id].Raid.Zone
		if z.Clan != 0 && z.Clan != clan {
			p.Stage = "waiting"
			return true
		}
		landing := boss.Actor.Position
		_, regional := e.geo.(QuestNavigator)
		if regional {
			switch p.Boss {
			case 12372:
				landing = Point{X: 113100, Y: 14500, Z: 10077}
			case 12211:
				landing = Point{X: 179700, Y: 113800, Z: -7709}
			case 12899:
				landing = Point{X: 183813, Y: -115157, Z: -3303}
			}
		}
		pos, ok := e.regionalFloor(landing)
		if !ok {
			return true
		}
		for _, id := range p.Members {
			c := e.byID[id]
			if h.pass != 0 {
				c.Bag.Items[h.pass]--
			}
			e.relocate(c, pos, "epic_entry", int64(h.pass))
		}
		p.Admitted = true
		p.Stage = "awakening"
		p.Next = e.at + h.wait
		*z = RaidZone{Clan: clan, Until: p.Next + 15000}
		if p.Calendar != nil {
			p.Calendar.SeenAt = e.at
		}
		if regional && p.Boss == 12899 {
			p.Stage = "passage"
			p.PassageUntil = e.at + 30*60000
			p.Next = 0
			z.Until = p.PassageUntil
			return true
		}
	}
	if boss == nil || !boss.present() {
		return true
	}
	if p.Boss == 12372 && !p.Gift && e.at >= p.Next-8000 {
		p.Gift = true
		if c := e.byID[p.Members[0]]; c != nil && c.present() {
			e.log("epic_wake_attack", boss, c, 4136)
			e.damage(blow{boss, c, int64(e.rawDamage(boss, c, Skill{ID: 4136, Physical: true, Power: 1000000}, Charge{}))}, "baium_gift")
		}
	}
	if e.at < p.Next {
		for _, id := range p.Members {
			e.used[id] = true
		}
		return true
	}
	if _, ok := e.geo.(QuestNavigator); ok && p.Boss == 12211 {
		// Antharas leaves the spawn ledge. The NSWE slope is one-way.
		muster := Point{X: 180600, Y: 114200, Z: -7704}
		if distance(boss.Actor.Position, muster) > 160 {
			e.questWalk(boss, muster, 96, "antharas_emerge")
			for _, id := range p.Members {
				e.used[id] = true
			}
			return true
		}
	}
	p.Stage = "gather"
	e.world.Guards[-boss.id].Raid.Zone.Until = e.at + 600000
	p.Next = 0
	e.log("epic_awake", boss, boss, int64(p.Boss))
	return false
}
