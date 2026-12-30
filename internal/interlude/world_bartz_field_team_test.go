package interlude

import "testing"

// Only the first pair of bots in the disposable joint hunt has a weapon
// and charges. The other parties provide unarmed controls.
func jointShotItems(g *Game) {
	if g.defs == nil {
		g.defs = itemDefs{}
	}
	// Match the unarmed fixture's damage and swing speed so the timed
	// rescue later in the hunt still uses its original combat baseline.
	weapon := bartzTestWeapon("SWORD", 50)
	weapon.stats["pAtkSpd"] = 450
	weapon.ss, weapon.sps = 2, 1
	g.defs[6701] = weapon
	g.defs[1835] = itemDef{slot: -1, handler: "SoulShots", shotSkill: 2039, shotLevel: 1, stackable: true}
	g.defs[2509] = itemDef{slot: -1, handler: "SpiritShot", shotSkill: 2061, shotLevel: 1, stackable: true}
	g.defs[1463] = itemDef{slot: -1, grade: "D", handler: "SoulShots", shotSkill: 2039, shotLevel: 2, stackable: true}
}

func checkJointShots(t *testing.T, p *huntingParty) {
	t.Helper()
	for i, s := range p.members[:2] {
		kind := i + 1
		id := []int32{1835, 2509}[i]
		used := int32(0)
		for _, hits := range s.shotUse[kind].counts {
			used += int32(hits)
		}
		if used == 0 || s.shots.loaded[kind] != id {
			t.Fatal("expected charged hits and one reload", i, used, s.shots)
		}
		for _, item := range []int32{1835, 2509, 1463} {
			want := int32(200)
			if item == id {
				want -= (used + 1) * s.shotCost(s.game.defs[id])
			}
			var left int32
			if err := s.game.db.QueryRowContext(t.Context(), "SELECT quantity FROM interlude_items WHERE character_id=$1 AND item_id=$2", s.actor.id, item).Scan(&left); err != nil || left != want || s.count(item) != want {
				t.Fatal("charge accounting", i, item, used, left, want, s.count(item), err)
			}
		}
		t.Log("paid charges", id, used, "attacks and one reload", s.count(id), "remaining")
	}
}
