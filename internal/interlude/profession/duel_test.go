package profession

import (
	"maps"
	"os"
	"path/filepath"
	"testing"
)

func TestSummonerDuelOutcomes(t *testing.T) {
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" {
		t.Skip("requires private trial rules")
	}
	b, err := os.ReadFile(filepath.Join(root, "230.json"))
	must(t, err)
	q, err := ReadRules(b)
	must(t, err)
	for i, name := range []string{"Almors", "Camoniell", "Belthus", "Basilla", "Celestiel", "Brynthea"} {
		t.Run(name, func(t *testing.T) {
			item := 3360 + 5*i
			p := Progress{Stage: 1, Vars: map[string]int{name: 2}, Bag: map[int]int{item: 1}}
			e := Request{Kind: "onAttack", Class: 11, Level: 40, Player: 7, NPC: 27102 + i, HP: 100, MaxHP: 100}
			refused, err := q.apply(p, e)
			must(t, err)
			if refused.Vars[name] != 2 {
				t.Fatal("owner started duel")
			}
			e.Pet = true
			e.Summon = 18
			e.HP = 99
			refused, err = q.apply(p, e)
			must(t, err)
			if refused.Vars[name] != 2 {
				t.Fatal("injured opponent")
			}
			e.HP = 100
			active, err := q.apply(p, e)
			must(t, err)
			if active.Vars[name] != 3 || active.Bag[item+1] != 1 || active.Bag[item] != 0 {
				t.Fatal(active)
			}
			e.World = active.World
			e.HP = 75
			same, err := q.apply(active.Progress, e)
			must(t, err)
			if same.Vars[name] != 3 || !maps.Equal(same.Bag, active.Bag) {
				t.Fatal("same pet penalized")
			}
			death := e
			death.Kind = "onDeath"
			death.Pet = false
			death.Summon = 0
			if _, err = q.apply(active.Progress, death); err == nil {
				t.Fatal("death before subscription")
			}
			for _, other := range []int{0, 19} {
				change := e
				change.Summon = other
				change.Pet = other != 0
				interference := change
				interference.World = WithDuel(active.World, e.NPC, 11, 42)
				foreign, err := q.apply(active.Progress, interference)
				must(t, err)
				want := DuelFoul{NPC: e.NPC, Owner: 11, Field: name}
				if foreign.Foul == nil || *foreign.Foul != want || foreign.Vars[name] != 3 ||
					!maps.Equal(foreign.Bag, map[int]int{item + 2: 1}) || foreign.World["deathListener"] != nil {
					t.Fatal("wrong penalty recipient", foreign)
				}
				if owner, pet := DuelFor(active.World, e.NPC); owner != e.Player || pet != e.Summon {
					t.Fatal("shared world changed")
				}
				foul, err := q.apply(active.Progress, change)
				must(t, err)
				if foul.Vars[name] != 5 || !maps.Equal(foul.Bag, map[int]int{item + 2: 1}) {
					t.Fatal("foul", foul)
				}
				duplicate, err := q.apply(foul.Progress, change)
				must(t, err)
				if !maps.Equal(duplicate.Bag, foul.Bag) {
					t.Fatal("duplicate foul")
				}
				death.World = foul.World
				loss, err := q.apply(active.Progress, death)
				must(t, err)
				if loss.Vars[name] != 4 || !maps.Equal(loss.Bag, active.Bag) {
					t.Fatal("defeat", loss)
				}
				repeat, err := q.apply(loss.Progress, death)
				must(t, err)
				if repeat.Vars[name] != 4 || !maps.Equal(repeat.Bag, loss.Bag) {
					t.Fatal("duplicate death")
				}
			}
		})
	}
}
