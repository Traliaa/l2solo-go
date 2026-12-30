package interlude

import (
	"testing"
	"time"
)

func TestStarterMortalBlow(t *testing.T) {
	w := &attackSkill{blow: 30, power: 100}
	for pos, threshold := range map[float64]int{1: 30, 1.1: 45, 1.2: 60} {
		hit := func(roll int, ss bool) int32 { return (template{}).mortalBlow(w, 100, 1, pos, 100, 1, ss, roll, 0) }
		if hit(threshold, false) != 0 || hit(threshold-1, false) <= 0 || hit(0, true) <= hit(0, false) {
			t.Fatal(pos)
		}
	}
}

func TestStarterCurseTicks(t *testing.T) {
	now := time.Now()
	n := &npc{hp: 10}
	n.setCurse(now, &npcCurse{group: "SLEEP", life: time.Minute}, point{}, nil)
	n.setCurse(now, &npcCurse{group: "POISON", life: 10 * time.Second, period: time.Second, value: 5}, point{}, nil)
	n.tickCurses(now.Add(time.Second))
	if _, ok := n.curses["SLEEP"]; ok || n.hp != 5 {
		t.Fatal(n.hp, n.curses)
	}
	n.tickCurses(now.Add(time.Minute))
	if n.hp != 1 || len(n.curses) != 0 {
		t.Fatal(n.hp, n.curses)
	}
}

func TestStarterPeerHeal(t *testing.T) {
	d := shieldSkill(1011)
	d.Modifier = nil
	d.Attack.modifier = nil
	d.Attack.heal = 5
	a, b := shieldPair(t, d, 32)
	b.health = 1
	now := time.Now()
	castShield(t, a, now)
	if len(a.pending) != 1 {
		t.Fatal("heal rejected")
	}
	tickShield(t, a, a.ready)
	tickShield(t, b, a.ready)
	if b.health <= 1 || a.mp != 70 || b.mp != 80 {
		t.Fatal(b.health, a.mp, b.mp)
	}
}

func TestMysticCapturedMonster(t *testing.T) {
	for _, tc := range []struct {
		name                                        string
		id, level, initial, cost, power, hit, reuse int32
		drain                                       float64
	}{
		{"Wind Strike", 1177, 1, 2, 7, 12, 4000, 6000, 0},
		{"Vampiric Touch", 1147, 11, 5, 20, 18, 4000, 12000, .4},
		{"Life Drain", 1090, 7, 5, 22, 15, 4000, 6000, .8},
		{"Drain Health", 70, 13, 3, 9, 20, 3000, 15000, .2},
	} {
		for _, mode := range []string{"switch", "cancel", "escape", "lost", "low MP", "wall", "dead before", "dead after"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				w := &attackSkill{id: tc.id, rank: 1, magicLevel: tc.level, hit: tc.hit, reuse: tc.reuse, initial: tc.initial, cost: tc.cost, power: tc.power, drain: tc.drain, reach: 600, escape: 1100, element: -1}
				if w.id == 70 {
					w.element, w.elementPower = 5, 20
				}
				a := spellFixture(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, Mode: "A1", MagicKind: "1", TargetKind: "ONE", Attack: w}, 2)
				n, other := a.visible[29], a.visible[30]
				now := time.Now()
				a.regen = now.Add(time.Minute)
				a.shots.loaded[2] = 2509
				if mode == "wall" {
					n.x, n.y = a.selected.PosX+32, a.selected.PosY
				}
				a.mp = w.initial + w.cost
				if mode == "low MP" {
					a.mp--
				}
				castShield(t, a, now)
				if mode == "low MP" {
					if len(a.pending) != 0 || a.mp != w.initial+w.cost-1 || !a.skillReuse[w.id].IsZero() {
						t.Fatal("unfunded cast")
					}
					return
				}
				if len(a.pending) != 1 || !a.pending[0].launch || a.pending[0].target != n || a.mp != w.cost {
					t.Fatal("start")
				}
				// Drain Health rolls at impact. Other starters roll at cast time.
				if w.id != 70 {
					a.pending[0].damage = 50
				}
				launch, hit := a.pending[0].at, a.ready
				clickPlayer(t, a, other.id)
				if a.target != other.id || !a.keepsCastTarget() {
					t.Fatal("selection aborted cast")
				}
				if mode == "escape" {
					n.y = a.selected.PosY + w.escape
				}
				tick := func(at time.Time) {
					t.Helper()
					if err := a.tickWithNPCs(at, func(*play, time.Time) error { return nil }); err != nil {
						t.Fatal(err)
					}
				}
				die := func() {
					n.hp = 0
					n.revive = hit.Add(time.Minute)
				}
				if mode == "dead before" {
					die()
				}
				if mode == "wall" {
					a.game.geo = shieldWall(t)
					if a.game.geo.canSeeTarget(position(a.selected), n.location()) {
						t.Fatal("wall fixture")
					}
				}
				tick(launch)
				if a.shots.loaded[2] != 2509 || a.mp != w.cost || mode != "dead before" && n.hp != n.maxHP || a.health != 100 {
					t.Fatal("early hit")
				}
				if mode == "cancel" {
					if err := a.action(packet{0x37, 0, 0}, launch.Add(time.Millisecond)); err != nil {
						t.Fatal(err)
					}
				}
				if mode == "dead after" {
					die()
				}
				if mode == "lost" {
					delete(a.visible, n.id)
				}
				tick(hit)
				tick(hit)
				if len(a.pending) != 0 || other.hp != other.maxHP {
					t.Fatal("redirected or stale hit")
				}
				if mode == "dead before" || mode == "dead after" {
					if n.hp != 0 || a.mp != 0 || a.health != 100 || a.shots.loaded[2] != 0 {
						t.Fatal("dead victim", n.hp, a.mp, a.health)
					}
				} else if mode == "switch" {
					damage := n.maxHP - n.hp
					if a.shots.loaded[2] != 0 || damage <= 0 || w.id != 70 && damage != 50 || a.mp != 0 || a.health != 100+float64(damage)*w.drain || a.target != other.id {
						t.Fatal("impact", n.hp, a.mp, a.health)
					}
				} else if a.shots.loaded[2] != 2509 || n.hp != n.maxHP || a.mp != w.cost || a.health != 100 {
					t.Fatal("failed cast settled")
				}
			})
		}
	}
}

func TestMysticHealFirstRank(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		w := &attackSkill{id: 1011, rank: 1, magicLevel: 3, initial: 2, cost: 8, heal: 49, reach: 600, escape: 1100, hit: 5000, reuse: 10000}
		a, _ := shieldPair(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, Mode: "A1", MagicKind: "1", TargetKind: "ONE", Attack: w}, 32)
		clickPlayer(t, a, a.actor.id)
		now := time.Now()
		a.regen = now.Add(time.Minute)
		a.health, a.mp = 80, 10
		castShield(t, a, now)
		if len(a.pending) != 1 || a.mp != 8 || a.health != 80 {
			t.Fatal("Heal start")
		}
		end := a.ready
		if cancel {
			if err := a.action(packet{0x37, 0, 0}, now.Add(time.Millisecond)); err != nil {
				t.Fatal(err)
			}
		}
		tickShield(t, a, end)
		tickShield(t, a, end)
		if cancel {
			if a.health != 80 || a.mp != 8 {
				t.Fatal("Heal after cancel", a.health, a.mp)
			}
		} else if a.health != 100 || a.mp != 0 {
			t.Fatal("Heal cap or cost", a.health, a.mp)
		}
	}
}

func TestMysticHealKeepsPlayer(t *testing.T) {
	for _, w := range []*attackSkill{
		{id: 1011, rank: 1, magicLevel: 3, initial: 2, cost: 8, heal: 49, reach: 600, escape: 1100, hit: 5000, reuse: 10000},
		{id: 1015, rank: 1, magicLevel: 10, initial: 5, cost: 20, heal: 66, reach: 600, escape: 1100, hit: 2000, reuse: 3000},
	} {
		for _, mode := range []string{"self", "peer", "peer after launch", "cancel", "relogin", "wall"} {
			a, b := shieldPair(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, Mode: "A1", MagicKind: "1", TargetKind: "ONE", Attack: w}, 32)
			now := time.Now()
			a.health, b.health = 60, 60
			a.mp = w.initial + w.cost
			syncPlayers(t, b, a)
			if mode == "self" {
				clickPlayer(t, a, a.actor.id)
			}
			n := &npc{id: 29, hp: 100, maxHP: 100, point: position(a.selected), data: &npcData{Type: "Monster", Level: 1}}
			a.visible = map[int32]*npc{n.id: n}
			castShield(t, a, now)
			if len(a.pending) != 1 || a.mp != w.cost {
				t.Fatal(w.id, mode, "start")
			}
			end := a.ready
			a.regen = end.Add(time.Minute)
			clickAt := now.Add(time.Millisecond)
			if mode == "peer after launch" {
				launch := a.pending[0].at
				if err := a.tickWithNPCs(launch, func(*play, time.Time) error { return nil }); err != nil {
					t.Fatal(err)
				}
				if len(a.pending) != 1 || a.pending[0].launch {
					t.Fatal("missing heal flight")
				}
				clickAt = launch.Add(time.Millisecond)
			}
			if err := a.action(packet{4}.ints(n.id, 0, 0, 0).bytes(0), clickAt); err != nil {
				t.Fatal(err)
			}
			if a.target != n.id || !a.keepsCastTarget() {
				t.Fatal(w.id, mode, "switch")
			}
			switch mode {
			case "cancel":
				if err := a.action(packet{0x37, 0, 0}, now.Add(time.Millisecond)); err != nil {
					t.Fatal(err)
				}
			case "relogin":
				b.leave()
				b.enter()
				b.health = 60
				syncPlayers(t, b, a)
			case "wall":
				a.game.geo = shieldWall(t)
			}
			b.regen = end.Add(time.Minute)
			for range 2 {
				if err := a.tickWithNPCs(end, func(*play, time.Time) error { return nil }); err != nil {
					t.Fatal(err)
				}
				tickShield(t, b, end)
			}
			own, peer, mp := 60., 60., w.cost
			if mode == "self" {
				own, mp = 100, 0
			}
			if mode == "peer" || mode == "peer after launch" {
				peer, mp = 100, 0
			}
			if a.health != own || b.health != peer || a.mp != mp || n.hp != 100 || len(a.pending) != 0 {
				t.Fatal(w.id, mode, a.health, b.health, a.mp)
			}
		}
	}
}
