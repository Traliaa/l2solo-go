package interlude

import (
	"fmt"
	"os"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestBabyReconnect(t *testing.T) {
	root := os.Getenv("TEST_CT0_FAMILY")
	if root == "" {
		t.Skip("requires private CT0 pack and disposable PostgreSQL")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []int32{42, 43, 44} {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			r := familyRoutes[id]
			ctx, _, db, c := quest404Database(t)
			g := &Game{gamePack: p, db: db, q: storage.New(db), reference: time.Now()}
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			var control int32
			must(db.QueryRowContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1) RETURNING object_id", c.id, r.control).Scan(&control))
			var s *play
			login := func() {
				t.Helper()
				if s != nil {
					s.leave()
				}
				s = &play{game: g, user: c.owner, ctx: ctx, stream: &stream{Conn: &packetSink{}}}
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				if !s.inside || s.itemObject(r.control) != control || s.count(r.control) != 1 {
					t.Fatal("missing control on login")
				}
			}
			login()
			defer func() { s.leave() }()
			t.Logf("career=%t gludio=%t", s.career != nil, g.gludio != nil)
			call := func() { t.Helper(); must(s.process(ctx, packet{0x14}.ints(control, 0))) }
			call()
			if s.petControl != control {
				t.Fatal("initial summon")
			}
			if s.career != nil {
				must(s.changePet(func(row *petRow) error { row.Hp -= 7; row.Mp -= 3; return nil }))
			} else {
				s.companion.hp -= 7
				s.companion.mp -= 3
				must(s.persistPet(time.Now(), true))
			}
			vitals := func() (int32, int32) {
				if s.career != nil {
					return s.career.pet.hp, s.career.pet.mp
				}
				return s.companion.hp, s.companion.mp
			}
			hp, mp := vitals()
			check := func(active bool) {
				t.Helper()
				var rows int
				var matched bool
				must(db.QueryRowContext(ctx, `SELECT count(*),coalesce(bool_and(control_id=$2 AND item_id=$3 AND hp=$4 AND mp=$5 AND active=$6),false)
 FROM interlude_profession_pets WHERE character_id=$1`, c.id, control, r.control, hp, mp, active).Scan(&rows, &matched))
				if rows != 1 || !matched {
					t.Fatalf("invalid stored pet rows=%d active=%t hp=%d mp=%d", rows, active, hp, mp)
				}
				if !active {
					if s.pet.id != 0 || s.petControl != 0 {
						t.Fatal("dismissed pet present")
					}
					return
				}
				h, m := vitals()
				if s.pet.id == 0 || s.actor.view.Load().pet.id != s.pet.id || s.petControl != control || s.pet.template.npc.ID != r.baby || h != hp || m != mp {
					t.Fatalf("active pet mismatch control=%d want %d hp/mp=%d/%d want %d/%d", s.petControl, control, h, m, hp, mp)
				}
			}
			check(true)
			for range 2 {
				login()
				check(true)
				buf := &s.Conn.(*packetSink).buf
				infos := 0
				for buf.Len() > 0 {
					if buf.Len() < 2 {
						t.Fatal("short header")
					}
					size := int(le.Uint16(buf.Next(2))) - 2
					if size < 1 || size > buf.Len() {
						t.Fatal("invalid frame")
					}
					frame := buf.Next(size)

					if frame[0] == 0xb1 {
						infos++
						if size < 13 || int32(le.Uint32(frame[5:])) != s.pet.id || int32(le.Uint32(frame[9:])) != 1000000+r.baby {
							t.Fatal("wrong PetInfo")
						}
					}
				}
				if infos != 1 {
					t.Fatal("PetInfo count", infos)
				}
				original := s.pet.id
				call()
				if s.pet.id != original {
					t.Fatal("duplicate summon")
				}
				check(true)
				must(s.process(ctx, packet{0x45}.ints(19, 0).bytes(0)))
				check(false)
				login()
				check(false)
				call()
				check(true)
			}
		})
	}
}
