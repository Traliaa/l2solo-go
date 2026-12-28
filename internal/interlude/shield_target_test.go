package interlude

import (
	"math"
	"os"
	"testing"
	"time"
)

// A visible player without geodata must not receive a buff through unknown terrain.
func TestShieldTargetBoundary(t *testing.T) {
	for _, tc := range []struct {
		name      string
		class, id int32
	}{{"Shield", 10, 1040}, {"SoulShield", 49, 1010}} {
		t.Run(tc.name, func(t *testing.T) {
			mod := &attackModifier{group: "PD_UP", priority: 1, factor: 1.08, duration: 20 * time.Minute}
			spell := &attackSkill{id: tc.id, rank: 1, initial: 2, cost: 8, hit: 2000, reuse: 5000, reach: 400, escape: 900, modifier: mod}
			d := skillDefinition{ID: tc.id, DisplayLevel: 1, Attack: spell, Modifier: mod}
			checkShieldSelection(t, tc.class, d)
			checkPeerShield(t, d)
		})
	}
}

func checkShieldSelection(t *testing.T, class int32, skill skillDefinition) {
	t.Helper()
	mods := &statMods{}
	cls := template{level: 7, hp: 100, mp: 100, pDef: 100, pSpeed: 300, mSpeed: 666, mods: mods}
	game := &Game{gamePack: gamePack{classes: roster{class: cls}, mods: mods}}
	join := func(id int32) *play {
		s := &play{game: game, inside: true, stream: &stream{Conn: &packetSink{}}, selected: &character{ObjectID: id, ClassID: class, PosX: id * 10}}
		s.enter()
		t.Cleanup(s.leave)
		return s
	}
	caster, peer := join(1), join(2)
	caster.learned = []skillDefinition{skill}
	now := time.Now()
	act := func(b packet) {
		t.Helper()
		if err := caster.action(b, now); err != nil {
			t.Fatal(err)
		}
	}
	selectID := func(id int32) { act(packet{4}.ints(id, 0, 0, 0).bytes(0)) }
	cast := packet{0x2f}.ints(skill.ID, 0).bytes(0)
	if len(game.chat) != 2 || peer.health <= 0 {
		t.Fatal("missing live peer")
	}
	if err := peer.syncPeers(); err != nil {
		t.Fatal(err)
	}
	if err := caster.syncPeers(); err != nil {
		t.Fatal(err)
	}
	selectID(999)
	act(cast)
	if caster.target != 0 || caster.mp != 100 || len(caster.pending) != 0 {
		t.Fatal("unknown target")
	}
	selectID(peer.selected.ObjectID)
	act(cast)
	if caster.target != peer.selected.ObjectID || caster.mp != 100 || len(caster.pending) != 0 || len(caster.skillReuse) != 0 || len(caster.boosts) != 0 || len(peer.boosts) != 0 {
		t.Fatal("missing geodata allowed buff transfer")
	}
	before, _, _ := caster.attributes()
	selectID(caster.selected.ObjectID)
	act(cast)
	if caster.mp != 98 || len(caster.pending) != 1 {
		t.Fatal("initial cost", caster.mp)
	}
	if err := caster.tick(caster.ready); err != nil {
		t.Fatal(err)
	}
	after, _, _ := caster.attributes()
	if caster.mp != 90 || math.Abs(after.defence-before.defence*1.08) > 1e-8 || len(peer.boosts) != 0 || peer.mp != 100 {
		t.Fatal("unexpected recipient or cost", caster.mp, peer.mp)
	}
}

func TestShieldTargetPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	for class, id := range map[int32]int32{10: 1040, 25: 1040, 38: 1040, 49: 1010} {
		matches := 0
		for _, v := range p.classes[class].training {
			if v.ID != id || v.Level != 1 {
				continue
			}
			matches++
			w := v.Def.Attack
			if v.Def.TargetKind != "ONE" || w == nil || w.reach != 400 || w.escape != 900 || w.initial != 2 || w.cost != 8 || w.modifier == nil || w.modifier.group != "PD_UP" {
				t.Fatalf("class %d skill %d target parameters changed", class, id)
			}
			checkShieldSelection(t, class, v.Def)
			checkPeerShield(t, v.Def)
		}
		if matches != 1 {
			t.Fatalf("class %d skill %d offers: %d", class, id, matches)
		}
	}
}
