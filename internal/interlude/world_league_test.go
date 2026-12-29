package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestBotSubclass(t *testing.T) {
	for _, c := range subTargets {
		if !canAddClass(118, 100, 100, nil, c) || canAddClass(c, 100, 100, nil, c) || canAddClass(118, 100, 100, []storage.InterludeClass{{ClassID: c, Xp: 100}}, c) {
			t.Fatal(c)
		}
	}
	if canAddClass(90, 100, 100, nil, 6) || canAddClass(94, 100, 100, nil, 12) || !canAddClass(94, 100, 100, nil, 16) {
		t.Fatal("class family")
	}
	priest := &npc{data: &npcData{Type: "VillageMasterPriest"}}
	if !teachesSub(priest, 17) || teachesSub(priest, 12) {
		t.Fatal("teacher")
	}
}
func TestBotLeague(t *testing.T) {
	var rows []storage.BotOlympiad
	for i := range 10 {
		for _, id := range []int32{11, 10} {
			rows = append(rows, storage.BotOlympiad{FightDay: 20261201 + int32(i), Winner: id, WinnerClass: 94, Loser: 20, LoserClass: 118})
		}
	}
	if len(champions(rows[:18])) != 0 {
		t.Fatal("short season")
	}
	if h := champions(rows); len(h) != 1 || h[94] != 10 {
		t.Fatal("tie", h)
	}
	if arenaDay(time.Date(2027, 1, 1, 0, 10, 0, 0, time.FixedZone("MSK", 10800))) != 20261231 {
		t.Fatal("UTC")
	}
	a, b := peerPair(t)
	a.publishPeer()
	b.publishPeer()
	end, err := a.game.BeginPvP(1, 2, true)
	if err != nil {
		t.Fatal(err)
	}
	f := &arenaFight{a: a, b: b, end: end, first: a.actor.match.Load(), second: b.actor.match.Load()}
	l := botLeague{}
	if err = l.finish(t.Context(), a.game, f); err != nil || a.actor.match.Load() != nil || b.actor.match.Load() != nil || len(l.scores) > 0 {
		t.Fatal("void match", err)
	}
}
func TestBotArena(t *testing.T) {
	skill := func(id, cost, power int32) skillDefinition {
		return skillDefinition{ID: id, DisplayLevel: 1, Attack: &attackSkill{id: id, rank: 1, hit: 500, cost: cost, power: power, reach: 500}}
	}
	base := template{skills: []skillDefinition{skill(1177, 50, 100), skill(1147, 5, 50), skill(1090, 1, 999)}}
	base.skills[2].BlockedOlympiad = "true"
	s := &play{selected: &character{ClassID: 94}}
	s.mp = 100
	now := time.Now()
	v := &peerView{hp: 100, maxHP: 100}
	if w := s.arenaSkill(now, base, v, 250); w == nil || w.id != 1177 {
		t.Fatal("caster", w)
	}
	s.selected.ClassID = 97
	if w := s.arenaSkill(now, base, v, 250); w == nil || w.id != 1147 {
		t.Fatal("support", w)
	}
	s.mp = 4
	if s.arenaSkill(now, base, v, 250) != nil {
		t.Fatal("mana")
	}
	s.mp = 100
	if s.arenaSkill(now, base, v, 501) != nil {
		t.Fatal("range")
	}
}
