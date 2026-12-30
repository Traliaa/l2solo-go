package interlude

import (
	"context"
	"math/rand/v2"
	"slices"
	"strings"

	"l2solo/internal/storage"
)

func (s *play) summonTeacher(n *npc) bool {
	return n != nil && (s.game.gludio != nil || len(s.game.fighterRanks) > 0) && s.ownsCharacter() && s.selected.ClassID >= 88 && s.base().level >= 76 && slices.Contains(s.game.teachers[n.data.ID], s.selected.ClassID)
}
func (s *play) enchantLink(n *npc, page string) string {
	if !s.summonTeacher(n) || !strings.Contains(page, "_SkillList") || strings.Contains(page, "_EnchantSkillList") {
		return page
	}
	return strings.Replace(page, "</body>", `<br><a action="bypass -h npc_%objectId%_EnchantSkillList">Skill Enchantment</a></body>`, 1)
}
func (s *play) summonOptions() []*summonSpec {
	var out []*summonSpec
	for _, d := range s.learned {
		if d.ID == 112 || d.ID == 28 || d.ID == 302 || d.ID == 320 {
			if s.selected == nil || s.selected.ClassID < 88 || !slices.ContainsFunc(s.game.classes[s.selected.ClassID].training, func(v skillLearn) bool {
				if v.ID != d.ID || v.Def.Attack == nil {
					return false
				}
				if d.ID == 302 || d.ID == 320 {
					w := v.Def.Attack
					return w.id == d.ID && w.rank == v.Level && (d.ID == 302 && v.Level == 9 || d.ID == 320 && v.Level == 10)
				}
				if d.ID == 28 {
					return v.Level == 49
				}
				return v.Level == 4 && v.Def.Attack.modifier != nil
			}) {
				continue
			}
		}
		if enchantableBoon(d.ID) {
			// GM-granted ranks alone do not make a class eligible for this route.
			if s.selected == nil || s.selected.ClassID < 88 || !slices.ContainsFunc(s.game.classes[s.selected.ClassID].training, func(v skillLearn) bool {
				return v.ID == d.ID && v.Level == secondBoon(d.ID).ranks && v.Def.Attack.peerShield()
			}) {
				continue
			}
		}
		next := max(101, d.DisplayLevel+1)
		if d.Attack != nil {
			add := func(rank int32) {
				if r := s.game.fighterRanks[[2]int32{d.ID, rank}]; r != nil && r.price.Previous == d.DisplayLevel {
					out = append(out, &r.price)
				}
			}
			add(next)
			if d.DisplayLevel < 101 {
				add(141)
			}
		}
		if s.game.gludio == nil {
			continue
		}
		w := s.game.gludio.bySkill[[2]int32{d.ID, next}]
		if w != nil && w.Previous == d.DisplayLevel {
			out = append(out, w)
		}
	}
	return out
}
func (s *play) summonList(n *npc) error {
	if !s.summonTeacher(n) || n != s.serviceNPC() {
		return s.send(packet{37})
	}
	s.npcMenu = npcMenu{trainer: n.id}
	rows := s.summonOptions()
	msg := packet{0xfe}.short(0x17).ints(int32(len(rows)))
	for _, w := range rows {
		msg = msg.ints(w.ID, w.Rank, w.SP)
		msg = le.AppendUint64(msg, uint64(w.XP))
	}
	return s.send(msg)
}
func (s *play) enchantRequest(b []byte, roll func(int) int) error {
	if len(b) != 11 {
		return errPacket
	}
	if le.Uint16(b[1:]) == 6 {
		s.summonQuote = nil
	}
	n := s.serviceNPC()
	fail := func() error { return s.send(packet{37}) }
	if !s.summonTeacher(n) || s.trainer != n.id || s.actor.match.Load() != nil || s.stall != nil {
		return fail()
	}
	var w *summonSpec
	for _, v := range s.summonOptions() {
		if v.ID == int32(le.Uint32(b[3:])) && v.Rank == int32(le.Uint32(b[7:])) {
			w = v
			break
		}
	}
	if w == nil {
		return fail()
	}
	level := s.base().level
	rate := w.Rates[min(level, 80)-76]
	if le.Uint16(b[1:]) == 6 {
		s.summonQuote = w
		p := packet{0xfe}.short(0x18).ints(w.ID, w.Rank, w.SP)
		p = le.AppendUint64(p, uint64(w.XP))
		if w.Rank == 101 || w.Rank == 141 {
			return s.send(p.ints(rate, 1, 4, 6622, 1, 0))
		}
		return s.send(p.ints(rate, 0))
	}
	if le.Uint16(b[1:]) != 7 || s.summonQuote != w {
		return fail()
	}
	s.summonQuote = nil
	c := s.selected
	floor := s.game.experience.ToLevel[level]
	if c.Sp < w.SP {
		return s.send(packet{0x64}.ints(1443, 0))
	}
	if c.Xp-w.XP < floor {
		return s.send(packet{0x64}.ints(1444, 0))
	}
	if (w.Rank == 101 || w.Rank == 141) && s.count(6622) < 1 {
		return s.send(packet{0x64}.ints(1439, 0))
	}
	before := s.actor.progress.Load()
	success := roll(100) < int(rate)
	rank, sp, xp := w.Base, int32(0), int64(0)
	if success {
		rank, sp, xp = w.Rank, w.SP, w.XP
	}
	var result storage.PaySummonEnchantRow
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		var e error
		result, e = q.PaySummonEnchant(ctx, storage.PaySummonEnchantParams{OwnerName: s.user, ObjectID: c.ObjectID, ClassID: c.ClassID, Experience: xp, Cost: sp, BeforeXp: c.Xp, LevelFloor: floor, RequiredSp: w.SP})
		if e != nil {
			return e
		}
		if w.Rank == 101 || w.Rank == 141 {
			if e = s.spend(ctx, q, s.findItem(6622), 1); e != nil {
				return e
			}
		}
		changed, e := q.ChangeSummonRank(ctx, storage.ChangeSummonRankParams{CharacterID: c.ObjectID, SkillID: w.ID, Previous: w.Previous, SkillLevel: rank})
		if e != nil {
			return e
		}
		if changed != 1 {
			return errRefused
		}
		return nil
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	c.Xp, c.Sp = result.Xp, result.Sp
	s.actor.progress.CompareAndSwap(before, &storage.AwardInterludeRow{Xp: c.Xp, Sp: c.Sp})
	if err = s.resumeTraining(s.ctx); err != nil {
		return err
	}
	msg := packet{0x64}.ints(1441, 0)
	if success {
		msg = packet{0x64}.ints(1440, 1, 4, w.ID, w.Rank)
	}
	if err = s.send(msg, s.info(), s.base().skillList(), s.bag().list(0)); err != nil {
		return err
	}
	if rank != w.Previous {
		if err = s.refreshSkillShortcuts(w.ID); err != nil {
			return err
		}
	}
	return s.summonList(n)
}
func (s *play) summonEnchant(b []byte) error { return s.enchantRequest(b, rand.IntN) }
