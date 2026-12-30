package interlude

import (
	"testing"
	"time"
)

func TestElementalWardDamage(t *testing.T) {
	now := time.Unix(100, 0)
	s := &play{game: &Game{gamePack: gamePack{mods: &statMods{}}}}
	s.pet = blessingPet()
	s.pet.template.stats["org_mdefend"] = 100
	s.companion.hp = 100
	s.companion.boons = map[int32]herbEffect{}
	n := &npc{data: &npcData{Level: 77, armed: true}}
	n.data.Stats.Attack.Magic = 100
	roll := func(limit int32) int32 { return limit / 2 }
	damage := func(i int32, at time.Time) (int, int32) {
		tpl := template{boosts: s.boosts}
		tpl.applyProtections(1, elements{})
		w := &attackSkill{element: i, elementPower: 20, power: 100, magicLevel: 77}
		player, _ := s.raidSpellDamage(n.data, 1, w, 77, tpl.traits, 100, false, roll)
		return player, s.flamePetDamage(n, w, roll, at)
	}
	player, pet := damage(0, now)
	if player <= 0 || pet <= 0 {
		t.Fatal("baseline")
	}
	for i, id := range []int32{1191, 1182, 1189} {
		h := herbEffect{id: id, group: secondBoon(id).group, amount: 30, until: now.Add(time.Duration(i+1) * time.Minute)}
		s.applyModifier(now, h)
		s.companion.boons[id] = h
	}
	// Only a matching innate attribute stacks with the spell. A neutral
	// spell instead inherits the strongest innate element.
	_, warded := damage(0, now)
	n.data.Stats.Attribute.Kind = "FIRE"
	n.data.Stats.Attribute.Value = 30
	_, fire := damage(0, now)
	_, water := damage(1, now)
	_, neutral := damage(-1, now)
	n.data.Stats.Attribute.Value = 0
	_, zero := damage(0, now)
	_, plain := damage(-1, now)
	if fire != pet || water != warded || zero != warded || neutral != plain || warded >= pet {
		t.Fatal("innate element", fire, pet, water, warded, zero, neutral, plain)
	}
	for elapsed := 0; elapsed <= 3; elapsed++ {
		at := now.Add(time.Duration(elapsed) * time.Minute)
		s.expireBoosts(at)
		s.expireServitor(at)
		for i := int32(0); i < 6; i++ {
			a, b := damage(i, at)
			active := int(i) >= elapsed && i < 3
			if active && (a >= player || b >= pet) || !active && (a != player || b != pet) {
				t.Fatal(elapsed, i, a, b, player, pet)
			}
		}
	}
}
