package population

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"slices"
	"testing"
)

func combatGroup() Party {
	return Party{
		{Hunter: Hunter{ID: 1, Level: 30, Role: "tank"}},
		{Hunter: Hunter{ID: 2, Level: 30, Role: "healer"}},
		{Hunter: Hunter{ID: 3, Level: 30, Role: "dps"}},
	}
}

func TestPartyCombatUpstream(t *testing.T) {
	raw, err := os.ReadFile("testdata/party_combat.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows := bytes.Split(bytes.TrimSpace(raw), []byte("\n"))
	if len(rows) != 48 {
		t.Fatal(len(rows))
	}
	p := combatGroup()
	for i, line := range rows {
		var c struct {
			HP, MP, Score, Distance, Restored  float64
			Skill                              PartySkill
			Priority, ActiveMobs, Self, Cursor int
			Anchored                           bool
			Facts                              StayFacts
			Decision                           StayDecision
			Mode, Effect, Family               string
			Owners                             [4]int64
		}
		if err := json.Unmarshal(line, &c); err != nil {
			t.Fatal(err)
		}
		if math.Abs(c.Skill.healScore(100-c.HP, 100, 40, 2)-c.Score) > 1e-12 || healPriority(c.HP/100, i%2 == 0) != c.Priority {
			t.Fatal(i, "healing")
		}
		f := PartyFighter{HP: c.HP, MaxHP: 100, MP: c.MP, MaxMP: 100, Skills: []PartySkill{{ID: 110, MP: 8}, {ID: 82, MP: 8}}}
		if cast := p[0].Tactic(f, PartyPressure{Threats: make([]PartyThreat, c.ActiveMobs), Approaching: !c.Anchored}, 1000); cast.Skill != c.Self {
			t.Fatal(i, cast, c.Self)
		}
		if got := c.Facts.Decide(); got != c.Decision {
			t.Fatal(i, got, c.Decision)
		}
		stack := ""
		if i%7 == 0 {
			stack = "pAtk"
		}
		if family := buffFamily(c.Effect, stack); family != c.Family {
			t.Fatal(i, family)
		}
		f.X = c.Distance
		f.Skills = []PartySkill{{ID: 5, MP: 15, Power: 40, Kind: "resurrect", Target: "corpse_player", ReuseMS: 30000}}
		plan, ok := p[:2].Revival(FightView{1: {MaxHP: float64(101 + i)}, 2: f}, "e", 1000)
		if ok != (c.Restored > 0) || plan.RestoredHP != c.Restored || ok && (plan.ReadyAt != 31000 || plan.RestUntil != 16000 || plan.Cost != 15 || plan.Caster != 2 || plan.Target != 1) {
			t.Fatal(i, plan)
		}
		roll := func() float64 { return float64(i) / 48 }
		a := p.Agreement(0, roll())
		v := LootView{Members: map[int64]LootMember{1: {}, 2: {}, 3: {}}, Roll: roll,
			Fits: func(id int64, bag Inventory, _ Loot) bool {
				if id == 1 {
					return len(bag) < i%3
				}
				return len(bag) < 1
			},
			Need: func(id int64, _ Inventory, item int) float64 { return float64((int(id) + item) % 2) }}
		var drops []PartyDrop
		for item := 1; item <= 4; item++ {
			drops = append(drops, PartyDrop{2, Loot{Item: item, Amount: 1}, item == 3})
		}
		out, ok := p.Allocate(drops, a, v)
		var owners [4]int64
		for _, award := range out.Awards {
			owners[award.Item.Item-1] = award.To
		}
		if !ok || a.Mode != c.Mode || out.Agreement.Cursor != c.Cursor || owners != c.Owners || len(out.Ground)+len(out.Awards) != 4 {
			t.Fatal(i, a, owners, c.Owners, out.Agreement.Cursor, c.Cursor)
		}
	}
}

func TestPartySupportAndControl(t *testing.T) {
	p := combatGroup()
	f := PartyFighter{HP: 100, MaxHP: 100, MP: 80, MaxMP: 100, Shield: true, Skills: []PartySkill{{ID: 18, Radius: 80}, {ID: 92}}}
	v := PartyPressure{Primary: 9, Threats: []PartyThreat{{ID: 9, Victim: 2, Distance: 60}, {ID: 10, Victim: 3, Distance: 80, Useful: map[int]bool{1201: true}}}}
	if p[0].Tactic(f, v, 1).Skill != 18 {
		t.Fatal("mass aggro")
	}
	v.Threats[1].Distance++
	if got := p[0].Tactic(f, v, 1); got.Skill != 92 || got.Target != 9 {
		t.Fatal(got)
	}
	f.Skills = []PartySkill{{ID: 1201, MP: 45}}
	if got := p[1].Tactic(f, v, 1); got.Skill != 1201 || got.Target != 10 {
		t.Fatal(got)
	}
	f.MP--
	if p[1].Tactic(f, v, 1).Skill != 0 {
		t.Fatal("MP reserve")
	}
	f.Skills = []PartySkill{{ID: 7, Kind: "hot", Target: "party", Power: 20, MP: 5, Ticks: 5, CastMS: 500, Level: 2}, {ID: 8, Kind: "heal", Target: "friendly", Power: 60, MP: 20, CastMS: 500}}
	view := FightView{1: {HP: 50, MaxHP: 100}, 2: f, 3: {HP: 15, MaxHP: 100}}
	if got := p.Heal(view, 2, 0, 1); got.Skill != 8 || got.Target != 3 {
		t.Fatal(got)
	}
	if got := p.Heal(view, 2, 1, 1); got.Skill != 7 || got.Target != 1 {
		t.Fatal(got)
	}
	view[1] = PartyFighter{HP: 50, MaxHP: 100, Effects: []PartyEffect{{ID: 7, Level: 1, Until: 2}}}
	view[3] = PartyFighter{HP: 70, MaxHP: 100}
	if p.Heal(view, 2, 0, 1).Skill != 8 || p.Heal(view, 2, 0, 2).Skill != 7 {
		t.Fatal("running heal")
	}
	view[3] = PartyFighter{HP: 0, MaxHP: 100}
	f.Skills = []PartySkill{{ID: 4, Target: "corpse_player", Kind: "resurrect"}}
	view[2] = f
	view[1] = PartyFighter{HP: 50, MaxHP: 100, FlagUntil: 10}
	if _, ok := p.Revival(view, "e", 9); ok {
		t.Fatal("unsafe rescue")
	}
	if _, ok := p.Revival(view, "e", 10); !ok {
		t.Fatal("safe rescue")
	}
}

func TestPartyBuffBudget(t *testing.T) {
	p := combatGroup()[:2]
	actors := map[int64]BuffActor{1: {Role: "tank"}, 2: {Role: "healer", Caster: true}}
	options := []BuffOption{
		{Provider: 2, Skill: PartySkill{ID: 1, Effect: "might"}},
		{Provider: 2, Skill: PartySkill{ID: 2, Effect: "chantOfBattle", Level: 2}, Aura: true, Recipients: []int64{1, 2}},
		{Provider: 2, Skill: PartySkill{ID: 3, Effect: "holy_weapon"}},
		{Provider: 2, Skill: PartySkill{ID: 4, Effect: "acumen"}},
	}
	buffs := p.Buffs(actors, options, nil, false)
	if len(buffs) != 2 || buffs[0].Skill.ID != 4 || buffs[1].Skill.ID != 2 {
		t.Fatal(buffs)
	}
	actors[2] = BuffActor{Role: "healer", Caster: true, Debuffs: 11, Protected: make([]PartyEffect, 19)}
	buffs = p.Buffs(actors, options, map[string]bool{"undead": true}, false)
	if len(buffs) != 2 || buffs[0].Skill.ID != 3 || buffs[1].Skill.ID != 1 {
		t.Fatal(buffs)
	}
}

func TestPartySettlement(t *testing.T) {
	p := combatGroup()
	pos := map[int64]PartyPosition{}
	for _, b := range p {
		pos[b.ID] = PartyPosition{Cold: true, Inside: true, Activity: "hunting"}
	}
	view := LootView{Members: map[int64]LootMember{1: {}, 2: {Target: 77, Bag: Inventory{5: 2}}, 3: {}}, Fits: func(_ int64, _ Inventory, _ Loot) bool { return true }}
	a := LootAgreement{Mode: "turn", Materials: []MaterialShare{{Owner: 2, Target: 77, Item: 5, Required: 8, Stored: 1}}}
	drops := []PartyDrop{{1, Loot{Item: 5, Amount: 8}, false}}
	r := HuntRound{At: 1000, Sequence: 1, Kills: []KillReward{{100, 10}}}
	out, ok := p.Settle(HuntProgress{}, pos, r, drops, a, view)
	if !ok || len(out.Loot.Awards) != 2 || out.Loot.Awards[0].To != 2 || out.Loot.Awards[0].Item.Amount != 5 || out.Loot.Awards[1].Item.Amount != 3 || a.Materials[0].Collected != 0 || view.Members[2].Bag[5] != 2 {
		t.Fatal(out)
	}
	if _, ok := p.Settle(out.Progress, pos, r, drops, a, view); ok {
		t.Fatal("duplicate")
	}
	gear := map[int]UpgradeItem{77: {ID: 77, Slot: 7, PAtk: 100}}
	view.Members[2] = LootMember{Compatible: gear, Target: 77}
	view.Members[3] = LootMember{Compatible: gear}
	weapon := PartyDrop{1, Loot{Item: 77, Kind: "Weapon.Sword", Amount: 1}, false}
	result, ok := p.Allocate([]PartyDrop{weapon, weapon}, LootAgreement{}, view)
	if !ok || len(result.Awards) != 2 || result.Awards[0].To != 2 || result.Awards[1].To != 3 || result.GearReceived[2] != 1 {
		t.Fatal(result)
	}
	p[2].Level = 1
	remaining, decisions := p.Continuation(map[int64]StayFacts{1: {BagReason: "inventory_capacity"}, 2: {Dead: true, SoloSooner: true}})
	if !slices.Equal(partyIDs(remaining), []int64{2}) || decisions[3].Reason != "party_outleveled" || decisions[1].Answer != "trip" {
		t.Fatal(decisions)
	}
	p[0].JoinFacts.BagReason = "inventory_capacity"
	if len((PartyLimits{}).FormParty(p[:2])) != 0 {
		t.Fatal("joined just to leave")
	}
}

func TestPartyBetweenFights(t *testing.T) {
	p := combatGroup()
	vitals := map[int64]Recovery{}
	actors := map[int64]BuffActor{}
	view := FightView{}
	for _, b := range p {
		vitals[b.ID] = Recovery{HP: 30, MaxHP: 100, MP: 18, MaxMP: 100}
		actors[b.ID] = BuffActor{Role: b.Role}
		view[b.ID] = PartyFighter{HP: 30, MaxHP: 100}
	}
	if p.Readiness(vitals) != "hunt" {
		t.Fatal("at floor")
	}
	vitals[1] = Recovery{HP: 30, MaxHP: 100, MP: 17, MaxMP: 100}
	if p.Readiness(vitals) != "rest" {
		t.Fatal("tank needs mana")
	}
	vitals[1] = Recovery{HP: 95, MaxHP: 100, MP: 17, MaxMP: 100, Resting: true}
	if p.Readiness(vitals) != "hunt" {
		t.Fatal("tank can resume")
	}
	vitals[2] = Recovery{MaxHP: 100}
	if p.Readiness(vitals) != "rescue" {
		t.Fatal("dead healer")
	}
	s := PartySkill{Kind: "buff", Target: "friendly", ID: 4, Effect: "shield", MP: 10, DurationMS: 60000, CastMS: 1000, ReuseMS: 5000}
	view[2] = PartyFighter{HP: 100, MaxHP: 100, MP: 20, Skills: []PartySkill{s}}
	view[1] = PartyFighter{HP: 100, MaxHP: 100, Effects: []PartyEffect{{ID: 4, Level: 1, Until: 16001}}}
	casts := p.PrepareBuffs(actors, view, 1000)
	if len(casts) != 2 || casts[0].Recipients[0] != 2 || casts[1].ReuseAt != 7000 {
		t.Fatal(casts)
	}
	casts = p.PrepareBuffs(actors, view, 1001)
	if len(casts) != 2 || casts[0].Recipients[0] != 1 || casts[1].Recipients[0] != 2 {
		t.Fatal(casts)
	}
}
