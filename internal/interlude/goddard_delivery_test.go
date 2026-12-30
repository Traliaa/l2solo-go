package interlude

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"l2solo/internal/storage"
)

type deliveryCase struct {
	id    int32
	name  string
	route goddardDelivery
}

var deliveryCases = []deliveryCase{
	{13, "Q00013_ParcelDelivery", goddardDelivery{31274, 31539, 7263, 82656}},
	{14, "Q00014_WhereaboutsOfTheArchaeologist", goddardDelivery{31263, 31538, 7253, 113228}},
}

func TestGoddardDeliveryStages(t *testing.T) {
	for _, tc := range deliveryCases {
		r := tc.route
		accept := fmt.Sprintf("%d-2.htm", r.sender)
		finish := fmt.Sprintf("%d-1.htm", r.recipient)
		for _, v := range []struct {
			npc, level, stage, next int32
			event                   string
		}{
			{r.sender, 73, 0, 0, accept}, {r.sender, 74, 0, 1, accept}, {r.sender, 74, 1, 1, accept},
			{r.sender, 74, 1, 1, finish}, {r.recipient, 74, 0, 0, finish}, {r.recipient, 74, 1, -1, finish},
		} {
			x := dwarfStep{q: tc.id, n: v.npc, level: v.level, stage: v.stage, action: v.event, delta: map[int32]int32{}}
			x.resolve()
			if x.stage != v.next || x.xp != 0 || x.sp != 0 {
				t.Fatal(tc.name, v, x)
			}
			switch v.next {
			case v.stage:
				if len(x.delta) > 0 {
					t.Fatal("unexpected item change", x)
				}
			case 1:
				if x.delta[r.item] != 1 {
					t.Fatal("wrong delivery", x)
				}
			case -1:
				if x.delta[57] != r.adena {
					t.Fatal("wrong payout", x)
				}
			}
		}
	}
}

func TestGoddardDeliveryPostgres(t *testing.T) {
	root := os.Getenv("TEST_CT0_DELIVERIES")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.dwarves == nil {
		t.Fatal("missing Goddard quests")
	}
	for _, tc := range deliveryCases {
		t.Run(tc.name, func(t *testing.T) { checkDelivery(t, p, tc) })
	}
}

func checkDelivery(t *testing.T, p gamePack, tc deliveryCase) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	ctx, _, db, c := quest404Database(t)
	g := &Game{gamePack: p, db: db, q: storage.New(db)}
	var s *play
	login := func(level int) {
		t.Helper()
		if s != nil {
			s.leave()
		}
		if level > 0 {
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
			must(err)
		}
		s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		if !s.inside {
			t.Fatal("login failed")
		}
	}
	login(73)
	defer func() { s.leave() }()
	r := tc.route
	prefix := "Script " + tc.name + " "
	accept := prefix + fmt.Sprintf("%d-2.htm", r.sender)
	action := fmt.Sprintf("%d-1.htm", r.recipient)
	finish := prefix + action
	click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
	page := func(id int32, num int) {
		t.Helper()
		name := fmt.Sprintf("%d-%d.htm", id, num)
		if s.page == "" || s.page != p.dwarves.pages[tc.id][name] {
			t.Fatalf("expected %s, got %.130s", name, s.page)
		}
	}
	visit := func(id int32) { t.Helper(); visitServiceNPC(t, s, id); click("Script") }
	visit(r.sender)
	page(r.sender, 1)
	click(accept)
	login(74)
	money, xp, sp := s.count(57), s.selected.Xp, s.selected.Sp
	// Carry both deliveries through cancellation, rollback and relogin.
	if tc.id == 14 {
		visit(31274)
		click("Script Q00013_ParcelDelivery 31274-2.htm")
		login(0)
	}
	check := func(stage, qty int32) {
		t.Helper()
		if tc.id == 14 && (s.journal[13] != 1 || s.count(7263) != 1) {
			t.Fatal("quest 14 changed the parcel")
		}
		var total int32
		for _, v := range s.bag() {
			if v.ItemID == r.item {
				total += v.Quantity
			}
		}
		if s.journal[tc.id] != stage || total != qty || s.count(57) != money || s.selected.Xp != xp || s.selected.Sp != sp {
			t.Fatalf("stage %d, items %d, adena %d (want %d), XP %d SP %d", s.journal[tc.id], total, s.count(57), money, s.selected.Xp, s.selected.Sp)
		}
	}
	check(0, 0)
	start := func() {
		t.Helper()
		visit(r.sender)
		page(r.sender, 0)
		click(finish)
		check(0, 0)
		click(accept)
		page(r.sender, 2)
		click(accept)
		login(0)
		check(1, 1)
		visit(r.sender)
		page(r.sender, 2)
	}
	start()
	must(s.process(ctx, packet{0x64}.ints(tc.id)))
	login(0)
	check(0, 0)
	start()
	visit(r.recipient)
	page(r.recipient, 0)
	owner := s.user
	s.user = "wrong_owner"
	click(finish)
	s.user = owner
	check(1, 1)
	if os.Getenv("TEST_CT0_DELIVERY_FAILURE") == "1" {
		_, err := db.ExecContext(ctx, fmt.Sprintf("ALTER TABLE interlude_items ADD CONSTRAINT delivery_refuse CHECK (character_id<>%d OR item_id<>57 OR quantity<=%d) NOT VALID", c.id, money))
		must(err)
		failure := s.process(ctx, packet{0x21}.text(finish))
		_, err = db.ExecContext(ctx, "ALTER TABLE interlude_items DROP CONSTRAINT delivery_refuse")
		must(err)
		if failure == nil || !strings.Contains(failure.Error(), "delivery_refuse") {
			t.Fatal("expected DB refusal", failure)
		}
		login(0)
		check(1, 1)
		visit(r.recipient)
		page(r.recipient, 0)
	}
	click(finish)
	page(r.recipient, 1)
	click(finish)
	money += r.adena
	check(-1, 0)
	s.journal[tc.id] = 1
	if err := s.runDwarf(&dwarfStep{q: tc.id, n: r.recipient, action: action}); !errors.Is(err, errRefused) {
		t.Fatal("stale claim", err)
	}
	login(0)
	check(-1, 0)
	visit(r.sender)
	if s.page != p.stories["alreadycompleted"] {
		t.Fatal("missing completion")
	}
	click(accept)
	click(finish)
	login(0)
	check(-1, 0)
	if tc.id == 14 {
		visit(31539)
		click("Script Q00013_ParcelDelivery 31539-1.htm")
		login(0)
		if s.count(57) != money+82656 || s.journal[13] != -1 || s.journal[14] != -1 || s.count(7263) != 0 || s.count(7253) != 0 {
			t.Fatal("combined payout")
		}
	}
}
