package interlude

import (
	"os"
	"path/filepath"
	"testing"

	pr "l2solo/internal/interlude/profession"
)

func TestSummonerRebind(t *testing.T) {
	for i, field := range []string{"Almors", "Camoniell", "Belthus", "Basilla", "Celestiel", "Brynthea"} {
		t.Run(field, func(t *testing.T) {
			var reg duelRegistry
			actor := &participant{id: 7}
			s := &play{life: life{actor: actor}}
			reg.slots[i] = duelRegistration{actor, 99}
			reg.forget(actor)
			crystal := 3361 + 5*i
			p := pr.Progress{Stage: 3, Vars: map[string]int{field: 3}, Bag: map[int]int{crystal: 1}}
			e := pr.Request{NPC: 27102 + i, Player: 7, Kind: "onAttack", Pet: true, Summon: 18, HP: 100, MaxHP: 100}
			check := func(event pr.Request, owner, pet int) {
				t.Helper()
				reg.bind(&event, p)
				if a, b := pr.DuelFor(event.World, event.NPC); a != owner || b != pet {
					t.Fatalf("duel %d/%d, expected %d/%d", a, b, owner, pet)
				}
			}
			bad := e
			bad.Kind = "onKill"
			check(bad, 0, 0)
			bad = e
			bad.HP--
			check(bad, 0, 0)
			bad = e
			bad.Pet = false
			check(bad, 0, 0)
			p.Bag[crystal] = 0
			check(e, 0, 0)
			p.Bag[crystal] = 1
			for _, state := range []int{1, 2, 4, 5, 6, 7} {
				p.Vars[field] = state
				check(e, 0, 0)
			}
			p.Vars[field] = 3
			slot := reg.bind(&e, p)
			if slot.owner != nil {
				t.Fatal("registration published before event accepted")
			}
			reg.publish(s, slot, e.NPC, pr.Transition{World: e.World})
			if slot.owner != actor || slot.pet != 18 || p.Bag[crystal] != 1 || p.Vars[field] != 3 {
				t.Fatal("paid duel not restored")
			}
			e.Player, e.Summon = 8, 19
			check(e, 7, 18)
		})
	}
}

func TestSummonerRebindVictory(t *testing.T) {
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" {
		t.Skip("requires compiled trial rules")
	}
	raw, err := os.ReadFile(filepath.Join(root, "230.json"))
	if err != nil {
		t.Fatal(err)
	}
	q, err := pr.ReadRules(raw)
	if err != nil {
		t.Fatal(err)
	}
	var reg duelRegistry
	s := &play{life: life{actor: &participant{id: 7}}}
	p := pr.Progress{Stage: 3, Vars: map[string]int{"Almors": 3}, Bag: map[int]int{3361: 1}}
	for _, kind := range []string{"onAttack", "onKill", "onKill"} {
		e := pr.Request{Kind: kind, NPC: 27102, Object: 11, Player: 7, Class: 11, Level: 39, Pet: true, Summon: 18, HP: 100, MaxHP: 100}
		slot := reg.bind(&e, p)
		r, _, err := q.Interact(os.DirFS(filepath.Join(root, "230")), p, e, pr.Dialog{})
		if err != nil {
			t.Fatal(err)
		}
		reg.publish(s, slot, e.NPC, r)
		p = r.Progress
		if kind == "onAttack" {
			if p.Vars["Almors"] != 3 || p.Bag[3361] != 1 || slot.owner != s.actor {
				t.Fatal("rebind", p)
			}
		} else if p.Vars["Almors"] != 6 || p.Bag[3361] != 0 || p.Bag[3364] != 1 || slot.owner != nil {
			t.Fatal("victory", p)
		}
	}
}
