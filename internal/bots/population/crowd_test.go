package population

import (
	"testing"
	"time"

	"l2solo/internal/botconfig"
)

// Co-located synthetic actors, indexed by ID. No game or database writes.
type crowd struct {
	live []bool
	now  time.Time
}

func (c *crowd) Near(_ Player, _ float64, n int) []Cold {
	rows := make([]Cold, 0, n)
	for i, hot := range c.live {
		if !hot {
			rows = append(rows, Cold{ID: int64(i + 1), Activity: "hunting"})
		}
		if len(rows) == n {
			break
		}
	}
	return rows
}

func (c *crowd) HotBots() []Hot {
	rows := make([]Hot, 0, len(c.live))
	for i, hot := range c.live {
		if hot {
			rows = append(rows, Hot{ID: int64(i + 1), Since: c.now, Plan: "hunting"})
		}
	}
	return rows
}

func (c *crowd) Activate(row Cold, _ Player, _ string) bool {
	if c.live[row.ID-1] {
		panic("duplicate activation")
	}
	c.live[row.ID-1] = true
	return true
}

func (c *crowd) Cool(row Hot) bool {
	if !c.live[row.ID-1] {
		panic("duplicate cooldown")
	}
	c.live[row.ID-1] = false
	return true
}

func TestCrowdConverges(t *testing.T) {
	const size = 1700
	c := &crowd{live: make([]bool, size), now: time.Unix(1000, 0)}
	var scan Scanner
	policy := FromProfile(botconfig.Defaults())
	players := []Player{{ID: 1}, {ID: 2}}
	for remaining := size; remaining > 0; remaining -= 6 {
		r := scan.Scan(c.now, policy, players, c)
		if len(r.Activated) != min(remaining, 6) || len(r.Cooled) != 0 || r.More != (remaining > 6) {
			t.Fatalf("activation remaining %d: %+v", remaining, r)
		}
	}
	for remaining := size; remaining > 0; remaining -= 20 {
		r := scan.Scan(c.now.Add(120*time.Second), policy, nil, c)
		if len(r.Cooled) != 20 || len(r.Activated) != 0 {
			t.Fatalf("cooldown remaining %d: %+v", remaining, r)
		}
	}
	if len(c.HotBots()) != 0 {
		t.Fatal("stranded actor")
	}
}
