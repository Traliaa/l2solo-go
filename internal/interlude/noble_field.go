package interlude

import (
	"fmt"
	"maps"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// Only the world controller supplies membership and mount state. Sessions never
// accept a clan, siege role, party or mount from a skill packet.
type NobleRole struct {
	Party, Clan                     int32
	Leader, Cursed, Strider, Flying bool
}
type CastleField struct {
	Inside, Headquarters                         func(x, y, z int32) bool
	Attackers, Defenders                         map[int32]bool
	GateID, GateX, GateY, GateZ, GateHP, GateDef int32
}
type Headquarters struct{ NPC, X, Y, Z, HP int32 }
type NobleField struct {
	siegeObjects
	mu     sync.Mutex
	castle CastleField
	flags  map[int32]Headquarters
	roles  map[*participant]NobleRole
	active bool
}

func (g *Game) BeginNobleField(c CastleField, members map[int32]NobleRole) (*NobleField, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if len(members) == 0 || c.GateID != 0 && (c.GateID < 0 || c.GateHP <= 0 || c.GateDef <= 0 || c.Inside == nil || !c.Inside(c.GateX, c.GateY, c.GateZ)) {
		return nil, fmt.Errorf("invalid field")
	}
	c.Attackers = maps.Clone(c.Attackers)
	c.Defenders = maps.Clone(c.Defenders)
	f := &NobleField{castle: c, active: true, flags: make(map[int32]Headquarters), roles: make(map[*participant]NobleRole)}
	for a := range g.chat {
		r, ok := members[a.id]
		if !ok {
			continue
		}
		if a.field.Load() != nil || r.Flying && r.Strider || r.Clan < 0 || r.Party < 0 || r.Leader && r.Clan == 0 || c.Attackers[r.Clan] && c.Defenders[r.Clan] {
			return nil, fmt.Errorf("invalid field member")
		}
		f.roles[a] = r
	}
	if len(f.roles) != len(members) {
		return nil, fmt.Errorf("missing field member")
	}
	for a := range f.roles {
		a.field.Store(f)
	}
	return f, nil
}

// SiegeFlagStatus.reduceHp calls the parent twice for advanced flags.
func (f *NobleField) DamageHeadquarters(clan, damage int32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	flag := f.flags[clan]
	if !f.active || flag.HP <= 0 || damage <= 0 {
		return false
	}
	flag.HP = max(0, flag.HP-damage/2)
	flag.HP = max(0, flag.HP-damage)
	f.flags[clan] = flag
	return true
}
func (f *NobleField) End() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.active = false
	f.retired.Store(true)
	for a := range f.roles {
		a.field.CompareAndSwap(f, nil)
	}
}
func (f *NobleField) Status(clan int32) (int32, Headquarters) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.active {
		return 0, Headquarters{}
	}
	return f.castle.GateHP, f.flags[clan]
}
func (s *play) fieldRole() (*NobleField, NobleRole) {
	if s.actor != nil {
		if f := s.actor.field.Load(); f != nil {
			return f, f.roles[s.actor]
		}
	}
	if s.actor != nil {
		return s.battlefield, NobleRole{Clan: s.actor.clan.id, Leader: s.actor.clan.leader, Strider: s.mount >= 12526 && s.mount <= 12528, Flying: s.mount == 12621}
	}
	return nil, NobleRole{}
}
func (s *play) inSiege(f *NobleField) bool {
	p := position(s.selected)
	return f != nil && f.castle.Inside != nil && f.castle.Inside(p.x, p.y, p.z)
}
func (s *play) nobleAllowed(w *attackSkill, f *NobleField, r NobleRole, finish bool) bool {
	if r.Flying {
		return w.id == 327
	}
	if w.id == 1325 {
		return true
	}
	if w.id == 327 || !s.inSiege(f) {
		return false
	}
	c := &f.castle
	p := position(s.selected)
	switch w.id {
	case 325:
		reach := w.reach
		if finish {
			reach = w.escape
		}
		if w, ok := f.walls[s.target]; ok {
			return r.Strider && !c.Defenders[r.Clan] && f.durability[w.ID] > 0 && distance3(p, w.nearest(p)) <= float64(reach)
		}
		return r.Strider && len(f.walls) == 0 && c.GateID > 0 && s.target == c.GateID && c.GateHP > 0 && distance3(p, point{c.GateX, c.GateY, c.GateZ}) <= float64(reach)
	case 326:
		return !r.Strider && r.Leader && !r.Cursed && c.Attackers[r.Clan] && c.Headquarters != nil && c.Headquarters(p.x, p.y, p.z) && f.flags[r.Clan].HP == 0
	case 1326, 1327:
		t, _, _ := s.attributes()
		return s.health > 200 && t.cp > 0 && float64(s.currentNobleCP(t))*2 >= t.cp
	}
	return false
}
func (s *play) currentNobleCP(t template) int32 {
	if s.seat == nil {
		if s.vitalsReady {
			return int32(min(s.fieldCP, t.cp))
		}
		return int32(t.cp)
	}
	return min(s.matchCP, int32(t.cp))
}
func (s *play) castField(now time.Time, t template, w *attackSkill) error {
	fail := func() error { return s.send(packet{37}) }
	if !s.canCastModifier(now, t, w) || t.pSpeed <= 0 || s.seat != nil && s.seat.olympiad {
		return fail()
	}
	f, r := s.fieldRole()
	if f != nil {
		f.mu.Lock()
	}
	ok := (f == nil || f.active) && s.nobleAllowed(w, f, r, false)
	if f != nil {
		f.mu.Unlock()
	}
	if !ok {
		return fail()
	}
	if err := s.stopAttack(); err != nil {
		return err
	}
	if paid, err := s.payNobleCast(w, t); !paid || err != nil {
		return err
	}
	id := s.actor.id
	target := id
	hit, reuse := w.hit, w.reuse
	shot := 1.0
	switch w.id {
	case 325, 327:
		hit = max(500, (hit+w.cool)*300/t.pSpeed)
		reuse = int32(int64(reuse) * 333 / int64(t.pSpeed))
		if w.id == 325 {
			target = s.target
		}
	case 326: // static
	default:
		hit, shot = s.magicCharge(hit * 333 / t.mSpeed)
		reuse = int32(int64(reuse) * 333 / int64(t.mSpeed))
	}
	s.mp -= w.initial
	s.startReuse(w.id, 1, now, reuse)
	s.ready = now.Add(time.Duration(hit) * time.Millisecond)
	s.pending = []impact{{at: s.ready, support: func(at time.Time) error {
		current, _ := s.fieldRole()
		if current != f || w.id == 325 && target != s.target || s.mount == 12621 && w.id != 327 || s.health <= 0 || s.mp < w.cost || !s.ownsCharacter() || s.journal[247] != -1 {
			return fail()
		}
		if f != nil {
			f.mu.Lock()
		}
		if f != nil && !f.active || !s.nobleAllowed(w, f, r, true) {
			if f != nil {
				f.mu.Unlock()
			}
			return fail()
		}
		s.mp -= w.cost
		switch w.id {
		case 325:
			stats, _, _ := s.attributes()
			c := &f.castle
			if wall, ok := f.walls[target]; ok {
				damage := physicalSkillDamage(stats.attack, float64(w.power), 1, float64(wall.Defence), 1, false)
				f.durability[target] = max(0, f.durability[target]-damage)
				c.GateHP = f.durability[c.GateID]
			} else {
				damage := physicalSkillDamage(stats.attack, float64(w.power), 1, float64(c.GateDef), 1, false)
				c.GateHP = max(0, c.GateHP-damage)
			}
		case 326:
			p := position(s.selected)
			f.flags[r.Clan] = Headquarters{35062, p.x, p.y, p.z + 50, 100000}
		default:
			if w.id == 1326 || w.id == 1327 {
				s.health -= 200
			}
			b := w.buff(at)
			s.applyModifier(at, b)
			if siegeGuard(s.boosts) && s.seat != nil {
				stats, _, _ := s.attributes()
				s.matchCP = min(s.matchCP, int32(stats.cp))
			}
			if w.id == 1325 && r.Party > 0 {
				for other, role := range f.roles {
					if other == s.actor || role.Party != r.Party {
						continue
					}
					q := &other.shields
					q.mu.Lock()
					if v := other.view.Load(); v != nil && !v.dead && distance3(position(s.selected), v.point) <= 1000 {
						q.enqueue(at, shieldDelivery{herbEffect: b, from: id})
					}
					q.mu.Unlock()
				}
			}
		}
		if f != nil {
			f.mu.Unlock()
		}
		if w.id == 1325 {
			s.shareFortune(at, w.buff(at))
		}
		if shot > 1 {
			if err := s.reload(2); err != nil {
				return err
			}
		}
		s.publishPeer()
		return s.send(packet{0x76}.ints(id, w.id, 1, 1, target), s.effects(at), s.info())
	}}}
	p := position(s.selected)
	return s.send(packet{0x48}.ints(id, target, w.id, 1, hit, reuse, p.x, p.y, p.z, 0, p.x, p.y, p.z), s.mana())
}

func loadFieldSkills(root string) (map[int32]*attackSkill, error) {
	out := map[int32]*attackSkill{}
	for _, name := range []string{"00300-00399", "01300-01399"} {
		var doc struct {
			Skills []struct {
				ID       int32  `xml:"id,attr"`
				Item     string `xml:"itemConsumeId"`
				Count    string `xml:"itemConsumeCount"`
				Hit      string `xml:"hitTime"`
				Reuse    string `xml:"reuseDelay"`
				Cost     string `xml:"mpConsume"`
				Initial  string `xml:"mpInitialConsume"`
				Group    string `xml:"abnormalType"`
				Duration string `xml:"abnormalTime"`
				Rank     string `xml:"abnormalLevel"`
			} `xml:"skill"`
		}
		if err := readDataXML(filepath.Join(root, "data/stats/skills", name+".xml"), &doc); err != nil {
			return nil, err
		}
		for _, v := range doc.Skills {
			id := v.ID
			if (id < 325 || id > 327) && (id < 1325 || id > 1327) {
				continue
			}
			w := &attackSkill{id: id, rank: 1}
			var duration, priority int32
			fields := map[*int32]string{&w.consumeID: v.Item, &w.consumeCount: v.Count, &w.hit: v.Hit, &w.reuse: v.Reuse}
			if id != 326 {
				fields[&w.cost] = v.Cost
			}
			if id == 326 || id >= 1325 {
				fields[&w.initial] = v.Initial
			}
			if id >= 327 {
				fields[&duration] = v.Duration
				fields[&priority] = v.Rank
			}
			for dst, raw := range fields {
				value, err := strconv.ParseInt(raw, 10, 32)
				*dst = int32(value)
				if err != nil || value <= 0 || value > 3600000 {
					return nil, fmt.Errorf("invalid skill %d parameter %q", id, raw)
				}
			}
			if id == 325 {
				w.power = 15005
				w.reach = 40
				w.escape = 400
				w.cool = 720
			}
			if id == 326 && w.consumeID != 2131 || id == 1325 && w.consumeID != 5806 || id != 326 && id != 1325 && w.consumeID != 3031 {
				return nil, fmt.Errorf("wrong field reagent %d", id)
			}
			if duration > 0 {
				w.modifier = &attackModifier{group: v.Group, priority: priority, duration: time.Duration(duration) * time.Second, factor: 1}
			}
			if out[id] != nil {
				return nil, fmt.Errorf("duplicate skill %d", id)
			}
			out[id] = w
		}
	}
	if len(out) != 6 {
		return nil, fmt.Errorf("incomplete field skills")
	}
	return out, nil
}

// CancelRate supplies the CT0 buff dispel rate before the individual buff
// level and duration checks. Only the field controller can request it.
func (f *NobleField) CancelRate(target int32, base, proficiency float64) (float64, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.active {
		return 0, false
	}
	for a := range f.roles {
		if a.id == target {
			if v := a.view.Load(); v != nil && !v.dead {
				divisor := 1 - (float64(v.cancelVulnerability)+proficiency)/100
				if divisor > 0 {
					return base / divisor, true
				}
			}
		}
	}
	return 0, false
}
