package interlude

import (
	"math"
	"testing"
	"time"
)

func boonOwner(t *testing.T, d skillDefinition) *play {
	t.Helper()
	s, _ := shieldPair(t, d, 32)
	s.pet = blessingPet()
	cls := s.game.classes[0]
	cls.radius[0] = 9.8
	s.game.classes[0] = cls
	s.pet.template.npc.Radius.Value = 12.8
	s.pet.pos = position(s.selected)
	s.pet.pos.x += 400
	s.companion.hp = 100
	s.companion.expires = time.Now().Add(time.Hour)
	clickPlayer(t, s, s.pet.id)
	if s.target != s.pet.id {
		t.Fatal("servitor selection")
	}
	return s
}

func checkServitorBoon(t *testing.T, d skillDefinition) {
	t.Helper()
	s := boonOwner(t, d)
	w := d.Attack
	now := time.Now()
	castShield(t, s, now)
	if len(s.pending) != 1 || s.pending[0].servitorID != s.pet.id || s.mp != 80-w.initial {
		t.Fatal("start", s.mp)
	}
	tickShield(t, s, s.ready.Add(-shieldFlight))
	if len(s.companion.boons) != 0 || s.mp != 80-w.initial {
		t.Fatal("early impact")
	}
	tickShield(t, s, s.ready)
	h := s.companion.boons[d.ID]
	if h.level != w.rank || h.amount != w.modifier.factor || !h.until.Equal(s.ready.Add(w.modifier.duration)) || len(s.boosts) != 0 || s.mp != 80-w.initial-w.cost {
		t.Fatal("impact", h, s.mp)
	}
	x := companionStats{magic: 100, mDef: 100, speed: 100, critical: 100}
	s.scaleServitor(&x, s.ready)
	got := map[int32]float64{1036: x.mDef / 100, 1059: x.magic / 100, 1077: float64(x.critical) / 100, 1085: s.servitorCasting(s.ready), 1086: float64(x.speed) / 100, 1087: float64(s.servitorEvasion(s.ready)), 1240: float64(s.servitorAccuracy(s.ready)), 1242: s.servitorBonus(1242, s.ready, 1)}
	for i := range int32(3) {
		id := elementalWard(i)
		got[id] = s.servitorBonus(id, s.ready, 0)
	}
	if math.Abs(got[d.ID]-h.amount) > 1e-8 {
		t.Fatal("stat", got)
	}
	s.mp = 80
	castShield(t, s, s.ready.Add(time.Millisecond))
	if len(s.pending) > 0 || s.mp != 80 {
		t.Fatal("reuse")
	}
	if s.expireServitor(h.until.Add(-time.Nanosecond)) || !s.expireServitor(h.until) || len(s.companion.boons) > 0 {
		t.Fatal("expiry")
	}
}

func TestServitorBoonInterruptions(t *testing.T) {
	d := shieldSkill(1086)
	d.Modifier.group = "ATTACK_TIME_DOWN"
	for _, cause := range []string{"wall", "ordinary", "foreign", "mana", "dead", "dismiss", "replace", "deselect", "drain", "expired"} {
		t.Run(cause, func(t *testing.T) {
			s := boonOwner(t, d)
			now := time.Now()
			switch cause {
			case "wall":
				blockBoonSight(t, s)
			case "ordinary":
				s.pet.template.summon = nil
			case "foreign":
				s.target = 999
			case "mana":
				s.mp = 9
			default:
				castShield(t, s, now)
				if len(s.pending) != 1 {
					t.Fatal("no cast")
				}
				tickShield(t, s, s.ready.Add(-shieldFlight))
				switch cause {
				case "dead":
					s.damageCompanion(100)
				case "dismiss":
					if err := s.dismissPet(); err != nil {
						t.Fatal(err)
					}
				case "replace":
					s.pet.id++
					s.target = s.pet.id
				case "deselect":
					s.target = 0
				case "drain":
					s.mp = 7
				case "expired":
					s.companion.expires = s.ready
				}
				mp := s.mp
				tickShield(t, s, s.ready)
				if s.mp != mp || len(s.pending) != 0 || len(s.companion.boons)+len(s.boosts) != 0 {
					t.Fatal("invalid impact", s.mp)
				}
				return
			}
			mp := s.mp
			castShield(t, s, now)
			if s.shieldWalk != nil || len(s.pending) != 0 || s.mp != mp || !s.skillReuse[d.ID].IsZero() {
				t.Fatal("invalid start")
			}
		})
	}
}

func TestServitorBoonLifetime(t *testing.T) {
	for _, death := range []bool{false, true} {
		d := shieldSkill(1086)
		d.Modifier.group = "ATTACK_TIME_DOWN"
		d.Modifier.priority = 2
		d.Modifier.factor = 1.33
		d.Attack.rank = 2
		d.DisplayLevel = 2
		s := boonOwner(t, d)
		now := time.Now()
		castShield(t, s, now)
		tickShield(t, s, s.ready)
		strong := s.companion.boons[1086]
		if strong.level != 2 {
			t.Fatal("missing stronger rank")
		}
		weak := shieldSkill(1086)
		weak.Modifier.group = "ATTACK_TIME_DOWN"
		weak.Modifier.factor = 1.15
		s.learned = []skillDefinition{weak}
		castShield(t, s, now.Add(6*time.Second))
		if len(s.pending) != 1 {
			t.Fatal("weaker cast")
		}
		tickShield(t, s, s.ready)
		if h := s.companion.boons[1086]; h.level != 2 || !h.until.Equal(strong.until) {
			t.Fatal("overwritten", h)
		}
		if death {
			s.damageCompanion(100)
		} else if err := s.dismissPet(); err != nil {
			t.Fatal(err)
		}
		if s.pet.id != 0 || s.target != 0 || len(s.companion.boons) != 0 {
			t.Fatal("stale servitor")
		}
	}
}

func blockBoonSight(t *testing.T, s *play) {
	t.Helper()
	s.pet.pos = position(s.selected)
	s.pet.pos.x += 32
	geo := shieldWall(t)
	s.game.geo = geo
	if geo.canSeeTarget(position(s.selected), s.pet.pos) {
		t.Fatal("unobstructed fixture")
	}
}

func TestServitorBoonRange(t *testing.T) {
	d := shieldSkill(1086)
	d.Modifier.group = "ATTACK_TIME_DOWN"
	for _, tc := range []struct {
		name             string
		start, launch, z int32
		success          bool
	}{
		{"401", 401, 908, 0, true},
		{"inside both radii", 420, 420, 0, true},
		{"escape boundary", 401, 909, 0, false},
		{"height ignored at start", 400, 400, 500, true},
		{"height at launch", 400, 400, 820, false},
		{"wall at launch", 401, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := boonOwner(t, d)
			s.pet.pos.x = s.selected.PosX + tc.start
			s.pet.pos.z = s.selected.PosZ + tc.z
			castShield(t, s, time.Now())
			if len(s.pending) != 1 || s.mp != 78 || s.shieldWalk != nil {
				t.Fatal("cast start", s.mp)
			}
			if tc.launch == 0 {
				blockBoonSight(t, s)
			} else {
				s.pet.pos.x = s.selected.PosX + tc.launch
			}
			tickShield(t, s, s.ready.Add(-shieldFlight))
			if (len(s.pending) == 1) != tc.success || s.mp != 78 {
				t.Fatal("launch", s.mp)
			}
			s.pet.pos.x = s.selected.PosX + 1000
			tickShield(t, s, s.ready)
			tickShield(t, s, s.ready.Add(time.Millisecond))
			want := int32(78)
			if tc.success {
				want = 70
			}
			if (len(s.companion.boons) == 1) != tc.success || s.mp != want || len(s.pending) != 0 {
				t.Fatal("impact", s.mp)
			}
		})
	}
}

func TestServitorBoonWalk(t *testing.T) {
	d := shieldSkill(1086)
	d.Modifier.group = "ATTACK_TIME_DOWN"
	for _, cause := range []string{"boundary", "walk", "follow", "dismiss", "mana", "wall", "rank"} {
		t.Run(cause, func(t *testing.T) {
			s := boonOwner(t, d)
			now := time.Now()
			s.pet.pos.x = s.selected.PosX + 600
			if cause == "boundary" {
				s.pet.pos.x = s.selected.PosX + 421
			}
			castShield(t, s, now)
			if s.shieldWalk == nil || len(s.move.path) == 0 || len(s.pending) != 0 || s.mp != 80 || len(s.skillReuse) != 0 {
				t.Fatal("approach")
			}
			switch cause {
			case "dismiss":
				if err := s.dismissPet(); err != nil {
					t.Fatal(err)
				}
			case "mana":
				s.mp = 9
			case "wall":
				blockBoonSight(t, s)
			case "rank":
				changed := shieldSkill(1086)
				changed.Attack.rank = 2
				s.learned = []skillDefinition{changed}
			case "follow":
				s.pet.pos.x = s.selected.PosX + 521
				tickShield(t, s, now)
				if s.shieldWalk == nil || s.destination != s.pet.pos || s.mp != 80 {
					t.Fatal("follow boundary")
				}
				s.pet.pos.x--
			default:
				now = now.Add(3 * time.Second)
				s.advance(now)
			}
			mp := s.mp
			tickShield(t, s, now)
			if s.shieldWalk != nil || len(s.move.path) != 0 || len(s.move.remaining) != 0 {
				t.Fatal("still moving")
			}
			if cause == "dismiss" || cause == "mana" || cause == "wall" || cause == "rank" {
				if len(s.pending) != 0 || s.mp != mp || len(s.skillReuse) != 0 {
					t.Fatal("invalid approach")
				}
				return
			}
			if len(s.pending) != 1 || s.mp != 78 {
				t.Fatal("arrival", s.mp)
			}
			castShield(t, s, now)
			tickShield(t, s, s.ready)
			tickShield(t, s, s.ready.Add(time.Millisecond))
			if len(s.companion.boons) != 1 || s.mp != 70 || len(s.pending) != 0 {
				t.Fatal("repeated cast", s.mp)
			}
		})
	}
}
