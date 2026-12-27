package siegepreview

// Solo routes for the three C4 quest rewards. One step is an interaction,
// a hunt (chance per thousand), or the acquisition of supplies.
type accessStep struct {
	npc                 int
	prey                []int
	chance, item, count int
	take, give          []int
}

func talk(id int, take, give []int) accessStep { return accessStep{npc: id, take: take, give: give} }
func hunt(item, count, chance int, ids ...int) accessStep {
	return accessStep{prey: ids, item: item, count: count, chance: chance}
}

var accessRoutes = map[int][]accessStep{
	12372: { // Q348, single visit to Baium
		talk(7864, nil, nil), hunt(4287, 1, 100, 657, 658), talk(7864, []int{4287}, []int{4288, 4289, 4290}),
		talk(7144, []int{4288}, nil), talk(7980, nil, nil), hunt(0, 1, 1000, 5184), talk(7980, nil, []int{4291}), talk(7977, []int{4291}, []int{4398}),
		talk(8001, []int{4289}, nil), talk(7978, nil, nil), hunt(4292, 1, 1000, 5182), talk(7978, []int{4292}, []int{4397}),
		talk(7645, []int{4290}, nil), talk(7979, nil, nil), hunt(4293, 1, 1000, 5183), talk(7979, []int{4293}, []int{4399}),
		talk(7864, []int{4397, 4398, 4399}, nil),
		{item: 1831, count: 5}, {item: 1061, count: 1},
		talk(7864, []int{1831, 1831, 1831, 1831, 1831, 1061}, []int{4294}),
		{prey: []int{828, 829}, item: 4295, count: 1, chance: 100, take: []int{4294}},
	},
	12211: { // Q337
		talk(7753, nil, []int{3852}),
		hunt(3853, 1, 1000, 679), hunt(3854, 1, 1000, 680), talk(7720, []int{3853, 3854}, []int{3864}),
		hunt(3855, 1, 1000, 650), hunt(3856, 1, 1000, 649), talk(7705, []int{3855, 3856}, []int{3864}),
		hunt(0, 1, 1000, 12079, 12080), hunt(3857, 1, 1000, 5171), talk(7857, []int{3857}, []int{3864}),
		hunt(0, 1, 200, 644), hunt(3858, 1, 1000, 5172), talk(7851, []int{3858}, []int{3864}),
		talk(7753, []int{3864, 3864, 3864, 3864}, nil),
		hunt(3859, 1, 1000, 5165), hunt(3862, 1, 1000, 5168), talk(7498, []int{3859, 3862}, []int{3864}),
		hunt(3860, 1, 1000, 5166), hunt(3863, 1, 1000, 5169), talk(7678, []int{3860, 3863}, []int{3864}),
		talk(7753, []int{3864, 3864, 3852}, []int{3890}), talk(7754, nil, nil),
		hunt(0, 1, 200, 134, 246, 277, 287), hunt(3861, 1, 1000, 5167), talk(7755, []int{3890, 3861}, []int{3865}),
	},
	12899: { // Q618
		talk(8540, nil, nil), talk(8271, nil, nil),
		hunt(7265, 50, 500, 1274, 1275, 1276, 1277, 1282, 1283, 1284, 1285, 1290, 1291, 1292, 1293),
		talk(8271, nil, []int{7266}), talk(8540, []int{7266}, []int{7267}),
	},
}

// Fallback positions for NPCs absent from the regional pack.
var accessStops = map[int]Point{
	7864: {X: 144096, Y: 23584, Z: -2120}, 7144: {X: 10344, Y: 14445, Z: -4240}, 8001: {X: 148653, Y: 16807, Z: -1544}, 7645: {X: 84274, Y: 143740, Z: -3400},
	7977: {X: -418, Y: 44174, Z: -3576}, 7978: {X: 181472, Y: 7158, Z: -2728}, 7979: {X: 50693, Y: 158674, Z: 368}, 7980: {X: 2908, Y: 44128, Z: -2712},
	7498: {X: -81913, Y: 153545, Z: -3176}, 7678: {X: 83684, Y: 55631, Z: -1512}, 7705: {X: 120171, Y: 75066, Z: -2368}, 7720: {X: 85332, Y: 16592, Z: -1776},
	7753: {X: 81296, Y: 149728, Z: -3464}, 7754: {X: 73211, Y: 118492, Z: -3704}, 7755: {X: 131176, Y: 114676, Z: -3728}, 7851: {X: 149216, Y: 25648, Z: -2120}, 7857: {X: 147456, Y: 22576, Z: -1992},
	8540: {X: 183664, Y: -114944, Z: -3336}, 8271: {X: 146396, Y: -58696, Z: -2968},
}

func accessSlot(id int) int64 { return 1<<41 + int64(id) }

// Scenario spawns use the regional combat engine, including death and respawn.
func (r *RegionIndex) loadAccessPrey() {
	for _, v := range []struct {
		id, level                           int
		hp, atk, def, md, spd, run, x, y, z float64
	}{
		{657, 64, 3384, 1135, 371, 331, 278, 198, 189321, 61569, -6104},
		{658, 65, 3465, 1184, 380, 340, 278, 198, 189041, 61303, -6104},
		{828, 70, 3862, 1445, 427, 382, 278, 176, 113773, 17303, 2952},
		{829, 71, 3938, 1239, 529, 390, 278, 187, 114172, 16317, 2992},
		{5184, 60, 3054, 711, 446, 299, 278, 220, 2908, 44128, -2712},
		{5182, 60, 3054, 782, 405, 299, 278, 220, 181472, 7158, -2728},
		{5183, 60, 3054, 2313, 259, 299, 249, 176, 50693, 158674, 368},
		{679, 54, 2562, 636, 313, 254, 278, 191, 165810, 34604, -3792},
		{680, 55, 2643, 737, 292, 261, 278, 191, 166016, 35577, -3888},
		{649, 58, 2889, 859, 318, 284, 278, 154, 174075, 60965, -4368},
		{650, 59, 2971, 902, 326, 291, 278, 187, 174383, 60356, -4400},
		{12079, 60, 3054, 860, 368, 299, 278, 160, 120155, 113611, -3688},
		{5171, 20, 541, 63, 86, 76, 278, 99, 120155, 113611, -3688},
		{644, 54, 2562, 699, 284, 254, 278, 191, 144071, 92696, -3504},
		{5172, 55, 2643, 737, 292, 261, 278, 154, 144071, 92696, -3504},
		{5165, 60, 3054, 782, 405, 299, 278, 0, -81247, 75607, -3368},
		{5166, 60, 3054, 782, 405, 299, 278, 0, 63707, 31164, -3728},
		{5167, 60, 3054, 782, 405, 299, 278, 0, 121642, 112445, -3848},
		{5168, 53, 2481, 662, 276, 247, 278, 110, -81240, 75639, -3300},
		{5169, 53, 2481, 547, 334, 247, 278, 88, 63766, 31139, -3400},
		{134, 59, 2971, 902, 326, 291, 278, 191, 121642, 112445, -3848},
		{246, 58, 2889, 751, 318, 284, 317, 191, 122483, 111473, -3808},
		{1274, 67, 3626, 1169, 373, 356, 278, 209, 158921, -43655, -3568},
		{1282, 69, 3784, 1757, 460, 373, 200, 187, 154933, -57109, -3272},
		{1290, 71, 3938, 1894, 481, 390, 200, 176, 138262, -55695, -3184},
	} {
		id := int64(v.id)
		if r.templates[id].MaxHP == 0 {
			var n npcTemplate
			n.Template.Kind = "Monster"
			n.Template.Level = v.level
			n.SelfID = id
			n.Vitals.MaxHP = v.hp
			n.Stats.PAtk = v.atk
			n.Stats.PDef = v.def
			n.Stats.MDef = v.md
			n.Stats.AtkSpd = v.spd
			n.Stats.AtkRadius = 40
			n.Speed.Run = v.run
			r.templates[id] = npcFighters([]npcTemplate{n})[id]
		}
		r.boss.access[v.id] = site{v.id, accessSlot(v.id), Point{X: v.x, Y: v.y, Z: v.z}, 5000}
	}
}
