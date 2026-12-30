package profession

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"strconv"
	"strings"
	"testing"
)

type proof struct{ class, mark, xp, sp int }

var proofs = map[int]proof{212: {4, 2633, 79832, 3750}, 214: {11, 2674, 80265, 30000}, 217: {4, 2734, 39571, 2500}, 226: {4, 2820, 134839, 50000}, 229: {4, 3307, 139796, 40000},
	211: {1, 2627, 72394, 11250}, 213: {7, 2673, 72126, 11000}, 215: {15, 2721, 77382, 16000},
	218: {19, 3140, 104591, 11250}, 219: {35, 3172, 68183, 1750}, 220: {45, 3203, 91457, 2500},
	222: {1, 2762, 47015, 20000}, 223: {1, 3276, 117454, 25000}, 224: {7, 3293, 54726, 20250},
	225: {7, 2809, 37831, 18750}, 227: {15, 2821, 164032, 17500}, 228: {11, 2840, 139039, 40000},
	230: {11, 3336, 148409, 30000}, 232: {50, 3390, 92955, 16250}, 233: {50, 2879, 63483, 17500},
}

func TestTrialPack(t *testing.T) {
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" {
		t.Skip("requires compiled trial rules and local dialogs")
	}
	for _, route := range routes {
		t.Run(strconv.Itoa(route.Class), func(t *testing.T) {
			bag := map[int]int{57: 100000, 1341: 1000}
			l := openLab(t, route.Parent, 15422851, bag)
			for _, id := range route.Quests {
				want := proofs[id]
				want.class = route.Parent
				state := playTrial(t, root, id, want, bag, l)
				bag = state.Bag
			}
			npc := masters[route.Script()][0]
			target, err := route.MasterAction(os.DirFS(filepath.Join(root, route.Script())))
			must(t, err)
			r, ok := Promotion(npc, route.Parent, target, 40, bag)
			if !ok || r != route {
				t.Fatal("wrong transfer", route, bag)
			}
			if l != nil && os.Getenv("TEST_CT0_0127") != "" {
				_, err = l.db.ExecContext(l.ctx, "INSERT INTO trial_test_choice VALUES ($1,$2,$3,$4)", l.id, npc, target, r.Class)
				must(t, err)
			} else {
				l.promote(r, bag)
			}
			if bag[7562] <= 0 {
				t.Fatal("missing diamonds")
			}
		})
	}
}
func playTrial(t *testing.T, root string, id int, want proof, bag map[int]int, l *lab) Transition {
	name := filepath.Join(root, strconv.Itoa(id))
	b, err := os.ReadFile(name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	q, err := ReadRules(b)
	if err != nil {
		t.Fatal(err)
	}
	files := os.DirFS(name)
	var dialog Dialog
	state := Transition{Progress: Progress{Bag: bag, Vars: map[string]int{}, Diamonds: map[string]bool{}}}
	e := Request{Level: 40, Class: want.class, MaxHP: 100, HP: 25, Object: 1, Player: 1}
	if id == 230 {
		e.Summon = 2
		e.Pet = true
		e.HP = 100
	}
	summons := map[int]int{}
	picked := map[int]bool{}
	visited := map[string]bool{}
	var lastNPC int
	var path, trace []string
	var errors []string
	var seen map[string]bool
	var try func(Request, int, Dialog) bool
	try = func(req Request, depth int, previous Dialog) (accepted bool) {
		checkpoint := len(trace)
		defer func() {
			if !accepted {
				trace = trace[:checkpoint]
			}
		}()
		trace = append(trace, fmt.Sprintf("%s %d %d %d %s", req.Kind, req.NPC, req.Roll(100), req.Weapon, req.Action))
		if req.NPC == 20279 || slices.Contains(q.Summons, req.NPC) && summons[req.NPC] == 0 {
			return false
		}
		if depth > 12 {
			return false
		}
		req.World = state.World
		if req.Kind == "onKill" {
			attack := req
			attack.Kind = "onAttack"
			if hit, er := q.apply(state.Progress, attack); er == nil {
				req.World = hit.World
				for _, fx := range hit.Effects {
					if fx.Name == "npc.setScriptValue" {
						req.ScriptValue = fx.Args[0].(int)
					}
				}
			}
		}
		result, next, err := q.Interact(files, state.Progress, req, previous)
		if err != nil {
			errors = append(errors, err.Error())
			return false
		}
		added := maps.Clone(summons)
		for _, fx := range result.Effects {
			switch fx.Name {
			case "addSpawn":
				added[fx.Args[0].(int)]++
			case "checkSpawn":
				added[fx.Args[0].(int)] = max(added[fx.Args[0].(int)], fx.Args[1].(int))
			}
		}
		newSpawn := false
		for id, n := range added {
			if n > 0 && summons[id] == 0 {
				newSpawn = true
			}
		}
		if !reflect.DeepEqual(state.Progress, result.Progress) || newSpawn {
			if id == 226 && result.Bag[2813] > 1 {
				return false
			}
			if id == 220 {
				for item := 3228; item <= 3232; item++ {
					if result.Bag[item] > state.Bag[item] && picked[item] {
						return false
					}
				}
				for _, item := range []int{3223, 3225, 3227, 3233} {
					if result.Bag[item] > 1 {
						return false
					}
				}
			}
			if id == 230 && result.Bag[3353] > 6 {
				return false
			}
			key := fmt.Sprint(result.Progress, added)
			if visited[key] {
				return false
			}
			visited[key] = true
			for item := 3228; item <= 3232; item++ {
				if result.Bag[item] > 0 {
					picked[item] = true
				}
			}
			path = append(path, fmt.Sprintf("%d%s/%d", req.NPC, req.Action, result.Stage))
			lastNPC = req.NPC
			if req.Kind == "onKill" && added[req.NPC] > 0 {
				added[req.NPC]--
			}
			summons = added
			if !reflect.DeepEqual(state.Progress, result.Progress) {
				l.save(id, state.Progress, result)
			}
			dialog = next
			state = result
			return true
		}
		if result.Page == "" || !strings.HasSuffix(result.Page, ".htm") {
			return false
		}
		if seen[result.Page] {
			return false
		}
		seen[result.Page] = true
		for _, a := range next.actions {
			req.Kind = "onEvent"
			req.Action = a
			if try(req, depth+1, next) {
				return true
			}
		}
		return false
	}
	for step := 0; step < 600 && state.Stage >= 0; step++ {
		errors = nil
		e.Weapon = 0
		for _, w := range []int{3026, 3027, 3028, 3029} {
			if state.Bag[w] > 0 {
				e.Weapon = w
			}
		}
		progress := false
		if state.Page != "" {
			seen = map[string]bool{}
			for _, a := range dialog.actions {
				req := e
				req.Kind = "onEvent"
				req.NPC = lastNPC
				req.Object = lastNPC
				req.Action = a
				if try(req, 0, dialog) {
					progress = true
					break
				}
			}
			if progress {
				continue
			}
		}
	outer:
		for _, roll := range []int{0, 99, 50, 25, 75, 10, 40, 60, 90} {
			e.Roll = func(n int) int { return roll * n / 100 }
			for _, group := range []struct {
				kind string
				ids  []int
			}{{"onAttack", q.AddAttackId}, {"onTalk", q.AddTalkId}, {"onKill", q.AddKillId}} {
				e.Kind = group.kind
				for j := range group.ids {
					npc := group.ids[(step+j)%len(group.ids)]
					e.NPC = npc
					e.Object = npc
					seen = map[string]bool{}
					if try(e, 0, Dialog{}) {
						progress = true
						break outer
					}
				}
			}
		}
		if !progress {
			break
		}
	}
	if state.Stage != -1 {
		for _, s := range errors {
			if !strings.Contains(s, "ineligible") {
				t.Log(s)
				break
			}
		}
		t.Fatalf("stage %d bag %v last %v", state.Stage, state.Bag, path[max(0, len(path)-4):])
	}
	if state.Bag[want.mark] != 1 || state.XP != want.xp || state.SP != want.sp {
		t.Fatal(state)
	}
	if _, err = q.apply(state.Progress, e); err == nil {
		t.Fatal("duplicate completion")
	}
	if l != nil && os.Getenv("LW_TEST_SOCKET") != "" {
		if err := os.WriteFile(filepath.Join(os.Getenv("LW_TEST_SOCKET"), fmt.Sprintf("path-%d-%d", want.class, id)), []byte(strings.Join(trace, "\n")), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return state
}

func TestChampionFangs(t *testing.T) {
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" {
		t.Skip("requires private rules")
	}
	b, err := os.ReadFile(filepath.Join(root, "223.json"))
	must(t, err)
	q, err := ReadRules(b)
	must(t, err)
	for _, class := range []int{1, 45} {
		for npc := 20577; npc <= 20582; npc++ {
			for _, count := range []int{98, 99, 100} {
				threshold := 500000 + 100000*(npc-20577)
				for _, roll := range []int{0, threshold - 1, min(threshold, 999999), 999999} {
					p := Progress{Stage: 12, Bag: map[int]int{3285: 1, 3291: 99, 3292: count}}
					r, err := q.apply(p, Request{Kind: "onKill", NPC: npc, Class: class, Level: 39, Player: 1, Roll: func(int) int { return roll }})
					must(t, err)
					want, stage := count, 12
					if count < 100 && roll < 500000+100000*(npc-20577) {
						want++
						if want == 100 {
							stage = 13
						}
					}
					if r.Bag[3292] != want || r.Bag[3291] != 99 || r.Stage != stage {
						t.Fatalf("%d %d %d: %+v", npc, count, roll, r)
					}
				}
			}
		}
	}
}
