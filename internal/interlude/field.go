// Adapted from CT0 NpcTemplate.calculateGroupDrops, HealPercent,
// ManaHealPercent, Buff and AbnormalStatusUpdate. See NOTICE.
package interlude

import (
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

type dropGroup struct {
	Chance float64     `xml:"chance,attr"`
	Items  []dropEntry `xml:"item"`
}
type dropEntry struct {
	ID     int32   `xml:"id,attr"`
	Min    int32   `xml:"min,attr"`
	Max    int32   `xml:"max,attr"`
	Chance float64 `xml:"chance,attr"`
}

func (d *npcData) validMonster() bool { return d.validateCombat(false) }
func (d *npcData) validateCombat(raidGuard bool) bool {
	a := d.Stats.Attack
	for _, v := range []float64{d.Stats.HP.Value, d.Stats.Defence.Magic, d.Stats.Defence.Physical, a.Power} {
		if !finitePositive(v) || v < 1 {
			return false
		}
	}
	for _, g := range d.Groups {
		if !(g.Chance > 0 && g.Chance <= 100) || len(g.Items) == 0 {
			return false
		}
		for _, i := range g.Items {
			if i.ID <= 0 || i.Min <= 0 || i.Max < i.Min || !(i.Chance > 0 && i.Chance <= 100) {
				return false
			}
		}
	}
	rewards := (len(d.Groups) > 0 || d.ID == 20150) && d.Reward.XP > 0 && d.Reward.SP >= 0
	if (d.ID >= 27099 && d.ID <= 27101) || fairyTree(d.ID) || raidGuard || dwarfQuestMonster(d.ID) || d.ID == 27024 || d.ID == 27030 || oracleMob(d.ID) || d.ID == 27056 || d.ID == 27058 || d.ID == 27319 || d.ID == 27045 || d.ID == 27054 || d.ID == 27320 || d.ID == 27031 || d.ID == 27036 || d.ID == 27038 || d.ID == 27119 || trialSummon(d.ID) {
		// These CT0 guards and quest mobs have no ordinary acquisition or drop table.
		rewards = len(d.Groups) == 0 && d.Reward.XP == 0 && d.Reward.SP == 0
	}
	return rewards && d.Level >= 1 && (!d.AI.Aggressive || d.ID == 20966) && a.Power > 0 && a.Speed > 0 && a.Spread >= 0 && a.Spread <= 100
}

// Default CT0 Rates.ini, independent item rolls and ordinary player rates.
// With independent rolls the occurrence counter never removes a cached item.
func (d *npcData) roll(level int32, random func() float64) []dropEntry {
	return d.rollRated(level, random, 1)
}
func (d *npcData) rollRated(level int32, random func() float64, multiplier float64) []dropEntry {
	var drops []dropEntry
	for _, g := range d.Groups {
		for _, item := range g.Items {
			lo, hi := int32(5), int32(10)
			if item.ID == 57 {
				lo, hi = 8, 15
			}
			gap := min(hi, max(lo, level-d.Level))
			chance := 100 - 90*float64(gap-lo)/float64(hi-lo)
			base := item.Chance * (g.Chance / 100)
			if item.ID != 57 {
				base = min(100, base*multiplier)
			}
			if random()*100 <= chance && random()*100 < base {
				drops = append(drops, item)
			}
		}
	}
	return drops
}

type herbEffect struct {
	shieldScale           float64
	reviver               string
	cleansable            bool
	spirit                *spiritSpec
	pvpPhysical           float64
	stealable             bool
	applied               time.Time
	magicLevel            int32
	period                time.Duration
	next                  time.Time
	group                 string
	priority              int32
	id, level, hit, reuse int32
	stat                  string
	amount                float64
	duration              time.Duration
	until                 time.Time
}

func loadHerb(root string, id, level int32) (*herbEffect, error) {
	var list struct {
		Skills []struct {
			ID       int32  `xml:"id,attr"`
			Duration string `xml:"abnormalTime"`
			Hit      string `xml:"hitTime"`
			Reuse    string `xml:"reuseDelay"`
			Tables   []struct {
				Name   string `xml:"name,attr"`
				Values string `xml:",chardata"`
			} `xml:"table"`
			Effects []struct {
				Name  string `xml:"name,attr"`
				Power string `xml:"power"`
				Mods  []struct {
					Stat  string `xml:"stat,attr"`
					Value string `xml:",chardata"`
				} `xml:",any"`
			} `xml:"effects>effect"`
		} `xml:"skill"`
	}
	lo := id / 100 * 100
	if err := readDataXML(filepath.Join(root, "data", "stats", "skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)), &list); err != nil {
		return nil, err
	}
	for _, s := range list.Skills {
		if s.ID != id || len(s.Effects) != 1 || level < 1 {
			continue
		}
		e := s.Effects[0]
		var duration int64
		if s.Duration != "" {
			var err error
			duration, err = strconv.ParseInt(s.Duration, 10, 32)
			if err != nil || duration <= 0 {
				break
			}
		}
		h := &herbEffect{id: id, level: level, stat: e.Name, duration: time.Duration(duration) * time.Second}
		hit, err := strconv.ParseInt(s.Hit, 10, 32)
		if err != nil {
			return nil, err
		}
		h.hit = int32(hit)
		reuse, err := strconv.ParseInt(s.Reuse, 10, 32)
		if err != nil {
			return nil, err
		}
		h.reuse = int32(reuse)
		value := e.Power
		if e.Name == "Buff" && len(e.Mods) == 1 && h.duration > 0 {
			h.stat = e.Mods[0].Stat
			value = e.Mods[0].Value
		} else if e.Name == "ManaHealPercent" || e.Name == "HealPercent" {
			for _, table := range s.Tables {
				vals := strings.Fields(table.Values)
				if table.Name == value && len(vals) >= int(level) {
					value = vals[level-1]
					break
				}
			}
		} else {
			break
		}
		h.amount, err = strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || !finitePositive(h.amount) {
			break
		}
		switch h.stat {
		case "HealPercent", "ManaHealPercent", "pAtk", "mAtk", "pAtkSpd", "mAtkSpd", "critRate", "runSpd":
			return h, nil
		}
	}
	return nil, fmt.Errorf("unsupported herb effect %d/%d", id, level)
}
func (s *play) effects(now time.Time) packet {
	ids := make([]int, 0, len(s.boosts))
	for id := range s.boosts {
		ids = append(ids, int(id))
	}
	sort.Ints(ids)
	p := packet{0x7f}.short(uint16(len(ids) + len(s.stances)))
	for _, id := range ids {
		h := s.boosts[int32(id)]
		p = p.ints(h.id).short(uint16(h.level)).ints(int32(max(0, h.until.Sub(now)) / time.Second))
	}
	for _, a := range s.stances {
		p = p.ints(a.id).short(uint16(a.rank)).ints(-int32(now.Sub(a.start) / time.Second))
	}
	return p
}
func (s *play) applyHerb(v *pile, effects []herbEffect, now time.Time) error {
	c := s.selected
	t := s.base()
	var msgs []packet
	if v.id != 0 {
		msgs = v.appendPickup(msgs, c.ObjectID)
	}
	for _, h := range effects {
		switch h.stat {
		case "HealPercent":
			s.health = s.recoverHP(t.hp, t.hp*h.amount/100)
		case "ManaHealPercent":
			s.setMana(min(t.mp, float64(s.mp)+s.mpPart+t.mp*h.amount/100))
		default:
			if s.boosts == nil {
				s.boosts = map[int32]herbEffect{}
			}
			h.until = now.Add(h.duration)
			h.applied = now
			s.boosts[h.id] = h
		}
		msgs = append(msgs, s.boostAnimation(h)...)
	}
	return s.send(append(msgs, s.effects(now), s.info())...)
}

func (s *play) boostAnimation(h herbEffect) []packet {
	c := s.selected
	return []packet{packet{0x48}.ints(c.ObjectID, c.ObjectID, h.id, h.level, h.hit, h.reuse, c.PosX, c.PosY, c.PosZ, 0, c.PosX, c.PosY, c.PosZ), packet{0x76}.ints(c.ObjectID, h.id, h.level, 1, c.ObjectID)}
}
