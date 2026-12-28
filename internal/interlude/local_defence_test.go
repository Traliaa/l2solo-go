//go:build localdev && botworldtest

package interlude

import (
	"testing"
	"time"
)

// Only incoming wounds and encounter timing are scripted. Hate transfers
// must come from damage through the server's attack and impact handlers.
func TestBotGroupDefence(t *testing.T) {
	db := botWorldDB(t, "TEST_BOT_DEFENCE_DB")
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const groups = 3
	g := huntFixture(t, db, groups, false)()
	_, e := db.ExecContext(ctx, `UPDATE interlude_characters SET pos_y=pos_y+5000*(substring(owner_name from '[0-9]+')::int-1),
        pos_x=pos_x+CASE WHEN owner_name LIKE '%healer' THEN 24 WHEN owner_name LIKE '%dps' THEN -24 ELSE 0 END`)
	must(e)
	for id, tpl := range g.classes {
		tpl.pDef, tpl.pAtk = 50, 50
		tpl.gains = map[int]levelGain{1: {HPRegen: 24, MPRegen: 24}}
		if id == 10 {
			tpl.skills = []skillDefinition{
				{ID: 1011, DisplayLevel: 7, Bonus: 100, Cost: 20, Hit: 500, Delay: 30000, RawRange: "600"},
				{ID: 1016, DisplayLevel: 1, Cost: 10, Hit: 500, Delay: 60000, RawRange: "400"},
			}
		}
		g.classes[id] = tpl
	}
	g.npcs = cells{}
	var packs [groups][3]*npc
	for i := range groups {
		for j, dx := range []int32{24, -24, 0} {
			n := &npc{id: int32(700000 + 3*i + j), point: point{spawnX + dx, spawnY + int32(i)*5000, spawnZ}, data: &npcData{Type: "Monster", Level: 1}, maxHP: 10000, hp: 10000}
			n.data.AI.Aggressive = true
			n.data.AI.AggroRange = 100
			d := &n.data.Stats
			d.Defence.Physical = 50
			d.Attack.Power, d.Attack.Speed, d.Attack.Reach = 1, 400, 50
			d.Run.Speed, d.Walk.Speed = 160, 135
			if j == 2 {
				n.hp = 0
			}
			packs[i][j] = n
			g.mobiles = append(g.mobiles, n)
			g.npcs[cellID(n.point)] = append(g.npcs[cellID(n.point)], n)
		}
	}
	w := localWorld{game: g, parties: make([]botParty, groups)}
	defer func() { must(w.close(ctx)) }()
	must(w.enter(ctx))
	now := time.Now()
	pulses := 0
	pulse := func() {
		t.Helper()
		now = now.Add(100 * time.Millisecond)
		must(w.pulse(now))
		pulses++
		for _, s := range w.owned {
			if len(s.pending) > 1 {
				t.Fatal("duplicate action", s.user)
			}
		}
	}
	hit := func(s *play, damage int32) {
		n := &npc{data: &npcData{Type: "Monster"}, hp: 100}
		n.hate = map[*participant]int64{s.actor: 1}
		n.amount, n.victim, n.hit, n.ready = damage, s.actor, now, now.Add(time.Minute)
		must(s.respond(n, now))
	}
	for i := range groups {
		hit(w.owned[3*i], 80)
		hit(w.owned[3*i+1], 55)
		w.owned[3*i+2].setMana(30)
	}
	pulse()
	for i := range groups {
		dd, tank, h := w.owned[3*i], w.owned[3*i+1], w.owned[3*i+2]
		if botEnemy(packs[i][0]) != h.actor || botEnemy(packs[i][1]) != dd.actor || tank.auto != packs[i][0] || dd.auto != nil || h.target != dd.actor.id || len(h.pending) != 1 {
			t.Fatal("initial intercept or triage", i, tank.target, h.target, len(h.pending))
		}
	}
	for range 5 {
		pulse()
	}
	for i := range groups {
		dd, h := w.owned[3*i], w.owned[3*i+2]
		if h.mp != 10 || dd.health < 95 {
			t.Fatal("reserve or heal", i, h.mp, dd.health)
		}
	}
	for tick := 0; ; tick++ {
		all := true
		for i := range groups {
			tank := w.owned[3*i+1]
			for _, n := range packs[i][:2] {
				if botEnemy(n) != tank.actor || n.damage[tank.actor] <= 0 {
					all = false
				}
			}
		}
		if all {
			break
		}
		if tick > 250 {
			t.Fatal("interception timeout")
		}
		pulse()
	}
	for i := range groups {
		packs[i][2].revive = now
		dd := w.owned[3*i]
		hit(dd, int32(dd.health)-20)
	}
	pulse()
	for i := range groups {
		p := &w.parties[i]
		if p.escape == nil || p.focus != nil {
			t.Fatal("no retreat", i)
		}
		for _, s := range p.members {
			if s.auto != nil || len(s.move.path) == 0 {
				t.Fatal("did not withdraw", s.user)
			}
		}
	}
	for tick := 0; ; tick++ {
		complete := true
		for i := range groups {
			if w.parties[i].escape != nil {
				complete = false
			}
		}
		if complete {
			break
		}
		if tick > 200 {
			t.Fatal("retreat timeout")
		}
		pulse()
	}
	for i := range groups {
		dd := w.owned[3*i]
		if distance3(position(dd.selected), packs[i][0].point) < 900 {
			t.Fatal("short retreat")
		}
		for _, n := range packs[i] {
			if botEnemy(n) != nil {
				t.Fatal("still engaged")
			}
		}
		hit(dd, 200)
	}
	pulse()
	for i := range groups {
		h := w.owned[3*i+2]
		if len(h.pending) != 1 || h.pending[0].heal == nil || h.pending[0].heal.ID != 1016 {
			t.Fatal("missing resurrection", i, h.mp)
		}
	}
	for range 5 {
		pulse()
	}
	for i := range groups {
		dd := w.owned[3*i]
		if dd.health != 70 || dd.actor.here.Load() == nil {
			t.Fatal("revive", i, dd.health)
		}
	}
	// The same death during resurrection cooldown must use a town restart.
	// Use one test town for the first lane.
	rally := position(w.owned[1].selected)
	town := rally
	town.x += 550
	g.restart = restartMap{towns: map[string][]point{"talking_island_town": {town}}}
	hit(w.owned[0], 200)
	pulse()
	if w.owned[0].health != 65 || distance3(position(w.owned[0].selected), town) > 80 {
		t.Fatal("town fallback")
	}
	var regrouped bool
	previous := position(w.owned[0].selected)
	var resumed [groups]bool
	for tick := 0; tick < 500; tick++ {
		pulse()
		current := position(w.owned[0].selected)
		if distance3(previous, current) > 16 {
			t.Fatal("regroup exceeded movement speed", previous, current)
		}
		previous = current
		if distance3(position(w.owned[0].selected), position(w.owned[1].selected)) < 32 {
			regrouped = true
		}
		for i := range groups {
			if w.owned[3*i+1].auto != nil {
				resumed[i] = true
			}
		}
		if regrouped && resumed == [groups]bool{true, true, true} {
			break
		}
	}
	if !regrouped || resumed != [groups]bool{true, true, true} {
		t.Fatal("no regroup or hunt", regrouped, resumed)
	}
	// Lose the healer in the middle of the next fight. Survivors must
	// disengage before calling the town restart, then wait for the healer.
	h := w.owned[2]
	hit(h, 200)
	pulse()
	if w.parties[0].escape == nil || h.health != 0 {
		t.Fatal("unsafe restart under attack", h.health)
	}
	for tick := 0; h.health == 0; tick++ {
		if tick > 200 {
			t.Fatal("no recovery after losing healer")
		}
		pulse()
	}
	if h.health != 65 || distance3(position(h.selected), town) > 80 {
		t.Fatal("healer town fallback", h.health)
	}
	for tick := 0; distance3(position(h.selected), position(w.owned[0].selected)) > 100; tick++ {
		if tick > 300 {
			t.Fatal("healer failed to regroup")
		}
		pulse()
	}
	users := w.owned
	must(w.close(ctx))
	for _, s := range users {
		rows, err := g.q.InterludeCharacters(ctx, s.user)
		must(err)
		if len(rows) != 1 || position(&rows[0]) != position(s.selected) {
			t.Fatal("saved position", s.user)
		}
	}
	if len(g.active)+len(g.chat)+db.Stats().InUse != 0 {
		t.Fatal("sessions retained")
	}
	t.Logf("defence pulses=%d groups=3 intercepts=6 emergency_heals=3 retreats=4 revivals=3 town=2 resumed=3 healer_regrouped=true", pulses)
}
