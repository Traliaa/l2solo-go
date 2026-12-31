package interlude

import (
	"testing"
	"time"
)

func TestTownScrollEligibility(t *testing.T) {
	s := stockHunter(t, 0, 0)
	defer s.leave()
	now := time.Now()
	s.health = 100
	s.selected.PosX, s.selected.PosY, s.selected.PosZ = 84584, 21992, -5288
	tile, err := parseRegion(flatMap(-1552))
	if err != nil {
		t.Fatal(err)
	}
	s.game.geo = &region{tiles: map[[2]int32]*region{{22, 19}: tile}}
	dest := point{80304, 56241, -1500}
	m := &s.game.restart
	m.grid = map[xy]string{{22, 18}: "oren_castle_town"}
	m.towns = map[string][]point{"talking_island_town": {dest}}
	if s.canTownScroll(now) || len(m.town(position(s.selected), 0)) != 1 {
		t.Fatal("only restart may use the missing-town fallback")
	}
	m.towns["oren_castle_town"] = []point{{80304, 56241, -500}, dest}
	if opts := s.townScrollDestinations(now); len(opts) != 1 || opts[0] != dest {
		t.Fatalf("Oren spawns %v", opts)
	}
	for _, bot := range []bool{false, true} {
		s.worldBot = bot
		if !s.canTownScroll(now) {
			t.Fatalf("valid cast denied, bot=%v", bot)
		}
		s.arrival = &npcArrival{}
		if s.canTownScroll(now) {
			t.Fatal("awaiting teleport acknowledgement")
		}
		s.arrival = nil
		s.ready = now.Add(time.Second)
		if s.canTownScroll(now) {
			t.Fatal("busy")
		}
		s.ready = time.Time{}
	}
	for i, at := range []point{
		{-114000, -250000, -3000}, {-116000, -251000, -3000}, {-113000, -251000, -3000},
		{-85279, -47892, -11424}, {-84028, -51905, -11420}, {-79780, -52067, -11516},
		{-78454, -48202, -11392}, {-81861, -45465, -11440},
	} {
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = at.x, at.y, at.z
		m.grid[xy{(at.x >> 15) + 20, (at.y >> 15) + 18}] = "oren_castle_town"
		if s.canTownScroll(now) || s.canUseHomeScroll(now) != (i >= 3) {
			t.Errorf("incorrect 2013/2214 restrictions for zone %d", 10501+i)
		}
	}
}

func TestTownScrollStack(t *testing.T) {
	v := held{def: itemDef{stackable: true, handler: "ItemSkills", shotSkill: 2013, shotLevel: 1}}
	v.ObjectID, v.ItemID, v.EquippedSlot, v.Quantity = 3, 736, -1, 2
	if !validTownScroll(&v) || validTownScroll(nil) {
		t.Fatal("expected an actual scroll stack")
	}
	v.Quantity = 0
	if validTownScroll(&v) {
		t.Fatal("empty stack")
	}
	v.Quantity, v.def.shotSkill = 1, 2214
	if validTownScroll(&v) {
		t.Fatal("wrong skill")
	}
}
