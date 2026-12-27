package interlude

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestAtlas(t *testing.T) {
	a := &participant{id: 14, name: "Test", owner: "private-owner", profession: 10}
	a.here.Store(&presence{point{-81, 32, 1}, 6})
	mob := &npc{id: 42, data: &npcData{ID: 33, Name: "Target", Type: "Monster", Level: 4}, hp: 22, maxHP: 55}
	g := Game{chat: map[*participant]chan packet{a: nil}}
	g.npcs = cells{{}: {mob}}
	frame := g.Atlas()
	b, e := json.Marshal(frame)
	if e != nil || strings.Contains(string(b), a.owner) || len(frame.Actors) != 2 || frame.Actors[0].Name != "Test" || frame.Actors[0].X != -81 || frame.Actors[0].Template != 10 || frame.Actors[1].HP != 22 {
		t.Fatal(frame)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 100 {
			a.here.Store(&presence{point{x: int32(i)}, 6})
			mob.moved.Store(&point{x: -int32(i)})
			mob.mu.Lock()
			mob.hp = 0
			mob.revive = time.Now().Add(time.Minute)
			mob.mu.Unlock()
		}
	}()
	for range 100 {
		_ = g.Atlas()
	}
	<-done
	a.here.Store(nil)
	v := g.Atlas().Actors
	if len(v) != 1 || v[0].Kind != "dead" || v[0].Revive <= 0 || v[0].X != -99 {
		t.Fatal(v)
	}
}
func TestAtlasPack(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	p, e := loadGamePack(root, "")
	if e != nil {
		t.Fatal(e)
	}
	g := Game{gamePack: p}
	seen := map[int32]bool{}
	for _, a := range g.Atlas().Actors {
		if a.Name == "" || seen[a.ID] || a.Template <= 0 || a.Kind == "mob" && a.MaxHP <= 0 {
			t.Fatal(a)
		}
		seen[a.ID] = true
	}
	if len(seen) != int(p.report.NPCs) {
		t.Fatal(len(seen))
	}
}
