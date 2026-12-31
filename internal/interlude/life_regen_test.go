package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestRegenCurrentArmorAndLevel(t *testing.T) {
	tpl := template{hp: 100, mp: 100, mods: &statMods{}, curve: &experienceData{Max: 3, ToLevel: []int64{0, 0, 68}}, gains: map[int]levelGain{2: {HP: 120, MP: 150, MPRegen: 10}}}
	s := testFighter(gamePack{classes: map[int32]template{0: tpl}}, 0, &npc{})
	s.learned = []skillDefinition{{ID: 214, Bonus: 2}}
	now := time.Unix(10000, 0)
	s.mp = 0
	check := func(at time.Time, mp int32) {
		t.Helper()
		if err := s.updateLife(at); err != nil || s.mp != mp {
			t.Fatalf("at %v mp=%d want %d err=%v", at, s.mp, mp, err)
		}
	}
	check(now, 0)
	s.actor.publishAward(storage.AwardInterludeRow{Xp: 68, Sp: 2})
	check(now.Add(time.Second), 150)
	s.mp = 0 // Spend the refill before checking the existing regeneration deadline.
	if s.actor.here.Load().level != 2 || s.selected.Sp != 2 || s.regen != now.Add(regenPeriod) {
		t.Fatal("late level or wrong deadline")
	}
	s.bags[1] = bag{{storage.InterludeItem{ItemID: 425, EquippedSlot: 10, Quantity: 1}, itemDef{robe: true}}}
	check(now.Add(regenPeriod), 10)
	s.bags[1] = append(s.bags[1], held{storage.InterludeItem{EquippedSlot: 11, Quantity: 1}, itemDef{robe: true}})
	check(now.Add(2*regenPeriod), 30)
	s.bags[1] = nil
	check(now.Add(4*regenPeriod), 50)
}
