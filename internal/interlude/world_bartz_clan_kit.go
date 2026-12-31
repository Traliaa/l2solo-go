package interlude

import (
	"errors"
	"slices"

	"l2solo/internal/storage"
)

const clanKitFlag = "L2SOLO_BARTZ_CLAN_KIT"

// FarmKit.kit adapted to a single committed gift. Only an ordinary,
// single-slot armor piece can be fitted without displacing other gear.
func (s *play) clanKitSlot(gift storage.InterludeItem) int32 {
	if gift.ObjectID <= 0 || gift.ItemID <= 0 || gift.CharacterID != s.actor.id || gift.Quantity != 1 || gift.EquippedSlot != -1 || gift.EnchantLevel != 0 ||
		s.qaPair.restore.ObjectID != 0 || s.qaPair.blocked[gift.ObjectID] || s.bag().dressed() {
		return -1
	}
	item := s.findItem(gift.ItemID)
	if item == nil || item.InterludeItem != gift {
		return -1
	}
	d := item.def
	switch d.slot {
	case 6, 9, 10, 11, 12:
	default:
		return -1
	}
	if d.kind != 1 || d.category != 1 || d.mask != 1<<d.slot || d.stats["pDef"] <= 0 || d.stackable || d.temporary || d.pvp != nil ||
		d.petRestricted || d.petSpecies != "" || d.weaponType != "" || d.handler != "" || d.etcType != "" || d.noTrade || d.noDrop || d.noDestroy || d.noSale ||
		d.potion != nil || d.shotSkill != 0 || len(d.herb) != 0 || d.arrow || d.bow || d.pole || d.lure || d.nonCombatRod {
		return -1
	}
	for _, h := range s.bag() {
		if h.EquippedSlot == d.slot || d.slot == 11 && h.EquippedSlot == 10 && h.def.mask == 0x8000 {
			return -1
		}
	}
	level := s.base().level
	if level < 20 || level >= maximumPlayerLevel || !wearableGrade(d.grade, level) || !bartzSuitable(classFamily(s.selected.ClassID), d) || s.gearUpgrade() != gift.ObjectID {
		return -1
	}
	return d.slot
}

func (w *worldTrio) clanKitReady(p *huntingParty, guard bartzClanPledge) bool {
	l, s := guard.leader, guard.donor
	if !w.bartzClanWorkEnabled(clanKitFlag) || !w.bartzClanWorkEnabled(clanGearFlag) || !p.clanTeam(l) || !slices.Contains(p.members, s) || guard.roster == nil || l.actor.roster() != guard.roster {
		return false
	}
	if run := w.clanPlans.run; run != nil && run.party == p {
		return false
	}
	return w.bartzClanParty(p, guard.now, false) == l && peerNear(l, s) && guard.clanMembersSafe(p.members)
}

// A refusal leaves the gift and resale cooldown intact. Periodic
// upgradeGear can still evaluate it on a later tick.
func (w *worldTrio) fitClanGift(p *huntingParty, guard bartzClanPledge, gift storage.InterludeItem) error {
	if !w.clanKitReady(p, guard) {
		return nil
	}
	s := guard.donor
	slot := s.clanKitSlot(gift)
	if slot < 0 {
		return nil
	}
	if err := s.processAt(s.ctx, packet{0x14}.ints(gift.ObjectID, 0), guard.now); err != nil {
		return err
	}
	for _, h := range s.bag() {
		if h.ObjectID != gift.ObjectID {
			continue
		}
		if h.InterludeItem == gift {
			return nil
		}
		gift.EquippedSlot = slot
		if h.InterludeItem == gift {
			s.publishPeer()
			return nil
		}
		break
	}
	return errors.New("inconsistent CT0 clan gift equipment")
}
