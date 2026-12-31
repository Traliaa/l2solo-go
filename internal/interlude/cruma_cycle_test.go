package interlude

import (
	"path/filepath"
	"testing"
	"time"

	"l2solo/internal/storage"
)

// Exercise the ordinary 200 ms QA scheduler and the synchronous reward path.
// A disposable database and flat tile isolate combat from room navigation.
func checkCrumaCycle(t *testing.T, root string, d *npcData) {
	for _, mode := range []string{"combat", "miss", "ground", "auto", "restart", "craft", "death", "return"} {
		t.Run(mode, func(t *testing.T) { runCrumaHunt(t, root, d, mode) })
	}
}
func runCrumaHunt(t *testing.T, root string, d *npcData, mode string) {
	smith := mode == "craft" || mode == "return"
	ctx, open, db, key := questDBFixture(t, smith || mode == "death")
	curve, err := loadExperience(root)
	if err != nil || curve == nil || curve.Max <= 42 {
		t.Fatal("experience", err)
	}
	var spawns spawnList
	if err := readDataXML(filepath.Join(root, "data/spawns/Others/20_21.xml"), &spawns); err != nil {
		t.Fatal(err)
	}
	var at point
	var delay int32
	for _, group := range spawns.Groups {
		for _, v := range group.NPCs {
			if v.ID == 20214 && v.X != nil && *v.X == 11101 && v.Y != nil && v.Z != nil {
				at, delay = point{*v.X, *v.Y, *v.Z}, v.Delay
			}
		}
	}
	if at != (point{11101, 117501, -12085}) || delay != 35 || d.Level != 41 || d.Reward.XP != 4056 || d.Reward.SP != 264 {
		t.Fatal("CT0 Excuro", at, delay)
	}
	geo, err := parseRegion(flatMap(int16(at.z)))
	if err != nil {
		t.Fatal(err)
	}
	path := qaPaths[3]
	if mode != "combat" {
		path = qaPaths[4]
	}
	xp := curve.ToLevel[41]
	if smith {
		xp = curve.ToLevel[44]
	}
	if _, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$1,class_id=$2 WHERE object_id=$3 AND owner_name=$4", xp, path.second, key.id, key.owner); err != nil {
		t.Fatal(err)
	}
	base := fixtureRoster()[0]
	if mode == "return" {
		base.race = 4
	}
	base.class, base.curve, base.mods = path.second, curve, &statMods{}
	base.gains = map[int]levelGain{}
	for level := 2; level <= 45; level++ {
		base.gains[level] = levelGain{Level: level, HP: 2000, MP: 100, CP: 300, CPRegen: 2}
	}
	base.pAtk, base.pSpeed, base.pDef, base.mDef, base.reach = 190, 300, 800, 400, 100
	g := &Game{db: db, q: storage.New(db)}
	g.server.ID = 1
	g.classes = roster{path.second: base}
	g.mods = base.mods
	g.geo = &region{tiles: map[[2]int32]*region{{20, 21}: geo}}
	data := *d
	if mode == "combat" {
		data.Groups = nil
	}
	hp := int32(data.Stats.HP.Value)
	n := &npc{id: 71001, data: &data, point: at, hp: hp, maxHP: hp, respawn: time.Duration(delay) * time.Second}
	c := &character{ObjectID: key.id, OwnerName: key.owner, ClassID: path.second, Xp: xp, Sp: 17, PosX: at.x - 32, PosY: at.y, PosZ: at.z}
	s := &play{ctx: ctx, game: g, stream: &stream{Conn: &packetSink{}}, user: key.owner, inside: true, worldBot: true, qaPilot: true, selected: c, bags: map[int32]bag{}, visible: map[int32]*npc{n.id: n}, cell: cellID(at)}
	var recipe *crumaLootCheck
	if mode != "combat" {
		recipe = prepareCrumaLoot(t, root, s, n, mode)
	}
	if smith || mode == "death" {
		s.selected.Name = path.name
		s.move.dirty = true
	}
	slots := 0
	s.combatRoll = func(k int32) int32 {
		switch k {
		case 10000:
			slots++
			if slots == 1 {
				return 1999
			}
			return 2000
		case 1000:
			return 100
		case 100:
			return 0
		}
		return k / 2
	}
	s.enter()
	t.Cleanup(s.leave)
	switch mode {
	case "craft", "return":
		prepareCrumaSmith(t, s, root)
	case "death":
		s.restoreVitals()
	}
	s.publishPeer()
	a := qaActor{path: path}
	a.session.members = []*play{s}
	a.party = huntingParty{members: a.session.members, home: position(c)}
	now := time.Now()
	if smith {
		// Bound all six encounters (up to 80s each) before wall-clock shop checks.
		now = now.Add(-10 * time.Minute)
	}
	tick := func() {
		t.Helper()
		cursor, trip := a.party.response.cursor, a.party.trip
		if err := a.party.pulse(now); err != nil {
			t.Fatal("pulse", err)
		}
		a.snapshot()
		a.observeHunt(now, cursor, trip)
		now = now.Add(200 * time.Millisecond)
	}
	sleeping, woke, resumed := false, false, false
	hits, after := 0, 0
	var sleepHP float64
	for i := 0; i < 400 && n.hp > 0; i++ {
		before := n.hp
		tick()
		if n.hp < before {
			hits++
			if resumed {
				after++
			}
		}
		if s.controlled(now.Add(-200*time.Millisecond), false) {
			if s.boosts[4046].group != "SLEEP" || s.auto != nil || len(s.pending) != 0 {
				t.Fatal("sleep did not halt attacks")
			}
			if !sleeping {
				sleepHP = s.health
			}
			sleeping = true
		} else if sleeping && !woke {
			if s.health >= sleepHP || s.health <= 0 {
				t.Fatal("not a waking blow", sleepHP, s.health)
			}
			woke = true
		}
		if woke && s.auto == n && s.target == n.id {
			resumed = true
		}
	}
	if n.hp != 0 || n.resolving || !resumed || hits < 3 || after < 2 || n.revive != now.Add(n.respawn-200*time.Millisecond) {
		t.Fatal("cycle", slots, sleeping, woke, resumed, hits, after, n.hp, n.resolving, n.revive.Sub(now), s.health, s.target)
	}
	if recipe != nil {
		recipe.settle(t, s, now, tick, mode, open)
	}
	for i := 0; i < 6 && mode != "restart"; i++ {
		tick()
	}
	if s.auto != nil || len(s.pending) > 0 || a.party.focus != nil || s.selected.Xp != xp+4056 || s.selected.Sp != 17+264 {
		t.Fatal("settlement", s.auto != nil, len(s.pending), a.party.focus != nil, s.selected.Xp-xp, s.selected.Sp)
	}
	var saved int64
	var sp int32
	if err := open().QueryRowContext(ctx, "SELECT xp,sp FROM interlude_characters WHERE owner_name=$1 AND object_id=$2", key.owner, key.id).Scan(&saved, &sp); err != nil || saved != xp+4056 || sp != 281 {
		t.Fatal("committed rewards", saved-xp, sp, err)
	}
	switch mode {
	case "craft", "return":
		checkCrumaSmith(t, s, root, open(), now, mode == "return", d)
	case "death":
		checkCrumaQADeath(t, s, n, open(), now, xp)
	}
}
