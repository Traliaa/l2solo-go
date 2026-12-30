package interlude

import (
	"os"
	"time"
)

// RaidKit.prepare / RaidLoadout.supplies, using only existing CT0 bags.
// One emergency heal and five compatible charges are admission minima,
// not grant amounts. Buying and consuming supplies remain normal actions.
func (s *play) raidWeapon(d itemDef, equipped bool) bool {
	class := classFamily(s.selected.ClassID)
	if d.slot != 7 || d.nonCombatRod || d.category == 3 || d.stackable || d.petRestricted ||
		d.petSpecies != "" || d.temporary || d.lure || d.potion != nil || d.stats["pAtkSpd"] <= 0 ||
		d.stats["pAtkRange"] <= 0 || !wearableGrade(d.grade, s.base().level) {
		return false
	}
	// Elven and dark elven knights are the first transfer into tank roles.
	if class == 19 || class == 32 {
		class = 4
	}
	if !bartzSuitable(class, d) {
		return false
	}
	if d.bow {
		if a := s.bag().arrowFor(d.grade); a == nil || a.Quantity < 5 {
			return false
		}
	}
	kind, cost := 1, d.ss
	if bartzMage(class) {
		kind, cost = 2, d.sps
	}
	if cost <= 0 {
		return false
	}
	charges := int32(0)
	if id := s.shots.loaded[kind]; equipped && id > 0 && s.usableCharge(id, kind) == cost && s.game.defs[id].grade == d.grade {
		charges++
	}
	for _, v := range s.bag() {
		shot := s.game.defs[v.ItemID]
		if v.EquippedSlot < 0 && v.Quantity > 0 && shot.shot() == kind && shot.stackable &&
			shot.shotSkill > 0 && shot.grade == d.grade && (v.ItemID < 6535 || v.ItemID > 6540) {
			charges += v.Quantity / cost
			if charges >= 5 {
				return true
			}
		}
	}
	return false
}

func (s *play) raidPotion() bool {
	for _, v := range s.bag() {
		if v.ItemID == 1060 && v.Quantity > 0 && v.EquippedSlot < 0 && v.def.potion != nil && v.def.potion.Power > 0 {
			return true
		}
	}
	return false
}

func (s *play) raidEquipped() bool {
	if !s.raidPotion() {
		return false
	}
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 {
			return v.Quantity == 1 && s.raidWeapon(v.def, true)
		}
	}
	return false
}

func (s *play) raidUpgrade() (id int32, ready bool) {
	if !s.raidPotion() || s.qaPair.restore.ObjectID != 0 || s.journal[234] == 7 {
		return 0, false
	}
	if s.career != nil {
		for quest := 211; quest <= 233; quest++ {
			if s.journal[quest] > 0 {
				return 0, false
			}
		}
	}
	class := classFamily(s.selected.ClassID)
	eval := s.gearEvaluator()
	var score int64
	equipped := s.raidEquipped()
	for _, v := range s.bag() {
		if v.EquippedSlot == 7 && (v.def.category == 3 || v.def.nonCombatRod) {
			return 0, false
		}
		if v.EquippedSlot >= 0 || v.Quantity != 1 || v.ObjectID <= 0 || v.def.temporary {
			continue
		}
		var gain int64
		if v.def.slot == 7 {
			if !s.raidWeapon(v.def, false) {
				continue
			}
			if !equipped {
				gain = int64(v.def.stats["pAtk"]) * int64(v.def.stats["pAtkSpd"])
				if bartzMage(class) {
					gain = int64(v.def.stats["mAtk"])
				}
			} else {
				gain = eval(&v)
			}
		} else if equipped && bartzSuitable(class, v.def) {
			gain = eval(&v)
		}
		if gain > score || gain == score && gain > 0 && v.ObjectID < id {
			id, score = v.ObjectID, gain
		}
	}
	return id, equipped || id != 0
}

func (w *worldTrio) bartzRaidKit(now time.Time) error {
	if w.qa || w.g == nil || w.g.server.ID != 1 || w.g.geo == nil || os.Getenv("L2SOLO_BARTZ_RAID_KIT") != "1" ||
		os.Getenv("L2SOLO_BARTZ_RAID") != "1" && os.Getenv("L2SOLO_BARTZ_MASS") != "1" {
		return nil
	}
	radius := 700.
	if os.Getenv("L2SOLO_BARTZ_RAID_TRAVEL") == "1" {
		radius = 2400
	}
	var bosses []*npc
	for _, b := range w.g.mobiles {
		if b.raid != nil && b.raid.boss == b && b.data.Type == "RaidBoss" && !b.raid.down.Load() && w.claims[b] == nil {
			bosses = append(bosses, b)
		}
	}
	if len(bosses) == 0 {
		return nil
	}
parties:
	for _, p := range w.parties {
		if p.raid.boss != nil || p.raid.travel != nil || p.raid.coalition != nil || p.raid.regroup != nil || now.Before(p.raid.kitCheck) || w.massBusy(p) || len(p.members) != 3 || p.members[0].game != w.g {
			continue
		}
		r, ok := p.raidRosterReady(now)
		if !ok || p.underAttack() {
			continue
		}
		seat := bartzSeat{party: p, raid: r, low: maximumPlayerLevel}
		for _, s := range p.members {
			if s.actor.pendingInvite.Load() || s.actor.inRoom.Load() {
				continue parties
			}
			level, _ := s.qaLevelXP()
			seat.low, seat.high = min(seat.low, level), max(seat.high, level)
		}
		near := false
		for _, b := range bosses {
			if distance3(position(r.tank.selected), b.location()) <= radius && seat.transitTarget(b, w.claims) {
				near = true
				break
			}
		}
		if !near {
			continue
		}
		p.raid.kitCheck = now.Add(5 * time.Second)
		var upgrades [3]int32
		for i, s := range p.members {
			if upgrades[i], ok = s.raidUpgrade(); !ok {
				continue parties
			}
		}
		for i, s := range p.members {
			if id := upgrades[i]; id != 0 {
				if err := s.wearUpgrade(id, func(b packet) error { return s.processAt(s.ctx, b, now) }); err != nil {
					return err
				}
				s.publishPeer()
			}
		}
	}
	return nil
}
