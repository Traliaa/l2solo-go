package interlude

import (
	"fmt"
	"path/filepath"
	"strconv"
	"time"
)

// Allow only known positive effects. Rank, strength, group and duration
// come from the same Interlude pack as ordinary player skills.
var gmBuffs = []struct {
	key, label string
	id         int32
	stat       string
}{
	{"power", "Мощь", 1068, "pAtk"},
	{"magic", "Магическая сила", 1059, "mAtk"},
	{"haste", "Скорость атаки", 1086, "pAtkSpd"},
	{"casting", "Скорость магии", 1085, "mAtkSpd"},
	{"critical", "Фокусировка", 1077, "critRate"},
	{"speed", "Скорость бега", 1204, "runSpd"},
	{"shield", "Щит", 1040, "pDef"},
	{"barrier", "Магический барьер", 1036, "mDef"},
	{"guidance", "Точность", 1240, "accCombat"},
	{"whisper", "Шёпот смерти", 1242, "critDmg"},
	{"regen", "Регенерация", 1044, "regHp"},
	{"elements", "Защита стихий", 1352, "protection"},
	{"divine", "Божественная защита", 1353, "protection"},
	{"arcane", "Магическая защита", 1354, "protection"},
	{"earth", "Земли", 264, "pDef"},
	{"life", "Жизни", 265, "regHp"},
	{"water", "Воды", 266, "rEvas"},
	{"warding", "Отражения", 267, "mDef"},
	{"wind", "Ветра", 268, "runSpd"},
	{"hunter", "Охотника", 269, "critRate"},
	{"invocation", "Призыва", 270, "darkRes"},
	{"flame", "Защиты от огня", 306, "fireRes"},
	{"storm", "Защиты от ветра", 308, "windRes"},
	{"warrior", "Воина", 271, "pAtk"},
	{"inspiration", "Вдохновения", 272, "accCombat"},
	{"mystic", "Мистика", 273, "mAtk"},
	{"fire", "Огня", 274, "critDmg"},
	{"fury", "Ярости", 275, "pAtkSpd"},
	{"aqua", "Защиты от воды", 307, "waterRes"},
	{"ground", "Защиты от земли", 309, "earthRes"},
}

func loadGMBuffs(root string) map[int32]herbEffect {
	out := make(map[int32]herbEffect)
	wanted := map[int32]string{}
	files := map[int32]bool{}
	for _, b := range gmBuffs {
		wanted[b.id] = b.stat
		files[b.id/100*100] = true
	}
	for lo := range files {
		var doc struct {
			Skills []skillDefinition `xml:"skill"`
		}
		path := filepath.Join(root, "data", "stats", "skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
		if err := readDataXML(path, &doc); err != nil {
			continue
		}
		for _, d := range doc.Skills {
			if stat, ok := wanted[d.ID]; ok {
				if h, valid := gmMaxRank(d, stat); valid {
					out[d.ID] = h
				}
			}
		}
	}
	return out
}

func gmMaxRank(d skillDefinition, stat string) (herbEffect, bool) {
	rank, err := strconv.ParseInt(d.Ranks, 10, 16)
	if err != nil || rank < 1 || d.Group == "" || d.Debuff == "true" || len(d.Effects) != 1 || d.Effects[0].Name != "Buff" {
		return herbEffect{}, false
	}
	d.DisplayLevel = int32(rank)
	priority, err := d.scalar(d.Priority)
	if err != nil || priority > 255 || priority != float64(int32(priority)) {
		return herbEffect{}, false
	}
	seconds, err := strconv.ParseInt(d.Lifetime, 10, 32)
	if err != nil || seconds < 1 {
		return herbEffect{}, false
	}
	h := herbEffect{id: d.ID, level: d.DisplayLevel, stat: stat, priority: int32(priority), group: d.Group, duration: time.Duration(seconds) * time.Second, stealable: true}
	if d.RawMagic != "" {
		v, e := d.scalar(d.RawMagic)
		if e != nil {
			return herbEffect{}, false
		}
		h.magicLevel = int32(v)
	}
	if protection(d.ID) {
		h.amount = 1
		return h, d.Group == protectionGroup(d.ID)
	}
	e := d.Effects[0]
	switch {
	case len(e.Mul) == 1 && e.Mul[0].Stat == stat:
		h.amount, err = d.scalar(e.Mul[0].Raw)
	case e.Add.Stat == stat:
		h.amount, err = d.scalar(e.Add.Value)
	default:
		return herbEffect{}, false
	}
	return h, err == nil
}

func (s *play) gmBuff(cmd string, now time.Time) error {
	all := cmd == "admin_buff" || cmd == "admin_buff all"
	var batch []herbEffect
	for _, b := range gmBuffs {
		if !all && cmd != "admin_buff "+b.key {
			continue
		}
		h, ok := s.game.gmEffects[b.id]
		if !ok {
			return s.gmNotice(fmt.Sprintf("Нет данных для усиления %d.", b.id))
		}
		h.until = now.Add(h.duration)
		batch = append(batch, h)
	}
	s.expireBoosts(now)
	var msgs []packet
	for _, h := range batch {
		if s.applyModifier(now, h) && !all {
			msgs = append(msgs, s.boostAnimation(h)...)
		}
	}
	return s.send(append(msgs, s.effects(now), s.info(), packet{37})...)
}
