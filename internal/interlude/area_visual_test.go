package interlude

import (
	"bytes"
	"slices"
	"strconv"
	"testing"
	"time"
)

func areaVisualFixture(t *testing.T, id int32, count int) (*play, *play, time.Time) {
	t.Helper()
	s, w, n := animationFixture(t)
	cls := s.game.classes[0]
	cls.mSpeed, cls.mAtk, cls.mp = 333, 30, 500
	s.game.classes[0] = cls
	s.mp, s.health, s.target = 500, 100, n.id
	n.data.Stats.Defence.Magic = 50
	n.hp, n.maxHP = 10000, 10000
	if count == 0 {
		delete(s.visible, n.id)
		s.target = 0
	}
	if count == 2 {
		other := &npc{id: 43, point: n.point, data: n.data, hp: 10000, maxHP: 10000}
		other.y += 15
		s.visible[other.id], w.visible[other.id] = other, other
	}
	skill := &attackSkill{id: id, rank: 1, hit: 4000, initial: 6, cost: 23, reach: 500, escape: 1000, area: 200, aura: id == 1171, power: 13, magicLevel: 20, element: 0}
	s.learned = []skillDefinition{{ID: id, DisplayID: id, DisplayLevel: 1, MagicKind: "1", Attack: skill}}
	now := time.Now()
	if err := s.processAt(s.ctx, packet{0x2f}.ints(id, 0).bytes(0), now); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 1 || len(s.pending[0].targets) != count || s.mp != 494 {
		t.Fatal("cast start", s.mp, len(s.pending))
	}
	return s, w, now
}

func areaVisualStep(t *testing.T, s *play) {
	t.Helper()
	if len(s.pending) != 1 {
		t.Fatal("pending", len(s.pending))
	}
	h := s.pending[0]
	s.pending = nil
	if err := s.elementImpact(h, h.at, func(int) int { return 0 }); err != nil {
		t.Fatal(err)
	}
}

func TestAreaVisualStart(t *testing.T) {
	for _, tc := range []struct {
		name  string
		id    int32
		count int
	}{
		{"flame", 1181, 2}, {"aura", 1171, 2}, {"empty", 1171, 0}, {"one", 1171, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, w, now := areaVisualFixture(t, tc.id, tc.count)
			target := s.actor.id
			if tc.id == 1181 {
				target = 42
			}
			launch := packet{0x76}.ints(s.actor.id, tc.id, 1, int32(tc.count))
			for _, n := range s.pending[0].targets {
				launch = launch.ints(n.id)
			}
			own := peerPackets(t, s, 0x48, 0x76, 0x6d, 14)
			if !bytes.HasPrefix(own[0], packet{0x48}.ints(s.actor.id, target, tc.id, 1, 4000)) || !bytes.Equal(own[1], launch) || !bytes.Equal(own[2], packet{0x6d}.ints(0, 4000, 4000)) {
				t.Fatal("cast packets", own)
			}
			if err := w.flushAnimations(); err != nil {
				t.Fatal(err)
			}
			seen := peerPackets(t, w, 0x48, 0x76)
			if !bytes.Equal(own[0], seen[0]) || !bytes.Equal(launch, seen[1]) {
				t.Fatal("observer")
			}
			if s.pending[0].at.Sub(now) != 3600*time.Millisecond {
				t.Fatal("validation time")
			}
			areaVisualStep(t, s)
			if s.mp != 494 {
				t.Fatal("early MP")
			}
			peerPackets(t, s)
			if len(s.pending) != 1 || !s.pending[0].at.Equal(s.ready) {
				t.Fatal("impact time")
			}
			areaVisualStep(t, s)
			peerPackets(t, s, 14)
			if s.mp != 471 || len(s.pending) != 0 {
				t.Fatal("MP", s.mp)
			}
			for _, n := range s.visible {
				if n.hp >= 10000 {
					t.Fatal("missed hit")
				}
			}
			if err := w.flushAnimations(); err != nil {
				t.Fatal(err)
			}
			peerPackets(t, w)
		})
	}
}

func TestAreaVisualVisibility(t *testing.T) {
	for _, mode := range []string{"hidden", "dead", "replaced", "primary", "despawn"} {
		t.Run(mode, func(t *testing.T) {
			s, w, _ := areaVisualFixture(t, 1181, 2)
			switch mode {
			case "despawn":
				w.hp = map[int32]int32{42: -1}
			case "primary":
				delete(w.visible, 42)
			case "hidden":
				delete(w.visible, 43)
			case "dead":
				w.hp = map[int32]int32{43: 0}
			case "replaced":
				w.visible[43] = &npc{id: 43}
			}
			if err := w.flushAnimations(); err != nil {
				t.Fatal(err)
			}
			if mode == "primary" || mode == "despawn" {
				peerPackets(t, w)
				return
			}
			seen := peerPackets(t, w, 0x48, 0x76)
			if !bytes.Equal(seen[1], packet{0x76}.ints(s.actor.id, 1181, 1, 1, 42)) {
				t.Fatal("hidden target leaked", seen[1])
			}
		})
	}
}

func TestAreaVisualRevalidation(t *testing.T) {
	s, w, _ := areaVisualFixture(t, 1181, 2)
	peerPackets(t, s, 0x48, 0x76, 0x6d, 14)
	s.visible[42].x += 1500
	areaVisualStep(t, s)
	if !slices.Equal(s.pending[0].targets, []*npc{s.visible[43]}) {
		t.Fatal("range filtering")
	}
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	seen := peerPackets(t, w, 0x48, 0x76)
	if !bytes.Equal(seen[1], packet{0x76}.ints(s.actor.id, 1181, 1, 2, 42, 43)) {
		t.Fatal("mutated launch list")
	}
	areaVisualStep(t, s)
	if s.visible[42].hp != 10000 || s.visible[43].hp >= 10000 {
		t.Fatal("wrong damage")
	}
}

func TestAreaVisualLethal(t *testing.T) {
	s, w, _ := areaVisualFixture(t, 1181, 2)
	s.writes = &pulseWrites{}
	n := s.visible[42]
	n.hp = 2
	peerPackets(t, s, 0x48, 0x76, 0x6d, 14)
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, w, 0x48, 0x76)
	areaVisualStep(t, s)
	if n.hp != 2 || s.mp != 494 {
		t.Fatal("early hit")
	}
	areaVisualStep(t, s)
	if len(s.writes.kills) != 1 {
		t.Fatal("kill count", len(s.writes.kills))
	}
	if err := s.writes.kills[0].settle(nil); err != nil {
		t.Fatal(err)
	}
	if n.hp != 0 || s.mp != 471 || s.visible[43].hp >= 10000 {
		t.Fatal("lethal hit", n.hp, s.mp)
	}
	peerPackets(t, s, 14)
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, w)
}

func TestAreaVisualInterrupt(t *testing.T) {
	s, w, now := areaVisualFixture(t, 1181, 2)
	if err := s.processAt(s.ctx, packet{0x37}.short(0), now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, s, 0x48, 0x76, 0x6d, 14, 0x49, 0x25, 0x2a)
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, w, 0x48, 0x76, 0x49)
	if s.mp != 494 || len(s.pending) != 0 || s.visible[42].hp != 10000 {
		t.Fatal("cancel")
	}
}

func TestAreaVisualPack(t *testing.T) {
	load := packShieldSkill(t)
	for _, id := range []int32{1167, 1176, 1181, 1295, 1296, 1298, 1367, 1381, 1382, 1072, 1417, 1101, 1104, 1108, 1171, 1208, 1209, 1210, 1213, 1246, 1247, 1248, 1272, 1273, 1344, 1345, 1360, 1361, 1366, 1399, 1096, 1099, 1174, 1383, 1384, 1385, 1049} {
		d := load(id, 1)
		skill, err := d.resolveAttack(1)
		if err != nil || skill == nil {
			t.Fatalf("%d: %v", id, err)
		}
		want := d.TargetKind == "AURA" || d.TargetKind == "FRONT_AREA" || d.TargetKind == "AREA" && id != 1049
		if d.TargetKind == "AURA" {
			checkEmptyAuraRanks(t, d)
		}
		if skill.area == 0 || d.MagicKind != "1" || skill.fixedAreaMagic() != want {
			t.Fatal(id, d.TargetKind)
		}
	}
}

func checkEmptyAuraRanks(t *testing.T, d skillDefinition) {
	t.Helper()
	ranks, err := strconv.Atoi(d.Ranks)
	if err != nil || ranks < 1 {
		t.Fatal(d.ID, d.Ranks)
	}
	s, w, n := animationFixture(t)
	delete(s.visible, n.id)
	cls := s.game.classes[0]
	cls.mSpeed, cls.mp = 333, 500
	s.game.classes[0] = cls
	s.health = 100
	now := time.Now()
	for rank := int32(1); rank <= int32(ranks); rank++ {
		skill, err := d.resolveAttack(rank)
		if err != nil || !skill.aura {
			t.Fatal(d.ID, rank, err)
		}
		if d.ID == 1171 && rank == 1 && (skill.initial != 10 || skill.cost != 40 || skill.hit != 4000) {
			t.Fatal("Blazing Circle rank 1 costs")
		}
		if skill.consumeID != 0 {
			// 1417 needs a spirit ore transaction. Start this check after payment.
			s.mp = 500 - skill.initial
			s.pending = []impact{{spell: skill, launch: true, announced: true, at: now}}
		} else {
			now = now.Add(time.Hour)
			s.mp = 500
			s.learned = []skillDefinition{{ID: d.ID, DisplayID: d.ID, DisplayLevel: rank, MagicKind: "1", Attack: skill}}
			if err := s.processAt(s.ctx, packet{0x2f}.ints(d.ID, 0).bytes(0), now); err != nil {
				t.Fatal(err)
			}
			own := peerPackets(t, s, 0x48, 0x76, 0x6d, 14)
			if !bytes.Equal(own[1], packet{0x76}.ints(s.actor.id, d.ID, rank, 0)) || s.mp != 500-skill.initial {
				t.Fatal("empty start", d.ID, rank, s.mp)
			}
			if err := w.flushAnimations(); err != nil {
				t.Fatal(err)
			}
			peerPackets(t, w, 0x48, 0x76)
		}
		areaVisualStep(t, s)
		if len(s.pending) != 1 || s.mp != 500-skill.initial {
			t.Fatal("launch", d.ID, rank, s.mp)
		}
		peerPackets(t, s)
		areaVisualStep(t, s)
		if len(s.pending) != 0 || s.mp != 500-skill.initial-skill.cost {
			t.Fatal("impact", d.ID, rank, s.mp)
		}
		peerPackets(t, s, 14)
	}
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, w)
	t.Logf("AURA %d: %d ranks", d.ID, ranks)
}

func TestAreaVisualLostTargets(t *testing.T) {
	for _, id := range []int32{1171, 1181} {
		s, w, _ := areaVisualFixture(t, id, 2)
		peerPackets(t, s, 0x48, 0x76, 0x6d, 14)
		delete(s.visible, 42)
		s.visible[43].x += 1500
		areaVisualStep(t, s)
		if len(s.pending) != 0 || s.mp != 494 {
			t.Fatal("lost targets", id, s.mp)
		}
		peerPackets(t, s, 0x49)
		if err := w.flushAnimations(); err != nil {
			t.Fatal(err)
		}
		peerPackets(t, w, 0x48, 0x76, 0x49)
	}
}

func TestAreaVisualEmptyInterrupt(t *testing.T) {
	s, w, now := areaVisualFixture(t, 1171, 0)
	areaVisualStep(t, s)
	if err := s.processAt(s.ctx, packet{0x37}.short(0), now.Add(3650*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if len(s.pending) != 0 || s.mp != 494 {
		t.Fatal("interrupted", s.mp)
	}
	peerPackets(t, s, 0x48, 0x76, 0x6d, 14, 0x49, 0x25, 0x2a)
	if err := w.flushAnimations(); err != nil {
		t.Fatal(err)
	}
	peerPackets(t, w, 0x48, 0x76, 0x49)
}

func TestAreaVisualEmptyRejection(t *testing.T) {
	for _, id := range []int32{1181, 1049, 1171} {
		s, w, _ := animationFixture(t)
		s.health, s.mp = 100, 100
		skill := &attackSkill{id: id, rank: 1, area: 200, aura: id != 1181, cost: 40}
		if id == 1171 {
			s.mp = 39
		}
		before := s.mp
		s.pending = []impact{{spell: skill, launch: true, at: time.Now()}}
		areaVisualStep(t, s)
		if s.mp != before || len(s.pending) != 0 {
			t.Fatal("unexpected empty cast", id)
		}
		peerPackets(t, s, 0x49)
		if err := w.flushAnimations(); err != nil {
			t.Fatal(err)
		}
		peerPackets(t, w, 0x49)
	}
}
