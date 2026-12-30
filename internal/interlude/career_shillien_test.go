package interlude

import (
	"testing"
	"time"

	pr "l2solo/internal/interlude/profession"
)

func TestRestoreShillienTrialEncounter(t *testing.T) {
	now := time.Unix(1000, 0)
	g := &Game{}
	g.careers = &careerPack{summons: map[int]*npcData{30613: {ID: 30613}, 27101: {ID: 27101, Type: "Monster"}}}
	g.careers.summons[27101].Stats.HP.Value = 100
	s := &play{game: g, selected: &character{PosX: 10, PosY: 20, PosZ: 30}, career: &career{objects: map[*npc]int{}}}
	for _, tc := range []struct {
		id, npcID, stage, target int
		want                     point
		end                      time.Time
	}{
		{219, 30476, 10, 30613, point{10, 20, 30}, time.Time{}},
		{229, 30630, 4, 27101, point{70381, 109638, -3726}, now.Add(120 * time.Second)},
	} {
		p := pr.Progress{Stage: tc.stage, Bag: map[int]int{}}
		if tc.id == 229 {
			s.restoreTrialEncounter(tc.id, tc.npcID, p, now)
			if len(s.career.objects) != 0 {
				t.Fatal("missing brimstone")
			}
			p.Bag[3323] = 1
		}
		s.restoreTrialEncounter(tc.id, tc.npcID+1, p, now)
		if len(s.career.objects) != 0 {
			t.Fatal("wrong NPC")
		}
		for range 2 {
			s.restoreTrialEncounter(tc.id, tc.npcID, p, now)
			s.restoreTrialEncounter(tc.id, tc.npcID, p, now)
			if len(s.career.objects) != 1 {
				t.Fatal(tc, len(s.career.objects))
			}
			for n, quest := range s.career.objects {
				if quest != tc.id || int(n.data.ID) != tc.target || n.point != tc.want || !g.spirits.live[n].Equal(tc.end) || !s.careerOwns(n, tc.id, now) {
					t.Fatal(tc, n)
				}
			}
			s.clearCareer(tc.id)
		}
		p.Stage++
		s.restoreTrialEncounter(tc.id, tc.npcID, p, now)
		if len(g.spirits.live) != 0 {
			t.Fatal("restored completed encounter")
		}
	}
}

func TestZeruelKilledOutsideOwnerSession(t *testing.T) {
	now := time.Unix(1000, 0)
	g := &Game{}
	d := &npcData{ID: 27101, Type: "Monster"}
	d.Stats.HP.Value = 100
	g.careers = &careerPack{summons: map[int]*npcData{27101: d}}
	s := &play{game: g, career: &career{objects: map[*npc]int{}, worlds: map[int]map[string]any{}, timers: map[careerTimer]careerDeadline{}}}
	p := pr.Progress{Stage: 4, Bag: map[int]int{3323: 1}}
	s.restoreTrialEncounter(229, 30630, p, now)
	old := g.spirits.snapshot(now)[0]
	old.health(now, 100)
	if !s.careerOwns(old, 229, now) {
		t.Fatal("owner lost the killing blow")
	}
	s.restoreTrialEncounter(229, 30630, p, now)
	s.restoreTrialEncounter(229, 30630, p, now)
	remaining := g.spirits.snapshot(now)
	if len(remaining) != 1 || remaining[0] == old || len(s.career.objects) != 1 || s.careerOwns(old, 229, now) {
		t.Fatal("stale or duplicate first encounter")
	}
	s.clearCareer(229)

	timer := careerTimer{229, "zeruel_cleanup"}
	s.career.worlds[229] = map[string]any{"_drevanulPrinceZeruel": true, "_swordOfBinding": true}
	s.career.timers[timer] = careerDeadline{due: now.Add(300 * time.Second)}
	last := s.spawnCareer(229, 27101, point{}, now.Add(299*time.Second))
	last.mu.Lock()
	last.resolving = true
	last.hp = 0
	last.mu.Unlock()
	s.pruneZeruel(now)
	if !s.careerOwns(last, 229, now) || s.career.worlds[229]["_drevanulPrinceZeruel"] != true {
		t.Fatal("pending death discarded")
	}
	last.mu.Lock()
	last.resolving = false
	last.mu.Unlock()
	s.pruneZeruel(now)
	if len(g.spirits.snapshot(now)) != 0 || len(s.career.objects) != 0 || len(s.career.worlds[229]) != 0 || len(s.career.timers) != 0 {
		t.Fatal("Evert still blocked")
	}
}

func TestZeruelDeadlineDuringKill(t *testing.T) {
	start := time.Unix(1000, 0)
	end := start.Add(299 * time.Second)
	cleanup := start.Add(300 * time.Second)
	hit := end.Add(-time.Nanosecond)
	timer := careerTimer{229, "zeruel_cleanup"}
	for _, result := range []string{"despawn", "rollback", "unknown", "foreign", "owner"} {
		g := &Game{}
		n := &npc{data: &npcData{ID: 27101, Type: "Monster"}, hp: 1}
		g.spirits.live = map[*npc]time.Time{n: end}
		c := &career{objects: map[*npc]int{n: 229}, worlds: map[int]map[string]any{229: {"_drevanulPrinceZeruel": true}}, timers: map[careerTimer]careerDeadline{timer: {due: cleanup}}}
		s := &play{game: g, career: c}
		s.journal[229] = 9
		n.resolving = result != "despawn"
		if len(g.spirits.snapshot(end)) != 0 || s.careerOwns(n, 229, end) {
			t.Fatal(result, "visible or hittable after deadline")
		}
		if result == "despawn" {
			s.pruneCareerSpawns(end)
			if len(c.objects) != 0 || c.worlds[229]["_drevanulPrinceZeruel"] != true {
				t.Fatal("expected one second between despawn and reset")
			}
		} else {
			if !s.pruneCareerSpawns(cleanup) || !s.careerOwns(n, 229, hit) || c.worlds[229]["_drevanulPrinceZeruel"] != true {
				t.Fatal(result, "pending hit discarded")
			}
			switch result {
			case "unknown":
				n.killUncertain = true
			case "rollback":
				n.resolving = false
			case "owner", "foreign":
				n.hp = 0
				g.spirits.snapshot(cleanup)
				if !s.pruneCareerSpawns(cleanup) || !s.careerOwns(n, 229, hit) {
					t.Fatal(result, "lost before careerHit")
				}
				if result == "owner" {
					s.removeCareerNPC(n)
				}
				n.resolving = false
			}
		}
		g.spirits.snapshot(cleanup)
		s.pruneCareerSpawns(cleanup)
		if len(g.spirits.live) != 0 || len(c.objects) != 0 || len(c.timers) != 0 || len(c.worlds[229]) != 0 || s.careerOwns(n, 229, hit) {
			t.Fatal(result, "stale encounter")
		}
	}
}
