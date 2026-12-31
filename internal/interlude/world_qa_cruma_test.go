package interlude

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQACGradeCrumaWalk(t *testing.T) {
	dir := os.Getenv("QA_CRUMA_GEO")
	if dir == "" {
		t.Skip("requires original 20_21.l2j")
	}
	tile, err := loadTile(filepath.Join(dir, "20_21.l2j"))
	if err != nil {
		t.Fatal(err)
	}
	geo := &region{tiles: map[[2]int32]*region{{20, 21}: tile}}
	if !geo.qaCrumaOpen() {
		t.Fatal("broken round trip")
	}
	for landing, start := range crumaLandings {
		s, m, _ := qaRingHunt(t)
		s.game.geo = geo
		target := &npc{id: 74, data: &npcData{Type: "Monster", Level: 41, ID: 20214}, point: point{20545, 116704, -12131}, hp: 100, maxHP: 100}
		target.data.Reward.XP = 1
		m.drops[1805] = []int32{20214}
		m.byID = map[int32][]*npc{20214: {target}}
		p := &huntingParty{members: []*play{s}, campus: m}
		s.visible = map[int32]*npc{target.id: target}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = start.x, start.y, start.z+5
		now := time.Unix(100, 0)
		s.selected.Xp = 4500
		if p.qaExcuro(s, now) != nil {
			t.Fatal("overlevel")
		}
		s.selected.Xp = 4100
		s.journal[216] = 6
		if busy, e := p.qaCrumaPulse(s, now); busy || e != nil {
			t.Fatal("trial", e)
		}
		s.journal[216] = 0
		if p.qaExcuro(s, now) != target {
			t.Fatal("missing source")
		}
		p.claims = huntClaims{target: &huntingParty{}}
		if p.qaExcuro(s, now) != nil {
			t.Fatal("claimed")
		}
		p.claims = nil
		target.hp = 0
		if p.qaExcuro(s, now) != nil {
			t.Fatal("dead")
		}
		target.hp = 100
		step := func(split bool) {
			t.Helper()
			at := position(s.selected)
			s.writes.at = now
			busy, e := p.qaCrumaPulse(s, now)
			if e != nil || !busy || len(s.move.path) == 0 || position(s.selected) != at {
				t.Fatal("no walk", at, busy, e)
			}
			if split {
				now = now.Add(time.Duration(float64(time.Second) * float64(len(s.move.path)) / float64(2*s.speed())))
				s.advance(now)
				if position(s.selected) == at || len(s.move.path) == 0 {
					t.Fatal("lost partial leg")
				}
				s.move = motion{}
				s.qaTravel = qaTravel{}
				return
			}
			now = now.Add(time.Minute)
			s.advance(now)
			if len(s.move.path) != 0 || position(s.selected) == at {
				t.Fatal("unfinished walk", at)
			}
		}
		for i := 0; !s.qaSmithSource(m, target, 1805, now); i++ {
			if i > 10 {
				t.Fatal("outward loop", position(s.selected))
			}
			step(i == 1)
		}
		if busy, e := p.qaCrumaPulse(s, now); busy || e != nil {
			t.Fatal("did not yield to hunt", e)
		}
		if p.home != target.point || !now.Before(p.nextField) {
			t.Fatal("kept previous field", p.home)
		}
		// A failed drop should leave the party hunting in this room for
		// one respawn, without claiming the dead or contested monster.
		target.hp = 0
		miss := now
		wait := func(at time.Time) {
			t.Helper()
			if busy, e := p.qaCrumaPulse(s, at); busy || e != nil || s.qaTravel.crumaHome || len(s.move.path) != 0 || !p.nextField.Equal(miss.Add(45*time.Second)) || p.claims[target] == p {
				t.Fatal("premature retreat or reserved spawn", at, busy, e, p.nextField)
			}
		}
		wait(miss)
		wait(miss.Add(34 * time.Second))
		target.hp = 100
		now = miss.Add(35 * time.Second)
		if busy, e := p.qaCrumaPulse(s, now); busy || e != nil || p.home != target.point || !p.nextField.Equal(now.Add(10*time.Second)) {
			t.Fatal("missed respawn", busy, e, p.home)
		}
		target.hp = 0
		miss = now.Add(time.Minute)
		wait(miss)
		target.hp = 100
		p.claims = huntClaims{target: &huntingParty{}}
		wait(miss.Add(35 * time.Second))
		if landing == 0 {
			now = miss.Add(45 * time.Second)
		} else {
			// Learning the recipe ends the wait immediately.
			s.botBook = []int32{21}
			now = miss.Add(36 * time.Second)
		}
		step(false)
		if !s.qaTravel.crumaHome || s.qaTravel.crumaField || !s.qaTravel.crumaWait.IsZero() {
			t.Fatal("wait extended")
		}
		p.claims = nil

		// Registration is covered by TestQACGradeSupply. Reconstruct the
		// return from the book alone with no session-local route state.
		s.botBook = []int32{21}
		s.qaTravel = qaTravel{}
		for i := 0; distance3(position(s.selected), qaCrumaRoad[0]) > 200; i++ {
			if i > 10 {
				t.Fatal("return loop", position(s.selected))
			}
			step(i == 2)
		}
	}
}
