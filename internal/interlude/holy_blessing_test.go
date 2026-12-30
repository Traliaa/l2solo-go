package interlude

import (
	"testing"
	"time"
)

func TestHolyBlessingKeepsTarget(t *testing.T) {
	for _, mode := range []string{"self to peer", "peer to self", "switch in flight", "relogin in flight"} {
		t.Run(mode, func(t *testing.T) {
			w := &attackSkill{id: 262, rank: 1, magicLevel: 38, cost: 92, heal: 236, reach: 600, escape: 1100, hit: 5000, reuse: 10000}
			a, b := shieldPair(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, Mode: "A1", MagicKind: "1", TargetKind: "ONE", Attack: w}, 32)
			cls := a.game.classes[0]
			cls.mp = 120
			a.game.classes[0] = cls
			a.health, b.health, a.mp = 60, 60, w.cost
			syncPlayers(t, b, a)
			next := a.actor.id
			if mode == "self to peer" {
				clickPlayer(t, a, a.actor.id)
				next = b.actor.id
			}
			now := time.Now()
			castShield(t, a, now)
			if len(a.pending) != 1 || a.mp != w.cost {
				t.Fatal("Holy Blessing start", a.mp)
			}
			end := a.ready
			a.regen = end.Add(time.Minute)
			switchAt := now.Add(time.Millisecond)
			if mode == "switch in flight" || mode == "relogin in flight" {
				launch := end.Add(-shieldFlight)
				tickShield(t, a, launch)
				if len(a.pending) != 1 || a.pending[0].launch || a.pending[0].recipient.actor != b.actor || a.mp != w.cost {
					t.Fatal("Holy Blessing launch")
				}
				switchAt = launch.Add(time.Millisecond)
			}
			if err := a.action(packet{4}.ints(next, 0, 0, 0).bytes(0), switchAt); err != nil {
				t.Fatal(err)
			}
			if a.target != next || len(a.pending) != 1 {
				t.Fatal("selection interrupted cast")
			}
			if mode == "relogin in flight" {
				b.leave()
				b.enter()
				b.health = 60
				syncPlayers(t, b, a)
			}
			b.regen = end.Add(time.Minute)
			for range 2 {
				tickShield(t, a, end)
				tickShield(t, b, end)
			}
			own, peer, mp := 60., 100., int32(0)
			switch mode {
			case "self to peer":
				own, peer = 100, 60
			case "relogin in flight":
				peer, mp = 60, w.cost
			}
			if a.target != next || len(a.pending) != 0 || a.health != own || b.health != peer || a.mp != mp {
				t.Fatal("Holy Blessing impact", a.target, a.health, b.health, a.mp)
			}
		})
	}
}
