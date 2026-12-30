package interlude

import (
	"testing"
	"time"
)

func checkAreaRanks(t *testing.T, p gamePack) {
	for id, base := range map[int32]int32{320: 10, 302: 9} {
		for _, class := range []int32{3, 46, 55, 57, 88, 89, 113, 117, 118} {
			s := play{game: &Game{gamePack: p}, selected: &character{ClassID: class}}
			s.learned = []skillDefinition{{ID: id, DisplayLevel: base, Attack: &attackSkill{id: id, rank: base}}}
			eligible := class == 117 || id == 320 && (class == 89 || class == 113 || class == 118)
			options := s.summonOptions()
			if !eligible {
				if len(options) != 0 {
					t.Fatal("wrong class", class, id)
				}
				continue
			}
			if len(options) != 2 || options[0].Rank != 101 || options[1].Rank != 141 {
				t.Fatal("initial options", class, id)
			}
			s.learned[0].DisplayLevel = base - 1
			if len(s.summonOptions()) != 0 {
				t.Fatal("premature", class, id)
			}
			for _, rank := range []int32{101, 129, 130, 141, 169, 170} {
				s.learned[0].DisplayLevel = rank
				opts := s.summonOptions()
				if rank == 130 || rank == 170 {
					if len(opts) != 0 {
						t.Fatal("past cap", id, rank)
					}
				} else if len(opts) != 1 || opts[0].Rank != rank+1 {
					t.Fatal("skip or switch", id, rank)
				}
			}
		}
		for _, start := range []int32{101, 141} {
			for i := int32(0); i < 30; i++ {
				rank := start + i
				r := p.fighterRanks[[2]int32{id, rank}]
				prev := rank - 1
				if i == 0 {
					prev = base
				}
				if r == nil || r.price.Previous != prev || r.price.Base != base || r.attack.rank != rank || r.attack.magicLevel != 76+i/3 {
					t.Fatal("rank", id, rank)
				}
				if i == 0 && (r.price.SP != 306000 || r.price.XP != 3060000 || r.price.Rates != [5]int32{82, 92, 97, 97, 97}) ||
					i == 29 && (r.price.SP != 2597000 || r.price.XP != 25970000 || r.price.Rates != [5]int32{0, 0, 0, 1, 1}) {
					t.Fatal("price", r.price)
				}
				w := r.attack
				if id == 320 {
					cost, power := int32(83), int32(30)
					if start == 141 {
						cost = 82 - i
					} else {
						power = [30]int32{30, 31, 32, 33, 34, 35, 36, 37, 38, 39, 39, 40, 41, 42, 43, 44, 45, 46, 47, 48, 48, 49, 50, 51, 52, 53, 54, 55, 56, 57}[i]
					}
					if w.cost != cost || w.wrathPower != power || w.cpPercent != 30 || w.dealsPhysicalDamage() || w.hate != 333 {
						t.Fatal("Wrath", rank, w)
					}
				} else {
					c := w.curse
					if w.cost != 204 || w.hate != 655 || w.element != 3 || w.elementPower != 20 || c == nil || c.priority != 3 {
						t.Fatal("Festival", rank, w)
					}
					if start == 101 {
						if c.group != "ATTACK_TIME_UP" || c.life != 30*time.Second || c.value != .77 || w.activation != (i*2+2)/3 {
							t.Fatal("speed", rank, c, w.activation)
						}
					} else if c.group != "DOT_ATTR" || c.life != 15*time.Second || c.period != 3330*time.Millisecond || c.value != 118 || w.activation != (i+1)/3 {
						t.Fatal("dot", rank, c, w.activation)
					}
				}
				if i == 29 {
					checkAreaEnchantCast(t, skillDefinition{ID: id, DisplayID: id, DisplayLevel: rank, Attack: &w})
				}
			}
		}
	}
}

func checkAreaEnchantCast(t *testing.T, d skillDefinition) {
	t.Helper()
	w := d.Attack
	if d.ID == 320 {
		cost := int32(83)
		if w.rank >= 141 {
			cost = 223 - w.rank
		}
		checkWrathMatch(t, d, cost)
		return
	}
	s := spellFixture(t, d, 2)
	now := time.Now()
	a, b := s.visible[29], s.visible[30]
	a.data.Level = w.magicLevel
	b.data.Level = w.magicLevel
	draws := []int{99, 0, 0, 99}
	roll := func(int) int { v := draws[0]; draws = draws[1:]; return v }
	if err := s.elementImpact(impact{spell: w, targets: []*npc{a, b}}, now, roll); err != nil {
		t.Fatal(err)
	}
	if len(draws) != 0 || a.spoil == nil || len(a.curses) != 0 || b.spoil != nil || b.curses[w.curse.group].npcCurse == nil || s.mp != 296 {
		t.Fatal("independent effects", w.rank)
	}
	foreign := &spoilClaim{owner: 99}
	a.spoil = foreign
	if s.festivalClaim(a, w, now, func(int) int { return 0 }) != 357 || a.spoil != foreign || a.curses[w.curse.group].npcCurse == nil {
		t.Fatal("foreign claim must survive without blocking the debuff", w.rank)
	}
	if w.rank < 141 {
		if b.curseFactor("ATTACK_TIME_UP") != .77 {
			t.Fatal("speed")
		}
	} else {
		b.tickCurses(now.Add(3330 * time.Millisecond))
		if b.hp != 9608 {
			t.Fatal("first tick", b.hp)
		}
		b.hp = 5
	}
	b.tickCurses(now.Add(w.curse.life))
	if len(b.curses) != 0 || w.rank >= 141 && b.hp != 1 {
		t.Fatal("expiry or lethal tick", w.rank, b.hp)
	}
}

func TestFestivalVulnerabilityOnlyChangesContinuousRoll(t *testing.T) {
	s := spellFixture(t, skillDefinition{}, 2)
	now := time.Now()
	w := &attackSkill{id: 302, rank: 101, magicLevel: 76, levelBonus: 1, element: 3, elementPower: 20,
		curse: &npcCurse{group: "ATTACK_TIME_UP", priority: 3, value: .77, life: 30 * time.Second}}
	for _, n := range s.visible {
		n.data.Level, n.data.Stats.Men = 76, 23
		if n.id == 30 {
			n.setCurse(now, &npcCurse{group: "MULTI_DEBUFF", life: 30 * time.Second}, point{}, nil)
		}
		// 10 base chance, increased by DEBUFF_VULN only on the second NPC.
		// At equal level the instant Spoil succeeds on 98 for both.
		draws := []int{12, 98}
		msg := s.festivalClaim(n, w, now, func(int) int { v := draws[0]; draws = draws[1:]; return v })
		_, landed := n.curses[w.curse.group]
		if msg != 612 || len(draws) != 0 || landed != (n.id == 30) {
			t.Fatal(n.id, msg, landed)
		}
	}
}
