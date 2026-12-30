package interlude

import (
	"encoding/json"
	"testing"
	"time"
)

// Enter a fresh dwarf after the joint hunt. No previous botQuarry pointer:
// recovery must use the visible corpse and its server-side ownership.
func testBartzSweepStorage(t *testing.T, g *Game) {
	t.Helper()
	ctx := t.Context()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	cls := g.classes[0]
	cls.class, cls.mp = 54, 250
	cls.training = nil
	for _, skill := range []int32{42, 254} {
		d := skillDefinition{ID: skill, DisplayLevel: 1, Attack: &attackSkill{id: skill, rank: 1, magicLevel: 1, hit: 900, reach: 40, escape: 400, cost: 3, reuse: 1500}}
		cls.training = append(cls.training, skillLearn{ID: skill, Level: 1, Required: 1, Def: d})
	}
	g.classes[54] = cls
	g.kits[54] = json.RawMessage("[]")
	if g.defs == nil {
		g.defs = itemDefs{}
	}
	g.defs[1864] = itemDef{slot: -1, stackable: true}
	_, err := g.db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash) VALUES ('sweeper','ordinary')")
	must(err)
	var id int32
	must(g.db.QueryRowContext(ctx, `INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
 VALUES ('sweeper',0,'Sweeper',54,0,0,0,0,-71354,258267,-3104) RETURNING object_id`).Scan(&id))
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", id)
	must(err)
	_, err = g.db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,42,1),($1,254,1)", id)
	must(err)
	s := &play{ctx: ctx, game: g, user: "sweeper", worldBot: true, stream: &stream{Conn: &packetSink{}}}
	must(s.list(ctx))
	must(s.process(ctx, packet{13}.ints(0)))
	must(s.process(ctx, packet{3}))
	defer s.leave()
	s.publishPeer()
	now := time.Now()
	at := position(s.selected)
	party := &huntingParty{members: []*play{s}, home: at, origin: at}
	corpse := func(object, owner int32) *npc {
		n := &npc{id: object, point: at, data: &npcData{Type: "Monster", Level: 1, ID: 20001, Spoil: []dropEntry{{ID: 1864, Min: 2, Max: 2, Chance: 100}}}, maxHP: 100}
		n.revive = now.Add(time.Minute)
		n.spoil = &spoilClaim{owner: owner, loot: map[int32]int32{1864: 2}}
		return n
	}
	mine, foreign := corpse(980002, id), corpse(980001, id+1)
	g.mobiles = append(g.mobiles, foreign, mine)
	g.npcs[cellID(at)] = append(g.npcs[cellID(at)], foreign, mine)
	must(s.syncNPCs())
	before := s.mp
	busy, err := party.bartzHarvest(now)
	must(err)
	if !busy || len(s.pending) != 1 || s.pending[0].target != mine {
		t.Fatal("missing sweep", busy, len(s.pending), s.visible[mine.id] == mine, s.mp, s.harvestSkill(42))
	}
	must(s.tick(s.ready))
	_, err = party.bartzHarvest(s.ready.Add(2 * time.Second))
	must(err)
	var total int
	must(g.db.QueryRowContext(ctx, "SELECT COALESCE(sum(quantity),0) FROM interlude_items WHERE character_id=$1 AND item_id=1864", id).Scan(&total))
	if mine.spoil != nil || foreign.spoil == nil || total != 2 || s.count(1864) != 2 || len(s.pending) != 0 || s.mp != before-3 {
		t.Fatal("sweep settlement", total, s.count(1864), len(s.pending), before, s.mp)
	}
	t.Log("recovered own spoil once, foreign claim intact, materials", total)
}
