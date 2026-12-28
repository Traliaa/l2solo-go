// Living Worlds CT0 0.1.27 WarriorFishingBlock. Timers advance on NPC observation.
package interlude

import (
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type catchTimer struct {
	target   *participant
	activate time.Time
	active   bool
}

// Only read the literal NPC lines from the local patch. Never run script code.
func (f *fishingData) loadCatchSpeech(dir string) error {
	raw, err := os.ReadFile(filepath.Join(dir, "scripts/ai/others/WarriorFishingBlock.java"))
	if err != nil {
		return err
	}
	literal := regexp.MustCompile(`"([^"\r\n]+)"`)
	for i, key := range []string{"SPAWN", "ATTACK", "KILL"} {
		_, tail, ok := strings.Cut(string(raw), "NPC_STRINGS_ON_"+key+" =")
		block, _, closed := strings.Cut(tail, "};")
		if !ok || !closed {
			return fmt.Errorf("missing fishing speech %s", key)
		}
		for _, m := range literal.FindAllStringSubmatch(block, -1) {
			f.speech[i] = append(f.speech[i], m[1])
		}
		if len(f.speech[i]) != 3 {
			return fmt.Errorf("unexpected fishing speech %s", key)
		}
	}
	return nil
}

func (g *Game) catchSpeech(n *npc, event int, name string) {
	if g == nil || g.fishing == nil || g.fishing.angling == nil || n.data.ID < 18319 || n.data.ID > 18326 {
		return
	}
	if event == 1 && rand.IntN(100) >= 33 {
		return
	}
	lines := g.fishing.angling.speech[event]
	if len(lines) == 0 {
		return
	}
	text := strings.ReplaceAll(lines[rand.IntN(len(lines))], "$s1!", name)
	id := n.data.Display
	if id == 0 {
		id = n.data.ID
	}
	g.broadcast(nil, n.location(), packet{2}.ints(n.id, 0, 1000000+id).text(text))
}

func (g *Game) visibleCatches(list []*npc, now time.Time) []*npc {
	var started []struct {
		n    *npc
		name string
	}
	g.spirits.mu.Lock()
	for n, t := range g.catches {
		n.mu.Lock()
		expired := !now.Before(t.activate.Add(50 * time.Second))
		if !n.resolving && (n.hp == 0 || expired || !t.active && !now.Before(t.activate) && (t.target == nil || t.target.here.Load() == nil)) {
			n.hp = 0 // invalidate pending attacks referencing the old object
			delete(g.catches, n)
			n.mu.Unlock()
			continue
		}
		shout := !n.resolving && !t.active && !now.Before(t.activate)
		if shout {
			t.active = true
			if n.hate == nil {
				n.hate = map[*participant]int64{}
				n.damage = map[*participant]int64{}
			}
			n.hate[t.target] += 2000
		}
		n.mu.Unlock()
		if shout {
			started = append(started, struct {
				n    *npc
				name string
			}{n, t.target.name})
		}
		list = append(list, n)
	}
	g.spirits.mu.Unlock()
	for _, v := range started {
		g.catchSpeech(v.n, 0, v.name)
	}
	return list
}
