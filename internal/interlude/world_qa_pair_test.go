package interlude

import (
	"bytes"
	"errors"
	"testing"
)

func TestQAPairedUpgrade(t *testing.T) {
	for _, flag := range []string{"0", "1"} {
		t.Setenv("L2SOLO_BARTZ_GEAR", flag)
		for _, tc := range []struct{ slot, mask, power int32 }{{1, 6, 24}, {4, 48, 16}} {
			piece := func(power int32) itemDef {
				return itemDef{slot: tc.slot, mask: tc.mask, category: 2, price: power * 10, stats: map[string]int32{"mDef": power}}
			}
			for _, weak := range []int{0, 1} {
				s := bartzGearFixture(56, piece(tc.power), piece(tc.power), piece(tc.power))
				b := s.bag()
				b[0].EquippedSlot, b[1].EquippedSlot = tc.slot, tc.slot+1
				b[weak].def = piece(10)
				if got := s.gearUpgrade(); got != [2]int32{3, 0}[weak] {
					t.Fatal("ordinary bot", tc, weak, got)
				}
				s.qaPilot = true
				if s.gearUpgrade() != 3 || s.candidateScore()(3) <= 0 {
					t.Fatal("missed upgrade", flag, tc, weak)
				}
				want := []packet{packet{0x14}.ints(3, 0)}
				if weak == 1 {
					want = append([]packet{packet{0x11}.ints(tc.slot + 1)}, want...)
				}
				err := s.wearUpgrade(3, func(p packet) error {
					if len(want) == 0 || !bytes.Equal(p, want[0]) {
						t.Fatal("command", tc, weak, p)
					}
					want = want[1:]
					if p[0] == 0x11 {
						b[1].EquippedSlot = -1
						return nil
					}
					// UseItem replaces the first unless only the second is free.
					pos := 0
					if b[0].EquippedSlot == tc.slot && b[1].EquippedSlot < 0 {
						pos = 1
					}
					b[pos].EquippedSlot = -1
					b[2].EquippedSlot = tc.slot + int32(pos)
					return nil
				})
				if err != nil || len(want) > 0 || b[weak].EquippedSlot != -1 || b[1-weak].EquippedSlot != tc.slot+int32(1-weak) || b[2].EquippedSlot != tc.slot+int32(weak) || s.gearUpgrade() != 0 || s.candidateScore()(3) != 0 {
					t.Fatal("pair", tc, weak, err, b)
				}
			}
		}
	}
}

func TestQAPairRefusal(t *testing.T) {
	for _, fail := range []int{1, 2, 3} {
		s := bartzGearFixture(56, itemDef{}, itemDef{}, itemDef{})
		s.qaPilot = true
		b := s.bag()
		for i, power := range []int32{24, 10, 24} {
			b[i].def = itemDef{category: 2, slot: 1, mask: 6, stats: map[string]int32{"mDef": power}}
		}
		b[0].EquippedSlot, b[1].EquippedSlot = 1, 2
		calls := 0
		err := s.wearUpgrade(3, func(p packet) error {
			calls++
			switch calls {
			case 1:
				if fail != 1 {
					b[1].EquippedSlot = -1
				}
			case 2:
				if fail == 3 {
					return errPacket
				}
			case 3:
				if !bytes.Equal(p, packet{0x14}.ints(2, 0)) {
					t.Fatal("restore", p)
				}
				b[1].EquippedSlot = 2
			default:
				t.Fatal("unexpected retry")
			}
			return nil
		})
		if fail == 3 {
			if !errors.Is(err, errPacket) || calls != 2 || b[1].EquippedSlot != -1 {
				t.Fatal("uncertain commit", calls, err)
			}
			continue
		}
		if err != nil || fail == 1 && calls != 1 || fail == 2 && calls != 3 || b[0].EquippedSlot != 1 || b[1].EquippedSlot != 2 || b[2].EquippedSlot != -1 {
			t.Fatal("refusal", fail, calls, err)
		}
	}
}

func TestQAPairDoubleRefusal(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_GEAR", "0")
	for _, result := range []string{"restored", "refused", "occupied", "changed", "missing"} {
		s := bartzGearFixture(56, itemDef{}, itemDef{}, itemDef{})
		s.qaPilot = true
		b := s.bag()
		for i, power := range []int32{24, 10, 24} {
			b[i].def = itemDef{category: 2, slot: 1, mask: 6, stats: map[string]int32{"mDef": power}}
		}
		b[0].EquippedSlot, b[1].EquippedSlot = 1, 2
		calls := 0
		err := s.wearUpgrade(3, func(p packet) error {
			calls++
			if calls == 1 {
				b[1].EquippedSlot = -1
			}
			return nil
		})
		if err != nil || calls != 3 || s.qaPair.restore.ObjectID != 2 || !s.qaPair.blocked[3] {
			t.Fatal("missing recovery", err, calls, s.qaPair)
		}
		switch result {
		case "occupied":
			b[2].EquippedSlot = 2
		case "changed":
			b[0].ObjectID = 4
		case "missing":
			b[1].ObjectID = 5
		}
		for range 3 {
			if err := s.retryQAPair(func(p packet) error {
				calls++
				if !bytes.Equal(p, packet{0x14}.ints(2, 0)) {
					t.Fatal(p)
				}
				if result == "restored" {
					b[1].EquippedSlot = 2
				}
				return nil
			}); err != nil {
				t.Fatal(err)
			}
		}
		if s.qaPair.restore.ObjectID != 0 || b[0].EquippedSlot != 1 {
			t.Fatal(result)
		}
		switch result {
		case "restored", "refused":
			if calls != 4 || (b[1].EquippedSlot == 2) != (result == "restored") || s.gearUpgrade() != 0 {
				t.Fatal(result, calls, s.qaPair)
			}
		default:
			if calls != 3 {
				t.Fatal("stale recovery", result, calls)
			}
		}
	}
}
