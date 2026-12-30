package interlude

import (
	"testing"
	"time"
)

func TestPhysicalSkillSpread(t *testing.T) {
	draws := 0
	got := physicalSkillSpread(10, func(n int32) int32 {
		if n != 21 {
			t.Fatal(n)
		}
		draws++
		if draws == 1 {
			return 0
		}
		return 20
	})
	if draws != 2 || got < 0.98999999 || got > 0.99000001 {
		t.Fatal(draws, got)
	}
}

func TestIronPunchFirstRank(t *testing.T) {
	w := &attackSkill{id: 29, rank: 1, magicLevel: 3, cost: 10, reach: 40, escape: 400, hit: 1600, cool: 296, reuse: 15000, power: 29, weapons: []string{"DUALFIST"}, follow: true, overHit: true, element: -1}
	d := skillDefinition{ID: 29, DisplayID: 29, DisplayLevel: 1, Mode: "A1", TargetKind: "ONE", Attack: w}
	for _, dies := range []bool{false, true} {
		s := spellFixture(t, d, 1)
		n := s.visible[29]
		n.data.Stats.Defence.Physical = 100
		now := time.Now()
		s.shots.loaded[1] = 1835
		s.mp = 10
		for _, kind := range []string{"FIST", "BLUNT", "DUALFIST"} {
			equipTestWeapon(s, itemDef{weaponType: kind, stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
			if kind == "DUALFIST" {
				s.mp = 9
			}
			before := s.mp
			castShield(t, s, now)
			if len(s.pending) != 0 || s.mp != before || s.shots.loaded[1] != 1835 || !s.skillReuse[29].IsZero() {
				t.Fatal("invalid start", kind)
			}
		}
		s.mp = 10
		castShield(t, s, now)
		castShield(t, s, now)
		if len(s.pending) != 1 || s.mp != 10 || s.pending[0].target != n || !s.skillReuse[29].After(s.ready) {
			t.Fatal("start or repeat")
		}
		for i := range 2 {
			if len(s.pending) != 1 {
				t.Fatal("phase", i)
			}
			h := s.pending[0]
			s.pending = nil
			if err := s.physicalImpact(h.at, h, n); err != nil {
				t.Fatal(err)
			}
			if i == 0 && dies {
				s.takeDamageAt(s.health, h.at)
				if len(s.pending) != 0 || s.mp != 10 || s.shots.loaded[1] != 1835 || n.hp != 10000 || s.canUsePhysical(s.skillReuse[29], w) {
					t.Fatal("death did not cancel punch")
				}
				break
			}
		}
		if !dies {
			if n.hp >= 10000 || s.mp != 0 || s.health != 100 || s.shots.loaded[1] != 0 {
				t.Fatal("impact", n.hp, s.mp, s.health)
			}
			s.mp = 10
			end := s.skillReuse[29]
			if s.canUsePhysical(end.Add(-time.Millisecond), w) || !s.canUsePhysical(end, w) {
				t.Fatal("reuse boundary")
			}
		}
	}
}

func TestShieldStunMatchFirstRank(t *testing.T) {
	w := &attackSkill{id: 92, rank: 1, magicLevel: 18, cost: 11, hit: 1200, cool: 300, reach: 40, escape: 400, reuse: 12000, trait: "SHOCK", activation: 80, levelBonus: 2, curse: &npcCurse{group: "STUN", priority: 1, life: 9 * time.Second, con: true}}
	d := skillDefinition{ID: 92, DisplayID: 92, DisplayLevel: 1, Mode: "A2", TargetKind: "ONE", Attack: w}
	a, b := shieldPair(t, d, 16)
	stop, err := a.game.BeginPvP(1, 2, false)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	if a.syncMatch() != nil || b.syncMatch() != nil {
		t.Fatal("match")
	}
	syncPlayers(t, a, b, a)
	now := time.Now()
	a.mp = 11
	a.shots.loaded[1] = 1835
	castShield(t, a, now)
	if len(a.pending) > 0 || !a.skillReuse[92].IsZero() {
		t.Fatal("missing shield")
	}
	equipControl(a, 92)
	castShield(t, a, now)
	castShield(t, a, now)
	for range 2 {
		if len(a.pending) != 1 || a.pending[0].support == nil {
			t.Fatal("missing or duplicate cast")
		}
		h := a.pending[0]
		a.pending = nil
		if err := h.support(h.at); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.seat.hits) != 1 || a.mp != 0 || a.health != 100 || a.shots.loaded[1] != 1835 || !a.skillReuse[92].After(a.ready) {
		t.Fatal("bad cost or delivery")
	}
	if hit := <-b.seat.hits; hit.damage != 0 || hit.attempt != nil {
		t.Fatal("unexpected physical damage")
	}
}

func TestPhysicalMatchCostAtImpact(t *testing.T) {
	for _, mode := range []string{"normal", "cancel", "change target", "target dead", "caster dead", "gear", "no MP", "queue full", "late shot"} {
		t.Run(mode, func(t *testing.T) {
			w := &attackSkill{id: 29, rank: 1, magicLevel: 3, cost: 10, reach: 40, escape: 400, hit: 1600, cool: 296, reuse: 15000, power: 29, weapons: []string{"DUALFIST"}, element: -1}
			a, b := shieldPair(t, skillDefinition{ID: 29, DisplayID: 29, DisplayLevel: 1, Mode: "A1", TargetKind: "ONE", Attack: w}, 16)
			stop, err := a.game.BeginPvP(1, 2, false)
			if err != nil {
				t.Fatal(err)
			}
			defer stop()
			if a.syncMatch() != nil || b.syncMatch() != nil {
				t.Fatal("match")
			}
			syncPlayers(t, a, b, a)
			equipTestWeapon(a, itemDef{weaponType: "DUALFIST", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
			a.mp = 10
			if mode != "late shot" {
				a.shots.loaded[1] = 1835
			}
			now := time.Now()
			castShield(t, a, now)
			castShield(t, a, now)
			advance := func() {
				if len(a.pending) != 1 || a.pending[0].support == nil {
					t.Fatal("missing phase")
				}
				h := a.pending[0]
				a.pending = nil
				if err := h.support(h.at); err != nil {
					t.Fatal(err)
				}
			}
			advance()
			if a.mp != 10 || len(b.seat.hits) != 0 || mode != "late shot" && a.shots.loaded[1] != 1835 {
				t.Fatal("premature payment")
			}
			switch mode {
			case "cancel":
				if err := a.action(packet{0x37, 0, 0}, a.ready.Add(-350*time.Millisecond)); err != nil {
					t.Fatal(err)
				}
			case "change target":
				clickPlayer(t, a, a.actor.id)
				if a.target != a.actor.id {
					t.Fatal("selection")
				}
			case "gear":
				a.bag()[0].ObjectID = 1
				if err := a.changeGear(t.Context(), packet{0x11}.ints(1)); err != nil || len(a.bag()) != 1 || a.bag()[0].EquippedSlot != 7 {
					t.Fatal("gear", err)
				}
			case "target dead":
				b.takeDamageAt(b.health, now)
				b.publishPeer()
			case "caster dead":
				a.takeDamageAt(a.health, now)
			case "no MP":
				a.mp = 9
			case "queue full":
				for len(b.seat.hits) < cap(b.seat.hits) {
					b.seat.hits <- matchHit{}
				}
			case "late shot":
				a.shots.loaded[1] = 1835
			}
			before, mp := len(b.seat.hits), a.mp
			if mode != "cancel" && mode != "caster dead" {
				advance()
			}
			if len(a.pending) != 0 {
				t.Fatal("stale strike")
			}
			if mode == "normal" || mode == "gear" || mode == "late shot" || mode == "change target" {
				if len(b.seat.hits) != 1 || a.mp != 0 || a.shots.loaded[1] != 0 {
					t.Fatal("unpaid or missing hit")
				}
				if hit := <-b.seat.hits; hit.damage <= 0 {
					t.Fatal("no damage")
				}
			} else if len(b.seat.hits) != before || a.mp != mp || a.shots.loaded[1] != 1835 {
				t.Fatal("failed hit consumed resources")
			}
		})
	}
}

func TestPhysicalVisibleCorpseAtHit(t *testing.T) {
	w := &attackSkill{id: 29, rank: 1, cost: 10, escape: 400, power: 29}
	a := spellFixture(t, skillDefinition{}, 2)
	n := a.visible[29]
	now := time.Now()
	a.shots.loaded[1] = 1835
	a.pending = []impact{{target: n, spell: w, at: now}}
	clickPlayer(t, a, 30)
	if len(a.pending) != 1 || a.target != 30 {
		t.Fatal("selection discarded cast")
	}
	n.hp = 0
	n.revive = now.Add(time.Minute)
	for range 2 {
		if err := a.tickWithNPCs(now, func(*play, time.Time) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if n.hp != 0 || a.visible[30].hp != 10000 || a.mp != 490 || a.shots.loaded[1] != 0 || len(a.pending) != 0 {
		t.Fatal("dead target", a.mp, n.hp)
	}
}

func TestStarterStrikeSelectThirdPlayer(t *testing.T) {
	for _, tc := range []struct {
		name string
		w    attackSkill
	}{
		{"Mortal Blow", attackSkill{id: 16, rank: 1, magicLevel: 3, cost: 9, reach: 40, escape: 400, hit: 1080, cool: 720, reuse: 11000, power: 73, blow: 20, weapons: []string{"DAGGER"}, follow: true, element: -1}},
		{"Power Shot", attackSkill{id: 56, rank: 1, magicLevel: 3, cost: 19, reach: 700, escape: 1200, hit: 3200, cool: 800, reuse: 25000, power: 65, weapons: []string{"BOW"}, overHit: true, element: -1}},
	} {
		for _, mode := range []string{"before launch", "after launch", "cancel", "lost selection before", "lost selection after", "lost opponent before", "lost opponent after"} {
			t.Run(tc.name+"/"+mode, func(t *testing.T) {
				w := &tc.w
				a, b := shieldPair(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, Mode: "A1", TargetKind: "ONE", Attack: w}, 16)
				c := &play{inside: true, game: a.game, selected: &character{ObjectID: 3, Name: "Three", PosX: a.selected.PosX + 32, PosY: a.selected.PosY}, stream: &stream{Conn: &packetSink{}}}
				c.enter()
				t.Cleanup(c.leave)
				stop, err := a.game.BeginPvP(1, 2, false)
				if err != nil {
					t.Fatal(err)
				}
				defer stop()
				if a.syncMatch() != nil || b.syncMatch() != nil {
					t.Fatal("match")
				}
				syncPlayers(t, c, a, b, a)
				equipTestWeapon(a, itemDef{weaponType: w.weapons[0], bow: w.id == 56, stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
				a.mp = 2 * w.cost
				a.shots.loaded[1] = 1835
				now := time.Now()
				castShield(t, a, now)
				if !a.castingStarterStrike() {
					t.Fatal("missing strike")
				}
				launch, hit := a.pending[0].at, a.ready
				clickAt := now.Add(time.Millisecond)
				if mode == "after launch" {
					tickShield(t, a, launch)
					clickAt = launch.Add(time.Millisecond)
				}
				selectThird := func() {
					t.Helper()
					if err := a.action(packet{4}.ints(c.actor.id, 0, 0, 0).bytes(0), clickAt); err != nil {
						t.Fatal(err)
					}
				}
				a.Conn.(*packetSink).buf.Reset()
				selectThird()
				frames := peerPackets(t, a, 0x61, 0xa6, 14)
				if int32(le.Uint32(frames[1][1:])) != c.actor.id || a.target != c.actor.id || !a.castingStarterStrike() {
					t.Fatal("selection lost strike")
				}
				selectThird()
				peerPackets(t, a, 0x25)
				wantTarget := c.actor.id
				disappear := func(other *play) {
					t.Helper()
					other.selected.PosX += 4 << 11
					other.publishPeer()
					syncPlayers(t, a)
					if other == c {
						wantTarget = 0
					}
					if a.target != wantTarget || a.peers[other.actor.id].actor != nil || !a.castingStarterStrike() {
						t.Fatal("unexpected visibility transition")
					}
				}
				switch mode {
				case "lost selection before":
					disappear(c)
				case "lost opponent before":
					disappear(b)
				}
				if mode != "after launch" {
					tickShield(t, a, launch)
				}
				switch mode {
				case "lost selection after":
					disappear(c)
				case "lost opponent after":
					disappear(b)
				}
				lostOpponent := mode == "lost opponent before" || mode == "lost opponent after"
				wantPending := mode != "lost opponent before"
				if a.castingStarterStrike() != wantPending || len(b.seat.hits) != 0 || a.mp != 2*w.cost || a.shots.loaded[1] != 1835 {
					t.Fatal("early settlement")
				}
				if mode == "cancel" {
					if err := a.action(packet{0x37, 0, 0}, launch.Add(time.Millisecond)); err != nil {
						t.Fatal(err)
					}
				}
				tickShield(t, a, hit)
				if mode != "cancel" && !lostOpponent {
					if a.shots.loaded[1] != 0 {
						t.Fatal("shot not consumed")
					}
					a.shots.loaded[1] = 1835
				}
				tickShield(t, a, hit)
				if len(a.pending) != 0 {
					t.Fatal("stale strike")
				}
				if mode == "cancel" || lostOpponent {
					if mode == "cancel" {
						wantTarget = 0
					}
					if a.target != wantTarget || len(b.seat.hits) != 0 || a.mp != 2*w.cost || a.shots.loaded[1] != 1835 {
						t.Fatal("paid canceled strike")
					}
					return
				}
				if a.target != wantTarget || len(b.seat.hits) != 1 || a.mp != w.cost || a.shots.loaded[1] != 1835 {
					t.Fatal("wrong selection or cost", a.target, len(b.seat.hits), a.mp)
				}
				// Mortal Blow can miss. Its delivery and animation still identify the victim.
				msg := (<-b.seat.hits).animation
				if len(msg) < 9 || msg[0] != 0x48 || int32(le.Uint32(msg[5:])) != b.actor.id {
					t.Fatal("redirected strike")
				}
			})
		}
	}
}

func TestPhysicalNPCStrikeLosesPeerSelection(t *testing.T) {
	for _, mode := range []string{"before launch", "after launch", "cancel", "death", "lost NPC"} {
		t.Run(mode, func(t *testing.T) {
			w := &attackSkill{id: 29, rank: 1, cost: 10, reach: 40, escape: 400, hit: 1600, cool: 296, reuse: 15000, power: 29, weapons: []string{"DUALFIST"}, follow: true, element: -1}
			a := spellFixture(t, skillDefinition{ID: w.id, DisplayID: w.id, DisplayLevel: 1, Mode: "A1", TargetKind: "ONE", Attack: w}, 1)
			n := a.visible[29]
			n.data.Stats.Defence.Physical = 100
			equipTestWeapon(a, itemDef{weaponType: "DUALFIST", stats: map[string]int32{"pAtk": 50, "pAtkSpd": 325}})
			a.mp = 20
			a.shots.loaded[1] = 1835
			now := time.Now()
			a.regen = now.Add(time.Minute)
			tick := func(at time.Time) {
				t.Helper()
				if err := a.tickWithNPCs(at, func(*play, time.Time) error { return nil }); err != nil {
					t.Fatal(err)
				}
			}
			castShield(t, a, now)
			if !a.castingStarterStrike() {
				t.Fatal("missing strike")
			}
			launch, hit := a.pending[0].at, a.ready
			clickPlayer(t, a, 2)
			if a.target != 2 {
				t.Fatal("peer selection")
			}
			if mode == "after launch" {
				tick(launch)
			}
			a.game.visibility.publish(a.peers[2].actor, nil)
			syncPlayers(t, a)
			if a.target != 0 || !a.castingStarterStrike() {
				t.Fatal("selection loss canceled strike")
			}
			if mode != "after launch" {
				tick(launch)
			}
			if !a.castingStarterStrike() || a.mp != 20 || a.shots.loaded[1] != 1835 || n.hp != n.maxHP {
				t.Fatal("launch")
			}
			switch mode {
			case "cancel":
				if err := a.action(packet{0x37, 0, 0}, launch.Add(time.Millisecond)); err != nil {
					t.Fatal(err)
				}
			case "death":
				a.takeDamageAt(a.health, launch.Add(time.Millisecond))
			case "lost NPC":
				delete(a.visible, n.id)
			}
			tick(hit)
			if len(a.pending) > 0 || a.auto != nil {
				t.Fatal("unexpected follow-up")
			}
			if mode == "before launch" || mode == "after launch" {
				if n.hp >= n.maxHP || a.mp != 10 || a.shots.loaded[1] != 0 {
					t.Fatal("missing hit", n.hp, a.mp)
				}
				a.shots.loaded[1] = 1835
			} else if n.hp != n.maxHP || a.mp != 20 || a.shots.loaded[1] != 1835 {
				t.Fatal("canceled strike charged")
			}
			hp, mp := n.hp, a.mp
			tick(hit)
			if n.hp != hp || a.mp != mp || a.shots.loaded[1] != 1835 {
				t.Fatal("repeated impact")
			}
		})
	}
}
