package interlude

import (
	"errors"
	"testing"
	"time"
)

// Combine the existing post-training combat and charge fixtures. Inventory
// writes go only to shotDebits, never to a game database.
func trainedShotHunter(t *testing.T, mage bool) (*play, *npc, *shotDebits) {
	t.Helper()
	var class int32
	skill := combatRank(3, 40)
	if mage {
		class = 10
		skill = combatRank(1177, 600)
		skill.DisplayLevel, skill.Attack.rank = 2, 2
		skill.Attack.cost, skill.Attack.power = 7, 13
		skill.Attack.hit, skill.Attack.reuse = 4000, 6000
		skill.Attack.magicLevel = 4
	}
	s, n := combatHunter(t, class, 16, skill)
	stock, debits := shotHunter(t, class, "D")
	t.Cleanup(stock.leave)
	if mage {
		addHuntShot(stock, 2510, 1, "D", "SpiritShot")
	} else {
		addHuntShot(stock, 1463, 2, "D", "SoulShots")
	}
	addHuntShot(stock, 1464, 2, "C", "SoulShots")
	s.game.server.ID = 1
	s.game.q, s.game.defs, s.bags = stock.game.q, stock.game.defs, stock.bags
	w := bartzTestWeapon("SWORD", 25)
	w.grade, w.ss, w.sps = "D", 2, 1
	s.bag()[2].def = w
	s.game.defs[s.bag()[2].ItemID] = w
	n.hp, n.maxHP = 5000, 5000
	n.data.Stats.Defence.Magic = 50
	n.ready = time.Now().Add(time.Minute)
	if s.qaPilot || !s.ownsCharacter() || !s.stockReady(time.Now()) {
		t.Fatal("not an ordinary hunter")
	}
	return s, n, debits
}

func TestWorldBotHuntCharges(t *testing.T) {
	for _, mode := range []string{"soul", "spirit", "wrongWeapon", "changeGrade", "rejected", "noMP"} {
		t.Run(mode, func(t *testing.T) {
			mage := mode == "spirit" || mode == "noMP"
			s, n, db := trainedShotHunter(t, mage)
			now := time.Now()
			p := huntingParty{members: []*play{s}, home: n.point}
			tick := func(at time.Time) {
				t.Helper()
				if err := p.pulse(at); err != nil {
					t.Fatal(err)
				}
			}
			switch mode {
			case "wrongWeapon":
				s.bag()[2].def.weaponType = "DAGGER"
			case "changeGrade":
				if err := s.enableHuntShots(now); err != nil || s.shots.loaded[1] != 1463 {
					t.Fatal("initial load", err)
				}
				if err := s.resetWeaponShots(); err != nil || s.shots != (shots{}) {
					t.Fatal("weapon reset", err)
				}
				s.bag()[2].def.grade = "C"
			case "rejected":
				db.reject = true
				if err := p.pulse(now); !errors.Is(err, errRefused) || len(db.debits) != 0 || s.count(1463) != 2 || s.shots.loaded[1] != 0 || len(s.pending) != 0 {
					t.Fatal("unexpected charge on refusal", err, s.shots)
				}
				db.reject = false
				now = now.Add(100 * time.Millisecond)
			case "noMP":
				s.mp = 0
			}
			tick(now)
			if p.focus != n || len(s.pending) != 1 {
				t.Fatal("no attack", s.target, s.shots)
			}
			if mode == "noMP" || mode == "wrongWeapon" {
				if s.auto != n || s.pending[0].spell != nil || !s.skillReuse[s.learned[0].ID].IsZero() {
					t.Fatal("invalid skill")
				}
				if mode == "noMP" && (s.mp != 0 || s.shots.loaded[2] != 2510) {
					t.Fatal("lost MP or paid preload", s.mp, s.shots)
				}
				tick(s.ready)
				if s.auto != n || len(s.pending) != 1 || len(db.debits) != 1 || mode == "noMP" && s.shots.loaded[2] != 2510 {
					t.Fatal("repeat failed", s.shots, db.debits)
				}
				return
			}
			slot, id, cost, debits := 1, int32(1463), int32(2), 1
			if mage {
				slot, id, cost = 2, 2510, 1
			}
			if mode == "changeGrade" {
				id, debits = 1464, 2
			}
			w := s.pending[0].spell
			if w == nil || w.id != s.learned[0].ID || w.rank != s.learned[0].DisplayLevel || s.shots.loaded[slot] != id || s.count(id) != 0 || len(db.debits) != debits || db.debits[debits-1] != cost {
				t.Fatal("wrong paid charge or rank", s.shots, db.debits)
			}
			tick(s.ready)
			if s.shots != (shots{}) || s.auto != n || len(s.pending) != 1 || s.pending[0].spell != nil || s.pending[0].flags&0x10 != 0 {
				t.Fatal("no ordinary follow-up", s.shots, s.auto == n, len(s.pending))
			}
			tick(s.ready)
			if s.auto != n || len(s.pending) != 1 || len(db.debits) != debits || mode != "changeGrade" && s.count(1464) != 2 {
				t.Fatal("duplicate debit or lost attack", s.shots, db.debits)
			}
		})
	}
}
