package interlude

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

func TestQATrialWeaponContinuation(t *testing.T) {
	for _, tc := range []struct {
		path, quest int
		stage, item int32
	}{
		{0, 212, 2, 3027}, {1, 212, 2, 3027}, {2, 212, 2, 3027},
		{1, 218, 18, 3026}, {2, 229, 9, 3029},
	} {
		path := qaPaths[tc.path]
		t.Run(fmt.Sprintf("%s/%d", path.name, tc.quest), func(t *testing.T) {
			s := qaMidHunter(t, path)
			s.selected.Xp = 4000
			s.game.geo = &region{}
			s.game.careers, s.career = &careerPack{}, &career{}
			s.journal[tc.quest] = tc.stage
			if s.qaNeedsTrialWeapon() {
				t.Fatal("missing weapon requested")
			}
			var weapon held
			weapon.ObjectID, weapon.ItemID, weapon.Quantity = 13, tc.item, 1
			weapon.EquippedSlot, weapon.def.slot = -1, 7
			s.bags[1] = append(s.bags[1], weapon)
			now := time.Now()
			p := huntingParty{members: []*play{s}, campus: &courseMap{}, nextGear: now.Add(time.Second)}
			p.trip = &courseTrip{actor: s, step: courseStep{trial: tc.quest}}
			if err := p.continueCourse(now); err != nil || p.trip != nil || p.nextGear.After(now) || p.nextCourse.After(now) {
				t.Fatal("continued past equipment pass", err)
			}
			if id := s.gearUpgrade(); id != weapon.ObjectID {
				t.Fatal("wrong weapon", id)
			}
			// A refused command may return nil without changing the bag.
			attempts := 0
			issue := func(cmd packet) error {
				attempts++
				if !bytes.Equal(cmd, packet{0x14}.ints(weapon.ObjectID, 0)) {
					t.Fatal("unexpected command", cmd)
				}
				return nil
			}
			if err := s.wearUpgrade(weapon.ObjectID, issue); err != nil || attempts != 1 || !s.qaNeedsTrialWeapon() || p.chooseCourse(now) != nil {
				t.Fatal("uncommitted weapon accepted", err)
			}
			s.qaPair.block(weapon.ObjectID)
			if err := p.upgradeGear(now); err != nil || !p.nextGear.After(now) || !s.qaNeedsTrialWeapon() {
				t.Fatal("refusal lost retry interval", err)
			}
			delete(s.qaPair.blocked, weapon.ObjectID)
			if err := p.upgradeGear(now.Add(time.Millisecond)); err != nil || s.dutyHand() != 0 {
				t.Fatal("immediate retry", err)
			}
			s.findItem(tc.item).EquippedSlot = 7
			if s.qaNeedsTrialWeapon() || s.gearUpgrade() != 0 {
				t.Fatal("attempted to replace the equipped trial weapon")
			}
			s.bags[1][1].EquippedSlot = -1
			s.journal[tc.quest]--
			if s.qaNeedsTrialWeapon() {
				t.Fatal("wrong stage")
			}
			s.journal[tc.quest]++
			s.qaPilot = false
			if s.qaNeedsTrialWeapon() {
				t.Fatal("non-QA route changed")
			}
		})
	}
}
