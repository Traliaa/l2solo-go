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

func TestAtlasWorldBot(t *testing.T) {
	g := &Game{reference: time.Now()}
	if !g.rates.apply([]byte(`{"General.expRate":"1"}`)) {
		t.Fatal("rates")
	}
	g.server.ID = 2
	bot := &participant{id: 11, owner: "private-service-user", name: "Ranger", mapBot: true}
	human := &participant{id: 12, owner: "private-owner", name: "Bot123"}
	bot.here.Store(&presence{point{100, 101, 102}, 7})
	human.here.Store(&presence{point{100, 101, 102}, 8})
	g.chat = map[*participant]chan packet{bot: nil, human: nil}
	a := g.Atlas()
	if len(a.Actors) != 2 || a.Server != 2 {
		t.Fatal(a)
	}
	for _, v := range a.Actors {
		if v.Kind != map[int32]string{11: "bot", 12: "player"}[v.ID] || v.Y != 101 {
			t.Fatal(v)
		}
	}
	b, err := json.Marshal(a)
	if err != nil || strings.Contains(string(b), "private-") {
		t.Fatal(string(b), err)
	}
	s := g.Observe()
	if s.Bots != 1 || s.Online != 1 || len(s.Cells) != 1 || s.Cells[0].Bots != 1 || s.Cells[0].Players != 1 {
		t.Fatal(s)
	}
	delete(g.chat, bot)
	if g.Observe().Bots != 0 || len(g.Atlas().Actors) != 1 {
		t.Fatal("stale bot")
	}
}
