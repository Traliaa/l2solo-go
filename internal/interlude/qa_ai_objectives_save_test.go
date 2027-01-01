package interlude

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
)

func objectiveHunter(t *testing.T) *play {
	t.Helper()
	s := stockHunter(t, 0, 0)
	s.game.mods = &statMods{}
	k := &npcData{ID: 27090, Type: "Monster"}
	k.Stats.HP.Value = 100
	s.game.careers = &careerPack{summons: map[int]*npcData{27090: k}}
	s.career = &career{objects: map[*npc]int{}}
	t.Cleanup(func() {
		if s.career != nil {
			s.leave()
		}
	})
	return s
}

func TestObjectiveKadeshExpiry(t *testing.T) {
	s := objectiveHunter(t)
	end := time.Unix(300, 0)
	hit := end.Add(-time.Millisecond)
	k := s.spawnCareer(224, 27090, position(s.selected), end)
	if !s.careerOwns(k, 224, hit) || s.careerOwns(k, 224, end) || delayedTrial(224) {
		t.Fatal("invalid Kadesh deadline or delay")
	}
	// The killing hit precedes expiry, but a second viewer refreshes the
	// shared registry while the kill transaction is still settling.
	k.resolving = true
	if len(s.game.temporaryNPCs(end)) != 0 || s.careerOwns(k, 224, end) {
		t.Fatal("expired target still visible or eligible")
	}
	if !s.careerOwns(k, 224, hit) {
		t.Fatal("lost pre-deadline hit before Q224 callback")
	}
	k.resolving = false
	s.game.temporaryNPCs(end)
	if s.careerOwns(k, 224, hit) {
		t.Fatal("retained settled summon")
	}
	unknown := s.spawnCareer(224, 27090, position(s.selected), end)
	unknown.resolving, unknown.killUncertain = true, true
	s.game.temporaryNPCs(end)
	if s.careerOwns(unknown, 224, hit) {
		t.Fatal("retained uncertain transaction")
	}
}

// The stage and the class below are inputs to the CT0 rule interpreter.
// Only the summon lifecycle runs on the bot. No inventory or XP is written.
func TestObjectiveKadeshReplanModel(t *testing.T) {
	root := os.Getenv("LW_TRIAL_FIXTURES")
	if root == "" {
		t.Skip("requires compiled CT0 trial rules")
	}
	raw, err := os.ReadFile(filepath.Join(root, "224.json"))
	if err != nil {
		t.Fatal(err)
	}
	q, err := pr.ReadRules(raw)
	if err != nil {
		t.Fatal(err)
	}
	files := os.DirFS(filepath.Join(root, "224"))
	pages := map[string]string{}
	entries, err := os.ReadDir(filepath.Join(root, "224"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range entries {
		if filepath.Ext(f.Name()) == ".htm" {
			b, e := os.ReadFile(filepath.Join(root, "224", f.Name()))
			if e != nil {
				t.Fatal(e)
			}
			pages[f.Name()] = string(b)
		}
	}
	p := pr.Progress{Stage: 10}
	e := pr.Request{Class: 22, Player: 1, Level: 39, Roll: func(int) int { return 0 }}
	apply := func(kind string, npc int) pr.Transition {
		t.Helper()
		e.Kind, e.NPC, e.Object = kind, npc, npc
		r, _, err := q.Interact(files, p, e, pr.Dialog{})
		if err != nil {
			t.Fatal(kind, npc, p.Stage, err)
		}
		if p.Stage != 14 && (r.XP != 0 || r.SP != 0 || r.Bag[3293] != 0) {
			t.Fatal("early reward", r)
		}
		p = r.Progress
		return r
	}
	for _, mob := range []int{20230, 20233, 20551, 20563} {
		apply("onKill", mob)
	}
	apply("onTalk", 30717)
	apply("onTalk", 30626)
	if p.Stage != 13 || p.Bag[3028] != 1 || p.Bag[17] != 10 {
		t.Fatal("bow quest", p)
	}
	hunt := func(s *play, at time.Time) *npc {
		t.Helper()
		plan := q.Propose(p, e, pages, 3293, func(n int) bool { return n == 20577 || n == 30626 })
		if !slices.Equal(plan.Monsters, []int{20577}) {
			t.Fatal("no Leto retry", plan)
		}
		for range 121 {
			apply("onKill", 20577)
		}
		if p.Bag[3306] != 121 {
			t.Fatal("counter", p)
		}
		r := apply("onKill", 20577)
		if p.Bag[3306] != 0 || p.Stage != 13 {
			t.Fatal("summon cost", p)
		}
		s.careerEffects(224, nil, r, at)
		live := s.game.temporaryNPCs(at)
		if len(live) != 1 || live[0].data.ID != 27090 || !s.careerOwns(live[0], 224, at.Add(300*time.Second-time.Millisecond)) || s.careerOwns(live[0], 224, at.Add(300*time.Second)) {
			t.Fatal("Kadesh ownership or TTL")
		}
		return live[0]
	}
	now := time.Unix(1000, 0)
	s := objectiveHunter(t)
	k := hunt(s, now)
	s.leave()
	if len(s.game.temporaryNPCs(now)) != 0 {
		t.Fatal("summon survived logout")
	}
	next := objectiveHunter(t)
	if next.careerOwns(k, 224, now) {
		t.Fatal("lost summon reused")
	}
	hunt(next, now)
	next.pruneCareerSpawns(now.Add(300 * time.Second))
	if len(next.career.objects) != 0 {
		t.Fatal("expired summon not pruned")
	}
	hunt(next, now.Add(301*time.Second))
	e.Weapon = 3028 // Model the right hand checked by the original onKill.
	apply("onKill", 27090)
	if p.Stage != 14 || p.Bag[3300] != 1 {
		t.Fatal("missing hand-in stage", p)
	}
	next.leave()
	plan := q.Propose(p, e, pages, 3293, func(n int) bool { return n == 20577 || n == 30626 })
	if plan.NPC != 30626 || len(plan.Actions) != 0 || len(plan.Monsters) != 0 {
		t.Fatal("hand-in after logout", plan)
	}
	done := apply("onTalk", plan.NPC)
	if p.Stage != -1 || p.Bag[3293] != 1 || p.Bag[3300] != 0 || p.Bag[3028] != 0 || done.XP != 54726 || done.SP != 20250 {
		t.Fatal("wrong reward", done)
	}
	if _, _, err = q.Interact(files, p, e, pr.Dialog{}); err == nil {
		t.Fatal("accepted duplicate hand-in")
	}
}
