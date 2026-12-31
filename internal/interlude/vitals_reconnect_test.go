package interlude

import (
	"bytes"
	"database/sql"
	"math"
	"testing"
	"time"
)

func TestCharacterVitalsOnReentry(t *testing.T) {
	g := &Game{}
	g.classes = roster{0: {hp: 100, cp: 80}}
	for _, tc := range []struct {
		valid                  bool
		hp, cp, wantHP, wantCP float64
	}{
		{false, 0, 0, 100, 80}, {true, 0, 0, 0, 0}, {true, 0.499, 13.75, 0, 13.75}, {true, 0.5, 0, 0.5, 0}, {true, 117, 91, 100, 80},
	} {
		c := character{ObjectID: 1, CurrentHp: sql.NullFloat64{Valid: tc.valid, Float64: tc.hp}, CurrentCp: sql.NullFloat64{Valid: tc.valid, Float64: tc.cp}}
		s := &play{game: g, selected: &c}
		s.health = 100
		s.restoreVitals()
		if s.health != tc.wantHP || s.fieldCP != tc.wantCP || s.currentNobleCP(s.base()) != int32(tc.wantCP) {
			t.Fatal(tc, s.health, s.fieldCP)
		}
		want := tc.hp
		if !tc.valid {
			want = 100
		}
		list := g.classes.selection([]character{c}, 0, nil)
		chosen := g.classes.selected(c, 0, 0)
		for _, p := range []packet{list[5:], chosen[1:]} {
			if got := math.Float64frombits(le.Uint64(p[48:])); got != want {
				t.Fatal("HP selection", tc, got)
			}
		}
	}
}

func checkVitalsRestart(t *testing.T, s *play, reader *sql.DB) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	id := s.selected.ObjectID
	restart := func(hp, cp float64) {
		t.Helper()
		must(s.process(s.ctx, packet{0x46}))
		var h, c float64
		must(reader.QueryRowContext(s.ctx, "SELECT current_hp,current_cp FROM interlude_characters WHERE object_id=$1", id).Scan(&h, &c))
		if h != hp || c != cp {
			t.Fatal("vitals SQL", h, c, hp, cp)
		}
		must(s.process(s.ctx, packet{13}.ints(0)))
		sink := &s.Conn.(*packetSink).buf
		sink.Reset()
		must(s.process(s.ctx, packet{3}))
		if s.health != hp || s.fieldCP != cp {
			t.Fatal("vitals restored", s.health, s.fieldCP, hp, cp)
		}
		// Inspect the actual EnterWorld frames before another command.
		var p []byte
		deaths := 0
		for sink.Len() > 0 {
			if sink.Len() < 3 {
				t.Fatal("short login frame")
			}
			size := int(le.Uint16(sink.Next(2))) - 2
			if size < 1 || size > sink.Len() {
				t.Fatal("login frame length", size)
			}
			msg := sink.Next(size)
			switch msg[0] {
			case 4:
				p = msg
			case 6:
				deaths++
				if !bytes.Equal(msg, packet{6}.ints(id, 1, 0, 0, 0, 0, 0)) {
					t.Fatal("death options")
				}
			}
		}
		if deaths > 1 || (deaths == 1) != (hp == 0) {
			t.Fatal("death frame", deaths, hp)
		}
		offset := 1 + 5*4 + len(packet{}.text(s.selected.Name)) + 12*4
		if len(p) < offset+8 || int32(le.Uint32(p[offset:])) != int32(s.base().hp) || int32(le.Uint32(p[offset+4:])) != int32(math.Round(hp)) {
			t.Fatal("UserInfo HP", hp)
		}
		// UserInfo ends in max/current CP and 42 bytes of appearance/flags.
		if int32(le.Uint32(p[len(p)-46:])) != int32(cp) || int32(le.Uint32(p[len(p)-50:])) != int32(s.base().cp) {
			t.Fatal("UserInfo CP", cp, s.base().cp)
		}
	}
	// Deplete field CP independently of PvE damage in this isolated fixture.
	s.fieldCP = 0
	s.takeDamageAt(s.health, time.Now())
	if s.health != 0 {
		t.Fatal("fatal damage")
	}
	restart(0, 0)
	now := time.Now()
	mp := float64(s.mp) + s.mpPart
	must(s.updateLife(now))
	must(s.updateLife(now.Add(2 * regenPeriod)))
	if s.health != 0 || s.fieldCP != 0 || s.actor.here.Load() != nil || float64(s.mp)+s.mpPart != mp {
		t.Fatal("dead regeneration")
	}
	must(s.process(s.ctx, packet{0x6d}.ints(2)))
	if s.health != 0 {
		t.Fatal("invalid revive")
	}
	// Use a single destination on the same flat tile, not a real town route.
	s.game.restart.towns = map[string][]point{"talking_island_town": {position(s.selected)}}
	must(s.process(s.ctx, packet{0x6d}.ints(0)))
	if s.health != s.base().hp*.65 || s.actor.here.Load() == nil || s.fieldCP != 0 {
		t.Fatal("town revival", s.health, s.fieldCP)
	}
	restart(s.health, 0)
	must(s.updateLife(now))
	must(s.updateLife(now.Add(regenPeriod)))
	stats, _, _ := s.attributes()
	want := max(1, stats.gains[int(stats.level)].CPRegen*float64(stats.level+89)/100*stats.mods.conAt(stats.con)) * 1.1
	if math.Abs(s.fieldCP-want) > 1e-8 {
		t.Fatal("CP regeneration", s.fieldCP, want)
	}
	restart(s.health, s.fieldCP)
}
