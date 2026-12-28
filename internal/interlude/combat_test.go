package interlude

import (
	"bytes"
	"encoding/json"
	"net"
	"sync"
	"testing"
	"time"

	"l2solo/internal/storage"
)

type packetSink struct {
	net.Conn
	buf bytes.Buffer
}

func (p *packetSink) Write(b []byte) (int, error) { return p.buf.Write(b) }
func TestConditionAndConcurrentHits(t *testing.T) {
	if hitRate(37, 34, 100) != 860 || hitRate(20, 99, 100) != 200 || hitRate(60, 40, 100) != 980 {
		t.Fatal("hit bounds")
	}
	b := hitBonus{Dark: bonusValue{-10}, Side: bonusValue{5}, Back: bonusValue{10}, High: bonusValue{3}}
	n := &npc{point: point{x: 10}, hp: 50, maxHP: 50, respawn: 15 * time.Second}
	for _, tc := range []struct {
		heading int32
		mod     int
		mult    float64
	}{{0, 103, 1.2}, {0x2000, 98, 1.1}, {0x8000, 93, 1}} {
		n.heading = tc.heading
		if m, f := b.condition(point{z: 51}, n, true); m != tc.mod || f != tc.mult {
			t.Fatal(m, f)
		}
	}
	now := time.Now()
	var wg sync.WaitGroup
	for range 64 {
		wg.Go(func() { n.health(now, 1) })
	}
	wg.Wait()
	if n.health(now.Add(15*time.Second-time.Nanosecond), 0) != 0 || n.health(now.Add(15*time.Second), 0) != 50 {
		t.Fatal("respawn")
	}
}
func checkStartingBattle(t *testing.T, p gamePack) {
	t.Helper()
	extra := 0
	if p.report.ClericQuest {
		extra = 35
	}
	if p.report.FighterPaths {
		extra += 392
	}
	if p.report.ElvenMystics {
		extra += 105
	}
	if p.report.DarkFighters {
		extra += 54
	}
	if p.report.DarkMystics {
		extra += 162
	}
	if p.report.OrcPaths {
		extra += 348
	}
	folk := 0
	if p.report.LittleWing {
		extra += 570
		folk += 4
	}
	if p.report.GetAPet {
		extra += 339
	}
	if p.report.Artisan {
		extra += 33
		folk++
	}
	if p.report.ShamanScavenger {
		extra += 89
		folk++
	}
	if p.report.ElvenPaths {
		extra += 25
		folk++
	}
	if len(p.kits) != 9 || p.report.Monsters != 562+extra || p.report.NPCs != 2123+extra+folk {
		t.Fatal(p.report)
	}
	var n *npc
	for _, group := range p.npcs {
		for _, v := range group {
			if v.data.ID == 18342 {
				n = v
				break
			}
		}
	}
	if n == nil || n.maxHP <= 0 || n.respawn != 15*time.Second {
		t.Fatal("gremlin")
	}
	now := time.Now()
	checkResponse(t, p, n)
	checkField(t, p)
	for _, id := range []int32{0, 44, 10} {
		var items []kitItem
		if err := json.Unmarshal(p.kits[id], &items); err != nil {
			t.Fatal(err)
		}
		var gear bag
		for i, v := range items {
			gear = append(gear, held{storage.InterludeItem{ObjectID: int32(i + 100), ItemID: v.ID, Quantity: v.Count, EquippedSlot: v.Slot}, p.defs[v.ID]})
		}
		if got := gear.doll(nil); !bytes.Equal(got[28:32], got[56:60]) || le.Uint32(got[28:]) == 0 {
			t.Fatal("right hand")
		}
		c := &character{ObjectID: 1, ClassID: id, PosX: n.x, PosY: n.y, PosZ: n.z}
		sink := &packetSink{}
		s := play{stream: &stream{Conn: sink}, selected: c, game: &Game{gamePack: p, reference: midnight(now)}, inside: true, bags: map[int32]bag{1: gear}, mp: 30}
		if err := s.syncNPCs(); err != nil {
			t.Fatal(err)
		}
		act := packet{4}.ints(n.id, 1, 2, 3).bytes(0)
		if err := s.action(act, now); err != nil || s.target != n.id {
			t.Fatal(err)
		}
		magic := packet{0x2f}.ints(1177, 0).bytes(0)
		c.PosX += 2000
		if err := s.action(act, now); err != nil || len(s.pending) != 0 {
			t.Fatal("range", err)
		}
		c.PosX = n.x
		if err := s.action(magic, now); err != nil {
			t.Fatal(err)
		}
		if id != 10 {
			if len(s.pending) != 0 {
				t.Fatal("unlearned spell")
			}
			if err := s.action(act, now); err != nil {
				t.Fatal(err)
			}
		} else if s.mp != 28 {
			t.Fatal("initial MP", s.mp)
		}
		count := 1
		if id == 44 {
			count = 2
		}
		if len(s.pending) != count {
			t.Fatal(id, len(s.pending))
		}
		last := s.pending[count-1]
		if id == 10 && (last.spell == nil || last.spell.magicLevel != 1 || last.spell.power != 12 || last.damage < 0) {
			t.Fatal(last)
		}
		if err := s.tick(s.pending[0].at.Add(-1)); err != nil || n.health(now, 0) != n.maxHP {
			t.Fatal("early", err)
		}
		if err := s.tick(last.at); err != nil || len(s.pending) != 0 {
			t.Fatal(err)
		}
		if id == 10 && (s.mp != 21 || n.health(last.at, 0) != max(0, n.maxHP-last.damage)) {
			t.Fatal("impact", s.mp, last)
		}
		if id != 10 && n.hp > 0 {
			if err := s.tick(s.ready); err != nil || len(s.pending) != count {
				t.Fatal("repeat", err)
			}
			if err := s.action([]byte{0x37, 0, 0}, s.ready); err != nil || s.auto != nil || len(s.pending) != 0 {
				t.Fatal("cancel", err)
			}
		}
		n.hp = n.maxHP
		n.revive = time.Time{}
	}
}
