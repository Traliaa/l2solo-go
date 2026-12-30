package interlude

import (
	"testing"
	"time"
)

func stockedRaid(t *testing.T, distance int32) (*worldTrio, *raidParty) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_RAID_KIT", "1")
	w, b := raidTravelWorld(t, 1, distance)
	weapon := bartzTestWeapon("SWORD", 100)
	weapon.ss, weapon.sps = 2, 1
	w.g.defs = itemDefs{
		1:    weapon,
		1060: {slot: -1, potion: &potionEffect{Power: 8}, stackable: true},
		1835: {slot: -1, handler: "SoulShots", shotSkill: 2039, shotLevel: 1, stackable: true},
		2509: {slot: -1, handler: "BlessedSpiritShot", shotSkill: 2039, shotLevel: 1, stackable: true},
	}
	for _, s := range w.members {
		id := s.actor.id
		shot, qty := int32(2509), int32(5)
		if s.selected.ClassID == 4 {
			shot, qty = 1835, 10
		}
		items := bag{peerPiece(s, 1, id*10, 1), peerPiece(s, 1060, id*10+1, 1), peerPiece(s, shot, id*10+2, qty)}
		items[0].EquippedSlot = 7
		s.bags = map[int32]bag{id: items}
	}
	return w, b
}

func TestBartzRaidKitAdmission(t *testing.T) {
	for _, mode := range []string{"ready", "dry", "wrong shot", "potion", "offhand", "grade", "mage", "unworn", "legacy", "qa"} {
		t.Run(mode, func(t *testing.T) {
			w, _ := stockedRaid(t, 1300)
			tank, medic, dps := w.members[2], w.members[1], w.members[0]
			switch mode {
			case "dry":
				tank.bag()[2].Quantity = 9
			case "wrong shot":
				medic.bag()[2] = peerPiece(medic, 1835, 99, 10)
			case "potion":
				dps.bag()[1].Quantity = 0
			case "offhand":
				tank.bag()[0].def.mask = 16384
			case "grade":
				tank.bag()[0].def.grade = "S"
			case "mage":
				medic.bag()[0].def.weaponType = "DAGGER"
			case "unworn":
				dps.bag()[0].EquippedSlot = -1
			case "legacy":
				t.Setenv("L2SOLO_BARTZ_RAID_KIT", "")
				dps.bags = nil
			case "qa":
				dps.qaPilot = true
			}
			now := time.Now()
			want := mode == "ready" || mode == "legacy"
			if _, ok := w.parties[0].bartzRaidReady(now); ok != want {
				t.Fatal("combat readiness", ok)
			}
			if err := w.bartzRaidTravel(now); err != nil || (w.parties[0].raid.travel != nil) != want {
				t.Fatal("march readiness", err)
			}
		})
	}
}

func TestBartzRaidKitChoiceAndRetry(t *testing.T) {
	w, _ := stockedRaid(t, 300)
	p := w.parties[0]
	tank, medic := w.members[2], w.members[1]
	tank.bag()[0].EquippedSlot = -1
	w.g.defs[2] = bartzTestWeapon("DAGGER", 300)
	tank.bags[tank.actor.id] = append(tank.bag(), peerPiece(tank, 2, 200, 1))
	if id, ok := tank.raidUpgrade(); !ok || id != tank.bag()[0].ObjectID {
		t.Fatal("one handed weapon", id)
	}
	medic.bag()[2].Quantity = 4
	now := time.Now()
	if err := w.bartzRaidKit(now); err != nil || !p.raid.kitCheck.After(now) || tank.bag()[0].EquippedSlot != -1 {
		t.Fatal("partial preparation", err)
	}
	medic.bag()[2].Quantity = 5
	if err := w.bartzRaidKit(now.Add(time.Second)); err != nil || tank.bag()[0].EquippedSlot != -1 {
		t.Fatal("early retry", err)
	}
	tank.bag()[0].EquippedSlot = 7
	if err := w.bartzRaidKit(now.Add(5 * time.Second)); err != nil || !p.startBartzRaid(now.Add(5*time.Second)) {
		t.Fatal("retry", err)
	}
}
