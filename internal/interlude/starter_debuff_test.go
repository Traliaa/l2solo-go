package interlude

import (
	"encoding/xml"
	"math"
	"testing"
	"time"
)

func TestMysticDebuffChance(t *testing.T) {
	d := &npcData{Level: 7}
	d.Stats.Defence.Magic = 100
	for _, id := range []int32{1092, 1095, 1097, 1100, 1164, 1168, 1184, 1206} {
		w := attackSkill{id: id, magicLevel: 7, activation: 70, levelBonus: 1}
		if w.curseChance(d, &statMods{}, 100, 1) != 25 || w.curseChance(d, &statMods{}, 0, 1) != 0 {
			t.Fatal(id)
		}
	}
}

func TestDreamingSpiritRepeat(t *testing.T) {
	d := skillDefinition{ID: 1097, MagicKind: "1", TargetKind: "ONE", Debuff: "true", Priority: "1", Lifetime: "30", Group: "SLEEP", Trait: "SLEEP", Wake: "true"}
	if err := xml.Unmarshal([]byte(`<skill><effects><effect name="Sleep"/><effect name="DefenceTrait"><SLEEP>100</SLEEP></effect></effects></skill>`), &d); err != nil {
		t.Fatal(err)
	}
	w := attackSkill{id: d.ID}
	if err := d.resolveCurse(&w); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	n := &npc{hp: 100}
	n.setCurse(now, w.curse, point{}, nil)
	n.setCurse(now.Add(6*time.Second), w.curse, point{}, nil)
	if !n.curses["SLEEP"].until.Equal(now.Add(30 * time.Second)) {
		t.Fatal("extended sleep")
	}
	n.tickCurses(now.Add(30 * time.Second))
	if len(n.curses) != 0 {
		t.Fatal("sleep did not expire")
	}
}

func TestStarterDotSettlement(t *testing.T) {
	for _, tc := range []struct {
		name, group, life, effect string
		id, cost                  int32
		ticks                     int
		power                     float64
	}{
		{"Venom", "POISON", "30", `<effect name="DamOverTime" ticks="5"><power>8</power></effect>`, 1095, 8, 9, 8},
		{"Curse Poison", "POISON", "30", `<effect name="DamOverTime" ticks="5"><power>8</power></effect>`, 1168, 8, 9, 8},
		{"Chill Flame", "DOT_ATTR", "15", `<effect name="DamOverTime" ticks="1"><power>20</power></effect>`, 1100, 12, 22, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := skillDefinition{ID: tc.id, MagicKind: "1", TargetKind: "ONE", Debuff: "true", Priority: "1", Lifetime: tc.life, Group: tc.group}
			if err := xml.Unmarshal([]byte("<skill><effects>"+tc.effect+"</effects></skill>"), &d); err != nil {
				t.Fatal(err)
			}
			w := &attackSkill{id: d.ID, rank: 1, magicLevel: 7, activation: 70, levelBonus: 1, cost: tc.cost, escape: 1100}
			if err := d.resolveCurse(w); err != nil {
				t.Fatal(err)
			}
			a := spellFixture(t, skillDefinition{}, 1)
			n := a.visible[29]
			now := time.Now()
			a.mp = 3 * w.cost
			apply := func(at time.Time, roll int) {
				t.Helper()
				if err := a.curseHit(n, impact{spell: w, shot: 1}, at, roll); err != nil {
					t.Fatal(err)
				}
			}
			apply(now, 25)
			if len(n.curses) != 0 || a.mp != 2*w.cost {
				t.Fatal("resisted")
			}
			apply(now, 0)
			if n.curses[tc.group].npcCurse != w.curse || a.mp != w.cost {
				t.Fatal("first application")
			}
			period := w.curse.period
			refresh := now.Add(2*period + time.Millisecond)
			apply(refresh, 0)
			if len(n.curses) != 1 || a.mp != 0 || !n.curses[tc.group].next.Equal(refresh.Add(period)) {
				t.Fatal("refresh")
			}
			end := refresh.Add(w.curse.life)
			n.tickCurses(end)
			n.tickCurses(end)
			want := float64(n.maxHP) - float64(2+tc.ticks)*tc.power*float64(float32(period.Milliseconds())/1000)
			if len(n.curses) != 0 || math.Abs(float64(n.hp)+n.fraction-want) > 1e-6 {
				t.Fatal("expiry", n.hp, n.fraction, want)
			}
			n.setCurse(end, w.curse, point{}, nil)
			n.hp = 2
			n.tickCurses(end.Add(period))
			if n.hp != 1 || n.fraction != 0 {
				t.Fatal("lethal dot")
			}
			n.hp = 0
			n.revive = end.Add(3 * period)
			n.tickCurses(end.Add(2 * period))
			if n.hp != 0 {
				t.Fatal("dead target")
			}
			if n.health(n.revive, 0) != n.maxHP || len(n.curses) != 0 {
				t.Fatal("effect survived respawn")
			}
		})
	}
}
