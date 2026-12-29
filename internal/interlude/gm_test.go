package interlude

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/time/rate"
	"l2solo/internal/storage"
)

func TestGMWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_GM")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	ctx, _, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	sink := &packetSink{}
	s := &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: sink}, visible: map[int32]*npc{}}
	t.Cleanup(s.leave)
	must(s.list(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	s.flood = rate.NewLimiter(rate.Inf, 1)
	check := func(cmd, want string) {
		t.Helper()
		sink.buf.Reset()
		b := packet{0x21}.text(cmd)
		if strings.HasPrefix(strings.TrimSpace(cmd), "//") || strings.HasPrefix(cmd, ".") {
			b = packet{0x38}.text(cmd).ints(0)
		}
		must(s.process(ctx, b))
		data := sink.buf.Bytes()
		if want == "" && (cmd == ".admin" || cmd == "//admin" || cmd == "admin_admin") {
			if len(data) < 3 || data[2] != 0x4a || !bytes.Contains(data, packet{}.text("Панель недоступна. Проверьте права GM этого персонажа на выбранном сервере.")) {
				t.Fatal("missing denial", cmd)
			}
			return
		}
		if want == "" {
			if len(data) != 3 || data[2] != 37 {
				t.Fatal("unexpected access", cmd)
			}
			return
		}
		if len(data) < 9 || data[2] != 15 {
			t.Fatal("no menu", cmd)
		}
		page, _ := readText(data[7:], 4096)
		if !strings.Contains(page, want) {
			t.Fatal(cmd, page)
		}
	}
	board := func(want bool) {
		t.Helper()
		sink.buf.Reset()
		must(s.process(ctx, packet{0x57}.ints(0)))
		data := sink.buf.Bytes()
		if len(data) < 3 || data[2] != 0x6e || bytes.Contains(data, packet{}.text("bypass admin_admin")[:len("bypass admin_admin")*2]) != want {
			t.Fatal("wrong GM link visibility", want)
		}
	}
	setDisabled := func(v bool) {
		_, e := db.ExecContext(ctx, "UPDATE player_accounts SET disabled=$1 WHERE username=$2", v, c.owner)
		must(e)
	}
	setDisabled(false)
	change := func(enable bool, revision int32) {
		n, e := s.game.q.ChangeCharacterGM(ctx, storage.ChangeCharacterGMParams{Actor: "admin", CharacterID: c.id, OwnerName: c.owner, GrantGm: enable, Expected: revision})
		must(e)
		if n != 1 {
			t.Fatal("change failed")
		}
	}
	native := func(command string, op byte) {
		t.Helper()
		sink.buf.Reset()
		must(s.process(ctx, packet{0x5b}.text(command)))
		if data := sink.buf.Bytes(); len(data) < 3 || data[2] != op {
			t.Fatalf("native %q: %x", command, data[:min(len(data), 10)])
		}
	}
	native("admin", 0x4a)
	native("buff", 37)
	native("teleport giran", 37)
	board(false)
	check(".admin", "")
	check("//admin", "")
	check("admin_status", "")
	check("admin_admin", "")
	change(true, 0)
	testGMGrants(t, s, sink)
	s.flood = rate.NewLimiter(0, 0)
	board(true)
	s.flood = rate.NewLimiter(rate.Inf, 1)
	check(".admin", "GM console")
	for _, kind := range []int32{1, 3, 4, 8} {
		sink.buf.Reset()
		must(s.process(ctx, packet{0x38}.text(".AdMiN").ints(kind)))
		if data := sink.buf.Bytes(); len(data) < 3 || data[2] != 15 {
			t.Fatal("menu in chat", kind)
		}
	}
	check(" //ADMIN  ", "GM console")
	check("//admin", "GM console")
	native(" AdMiN ", 15)
	native("teleport", 15)
	native("buffs", 15)
	native("teleport 0 0 0", 37)
	native("buff 999999", 37)
	sink.buf.Reset()
	must(s.process(ctx, packet{0x5b}.text("heal").bytes(1)))
	if data := sink.buf.Bytes(); len(data) != 3 || data[2] != 37 {
		t.Fatal("accepted trailing bytes")
	}
	s.health = 1
	s.setMana(0)
	native("heal", 14)
	if s.health != s.base().hp || s.mp != int32(s.base().mp) {
		t.Fatal("heal")
	}
	base, _, _ := s.attributes()
	native("buff speed", 0x48)
	if len(s.boosts) != 1 || s.boosts[1204].level != 2 {
		t.Fatal("individual effect")
	}
	native("buff", 0x7f)
	beforeRefresh := s.boosts[1204].until
	native("buff all", 0x7f)
	now := time.Now()
	if len(s.boosts) != 30 || !s.boosts[1204].until.After(beforeRefresh) || le.Uint16(s.effects(now)[1:]) != 30 {
		t.Fatal("buff count or refresh", len(s.boosts))
	}
	for _, b := range gmBuffs {
		h := s.boosts[b.id]
		life := 20 * time.Minute
		if b.id < 1000 {
			life = 2 * time.Minute
		}
		if h.duration != life || h.until.Sub(h.applied) != life || h.level < 1 || gmTool("admin_buff "+b.key) != "buff" {
			t.Fatal("buff", b.id, h)
		}
	}
	boosted, _, _ := s.attributes()
	if boosted.attack <= base.attack || boosted.magic <= base.magic || boosted.defence <= base.defence || boosted.mDef <= base.mDef || boosted.pSpeed <= base.pSpeed || boosted.mSpeed <= base.mSpeed || boosted.accuracy != base.accuracy+8 || boosted.evasion != base.evasion+3 || boosted.run != base.run+53 || boosted.crit <= base.crit || boosted.traits.criticalDamage <= base.traits.criticalDamage || boosted.traits.resistance[0] != base.traits.resistance[0]+60 || boosted.regenHPFactor() < 1.43 {
		t.Fatalf("buff stats: run %d/%d accuracy %d/%d evasion %d/%d crit %d/%d hp %f", base.run, boosted.run, base.accuracy, boosted.accuracy, base.evasion, boosted.evasion, base.crit, boosted.crit, boosted.regenHPFactor())
	}
	rows, _ := s.snapshotSkills(now)
	restored := play{game: s.game}
	must(restored.resumeSkills(rows, now))
	if len(restored.boosts) != 30 || restored.boosts[1068].level != 3 || restored.boosts[1086].level != 2 || restored.boosts[1036].level != 2 {
		t.Fatal("restored ranks")
	}
	restored.expireBoosts(now.Add(2 * time.Minute))
	if len(restored.boosts) != 14 {
		t.Fatal("song expiration")
	}
	restored.expireBoosts(now.Add(20 * time.Minute))
	if len(restored.boosts) != 0 {
		t.Fatal("buff expiration")
	}
	strong := herbEffect{id: 1010, priority: 4, group: "PD_UP", until: now.Add(time.Hour), stat: "pDef", amount: 1.3}
	if !s.applyModifier(now, strong) {
		t.Fatal("stronger defense rejected")
	}
	native("buff all", 0x7f)
	if s.boosts[1010].id != 1010 || s.boosts[1040].id != 0 || len(s.boosts) != 30 {
		t.Fatal("replaced stronger buff")
	}
	before, gold := position(s.selected), s.count(57)
	s.game.geo = nil
	native("teleport giran", 0x4a)
	if position(s.selected) != before {
		t.Fatal("moved without geodata")
	}
	s.game.geo = p.geo
	check("admin_teleport", "admin_teleport giran")
	check("admin_buffs", "admin_buff speed")
	for _, town := range gmTowns {
		if town.key == "giran" {
			continue
		}
		native("teleport "+town.key, 0x28)
		at := position(s.selected)
		floor, walkable := p.geo.entrySurface(at)
		if !walkable || at.z != floor.z+5 {
			t.Fatal("unsafe arrival", town.key, at)
		}
		found := false
		for _, pt := range p.restart.towns[town.region] {
			if pt.x == at.x && pt.y == at.y {
				found = true
			}
		}
		if !found {
			t.Fatal(town.key, at)
		}
	}
	s.sitting = true
	native("teleport giran", 0x4a)
	s.sitting = false
	native("teleport giran", 0x28)
	at := position(s.selected)
	chars, err := s.game.q.InterludeCharacters(ctx, c.owner)
	must(err)
	if at == before || len(chars) != 1 || position(&chars[0]) != at || s.count(57) != gold || distance3(at, point{82480, 149087, -3350}) > 150 {
		t.Fatal("Giran teleport", at)
	}
	check("admin_admin", "GM console")
	check("admin_status", "World sessions:")
	check("admin_position", fmt.Sprint(c.id))
	check("admin_kill", "")
	check("admin_position 1", "")
	setDisabled(true)
	board(false)
	check(".admin", "")
	check("admin_status", "")
	setDisabled(false)
	check("admin_grant item self 57 999", "Подтвердить")
	token := s.gmPending.token
	change(false, 1)
	check("admin_grant confirm "+token, "")
	if s.count(57) != gold {
		t.Fatal("grant after revocation")
	}
	s.health = 1
	native("heal", 37)
	native("teleport giran", 37)
	native("buff", 37)
	if s.health != 1 || position(s.selected) != at {
		t.Fatal("revoked action")
	}
	board(false)
	check(".admin", "")
	check("admin_admin", "")
	check("admin_position", "")
}

func TestGMBuffIncompletePack(t *testing.T) {
	sink := &packetSink{}
	g := &Game{}
	g.gmEffects = make(map[int32]herbEffect)
	for _, b := range gmBuffs[:len(gmBuffs)-1] {
		g.gmEffects[b.id] = herbEffect{id: b.id, duration: time.Minute}
	}
	s := play{game: g, stream: &stream{Conn: sink}}
	if err := s.gmBuff("admin_buff", time.Now()); err != nil {
		t.Fatal(err)
	}
	if len(s.boosts) != 0 || sink.buf.Len() < 3 || sink.buf.Bytes()[2] != 0x4a {
		t.Fatal("partial buff or missing notice")
	}
}
