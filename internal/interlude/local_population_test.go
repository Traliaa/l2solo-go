//go:build localdev && botworldtest

package interlude

import (
	"testing"
	"time"

	pop "l2solo/internal/bots/population"
	"l2solo/internal/storage"
)

func populationFixture(t *testing.T, g *Game) string {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// Invert the fixture names deliberately. Only profession can identify roles.
	g.classes[4], g.classes[1] = g.classes[0], g.classes[0]
	tpl := g.classes[10]
	tpl.curve = &experienceData{Max: 7, ToLevel: []int64{0, 0, 10000, 20000, 30000, 40000, 50000}}
	for i := 2; i <= 6; i++ {
		tpl.gains[i] = levelGain{HP: 100, MP: 100}
	}
	g.classes[15] = tpl
	_, err := g.db.ExecContext(ctx, `UPDATE interlude_characters SET class_id=CASE WHEN owner_name LIKE '%tank' THEN 1 WHEN owner_name LIKE '%dps' THEN 4 ELSE 15 END, xp=CASE WHEN owner_name='localbot1healer' THEN 50000 ELSE 0 END`)
	must(err)
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags SELECT object_id FROM interlude_characters")
	must(err)
	must(ensureLocalMemory(ctx, g.db))
	id := func(name string) int64 {
		var v int64
		must(g.db.QueryRowContext(ctx, "SELECT object_id FROM interlude_characters WHERE owner_name=$1", name).Scan(&v))
		return v
	}
	now := time.Now()
	leader := id("localbot1dps")
	m := pop.NewSocialMemory(leader)
	for user, kind := range map[string]string{"localbot999healer": "party_formed", "localbot1healer": "helped_in_combat", "localbot2healer": "killed"} {
		if m.Record(now, pop.Interaction{Key: user, Bot: leader, Player: id(user), Type: kind, At: now.UnixMilli()}) != "applied" {
			t.Fatal("memory")
		}
	}
	raw, err := m.Save()
	must(err)
	_, err = g.db.ExecContext(ctx, "INSERT INTO local_bot_relations VALUES($1,1,$2)", leader, raw)
	must(err)
	_, err = g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES('visitor','fixture',true)")
	must(err)
	count, err := g.q.CreateInterludeCharacter(ctx, storage.CreateInterludeCharacterParams{OwnerName: "visitor", Name: "Visitor", ClassID: 0, PosX: spawnX, PosY: spawnY, PosZ: spawnZ})
	must(err)
	if count != 1 {
		t.Fatal("visitor")
	}
	return "visitor"
}

func checkConcurrentGroups(t *testing.T, g *Game) {
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// The first tank is isolated. Other groups must still form.
	_, err := g.db.ExecContext(ctx, "UPDATE interlude_characters SET pos_x=pos_x+5000 WHERE owner_name='localbot1dps'")
	must(err)
	g.npcs = nil
	g.mobiles = nil
	w := localWorld{game: g, population: &localPopulation{}, squad: make(map[*play]*localPartner), parties: make([]botParty, 4)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	now := time.Now()
	tick := func(delta time.Duration) {
		now = now.Add(delta)
		must(w.pulse(now))
	}
	tick(time.Second)
	check := func() {
		seen := map[int32]bool{}
		for i := range w.parties {
			p := &w.parties[i]
			if len(p.roster) != 3 || len(p.members) != 3 {
				t.Fatal("incomplete party", i)
			}
			leader := p.members[p.roster[0].ID].actor
			r := leader.roster()
			if r == nil || r.members[0] != leader || len(r.members) != 3 || p.roster[0].Role != "tank" {
				t.Fatal("wrong leader")
			}
			for _, a := range r.members {
				if seen[a.id] || a.roster() != r || p.members[int64(a.id)] == nil {
					t.Fatal("shared bot")
				}
				seen[a.id] = true
			}
		}
		if len(seen) != 12 || len(w.owned) != 12 || len(g.active) != 12 || g.active["localbot1dps"] {
			t.Fatal("reservation leak or isolated anchor")
		}
	}
	check()
	first := &w.parties[0]
	oldLeader := first.members[first.roster[0].ID]
	oldLeader.leave()
	tick(time.Second)
	check()
	// The eleven uninterrupted sessions must not be reloaded from SQL.
	for _, c := range w.population.candidates {
		if s := w.owners[int32(c.ID)]; s != nil && s != first.members[first.roster[0].ID] {
			t.Fatal("active companion reloaded as a reserve", c.ID)
		}
	}
	// Exclude every reserve healer briefly. No DPS substitution or churn.
	for _, c := range w.population.candidates {
		if c.Role == "healer" {
			w.population.excluded[c.ID] = now.Add(4 * time.Second)
		}
	}
	var gone int64
	for _, b := range first.roster {
		if b.Role == "healer" {
			gone = b.ID
			first.members[b.ID].leave()
			break
		}
	}
	tick(time.Second)
	if len(first.roster) != 2 || len(w.owned) != 11 {
		t.Fatal("filled vacancy with wrong role")
	}
	tick(2 * time.Second)
	if len(first.roster) != 2 {
		t.Fatal("recruitment throttle")
	}
	tick(4 * time.Second)
	check()
	if first.members[gone] != nil {
		t.Fatal("recycled departed actor")
	}
	t.Log("four independent groups, automatic leader transfer, healer vacancy and recovery")
}
