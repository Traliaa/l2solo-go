package interlude

import (
	"math"
	"sync"
	"testing"
	"time"
)

func shieldPair(t *testing.T, skill skillDefinition, dist int32) (*play, *play) {
	t.Helper()
	g, err := parseRegion(flatMap(0))
	if err != nil {
		t.Fatal(err)
	}
	a, b := peerPair(t)
	a.game.geo = g
	cls := a.game.classes[0]
	cls.pDef = 100
	a.game.classes[0] = cls
	a.selected.PosX, a.selected.PosY = regionX+8, regionY+8
	b.selected.PosX, b.selected.PosY = a.selected.PosX+dist, a.selected.PosY
	a.learned = []skillDefinition{skill}
	syncPlayers(t, b, a, b)
	clickPlayer(t, a, b.selected.ObjectID)
	return a, b
}
func castShield(t *testing.T, a *play, now time.Time) {
	t.Helper()
	if err := a.action(packet{0x2f}.ints(a.learned[0].ID, 0).bytes(0), now); err != nil {
		t.Fatal(err)
	}
}
func tickShield(t *testing.T, s *play, now time.Time) {
	t.Helper()
	if err := s.tick(now); err != nil {
		t.Fatal(err)
	}
}
func checkPeerShield(t *testing.T, d skillDefinition) {
	t.Helper()
	a, b := shieldPair(t, d, 399)
	before, _, _ := b.attributes()
	now := time.Now()
	castShield(t, a, now)
	if len(a.pending) != 1 || a.mp != 78 || a.pending[0].recipient.actor != b.actor || len(b.boosts) != 0 {
		t.Fatal("cast start", a.mp)
	}
	now = a.ready
	tickShield(t, a, now)
	if a.mp != 70 || len(a.boosts) != 0 || len(b.boosts) != 0 {
		t.Fatal("cross-session mutation", a.mp)
	}
	tickShield(t, b, now)
	buffed, _, _ := b.attributes()
	end := now.Add(20 * time.Minute)
	if before.defence <= 0 || b.mp != 80 || len(b.boosts) != 1 || !b.boosts[d.ID].until.Equal(end) || math.Abs(buffed.defence-before.defence*1.08) > 1e-8 {
		t.Fatal("recipient", b.boosts, b.mp, buffed.defence)
	}
	tickShield(t, b, end.Add(-time.Nanosecond))
	if len(b.boosts) != 1 {
		t.Fatal("early expiry")
	}
	tickShield(t, b, end)
	if after, _, _ := b.attributes(); len(b.boosts) != 0 || after.defence != before.defence {
		t.Fatal("late expiry")
	}
}

func shieldSkill(id int32) skillDefinition {
	m := &attackModifier{group: "PD_UP", factor: 1.08, duration: 20 * time.Minute, priority: 1}
	w := &attackSkill{id: id, rank: 1, initial: 2, cost: 8, hit: 2000, reuse: 5000, reach: 400, escape: 900, modifier: m}
	return skillDefinition{ID: id, DisplayLevel: 1, Attack: w, Modifier: m}
}
func TestPeerShieldInterrupted(t *testing.T) {
	for _, cause := range []string{"logout", "relogin", "dead", "revived", "range", "wall", "deselect"} {
		t.Run(cause, func(t *testing.T) {
			a, b := shieldPair(t, shieldSkill(1040), 32)
			castShield(t, a, time.Now())
			if len(a.pending) != 1 || a.mp != 78 {
				t.Fatal("cast did not start")
			}
			switch cause {
			case "logout":
				b.leave()
			case "relogin":
				b.leave()
				b.enter()
			case "dead":
				b.health = 0
			case "revived":
				b.health = 0
				syncPlayers(t, b)
				b.health = 80
			case "range":
				b.selected.PosX = a.selected.PosX + 900
			case "wall":
				a.game.geo = shieldWall(t)
			case "deselect":
				if err := a.action(packet{0x37, 0, 0}, time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			syncPlayers(t, b)
			tickShield(t, a, a.ready)
			if b.actor != nil {
				tickShield(t, b, a.ready)
			}
			if a.mp != 78 || len(a.boosts) != 0 || len(b.boosts) != 0 || len(a.pending) != 0 {
				t.Fatal("cancelled cast", a.mp)
			}
		})
	}
}
func TestPeerShieldWalk(t *testing.T) {
	a, b := shieldPair(t, shieldSkill(1010), 500)
	now := time.Now()
	castShield(t, a, now)
	if a.shieldWalk == nil || len(a.move.path) == 0 || a.mp != 80 || len(a.pending) != 0 {
		t.Fatal("no approach")
	}
	now = now.Add(2 * time.Second)
	a.advance(now)
	tickShield(t, a, now)
	if a.shieldWalk != nil || len(a.pending) != 1 || a.mp != 78 || distance2(position(a.selected), position(b.selected)) >= 400 {
		t.Fatal("out of range", a.mp)
	}
	b.selected.PosX = a.selected.PosX + 899
	syncPlayers(t, b)
	tickShield(t, a, a.ready)
	tickShield(t, b, a.ready)
	if a.mp != 70 || len(b.boosts) != 1 {
		t.Fatal("effect range")
	}
}
func TestPeerShieldReplacement(t *testing.T) {
	a, b := shieldPair(t, shieldSkill(1040), 40)
	now := time.Now()
	for _, id := range []int32{1040, 1010} {
		a.learned = []skillDefinition{shieldSkill(id)}
		castShield(t, a, now)
		now = a.ready
		tickShield(t, a, now)
		tickShield(t, b, now)
		got, _, _ := b.attributes()
		if len(b.boosts) != 1 || b.boosts[id].id != id || math.Abs(got.defence-97.2) > 1e-8 {
			t.Fatal("stacking", got.defence, b.boosts)
		}
	}
}

func TestPeerShieldConcurrent(t *testing.T) {
	a, b := shieldPair(t, shieldSkill(1040), 32)
	b.learned = []skillDefinition{shieldSkill(1010)}
	clickPlayer(t, b, a.selected.ObjectID)
	now := time.Now()
	castShield(t, a, now)
	castShield(t, b, now)
	at := a.ready
	if len(a.pending) != 1 || len(b.pending) != 1 || !b.ready.Equal(at) {
		t.Fatal("casts not started")
	}
	var wg sync.WaitGroup
	for _, s := range []*play{a, b} {
		wg.Go(func() {
			if err := s.tick(at); err != nil {
				t.Error(err)
			}
			if err := s.syncPeers(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	for _, s := range []*play{a, b} {
		tickShield(t, s, at.Add(time.Millisecond))
		if s.mp != 70 || len(s.boosts) != 1 || s.boosts[s.learned[0].ID].id != 0 {
			t.Fatal("recipient isolation", s.mp, s.boosts)
		}
	}
}

func TestPeerShieldGuard(t *testing.T) {
	for _, tc := range []string{"wrong skill", "not enough MP", "lost while walking", "logout before delivery"} {
		t.Run(tc, func(t *testing.T) {
			a, b := shieldPair(t, shieldSkill(1010), 32)
			now := time.Now()
			switch tc {
			case "wrong skill":
				a.learned = []skillDefinition{shieldSkill(1068)}
			case "not enough MP":
				a.mp = 9
			case "lost while walking":
				b.selected.PosX = a.selected.PosX + 600
				syncPlayers(t, b)
			case "logout before delivery":
				castShield(t, a, now)
				tickShield(t, a, a.ready)
				if a.mp != 70 {
					t.Fatal("completed cast")
				}
				b.leave()
				b.enter()
				tickShield(t, b, a.ready)
				if len(b.boosts) != 0 {
					t.Fatal("stale delivery after reconnect")
				}
				return
			}
			mp := a.mp
			castShield(t, a, now)
			if tc == "lost while walking" {
				if a.shieldWalk == nil {
					t.Fatal("did not approach")
				}
				b.leave()
				tickShield(t, a, now)
			}
			if a.mp != mp || a.shieldWalk != nil || len(a.pending) != 0 || len(a.move.path) != 0 || len(a.skillReuse) != 0 {
				t.Fatal("unexpected cast")
			}
		})
	}
}

func TestPeerShieldLaunchWindow(t *testing.T) {
	for _, lost := range []bool{false, true} {
		a, b := shieldPair(t, shieldSkill(1040), 100)
		castShield(t, a, time.Now())
		at := a.ready.Add(-400 * time.Millisecond)
		tickShield(t, a, at)
		if len(a.pending) != 1 || a.pending[0].launch || a.mp != 78 || len(b.boosts) != 0 {
			t.Fatal("launch consumed final cost")
		}
		if lost {
			b.leave()
		} else {
			b.selected.PosX = a.selected.PosX + 950
			syncPlayers(t, b)
		}
		tickShield(t, a, a.ready)
		if lost {
			if a.mp != 78 {
				t.Fatal("disconnected recipient")
			}
			continue
		}
		tickShield(t, b, a.ready)
		if a.mp != 70 || len(b.boosts) != 1 {
			t.Fatal("distance rechecked after launch")
		}
	}
}

func shieldWall(t *testing.T) *region {
	t.Helper()
	block := []byte{1}
	for i := range 64 {
		var z int16
		if i == 8 {
			z = 56
		}
		block = cell(block, z, 15)
	}
	geo, err := parseRegion(append(block, flatMap(0)[3:]...))
	if err != nil {
		t.Fatal(err)
	}
	return geo
}
