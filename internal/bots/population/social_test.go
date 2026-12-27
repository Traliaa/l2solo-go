package population

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"
)

func TestSocialUpstream(t *testing.T) {
	f, err := os.ReadFile("testdata/social.jsonl")
	if err != nil {
		t.Fatal(err)
	}

	m := NewSocialMemory(1)
	scan := bufio.NewScanner(bytes.NewReader(f))
	count := 0
	for scan.Scan() {
		count++
		var c struct {
			Event                               Interaction
			Now, ReadAt                         int64
			ReadHours                           *float64
			Status, Disposition, Label, Refusal string
			Scores                              [8]float64
			Reasons                             []SocialReason
		}
		if err := json.Unmarshal(scan.Bytes(), &c); err != nil {
			t.Fatal(err)
		}
		if got := m.Record(time.UnixMilli(c.Now), c.Event); got != c.Status {
			t.Fatalf("%d: %s want %s", count, got, c.Status)
		}
		s := m.Snapshot(1, c.Event.Player, time.UnixMilli(c.ReadAt), c.ReadHours)
		scores := [8]float64{s.Affinity, s.Trust, s.Hostility, s.Fear, s.Familiarity, s.Grudge, s.Gratitude, s.Irritation}
		for i, v := range scores {
			if math.IsNaN(v) || math.Abs(v-c.Scores[i]) > 1e-10 {
				t.Fatalf("%d: scores %v want %v", count, scores, c.Scores)
			}
		}
		if !slices.Equal(s.Reasons, c.Reasons) || s.Relationship() != c.Label || s.Disposition() != c.Disposition || s.PartyRefusal(false, false) != c.Refusal {
			t.Fatalf("%d: %+v want %s", count, s, scan.Text())
		}
	}
	if scan.Err() != nil || count != 49 {
		t.Fatalf("rows %d error %v", count, scan.Err())
	}
}

func TestSocialDecisions(t *testing.T) {
	m := NewSocialMemory(1)
	now := time.UnixMilli(1000)
	add := func(types ...string) {
		for _, kind := range types {
			key := fmt.Sprint(m.Snapshot(1, 2, now, nil).Revision)
			if got := m.Record(now, Interaction{Bot: 1, Player: 2, Key: key, Type: kind, At: 1000}); got != "applied" {
				t.Fatal(got)
			}
		}
	}
	quote := func(player int64) int64 {
		var n Negotiation
		view := BargainView{Online: true, Plan: "merchant", Projection: true, Player: player, Memory: m, Relationship: "trusted",
			Stock: BargainStock{Instance: 5, Amount: 2, Item: 11, Listed: 1000, ListedCount: 2, Revision: 1, Line: 1}}
		if got := n.Quote(now, Hunter{ID: 1}, view, 1, nil); got != "quoted" {
			t.Fatal(got)
		}
		return n.Unit
	}
	if quote(2) != 1000 || m.Snapshot(1, 2, now, nil).Known {
		t.Fatal("quote created evidence")
	}
	add("gift", "party_formed", "trade_completed")
	if quote(2) != 960 || m.Friendship(1, 2, now.Add(14*24*time.Hour), false) != "accepted" {
		t.Fatal("friendship must read stored trust")
	}
	add("crafted_for", "party_dismissed")
	chat := m.Snapshot(1, 2, now, nil).ChatMemory()
	if chat.TradesCompleted != 1 || chat.GroupRuns != 1 || quote(2) != 920 || quote(3) != 1000 {
		t.Fatal(chat)
	}
	if m.Friendship(1, 2, now, false) != "recently_abandoned" || m.Friendship(1, 2, now.Add(5*time.Minute), false) != "accepted" {
		t.Fatal("abandonment")
	}
	add("insulted")
	if m.Friendship(1, 2, now.Add(time.Hour), false) != "insults" {
		t.Fatal("insult forgotten")
	}
	add("killed", "attacked")
	s := m.Snapshot(1, 2, now, nil)
	if s.Relationship() != "friendly" || s.Disposition() != "hostile" || s.PartyRefusal(false, false) != "relationship_hostile" {
		t.Fatal(s)
	}
	if m.Snapshot(2, 1, now, nil).PartyRefusal(false, false) != "relationship_unloaded" || m.Snapshot(1, 3, now, nil).PartyRefusal(true, false) == "" {
		t.Fatal("party veto")
	}
}

func TestSocialRestore(t *testing.T) {
	m := NewSocialMemory(1)
	now := time.UnixMilli(10000)
	e := Interaction{Bot: 1, Player: 2, Key: "heal", At: 10000}
	if m.RecordHeal(now, e, 40, 60, 100) != "insignificant_heal" || m.RecordHeal(now, e, 39, 44, 100) != "applied" {
		t.Fatal("heal limits")
	}
	e.Type = "healed"
	for i := int64(1); i <= 130; i++ {
		if got := m.Record(now, Interaction{Bot: 1, Player: 2 + i, At: i, Key: fmt.Sprint(i), Type: "chat"}); got != "applied" {
			t.Fatal(got)
		}
	}
	raw, err := m.Save()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LoadSocialMemory(2, raw); err == nil {
		t.Fatal("wrong owner")
	}
	restored, err := LoadSocialMemory(1, raw)
	if err != nil {
		t.Fatal(err)
	}
	if restored.Record(now, e) != "duplicate" {
		t.Fatal("replay")
	}
	e.Type = "gift"
	if restored.Record(now, e) != "key_collision" {
		t.Fatal("collision")
	}
	e.At = 1
	e.Key = "1"
	e.Player = 3
	if restored.Record(now, e) != "expired_event" || !restored.Snapshot(1, 3, now, nil).Known {
		t.Fatal("player lost on journal eviction")
	}
	s := restored.Snapshot(1, 2, now, nil)
	s.Counts["healed"] = 20
	s.Reasons[0].Type = "killed"
	fresh := restored.Snapshot(1, 2, now, nil)
	if fresh.Counts["healed"] != 1 || fresh.Reasons[0].Type != "healed" {
		t.Fatal("shared snapshot")
	}
}
