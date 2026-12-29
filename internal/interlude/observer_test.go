package interlude

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestWorldObserver(t *testing.T) {
	a := &participant{id: 17, owner: "private-account"}
	a.here.Store(&presence{point: point{x: -1, y: 4096}})
	mob := &npc{data: &npcData{Type: "Monster"}, hp: 30}
	mob.moved.Store(&point{x: -100, y: 4096})
	g := &Game{chat: map[*participant]chan packet{a: nil}, reference: time.Now()}
	g.npcs = cells{{}: {mob, {data: &npcData{Type: "Merchant"}}}}
	g.ground.items = map[int32]*pile{1: {at: time.Now(), duration: time.Minute}, 2: {claimed: true, at: time.Now(), duration: time.Minute}, 3: {at: time.Now().Add(-time.Hour), duration: time.Second}}
	if !g.rates.apply([]byte(`{"General.expRate":"2"}`)) {
		t.Fatal("rates")
	}
	p := g.Presence()
	if len(p.IDs) != 1 || p.IDs[0] != 17 || p.At.IsZero() {
		t.Fatal(p)
	}
	s := g.Observe()
	if s.Online != 1 || s.Ground != 1 || len(s.Cells) != 2 || s.Cells[0].NPCs != 1 || s.Cells[1] != (WorldCell{X: -1, Y: 2, Players: 1, Alive: 1}) || s.Rates != [4]float64{2, 1, 1, 1} {
		t.Fatal(s)
	}
	raw, err := json.Marshal(s)
	if err != nil || strings.Contains(string(raw), a.owner) {
		t.Fatal("unexpected identity")
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 200 {
			mob.mu.Lock()
			mob.hp = int32(i % 2)
			mob.mu.Unlock()
			a.here.Store(&presence{point: point{x: int32(i)}})
		}
	}()
	for range 200 {
		_ = g.Presence()
		_ = g.Observe()
	}
	<-done
	mob.hp = 0
	delete(g.chat, a)
	s = g.Observe()
	if s.Online != 0 || s.Cells[1].Dead != 1 || s.Cells[1].Alive != 0 {
		t.Fatal(s)
	}
}

func TestWorldObserverPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires operator datapack")
	}
	p, err := loadGamePack(root, "")
	if err != nil {
		t.Fatal(err)
	}
	g := Game{gamePack: p, reference: time.Now()}
	s := g.Observe()
	var monsters, npcs int
	for _, c := range s.Cells {
		monsters += c.Alive + c.Dead
		npcs += c.NPCs
	}
	if monsters != p.report.Monsters || npcs+monsters != p.report.NPCs || s.Regions == 0 || monsters == 0 {
		t.Fatal(npcs, monsters, p.report)
	}
	t.Log("sectors", len(s.Cells), "NPC", npcs, "monsters", monsters, "regions", s.Regions)
}
