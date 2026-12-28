package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestFishingContestRestart(t *testing.T) {
	zone := time.FixedZone("MSK", 3*3600)
	saved := time.Date(2026, 6, 2, 19, 0, 0, 0, zone)
	now := time.Date(2026, 6, 29, 12, 30, 10, 123456000, zone)
	c := fishingContest{End: saved, Current: []fishingRecord{{Name: "Old", Length: 74}}, Refresh: now.Add(time.Hour)}
	c.restore(now)
	want := time.Date(2026, 6, 30, 19, 0, 0, 123000000, zone)
	if len(c.Winners) != 1 || c.Winners[0].Name != "Old" || !c.End.Equal(want) || !c.Refresh.IsZero() {
		t.Fatal("overdue restart", c)
	}
	c.restore(now)
	if len(c.Winners) != 1 || !c.End.Equal(want) {
		t.Fatal("duplicate completion")
	}
	c.advance(want.Add(22 * time.Hour))
	if !c.End.Equal(want.AddDate(0, 0, 7)) {
		t.Fatal("timer drift", c.End)
	}
}

func TestFishingContestTimer(t *testing.T) {
	ctx, _, db, _ := quest404Database(t)
	q := storage.New(db)
	original, err := q.LockFishingChampionship(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := q.SaveFishingChampionship(ctx, original); err != nil {
			t.Error(err)
		}
	}()
	deadline := time.Now().Add(400 * time.Millisecond)
	data, err := json.Marshal(fishingContest{End: deadline, Current: []fishingRecord{{Name: "A", Length: 68}, {Name: "B", Length: 80}}})
	if err != nil {
		t.Fatal(err)
	}
	if err = q.SaveFishingChampionship(ctx, data); err != nil {
		t.Fatal(err)
	}
	g := &Game{db: db, q: q}
	if err = g.startContest(ctx); err != nil {
		t.Fatal(err)
	}
	defer g.Close()
	// No game event or ranking query may perform the rollover for the timer.
	read := func() fishingContest {
		var raw []byte
		if err := db.QueryRowContext(ctx, "SELECT standings FROM interlude_fishing_championship WHERE singleton").Scan(&raw); err != nil {
			t.Fatal(err)
		}
		var v fishingContest
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	if len(read().Current) != 2 {
		t.Fatal("early finish")
	}
	for time.Now().Before(deadline.Add(4 * time.Second)) {
		time.Sleep(25 * time.Millisecond)
		c := read()
		if len(c.Winners) == 2 {
			if c.Winners[0].Name != "B" || len(c.Current) != 0 || !c.End.After(deadline) {
				t.Fatal(c)
			}
			g.Close()
			return
		}
	}
	t.Fatal("no autonomous settlement")
}

func TestFishingPotionOffline(t *testing.T) {
	ctx, _, db, c := quest404Database(t)
	q := storage.New(db)
	if ok, err := q.FishingPotionAccess(ctx); err != nil || !ok {
		t.Fatal("potion storage", err)
	}
	rows, err := q.InterludeCharacters(ctx, c.owner)
	if err != nil {
		t.Fatal(err)
	}
	s := &play{game: &Game{db: db, q: q}, user: c.owner, selected: &rows[0]}
	p := fishingPotion{rank: 3, level: 8, duration: time.Hour}
	f := &fishingData{potions: map[int32]fishingPotion{8195: p}}
	s.game.fishing = &fishExchange{angling: f}
	s.actor = &participant{id: c.id}
	s.health = 1
	now := time.Now()
	s.applyFishingEffect(p, now.Add(27*time.Second+time.Millisecond))
	s.game.classes = roster{0: {skills: []skillDefinition{{ID: 1216, DisplayLevel: 1}}}}
	s.startReuse(1216, 1, now, 12000)
	stopped, cancel := context.WithCancel(ctx)
	cancel()
	if err = s.saveSkillState(stopped, now); err != nil {
		t.Fatal(err)
	}
	s.boosts = nil
	s.skillReuse, s.timestamps = nil, nil
	later := now.Add(72 * time.Hour)
	s.user = "wrong_owner"
	if err = s.restoreSkillState(ctx, later); err != nil || len(s.boosts) > 0 {
		t.Fatal("owner", err)
	}
	s.user = c.owner
	f.potions[8195] = fishingPotion{rank: 4}
	if err = s.restoreSkillState(ctx, now); err == nil {
		t.Fatal("accepted mismatched rank")
	}
	if len(s.timestamps) > 0 {
		t.Fatal("partial restore")
	}
	var n int
	if err = db.QueryRowContext(ctx, "SELECT count(*) FROM interlude_skill_state WHERE character_id=$1", c.id).Scan(&n); err != nil || n != 1 {
		t.Fatal("lost timestamps on failed claim", err)
	}
	f.potions[8195] = p
	if err = s.restoreSkillState(ctx, later); err != nil {
		t.Fatal(err)
	}
	h := s.boosts[2274]
	if h.level != 3 || h.amount != 8 || h.until.Sub(later) != 28*time.Second {
		t.Fatal(h)
	}
	args := storage.TakeFishingPotionParams{OwnerName: c.owner, CharacterID: c.id}
	if _, err = q.TakeFishingPotion(ctx, args); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("not consumed", err)
	}
	if err = s.saveSkillState(ctx, h.until); err != nil {
		t.Fatal(err)
	}
	if _, err = q.TakeFishingPotion(ctx, args); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("expired saved", err)
	}
	s.health = 0
	if err = s.saveSkillState(ctx, later); err != nil {
		t.Fatal(err)
	}
	if _, err = q.TakeFishingPotion(ctx, args); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("dead saved", err)
	}
}
