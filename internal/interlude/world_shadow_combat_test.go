package interlude

import (
	"fmt"
	"testing"
	"time"
)

// Run the learned spell and weapon expiry together, outside the shop and
// without the optional outfitting policy. No items or balances are seeded.
func TestShadowCombatKnight(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_KIT", "0")
	checkTransferCT0(t, 402, true, func(s *play, root string) {
		must := func(err error) {
			t.Helper()
			if err != nil {
				t.Fatal(err)
			}
		}
		teacher, seller := knightLessonNPCs(t, s, root)
		now := earnKnightBook(t, s, root, time.Now())
		sp := s.selected.Sp
		must(s.visitCourse(seller, dialog(31670, fmt.Sprintf("npc_%d_Buy 3167000", seller.id)), now))
		must(s.process(s.ctx, packet{0x1f}.ints(3167000, 1, 1097, 1)))
		for rank := int32(1); rank <= 2; rank++ {
			now = now.Add(12 * time.Second)
			must(s.visitCourse(teacher, dialog(30691, fmt.Sprintf("npc_%d_SkillList", teacher.id)), now))
			must(s.process(s.ctx, packet{0x6c}.ints(70, rank, 0)))
		}
		if s.qaPilot || s.bartzKit() || s.selected.Sp != sp-4600 || s.count(1097) != 0 {
			t.Fatal("Drain training", sp, s.selected.Sp, s.count(1097))
		}
		campus := &courseMap{racial: true, knight: true, populationSecond: true}
		campus.index(s.game)
		now = now.Add(time.Minute)
		trip := s.shadowTrip(campus, now)
		if trip == nil {
			t.Fatal("no shadow exchange")
		}
		must(s.visitCourse(trip.target, trip.step, now))
		sword := s.itemObject(8821)
		if sword == 0 || s.dutyHand() != 8821 || s.count(8869) != 14 {
			t.Fatal("shadow exchange", sword, s.dutyHand())
		}
		old := s.findItem(2369)
		if old == nil {
			t.Fatal("starter lost")
		}
		backup := old.ObjectID
		s.visible = map[int32]*npc{}
		mob := lessonMob(s, 810787, 0, 45)
		mob.data.Stats.Defence.Magic = 30
		s.game.mobiles = []*npc{mob}
		now = now.Add(time.Second)
		mp := s.mp
		must(s.engageMob(mob, now))
		if len(s.pending) == 0 || s.pending[0].spell == nil || s.pending[0].spell.id != 70 || s.pending[0].spell.rank != 2 {
			t.Fatal("no Drain II", mp, len(s.pending))
		}
		spell := s.pending[0].spell
		for i := 0; i < 2 && len(s.pending) > 0; i++ {
			now = s.pending[0].at
			must(s.tick(now))
		}
		if s.mp >= mp || mp-s.mp > spell.initial+spell.cost || s.dutyHand() != 8821 || s.shots != (shots{}) {
			t.Fatal("Drain without charges", mp, s.mp, s.dutyHand(), s.shots)
		}
		t.Log("Drain II MP", mp, s.mp, "initial/cost", spell.initial, spell.cost, "target hp", mob.hp)
		must(s.action(packet{0x37}.short(0), now.Add(time.Second)))
		must(s.tick(now.Add(4 * time.Second)))
		for i := 0; i < 90 && !s.shadowDue[sword].IsZero(); i++ {
			now = s.shadowDue[sword].Add(time.Millisecond)
			must(s.shadowTick(now))
		}
		if s.itemObject(8821) != 0 || s.count(2369) != 1 || s.count(8869) != 14 || s.shadowTrip(campus, now) != nil {
			t.Fatal("unexpected inventory at expiry")
		}
		party := huntingParty{members: []*play{s}, campus: campus}
		evaluate := s.gearEvaluator()
		if v := s.findItem(2369); v == nil || v.ObjectID != backup || !v.def.petRestricted || evaluate(v) <= 0 {
			t.Fatal("starter not usable")
		}
		other := *s.findItem(2369)
		other.CharacterID++
		if evaluate(&other) != 0 || s.candidateScore()(2369) != 0 {
			t.Fatal("allowed foreign starter or shop quote")
		}
		if dagger := s.findItem(10); dagger == nil || evaluate(dagger) != 0 {
			t.Fatal("allowed unrelated restricted weapon")
		}
		for i := 0; i < 3; i++ {
			now = now.Add(15 * time.Second)
			must(party.upgradeGear(now))
		}
		if s.dutyHand() != 2369 {
			t.Fatal("unarmed after expiry", s.dutyHand(), s.gearUpgrade())
		}
		var slot int32
		must(s.game.db.QueryRowContext(s.ctx, "SELECT equipped_slot FROM interlude_items WHERE character_id=$1 AND object_id=$2 AND item_id=2369", s.selected.ObjectID, backup).Scan(&slot))
		if slot != 7 || s.itemObject(8821) != 0 || s.count(8869) != 14 {
			t.Fatal("starter not persisted", slot)
		}
		t.Log("restored starter", backup, "slot", slot)
	})
}
