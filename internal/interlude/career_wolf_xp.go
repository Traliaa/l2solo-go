package interlude

import (
	"math"
	"sort"
)

// CT0 Pet.deathPenalty is based on the interval between consecutive levels.
type petExperience struct {
	current, before int32
}

func (x *petExperience) lose(w *petTemplate) {
	if x.before != 0 {
		return
	}
	x.before = x.current
	level, a := x.stats(w)
	percent := 6.5 - 0.07*float64(level)
	loss := int32(math.Round(float64(a["next"]-a["exp"]) * percent / 100))
	if x.current >= loss {
		x.current -= loss
	}
}
func (x *petExperience) restore(power int) {
	if x.before > 0 {
		x.current += int32(math.Round(float64(x.before-x.current) * float64(power) / 100))
		x.before = 0
	}
}

func (x petExperience) stats(w *petTemplate) (int32, map[string]int32) {
	if len(w.levels) > 2 {
		level := 1 + sort.Search(len(w.levels)-3, func(i int) bool { return w.levels[i+2]["exp"] > x.current })
		return int32(level), w.levels[level]
	}
	if x.current < w.stats["exp"] && w.previous != nil {
		return w.npc.Level - 1, w.previous
	}
	return w.npc.Level, w.stats
}

func (s *play) wolfStatus() packet {
	p, v := &s.career.pet, s.pet
	level, a := p.xp.stats(v.template)
	msg := packet{0xb5}.ints(2, v.id, v.pos.x, v.pos.y, v.pos.z).text(s.selected.Name).
		ints(p.fed, a["max_meal"], p.hp, p.maxHP, p.mp, a["org_mp"], level)
	for _, val := range []int32{p.xp.current, a["exp"], a["next"]} {
		msg = le.AppendUint64(msg, uint64(val))
	}
	return msg
}
