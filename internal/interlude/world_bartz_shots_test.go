package interlude

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"testing"
	"time"

	"l2solo/internal/storage"
)

type shotDebits struct {
	storage.DBTX
	debits []int32
	reject bool
}

func (d *shotDebits) ExecContext(_ context.Context, _ string, args ...any) (sql.Result, error) {
	if d.reject {
		return driver.RowsAffected(0), nil
	}
	d.debits = append(d.debits, args[len(args)-1].(int32))
	return driver.RowsAffected(1), nil
}

func shotHunter(t *testing.T, class int32, grade string) (*play, *shotDebits) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_SHOTS", "1")
	t.Setenv("L2SOLO_BARTZ_STOCK", "0")
	s := stockHunter(t, 100000, 1)
	s.game.classes[class] = s.game.classes[0]
	s.selected.ClassID = class
	d := &shotDebits{}
	s.game.q = storage.New(d)
	s.bags[1] = append(s.bags[1], held{storage.InterludeItem{ItemID: 6701, ObjectID: 4, EquippedSlot: 7, Quantity: 1}, itemDef{slot: 7, grade: grade, ss: 2, sps: 1}})
	return s, d
}

func addHuntShot(s *play, id, qty int32, grade, handler string) {
	def := itemDef{grade: grade, price: 2, handler: handler, shotSkill: 2039, shotLevel: 1, stackable: true}
	s.game.defs[id] = def
	if qty > 0 {
		s.bags[1] = append(s.bags[1], held{storage.InterludeItem{ItemID: id, ObjectID: id + 10000, EquippedSlot: -1, Quantity: qty}, def})
	}
}

func TestBartzShotsSelection(t *testing.T) {
	for i, grade := range []string{"", "D", "C", "B", "A", "S"} {
		for _, class := range []int32{0, 12, 94} {
			s, _ := shotHunter(t, class, grade)
			ss := []int32{1835, 1463, 1464, 1465, 1466, 1467}[i]
			sp := []int32{2509, 3948, 3949, 3950, 3951, 3952}[i]
			addHuntShot(s, 6535, 100, grade, "SoulShots")
			addHuntShot(s, 100, 100, grade, "SoulShots")
			addHuntShot(s, 101, 100, grade, "SpiritShot")
			addHuntShot(s, ss, 4, grade, "SoulShots")
			addHuntShot(s, sp, 4, grade, "BlessedSpiritShot")
			want := ss
			if class != 0 {
				want = sp
			}
			if got := s.pouchItem(s.shotPouch()); got != want {
				t.Fatal(grade, class, want, got)
			}
			s.bags[1][2].def.bow = true
			if got := s.pouchItem(s.shotPouch()); got != ss {
				t.Fatal("bow", grade, class, got)
			}
		}
	}
}

func TestBartzShotsActivation(t *testing.T) {
	s, d := shotHunter(t, 0, "B")
	addHuntShot(s, 1463, 100, "D", "SoulShots")
	addHuntShot(s, 1465, 4, "B", "SoulShots")
	addHuntShot(s, 3950, 2, "B", "BlessedSpiritShot")
	now := time.Now()
	for range 2 {
		if err := s.enableHuntShots(now); err != nil {
			t.Fatal(err)
		}
	}
	if s.shots.auto[1] != 1465 || s.shots.loaded[1] != 1465 || len(d.debits) != 1 || d.debits[0] != 2 || s.count(1465) != 2 || s.count(1463) != 100 {
		t.Fatal(s.shots, d.debits)
	}
	if err := s.reload(1); err != nil || s.count(1465) != 0 || len(d.debits) != 2 {
		t.Fatal("reload", err)
	}
	if err := s.enableHuntShots(now); err != nil || s.shots.auto[1] != 0 || s.shots.loaded[1] != 1465 {
		t.Fatal("last paid charge", s.shots, err)
	}
	s.bags[1][2].def.grade = "D"
	if err := s.enableHuntShots(now); err != nil || s.shots.loaded[1] != 1463 || s.count(1463) != 98 || s.count(3950) != 2 {
		t.Fatal("switch", s.shots, err)
	}
	s.bags[1][2].EquippedSlot = -1
	if err := s.enableHuntShots(now); err != nil || s.shots != (shots{}) {
		t.Fatal("disarm", s.shots, err)
	}
}

func TestBartzShotsMagic(t *testing.T) {
	s, d := shotHunter(t, 12, "B")
	addHuntShot(s, 1465, 5, "B", "SoulShots")
	addHuntShot(s, 2512, 8, "B", "SpiritShot")
	addHuntShot(s, 3950, 1, "B", "BlessedSpiritShot")
	now := time.Now()
	if err := s.enableHuntShots(now); err != nil || s.shots.loaded[2] != 3950 || len(d.debits) != 1 || d.debits[0] != 1 {
		t.Fatal("mage", err, s.shots)
	}
	if err := s.enableHuntShots(now); err != nil || s.shots.auto[2] != 2512 || s.count(2512) != 8 {
		t.Fatal("paid shot replaced", err)
	}
	if err := s.reload(2); err != nil || s.shots.loaded[2] != 2512 || s.count(2512) != 7 {
		t.Fatal("spiritshot fallback", err)
	}
}

func TestBartzShotsIneligible(t *testing.T) {
	for _, name := range []string{"no cost", "no charges", "fishing", "dead", "pending", "another owner", "no flag", "rejected debit"} {
		t.Run(name, func(t *testing.T) {
			s, d := shotHunter(t, 0, "B")
			addHuntShot(s, 1465, 1, "B", "SoulShots")
			addHuntShot(s, 6535, 20, "B", "SoulShots")
			if name != "no charges" && name != "fishing" {
				s.findItem(1465).Quantity = 4
			}
			before := s.count(1465)
			switch name {
			case "no cost":
				s.bags[1][2].def.ss = 0
			case "dead":
				s.health = 0
			case "pending":
				s.pending = []impact{{}}
			case "another owner":
				s.actor.owner = "other"
			case "no flag":
				t.Setenv("L2SOLO_BARTZ_SHOTS", "0")
			case "rejected debit":
				d.reject = true
			}
			err := s.bartzShots(time.Now())
			if (err != nil) != (name == "rejected debit") || s.shots.loaded[1] != 0 || len(d.debits) != 0 || s.count(1465) != before {
				t.Fatal(err, s.shots, d.debits)
			}
		})
	}
}

func TestBartzShotsMerchant(t *testing.T) {
	s, _ := shotHunter(t, 0, "B")
	addHuntShot(s, 1465, 100, "B", "SoulShots")
	addHuntShot(s, 1463, 0, "D", "SoulShots")
	n := &npc{id: 7, data: &npcData{ID: 30101, Type: "Merchant"}, point: point{x: 1000}}
	s.game.shops = map[int32]storeList{89: {NPCs: []int32{30101}, Items: []product{{ID: 1463}, {ID: 1465}}}}
	s.game.tax = map[int32]int32{7: 50}
	m := &courseMap{stores: []townStore{{n, 89}}}
	if plan := s.townSupplies(m).restock; plan == nil || plan.vendor != n || plan.cart[1].id != 1465 || plan.cart[1].count != 2900 || plan.cart[1].price != 3 {
		t.Fatal("taxed refill", plan)
	}
	s.findItem(1465).Quantity = 301
	if s.townSupplies(m).restock != nil {
		t.Fatal("premature trip")
	}
	s.findItem(1465).Quantity = 300
	s.findItem(57).Quantity = 3100
	if s.townSupplies(m).restock != nil {
		t.Fatal("small purchase")
	}
	s.findItem(1465).Quantity = 1
	if plan := s.townSupplies(m).restock; plan == nil || plan.cart[1].count != 32 {
		t.Fatal("reserve and whole charges", plan)
	}
	s.findItem(57).Quantity = 3000
	if s.townSupplies(m).restock != nil {
		t.Fatal("reserve spent")
	}
}
