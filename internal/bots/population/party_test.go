package population

import (
	"bytes"
	"encoding/json"
	"os"
	"slices"
	"testing"
	"time"
)

func partyIDs(p Party) []int64 {
	var ids []int64
	for _, b := range p {
		ids = append(ids, b.ID)
	}
	return ids
}
func TestPartyUpstream(t *testing.T) {
	raw, err := os.ReadFile("testdata/party.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(raw), []byte("\n"))
	if len(rows) != 48 {
		t.Fatal(len(rows))
	}
	for i, line := range rows {
		var c struct {
			Pool                       Party
			Maximum                    int
			Leader                     int64
			Willing, Members, Recruits []int64
			Shares                     []struct {
				Index   int
				Exp, SP int64
			}
		}
		if err := json.Unmarshal(line, &c); err != nil {
			t.Fatal(err)
		}
		l := PartyLimits{Maximum: c.Maximum}
		p := l.FormParty(c.Pool)
		if ids := partyIDs(willing(c.Pool)); !slices.Equal(ids, c.Willing) {
			t.Fatalf("%d willing %v want %v", i, ids, c.Willing)
		}
		if ids := partyIDs(p); !slices.Equal(ids, c.Members) || p.Leader().ID != c.Leader {
			t.Fatalf("%d members %v leader %d want %v %d", i, ids, p.Leader().ID, c.Members, c.Leader)
		}
		if ids := partyIDs(l.Recruits(p[:min(len(p), 2)], c.Pool)); !slices.Equal(ids, c.Recruits) {
			t.Fatalf("%d recruits %v want %v", i, ids, c.Recruits)
		}
		rewards := p.Rewards([]KillReward{{103, 17}})
		if len(rewards) != len(c.Shares) {
			t.Fatal(i, rewards)
		}
		for _, s := range c.Shares {
			if rewards[p[s.Index].ID] != (KillReward{s.Exp, s.SP}) {
				t.Fatal(i, rewards, s)
			}
		}
	}
}

func TestPartyHunt(t *testing.T) {
	bot := func(id int64) PartyCandidate {
		return PartyCandidate{Hunter: Hunter{ID: id, Level: 30}, SocialReady: true}
	}
	p := Party{bot(1), bot(3)}
	p[0].Requested = true
	p[1].Role = "tank"
	spot := PartyPosition{Inside: true, Cold: true, Activity: "grouped"}
	other := spot
	other.X = 900
	other.Z = 200
	pos := map[int64]PartyPosition{1: spot, 3: other}
	goal := PartyGoal{Spot: "a", ObjectiveNPC: 22, AcquisitionNPC: 33, LeaderPlanNPC: 44}
	mob := Mob{ID: 4, TemplateID: 44, Attackable: true, Matchup: Matchup{Eligible: true}, SpotID: "a", Level: 30}
	target := mob
	target.ID = 5
	target.TemplateID = 22
	target.Distance = 300
	mobs := []Mob{mob, target}
	if pick, ok := p.Pull(goal, pos, 1, mobs); !ok || pick.ID != 5 {
		t.Fatal(pick)
	}
	other.X++
	pos[3] = other
	if _, ok := p.Pull(goal, pos, 1, mobs); ok {
		t.Fatal("split party")
	}
	other.Travel = true
	other.Arrival = 500
	pos[3] = other
	if a := p.Assemble(pos, 100); a.Until != 500 || len(a.Absent) > 0 {
		t.Fatal(a)
	}
	pos[3] = spot
	round := HuntRound{Sequence: 1, At: 200000, ElapsedMS: 160000, CombatMS: 150000, Kills: []KillReward{{1, 1}, {1, 1}}}
	first, ok := p.Resolve(HuntProgress{}, pos, round)
	if !ok || first.Rewards[1].Exp != 2 || len(first.Credits) != 2 || first.Credits[0].DurationMS != 135000 {
		t.Fatal(first)
	}
	if _, ok := p.Resolve(first.Progress, pos, round); ok {
		t.Fatal("replayed round")
	}
	next := first.NextParty(p)
	if p[0].History[3].Runs != 0 || next[0].History[3].Runs != 1 || next[0].Memory[3].Trust != 1 {
		t.Fatal(next)
	}
	newcomer := bot(2)
	newcomer.Role = "tank"
	selected := PartyLimits{Maximum: 2}.FormParty(append(next, newcomer))
	if !slices.Equal(partyIDs(selected), []int64{1, 3}) {
		t.Fatal(selected)
	}
	round.Sequence++
	round.At += 10000
	round.CombatMS = 7000
	second, ok := next.Resolve(first.Progress, pos, round)
	if !ok || len(second.Credits) != 0 || second.Progress.Pending["1:3"] != 7000 {
		t.Fatal(second)
	}
	round.Sequence++
	round.At += 1790000
	third, ok := next.Resolve(second.Progress, pos, round)
	if !ok || len(third.Credits) != 2 || third.Credits[0].DurationMS != 14000 {
		t.Fatal(third)
	}
	round.Sequence++
	round.At++
	round.Losses = true
	loss, ok := next.Resolve(third.Progress, pos, round)
	if !ok || len(loss.Credits) != 0 || loss.Progress.Pending["1:3"] != 0 {
		t.Fatal(loss)
	}
}

func TestPartyBonds(t *testing.T) {
	history := PartyHistory{}
	for i := int64(2); i <= 24; i++ {
		history[i] = PartyBond{1, i}
		if i <= 9 {
			history[i] = PartyBond{5, i}
		}
	}
	h := history.record(1, Party{{Hunter: Hunter{ID: 1}}, {Hunter: Hunter{ID: 25}}}, 25)
	if len(h) != 16 || h[2].Runs != 5 || h[18].Runs != 1 || h[17].Runs != 0 || h[25].Runs != 1 {
		t.Fatal(h)
	}
}

func TestPartyFriendRoster(t *testing.T) {
	r := FriendRoster{Player: 100}
	now := time.UnixMilli(9000)
	for id := int64(1); id <= 9; id++ {
		m := NewSocialMemory(id)
		if r.Request(id, m, now, false) != "low_trust" || r.Toggle(id, false) != "not_friend" {
			t.Fatal(id)
		}
		for _, key := range []string{"a", "b"} {
			if m.Record(now, Interaction{Key: key, Bot: id, Player: 100, At: 9000, Type: "gift"}) != "applied" {
				t.Fatal(id)
			}
		}
		if r.Request(id, m, now, false) != "accepted" {
			t.Fatal(id)
		}
		result := r.Toggle(id, false)
		if id <= 8 && result != "selected" || id == 9 && result != "const_full" {
			t.Fatal(id, result)
		}
	}
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var restored FriendRoster
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	restored.Remove(1)
	if restored.Toggle(9, false) != "selected" || restored.Toggle(1, false) != "not_friend" {
		t.Fatal(restored)
	}
	if ids := restored.Companions(map[int64]bool{1: true, 5: true, 9: true}); !slices.Equal(ids, []int64{5, 9}) {
		t.Fatal(ids)
	}
}
