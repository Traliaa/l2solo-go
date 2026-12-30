package interlude

import (
	"bytes"
	"encoding/json"
	"testing"

	"l2solo/internal/storage"
)

const nelsyaAccept = "Script Q00165_ShilensHunt 30348-03.htm"

func TestDarkGuardAvailability(t *testing.T) {
	s, _ := peerPair(t)
	s.selected.OwnerName = s.user
	s.game.darkPages = darkPages{8: {}, 168: {}, 166: {}}
	s.journal[166] = 1
	n := &npc{id: 71, data: &npcData{Type: "Guard"}, point: position(s.selected)}
	s.target, s.pageSource, s.visible = n.id, n, map[int32]*npc{n.id: n}
	for _, id := range []int32{30140, 30224, 30348, 30355} {
		n.data.ID, n.data.Type = id, "Guard"
		if id == 30140 {
			n.data.Type = "Warehouse"
		}
		s.journal[8], s.journal[168] = 3, 2
		before := s.journal
		wantPage := darkGuardNoQuest
		if id == 30355 {
			wantPage = roselynNoQuest
		}
		s.page = `<a action="bypass Script">`
		if err := s.bypass(packet{}.text("Script")); err != nil || s.page != wantPage || s.journal != before {
			t.Fatal(id, s.page, err)
		}
		peerPackets(t, s, 15, 37)
		s.page = `<a action="bypass ` + nelsyaAccept + `">`
		if handled, err := s.darkDialog(nelsyaAccept); handled || err != nil || s.journal != before {
			t.Fatal("unavailable quest", id, err)
		}
	}
	s.game.darkPages[165] = map[string]string{}
	for eight := int32(0); eight <= 3; eight++ {
		for supplies := int32(0); supplies <= 4; supplies++ {
			s.journal[8], s.journal[168] = eight, supplies
			choices := s.darkOptions(n)
			want := map[int32]bool{}
			if eight == 1 || eight == 2 {
				want[8] = true
			}
			if supplies == 3 || supplies == 4 {
				want[168] = true
			}
			for _, q := range choices {
				if !want[q.id] {
					t.Fatal(eight, supplies, q)
				}
				delete(want, q.id)
			}
			if len(want) != 0 {
				t.Fatal(eight, supplies, want)
			}
		}
	}
}

func TestNelsyaWithMassOfDarkness(t *testing.T) {
	s, _ := peerPair(t)
	s.selected.OwnerName = s.user
	s.game.darkPages = darkPages{165: {}, 166: {}}
	s.journal[166] = 1
	n := &npc{id: 71, data: &npcData{ID: 30348}, point: position(s.selected)}
	s.target, s.pageSource, s.visible = n.id, n, map[int32]*npc{n.id: n}
	if choices := s.darkOptions(n); len(choices) != 1 || choices[0].id != 165 {
		t.Fatal(choices)
	}
	s.page = `<a action="bypass Script">`
	if handled, err := s.darkDialog(nelsyaAccept); handled || err != nil {
		t.Fatal("acceptance without offer", err)
	}
	x := dwarfStep{q: 165, n: 30348, race: 2, level: 3, action: "talk"}
	x.resolve()
	if x.page != "30348-02.htm" || x.stage != 0 {
		t.Fatal(x.page, x.stage)
	}
	var ok bool
	x.action, ok = darkQuestAction(nelsyaAccept, darkVillage[165].name, n.id)
	if !ok {
		t.Fatal("missing event")
	}
	x.resolve()
	if x.stage != 1 || x.page != "30348-03.htm" || len(x.delta) != 0 {
		t.Fatal(x.page, x.stage)
	}
	x.resolve()
	if x.page != "30348-04.htm" || x.stage != 1 || len(x.delta) != 0 {
		t.Fatal("replayed acceptance", x)
	}
	x.action, x.n, x.roll, x.delta = "kill", 20456, func(int) int { return 0 }, map[int32]int32{}
	x.resolve()
	if x.delta[1160] != 1 || x.stage != 1 {
		t.Fatal(x.delta, x.stage)
	}
}

func TestNelsyaPostgresReentry(t *testing.T) {
	ctx, open, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET class_id=31, xp=363 WHERE object_id=$1", c.id)
	must(err)
	const undriasAccept = "Script Q00166_MassOfDarkness 30130-04.htm"
	const root = `<a action="bypass Script">`
	u := &npc{id: 70, data: &npcData{ID: 30130, Type: "Folk", pages: map[int]string{0: root}}}
	n := &npc{id: 71, data: &npcData{ID: 30348, Type: "Guard", pages: map[int]string{0: root}}}
	login := func() *play {
		conn := open()
		g := &Game{db: conn, q: storage.New(conn)}
		g.stories = stories{}
		g.classes = roster{31: {class: 31, race: 2, hp: 80, mp: 30, mods: &statMods{}, curve: &experienceData{Max: 4, ToLevel: []int64{0, 0, 68, 363}}, gains: map[int]levelGain{2: {HP: 90, MP: 40}, 3: {HP: 100, MP: 50}}}}
		g.kits = map[int32]json.RawMessage{31: json.RawMessage("[]")}
		g.defs = itemDefs{57: {slot: -1, kind: 4, category: 5, stackable: true}, 1088: {slot: -1, kind: 4, category: 3, stackable: true, noTrade: true, noSale: true, noDrop: true}}
		g.darkPages = darkPages{
			166: {"30130-03.htm": `<a action="bypass ` + undriasAccept + `">`, "30130-04.htm": "letter", "30130-05.htm": "delivery"},
			165: {"30348-02.htm": `<a action="bypass ` + nelsyaAccept + `">`, "30348-03.htm": "accepted", "30348-04.htm": "progress"}}
		chars, e := g.q.InterludeCharacters(ctx, c.owner)
		must(e)
		if len(chars) != 1 || chars[0].ObjectID != c.id {
			t.Fatal(chars)
		}
		s := &play{inside: true, user: c.owner, ctx: ctx, game: g, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{n.id: n, u.id: u}, chars: chars, selected: &chars[0]}
		s.actor = &participant{id: c.id, owner: c.owner}
		base := s.base()
		if base.level != 3 || base.hp != 100 {
			t.Fatal(base.level, base.hp)
		}
		s.health, s.mp = base.hp, int32(base.mp)
		must(s.loadBags(ctx))
		must(s.resumeStories(ctx))
		return s
	}
	visit := func(s *play, v *npc) {
		s.target = v.id
		v.point = position(s.selected)
		must(s.talk(v, 0))
		must(s.bypass(packet{}.text("Script")))
	}
	s := login()
	if s.count(57) != 123 || s.count(1088) != 0 || s.journal[166] != 0 {
		t.Fatal("initial bag or stage")
	}
	visit(s, u)
	if !hasBypass(s.page, undriasAccept) {
		t.Fatal(s.page)
	}
	must(s.bypass(packet{}.text(undriasAccept)))
	if s.page != "letter" || s.count(1088) != 1 || s.journal[166] != 1 || s.journal[165] != 0 {
		t.Fatal(s.page, s.bag())
	}
	first := peerPackets(t, s, 15, 37, 15, 37, 0x1b, 0x80, 4, 15, 37)
	if !bytes.Equal(first[4], s.bag().list(0)) || !bytes.Equal(first[5], packet{0x80, 1, 0}.ints(166, 1)) {
		t.Fatal(first)
	}
	must(s.bypass(packet{}.text(undriasAccept)))
	peerPackets(t, s, 37)
	visit(s, n)
	if !hasBypass(s.page, nelsyaAccept) || s.journal[165] != 0 || s.journal[166] != 1 {
		t.Fatal(s.page)
	}
	must(s.bypass(packet{}.text(nelsyaAccept)))
	if s.page != "accepted" || s.journal[165] != 1 || s.journal[166] != 1 {
		t.Fatal(s.page)
	}
	out := peerPackets(t, s, 15, 37, 15, 37, 0x1b, 0x80, 4, 0x98, 15, 37)
	if !bytes.Equal(out[5], packet{0x80, 2, 0}.ints(165, 1, 166, 1)) || !bytes.Equal(out[7], packet{0x98}.ints(0).text("ItemSound.quest_accept").zero(24)) {
		t.Fatal(out)
	}
	must(s.bypass(packet{}.text(nelsyaAccept)))
	peerPackets(t, s, 37)
	s = login()
	if s.count(57) != 123 || s.count(1088) != 1 || !bytes.Equal(s.journal.list(), out[5]) {
		t.Fatal("lost inventory or quest on reentry", s.bag())
	}
	visit(s, u)
	if s.page != "delivery" {
		t.Fatal(s.page)
	}
	visit(s, n)
	peerPackets(t, s, 15, 37, 15, 37, 15, 37, 15, 37)
	if s.page != "progress" || s.journal[165] != 1 || s.journal[166] != 1 {
		t.Fatal(s.page)
	}
}
