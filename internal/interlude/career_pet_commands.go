package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"path/filepath"
	"time"

	db "l2solo/internal/interlude/profession/professiondb"
)

type petCommand struct {
	attackSkill
	self, magic            bool
	life                   time.Duration
	pDef, mDef, speed, run float64
}
type petCast struct {
	skill  petCommand
	target *npc
	at     time.Time
}

func (p *gamePack) loadPetCommands(root string, pets []*petTemplate) error {
	var list struct {
		Skills []skillDefinition `xml:"skill"`
	}
	if err := readDataXML(filepath.Join(root, "data", "stats", "skills", "04700-04799.xml"), &list); err != nil {
		return err
	}
	names := map[string]uint32{"PhysicalSpecial": 1003, "Buff": 1004, "DDMagic": 1005, "Heal": 1006}
	for _, w := range pets {
		w.commands = make(map[uint32]petCommand)
		for _, ref := range w.npc.PetSkills {
			action := names[ref.Name]
			if action == 0 {
				continue
			}
			if ref.Level != 1 || ref.ID != [4]int32{4710, 4711, 4712, 4713}[action-1003] {
				return fmt.Errorf("invalid pet command %d", action)
			}
			for _, d := range list.Skills {
				if d.ID != ref.ID {
					continue
				}
				d.DisplayLevel = ref.Level
				c := petCommand{self: d.TargetKind == "SELF", magic: d.MagicKind == "1"}
				c.id, c.rank = d.ID, ref.Level
				if len(d.Effects) == 0 {
					return fmt.Errorf("missing pet effect %d", c.id)
				}
				if c.id == 4713 {
					d.RawPower = d.Effects[0].Power
				}
				var seconds int32
				for dst, raw := range map[*int32]string{&c.cost: d.RawCost, &c.hit: d.RawHit, &c.cool: d.RawCool, &c.reuse: d.RawDelay, &c.power: d.RawPower, &c.reach: d.RawRange, &c.escape: d.RawEffectRange, &seconds: d.Lifetime, &c.magicLevel: d.RawMagic, &c.activation: d.Activation, &c.levelBonus: d.LevelBonus} {
					if raw == "" || dst == &c.activation && c.id != 4710 {
						continue
					}
					v, err := d.scalar(raw)
					if err != nil {
						return err
					}
					*dst = int32(v)
				}
				c.life = time.Duration(seconds) * time.Second
				for _, mul := range d.Effects[0].Mul {
					dst := map[string]*float64{"pDef": &c.pDef, "mDef": &c.mDef, "pAtkSpd": &c.speed, "runSpd": &c.run}[mul.Stat]
					if dst == nil {
						return fmt.Errorf("unexpected pet modifier %s", mul.Stat)
					}
					v, err := d.scalar(mul.Raw)
					if err != nil {
						return err
					}
					*dst = v
				}
				if c.cost <= 0 || c.hit <= 0 || c.self != (action == 1004 || action == 1006) || c.magic != (action >= 1005) || !c.self && (c.reach <= 0 || c.escape <= 0 || c.power <= 0) || c.id == 4711 && (c.speed*c.run*c.pDef*c.mDef == 0 || c.life <= 0) {
					return fmt.Errorf("incomplete pet skill %d", c.id)
				}
				w.commands[action] = c
			}
			if _, ok := w.commands[action]; !ok {
				return fmt.Errorf("missing pet skill %d", ref.ID)
			}
		}
	}
	return nil
}

func (s *play) loadPetTimers(ctx context.Context) error {
	rows, err := db.New(s.game.db).PetSkills(ctx, db.PetSkillsParams{ControlID: s.petControl, Column2: time.Now().UnixMilli()})
	if err != nil {
		return err
	}
	p := &s.career.pet
	p.ready = make(map[int32]time.Time)
	p.effects = make(map[int32]time.Time)
	now := time.Now()
	p.ailments = make(map[string]herbEffect)
	for _, r := range rows {
		until := time.UnixMilli(r.UntilMs)
		if !now.Before(until) {
			continue
		}
		if petHealOverTime(r.SkillID) {
			h := s.game.effectCatalog()[[2]int32{r.SkillID, r.SkillRank}]
			if h.id == r.SkillID && h.period > 0 && until.Sub(now) <= h.duration && until.After(p.ailments[h.group].until) {
				h.next = now.Add(h.period)
				h.until = until
				p.ailments[h.group] = h
			}
			continue
		}
		if farmDebuff(r.SkillID) {
			if h, ok := s.game.effectCatalog()[[2]int32{r.SkillID, r.SkillRank}]; ok {
				h.until = until
				p.ailments[h.group] = h
			}
			continue
		}
		if w := s.game.dots[[2]int32{r.SkillID, r.SkillRank}]; w != nil && w.area > 0 && w.curse != nil {
			h := w.dotEffect(now)
			h.until = until
			p.ailments[h.group] = h
			continue
		}
		p.effects[r.SkillID] = until
	}
	return nil
}

// Summon.storeEffect saves remaining time on dismissal and logout.
// Reuse belongs to the current summon, not to the stored effects.
func (s *play) pausePetEffects() {
	if s.pet.id == 0 || s.petDead() || (len(s.career.pet.effects) == 0 && len(s.career.pet.ailments) == 0) || s.game.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(s.ctx), 3*time.Second)
	defer cancel()
	if err := db.New(s.game.db).PausePetSkills(ctx, db.PausePetSkillsParams{ControlID: s.petControl, PausedMs: time.Now().UnixMilli()}); err != nil {
		slog.Error("pause pet effects", "control", s.petControl, "error", err)
	}
}

func (s *play) petTimer(id int32, until time.Time, cost, heal int32) error {
	p := &s.career.pet
	err := s.changePetTx(func(ctx context.Context, tx *sql.Tx, r *petRow) error {
		if r.Hp <= 0 || r.Mp < cost {
			return errRefused
		}
		r.Mp -= cost
		r.Hp = min(p.maxHP, r.Hp+heal)
		if until.IsZero() {
			return nil
		}
		return db.New(tx).StorePetSkill(ctx, db.StorePetSkillParams{ControlID: r.ControlID, SkillID: id, UntilMs: until.UnixMilli()})
	})
	if err == nil && !until.IsZero() {
		p.effects[id] = until
	}
	return err
}
func (s *play) petRooted(now time.Time) bool {
	if s.career == nil {
		return false
	}
	p := &s.career.pet
	return now.Before(p.ailments["STUN"].until) || now.Before(p.ailments["ROOT_MAGICALLY"].until) || now.Before(p.effects[4515]) || now.Before(p.effects[4711]) || p.cast != nil && !p.cast.at.IsZero()
}
func (s *play) orderPetSkill(action uint32, now time.Time) error {
	p := &s.career.pet
	c, ok := s.pet.template.commands[action]
	if now.Before(p.ailments["STUN"].until) || !ok || s.health <= 0 || s.petDead() || !s.ownsCharacter() || !s.hasPetControl() || p.cast != nil || !s.career.attack.hit.IsZero() || now.Before(p.ready[c.id]) || now.Before(p.effects[4515]) || now.Before(p.effects[4215]) {
		return s.send(packet{37})
	}
	level, _ := p.xp.stats(s.pet.template)
	if level-s.base().level > 20 {
		return s.send(packet{0x64}.ints(1918, 0), packet{37})
	}
	if p.fed <= 0 {
		return s.send(packet{0x64}.ints(1864, 0))
	}
	if p.mp < c.cost {
		return s.send(packet{37})
	}
	cast := &petCast{skill: c}
	if !c.self {
		cast.target = s.visible[s.target]
		if !s.duelAllowed(cast.target, s.pet.id) {
			return s.send(packet{37})
		}
	}
	p.cast = cast
	s.career.attack.pickup = nil
	s.career.attack.step = time.Time{}
	return s.tickPetCast(now)
}
func (s *play) tickPetCast(now time.Time) error {
	p := &s.career.pet
	cast := p.cast
	c, n := cast.skill, cast.target
	cancel := func() error { p.cast = nil; return s.send(packet{0x49}.ints(s.pet.id)) }
	if s.health <= 0 || s.petDead() || !s.hasPetControl() || p.mp < c.cost || p.fed <= 0 {
		return cancel()
	}
	from := s.pet.pos
	to, id := from, s.pet.id
	if n != nil {
		if !s.duelAllowed(n, s.pet.id) || n.health(now, 0) <= 0 {
			return cancel()
		}
		to, id = n.location(), n.id
		if cast.at.IsZero() {
			reach := float64(c.reach) + s.pet.template.npc.Radius.Value + n.data.Radius.Value
			if distance2(from, to) >= reach {
				if s.petRooted(now) {
					return cancel()
				}
				level, _ := p.xp.stats(s.pet.template)
				return s.chasePetTarget(now, to, reach, level)
			}
		} else if distance3(from, to) > float64(c.escape)+s.pet.template.npc.Radius.Value {
			return cancel()
		}
		if !s.game.geo.canSeeTarget(from, to) {
			return cancel()
		}
	}
	v := s.petStats(now)
	if cast.at.IsZero() {
		speed, scale, floor := v.speed, int32(300), int32(500)
		if c.magic {
			speed, scale, floor = v.casting, 333, 550
		}
		speed = max(1, speed)
		hit := max(floor, (c.hit+c.cool)*scale/speed)
		reuse := int32(float32(c.reuse) * (333 / float32(speed)))
		p.ready[c.id] = now.Add(time.Duration(reuse) * time.Millisecond)
		cast.at = now.Add(time.Duration(hit) * time.Millisecond)
		return s.send(packet{0x48}.ints(s.pet.id, id, c.id, c.rank, hit, reuse, from.x, from.y, from.z, 0, to.x, to.y, to.z))
	}
	if now.Before(cast.at) {
		return nil
	}
	p.cast = nil
	var heal int32
	until := p.effects[c.id]
	if c.id == 4711 {
		until = now.Add(c.life)
	}
	if c.id == 4713 {
		// Heal.onStart includes all summons in the shot bonus branch, even uncharged.
		heal = c.power + c.cost + int32(math.Sqrt(2*v.magic))
	}
	if err := s.petTimer(c.id, until, c.cost, heal); err != nil {
		return err
	}
	if err := s.send(packet{0x76}.ints(s.pet.id, c.id, c.rank, 1, id), s.currentPetInfo()); err != nil || n == nil {
		return err
	}
	if s.petRaidPenalty(n) {
		return s.cursePet(now, c.magic)
	}
	return s.petSkillHit(n, c, v, now)
}
func (s *play) petRaidPenalty(n *npc) bool {
	if n.raid == nil {
		return false
	}
	level, _ := s.career.pet.xp.stats(s.pet.template)
	return level > n.data.Level+8
}
func (s *play) cursePet(now time.Time, magic bool) error {
	id, life := int32(4515), 120*time.Second
	if magic {
		id, life = 4215, time.Hour
	}
	s.career.attack = duelAttack{}
	if err := s.petTimer(id, now.Add(life), 0, 0); err != nil {
		return err
	}
	return s.send(packet{0x48}.ints(s.pet.id, s.pet.id, id, 1, 0, 0, s.pet.pos.x, s.pet.pos.y, s.pet.pos.z, 0, s.pet.pos.x, s.pet.pos.y, s.pet.pos.z))
}
func (s *play) petSkillHit(n *npc, c petCommand, v petStats, now time.Time) error {
	d := n.data
	lm := float64(d.Level+89) / 100
	roll := func(limit int32) int32 { return int32(s.pathRoll(int(limit))) }
	var damage int32
	if c.magic {
		def := math.Trunc(d.Stats.Defence.Magic) * factor(&s.game.mods.men, d.Stats.Men) * lm
		if def <= 0 {
			return errors.New("invalid magic defence")
		}
		power := 91 * math.Sqrt(v.magic) * float64(c.power) / def
		fail := int(math.Round(math.Pow(1.3, float64(d.Level-c.magicLevel))))
		// Formulas.calcMagicDam reduces failed hits only for player casters.
		critical := s.pathRoll(1000) < 10
		if s.pathRoll(100) < 100-fail && critical {
			power *= 3
		}
		damage = int32(power * rollFactor(v.spread, roll))
	} else {
		_, pos := s.game.bonus.condition(s.pet.pos, n, gameMinutes(s.game.reference, now) < 360)
		damage = physicalSkillDamage(v.attack, float64(c.power), pos, math.Trunc(d.Stats.Defence.Physical)*lm, rollFactor(v.spread, roll)*rollFactor(v.spread, roll), false)
	}
	if err := s.landFrom(n, now, damage, false, nil, s.pet.id); err != nil {
		return err
	}
	if c.id == 4710 && n.raid == nil {
		chance := float64((c.magicLevel-d.Level+3)*c.levelBonus+c.activation+30-d.Stats.Con) * 1.01
		if float64(roll(100)) < max(0, min(25, chance)) {
			n.mu.Lock()
			if n.hp > 0 && !n.resolving {
				n.setCurse(now, &npcCurse{group: "STUN", priority: 1, life: c.life, con: true}, s.pet.pos, s.game.geo)
			}
			n.mu.Unlock()
		}
	}
	return nil
}
