package interlude

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// Isolated stage fixture, not evidence that a bot earned the level or tokens.
func TestOrdinaryContestedCT0(t *testing.T) {
	root := os.Getenv("QA_TUTORIAL_DATA")
	if root == "" {
		t.Skip("requires original starter templates")
	}
	classes, err := loadRoster(root, 81)
	if err != nil {
		t.Fatal(err)
	}
	curve, err := loadExperience(root)
	if err != nil {
		t.Fatal(err)
	}
	geo, err := parseRegion(flatMap(-4000))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ q, stage, class, child, mob, slot int32 }{
		{402, 1, 0, 4, 20775, 19}, {404, 2, 10, 11, 20359, 4}, {407, 2, 18, 22, 20053, 5}, {411, 3, 31, 35, 20369, 6}, {414, 1, 44, 45, 27045, 7},
	} {
		modes := []string{"free", "hidden", "claimed", "changed"}
		if tc.q == 402 || tc.q == 404 {
			modes = append(modes, "turn-in")
		}
		for _, mode := range modes {
			t.Run(fmt.Sprintf("%d/%s", tc.q, mode), func(t *testing.T) {
				g := &Game{}
				g.server.ID = 1
				g.report.KnightQuest, g.report.WizardQuest, g.report.ElvenPaths, g.report.DarkFighters, g.report.OrcPaths = true, true, true, true, true
				g.geo = geo
				c := classes[tc.class]
				c.curve, c.mods = curve, &statMods{}
				g.classes, g.mods = roster{tc.class: c, tc.child: {class: tc.child}}, c.mods
				from := point{regionX + 128, regionY + 128, -4000}
				user := fmt.Sprintf("w1_starter_%d", tc.slot)
				s := &play{ctx: t.Context(), stream: &stream{Conn: &packetSink{}}, game: g, user: user, worldBot: true, inside: true,
					selected: &character{OwnerName: user, ObjectID: 1, ClassID: tc.class, Xp: curve.ToLevel[20], PosX: from.x, PosY: from.y, PosZ: from.z}, cell: cellID(from)}
				s.enter()
				defer s.leave()
				s.journal[tc.q] = tc.stage
				if tc.q == 402 {
					s.knight = &route402{}
					state, _ := s.knight.saved.Choose(30417, 8, 0, 20)
					s.knight.saved.State, _ = state.Choose(30332, 2, 0, 20)
				}
				data := &npcData{ID: tc.mob, Type: "Monster"}
				data.Stats.Defence.Physical = 50
				a := &npc{id: 71, data: data, point: point{from.x + 32, from.y, from.z}, hp: 100, maxHP: 100}
				b := &npc{id: 72, data: data, point: point{from.x + 64, from.y, from.z}, hp: 100, maxHP: 100}
				s.visible = map[int32]*npc{a.id: a, b.id: b}
				m := &courseMap{racial: true, populationSecond: true, byID: map[int32][]*npc{tc.mob: {a, b}}}
				party := huntingParty{members: []*play{s}, campus: m, home: from}
				now := time.Now()
				trip := party.chooseCourse(now)
				if trip == nil || !trip.profession || trip.target != a {
					t.Fatal("objective", tc.q, s.base().level, s.careerStep(m).mobs)
				}
				party.trip = trip
				other := &participant{id: 42}
				other.here.Store(&presence{from, 20})
				a.hate = map[*participant]int64{other: 1}
				switch mode {
				case "turn-in":
					// A delayed decision sees the same spawn alive and claimed
					// after the objective changed. This fixture tests routing only.
					giver := int32(30411)
					if tc.q == 402 {
						giver = 30332
						for range 10 {
							s.knight.saved.State = s.knight.saved.Kill(tc.mob, 0)
						}
					} else {
						s.journal[404]++
					}
					npcAt := &npc{id: 73, point: from, data: &npcData{ID: giver, Type: "Folk"}}
					m.byID[giver] = []*npc{npcAt}
					if s.careerStep(m).npc != giver {
						t.Fatal("missing turn-in objective", tc.q)
					}
					if busy, err := party.coursePulse(now); err != nil || !busy {
						t.Fatal(busy, err)
					}
					if trip.back || trip.target != npcAt || s.auto != nil || s.closingOn != nil || a.hp != 100 || b.hp != 100 {
						t.Fatal("claimed respawn diverted hand-in", tc.q, trip.back, trip.target.data.ID)
					}
					return
				case "hidden":
					delete(s.visible, b.id)
				case "claimed":
					b.hate = map[*participant]int64{other: 1}
				case "changed":
					if tc.q == 402 {
						s.knight = nil
					} else {
						s.journal[tc.q]++
					}
				}
				deadline := trip.until
				if busy, err := party.coursePulse(now); err != nil || !busy {
					t.Fatal(busy, err)
				}
				if mode != "free" {
					if !trip.back || trip.target != a {
						t.Fatal("invalid fallback", tc.q, mode)
					}
					return
				}
				if trip.target != b || trip.back || trip.until != deadline {
					t.Fatal("abandoned free target", tc.q)
				}
				if busy, err := party.coursePulse(now.Add(200 * time.Millisecond)); err != nil || !busy {
					t.Fatal(busy, err)
				}
				if s.target != b.id || (s.auto != b && s.closingOn != b && len(s.pending) == 0) || a.hp != 100 || s.selected.Xp != curve.ToLevel[20] || s.journal[tc.q] != tc.stage {
					t.Fatal("attack", tc.q, s.target, a.hp)
				}
			})
		}
	}
}
