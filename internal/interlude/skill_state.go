// CT0 Player.storeEffect/restoreEffects, Creature and SkillCoolTime. See NOTICE.
package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"l2solo/internal/storage"
)

type skillStamp struct {
	ID, Rank, ReuseMS int32
	EndMS             int64
}

// A zero duration means reuse only. Offline time advances EndMS, never Seconds.
type savedSkill struct {
	skillStamp
	Seconds int32
	// Offline time pauses bot potions between ticks. Old rows only have
	// whole seconds and retain the original full-period restart.
	PotionLeft time.Duration  `json:",omitempty"`
	PotionNext time.Duration  `json:",omitempty"`
	Servitor   *savedServitor `json:",omitempty"`
}

func (s *play) liveStamps(now time.Time) []skillStamp {
	var stamps []skillStamp
	for _, v := range s.timestamps {
		if v.EndMS > now.UnixMilli() {
			stamps = append(stamps, v)
		}
	}
	sort.Slice(stamps, func(i, j int) bool { return stamps[i].ID < stamps[j].ID })
	return stamps
}

func (s *play) coolTimes(now time.Time) packet {
	stamps := s.liveStamps(now)
	p := packet{0xc1}.ints(int32(len(stamps)))
	for _, v := range stamps {
		p = p.ints(v.ID, v.Rank, v.ReuseMS/1000, max(1, int32((v.EndMS-now.UnixMilli())/1000)))
	}
	return p
}

// BuffInfo.getTime subtracts only whole seconds of elapsed play time.
func pausedSeconds(end, now time.Time) int32 {
	if !end.After(now) {
		return 0
	}
	return int32((end.Sub(now) + time.Second - 1) / time.Second)
}

func (s *play) snapshotSkills(now time.Time) ([]savedSkill, savedSkill) {
	byID := map[int32]savedSkill{}
	for _, v := range s.liveStamps(now) {
		byID[v.ID] = savedSkill{skillStamp: v}
	}
	if s.raidPenalty > 0 {
		byID[5076] = penaltyRow(s.raidPenalty)
	}
	var fishing savedSkill
	if s.health > 0 || s.preservedOnDeath {
		for _, h := range s.boosts {
			sec := pausedSeconds(h.until, now)
			if sec == 0 {
				continue
			}
			v := byID[h.id]
			v.ID, v.Rank, v.Seconds = h.id, h.level, sec
			if h.id == 2274 {
				fishing = v
				continue
			}
			byID[h.id] = v
		}
		if sec := pausedSeconds(s.potion.until, now); sec > 0 && !s.potion.next.IsZero() {
			v := byID[2031]
			v.ID, v.Rank, v.Seconds = 2031, 1, sec
			if s.worldBot {
				v.PotionLeft = s.potion.until.Sub(now)
				v.PotionNext = max(time.Nanosecond, s.potion.next.Sub(now))
			}
			byID[2031] = v
		}
	}
	rows := make([]savedSkill, 0, len(byID))
	for _, v := range byID {
		rows = append(rows, v)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return s.appendServitors(rows, now), fishing
}

// CT0 Player.restore restores resources after equipment, training and effects.
// Go uses zero HP for a corpse. Do not run kill rewards or apply a second death.
func (s *play) restoreVitals() {
	t := s.base()
	c := s.selected
	if v := c.CurrentMp; v.Valid {
		s.setMana(min(v.Float64, t.mp))
	}
	s.fieldCP = t.cp
	if v := c.CurrentCp; v.Valid {
		s.fieldCP = min(v.Float64, t.cp)
	}
	if v := c.CurrentHp; v.Valid {
		s.health = min(v.Float64, t.hp)
		if v.Float64 < 0.5 {
			s.health = 0
			if s.actor != nil {
				s.actor.here.Store(nil)
			}
		}
	}
	s.vitalsReady = true
}

// A lethal hit commits XP after updateLife. If a bot leaves in that same
// tick, entry will already see the new level and skip the LevelUp refill.
// Evaluate the usual caps at the committed XP without advancing the session.
func (s *play) snapshotHealthMana() (float64, float64) {
	hp, mana := max(0, s.health), max(0, float64(s.mp)+s.mpPart)
	if !s.worldBot || !s.vitalsReady || hp == 0 || s.visualLevel <= 0 {
		return hp, mana
	}
	xp := s.selected.Xp
	if award := s.actor.progress.Load(); award != nil && award.Xp > xp {
		xp = award.Xp
	}
	base := s.baseAtXP(xp)
	if base.level <= s.visualLevel {
		return hp, mana
	}
	caps, _, _ := s.attributesFrom(base)
	return s.recoverHP(caps.hp, caps.hp), caps.mp
}

func (s *play) saveSkillState(parent context.Context, now time.Time) (saveErr error) {
	if s.worldBot {
		defer func() {
			if saveErr != nil {
				s.game.botSaveFailed.Store(true)
			}
		}()
	}
	if s.selected == nil || s.actor == nil {
		return nil
	}
	if len(s.shadowDue) != 0 {
		if err := s.pauseShadow(parent, now); err != nil {
			return err
		}
	}
	rows, f := s.snapshotSkills(now)
	hp, mana := s.snapshotHealthMana()
	// Match CP belongs to the practice session, never to the field snapshot.
	cp := max(0, s.fieldCP)
	changed := func(v sql.NullFloat64, current float64) bool { return !v.Valid || v.Float64 != current }
	saveVitals := s.vitalsReady && (changed(s.selected.CurrentMp, mana) || changed(s.selected.CurrentHp, hp) || changed(s.selected.CurrentCp, cp))
	if len(rows) == 0 && f.Seconds == 0 && !saveVitals {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	if saveVitals {
		n, err := q.SaveCharacterVitals(ctx, storage.SaveCharacterVitalsParams{OwnerName: s.user, ObjectID: s.selected.ObjectID, Mana: mana, Health: hp, Cp: cp})
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("vitals owner no longer matches")
		}
	}
	if len(rows) > 0 {
		raw, err := json.Marshal(rows)
		if err != nil {
			return err
		}
		n, err := q.SaveSkillState(ctx, storage.SaveSkillStateParams{OwnerName: s.user, CharacterID: s.selected.ObjectID, Skills: raw})
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("skill state owner no longer matches")
		}
	}
	if f.Seconds > 0 {
		n, err := q.SaveFishingPotion(ctx, storage.SaveFishingPotionParams{OwnerName: s.user, CharacterID: s.selected.ObjectID, SkillLevel: f.Rank, RemainingSeconds: f.Seconds})
		if err != nil {
			return err
		}
		if n != 1 {
			return errors.New("fishing potion owner no longer matches")
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if saveVitals {
		s.selected.CurrentHp = sql.NullFloat64{Float64: hp, Valid: true}
		s.selected.CurrentCp = sql.NullFloat64{Float64: cp, Valid: true}
		s.selected.CurrentMp = sql.NullFloat64{Float64: mana, Valid: true}
	}
	return nil
}

// A recipient need not know the caster's skill. Rebuild modifiers from
// definitions, never from serialized stat values or by casting again.
func (g *Game) effectCatalog() map[[2]int32]herbEffect {
	g.indexEffects.Do(func() {
		index := make(map[[2]int32]herbEffect)
		if g.careers != nil {
			for _, d := range g.careers.summons {
				if d != nil && d.farm != nil {
					for _, w := range d.farm.attacks {
						index[[2]int32{w.id, w.level}] = w.herbEffect
					}
					for _, w := range d.farm.buffs {
						index[[2]int32{w.id, w.level}] = w.herbEffect
					}
				}
			}
		}
		add := func(d *skillDefinition) {
			key := [2]int32{d.ID, d.DisplayLevel}
			if partyForce(d.ID) && d.Attack != nil {
				for rank := int32(1); rank <= 3; rank++ {
					b := forceBuff(d.ID, rank)
					index[[2]int32{b.id, rank}] = b
				}
			}
			if _, ok := index[key]; !ok {
				index[key] = herbEffect{}
			}
			if d.Attack != nil && d.ID == 1231 {
				index[key] = d.Attack.flareEffect(time.Time{})
			}
			if d.Attack != nil && greaterHeal(d.ID) {
				index[key] = d.Attack.greaterEffect(time.Time{})
			}
			if d.Attack != nil && d.ID == 368 {
				index[key] = vengeanceEffect(time.Time{})
			}
			if d.Attack != nil && d.ID == 369 {
				index[key] = d.Attack.evadeEffect(time.Time{})
			}
			if w := d.Attack; w != nil && fighterStrike(w.id) && w.curse != nil {
				index[key] = w.dotEffect(time.Time{})
			}
			if w := d.Attack; w != nil && w.modifier != nil {
				h := w.buff(time.Time{})
				h.duration = w.modifier.duration
				index[[2]int32{h.id, h.level}] = h
			}
		}
		for i := range g.partyRevival {
			add(&g.partyRevival[i].Def)
		}
		for i := range g.nobleSkills {
			add(&g.nobleSkills[i])
		}
		for _, t := range g.classes {
			for i := range t.skills {
				add(&t.skills[i])
			}
			for i := range t.training {
				add(&t.training[i].Def)
			}
			for i := range t.unlocks {
				add(&t.unlocks[i].skill)
			}
		}
		for _, item := range g.defs {
			for _, h := range item.herb {
				if h.duration > 0 && h.stat != "HealPercent" && h.stat != "ManaHealPercent" {
					index[[2]int32{h.id, h.level}] = h
				}
			}
		}
		for key, r := range g.fighterRanks {
			index[key] = herbEffect{}
			if r.attack.modifier != nil {
				h := r.attack.buff(time.Time{})
				h.duration = r.attack.modifier.duration
				index[key] = h
			}
			if r.attack.curse != nil {
				index[key] = r.attack.dotEffect(time.Time{})
			}
		}
		for key, w := range g.dots {
			if w.curse != nil {
				index[key] = w.dotEffect(time.Time{})
			}
		}
		if g.gludio != nil {
			for key := range g.gludio.bySkill {
				index[key] = herbEffect{}
			}
			for key, w := range g.gludio.powerIndex {
				if w.Target == "PARTY" && w.AbnormalTime > 0 {
					index[key] = w.effect(time.Time{})
				}
			}
		}
		for _, h := range g.gmEffects {
			key := [2]int32{h.id, h.level}
			if index[key].id == 0 {
				index[key] = h
			}
		}
		index[[2]int32{guideBlessingID, 1}] = guideBlessingEffect()
		g.effectIndex = index
	})
	return g.effectIndex
}

func (s *play) resumeSkills(rows []savedSkill, now time.Time) error {
	for _, v := range rows {
		if v.ID <= 0 || v.Rank <= 0 || v.Seconds < 0 || v.ReuseMS < 0 {
			return errors.New("invalid offline skill")
		}
		if v.Servitor != nil {
			if s.game.gludio != nil && s.game.gludio.bySkill[[2]int32{v.ID, v.Rank}] != nil && v.Servitor.Slot >= 0 && v.Servitor.Slot <= 3 {
				s.rememberServitor(v)
			}
			continue
		}
		if v.ID == 5076 && v.Rank <= 15 {
			s.raidPenalty = v.Rank
			continue
		}
		// Player.restoreEffects skips missing definitions, including reuse-only rows.
		h, ok := s.game.effectCatalog()[[2]int32{v.ID, v.Rank}]
		if !ok && v.ID != 2031 {
			continue
		}
		if v.ID == 2031 && (v.Rank != 1 || s.game.defs[1060].potion == nil) {
			return errors.New("incompatible healing potion")
		}
		if v.EndMS > now.UnixMilli()+10 && v.ReuseMS > 0 {
			s.startReuse(v.ID, v.Rank, time.UnixMilli(v.EndMS-int64(v.ReuseMS)), v.ReuseMS)
			if v.ID == 2031 {
				s.potion.ready = time.UnixMilli(v.EndMS)
			}
		}
		if v.Seconds == 0 {
			continue
		}
		remaining := time.Duration(v.Seconds) * time.Second
		if v.ID == 2031 {
			p := s.game.defs[1060].potion
			if v.Seconds > p.Seconds {
				return errors.New("incompatible healing potion")
			}
			ready := s.potion.ready
			s.potion = *p
			s.potion.ready = ready
			s.potion.next = now.Add(p.period())
			s.potion.until = now.Add(remaining)
			if v.PotionLeft > 0 && v.PotionLeft <= remaining && remaining-v.PotionLeft < time.Second &&
				v.PotionNext > 0 && v.PotionNext <= p.period() {
				s.potion.next = now.Add(v.PotionNext)
				s.potion.until = now.Add(v.PotionLeft)
				s.potion.Seconds = v.Seconds
			}
			continue
		}
		if h.id == 0 {
			continue
		}
		if remaining > h.duration {
			return errors.New("invalid remaining skill duration")
		}
		if s.boosts == nil {
			s.boosts = map[int32]herbEffect{}
		}
		h.until = now.Add(remaining)
		h.applied = h.until.Add(-h.duration)
		if h.period > 0 {
			h.next = now.Add(h.period)
		}
		s.boosts[h.id] = h
	}
	return nil
}

func (s *play) resumeFishing(ctx context.Context, q *storage.Queries, now time.Time) error {
	f := s.anglingData()
	if f == nil || len(f.potions) == 0 {
		return nil
	}
	row, err := q.TakeFishingPotion(ctx, storage.TakeFishingPotionParams{OwnerName: s.user, CharacterID: s.selected.ObjectID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	remaining := time.Duration(row.RemainingSeconds) * time.Second
	for _, p := range f.potions {
		if p.rank == row.SkillLevel && remaining > 0 && remaining <= p.duration {
			s.applyFishingEffect(p, now.Add(remaining))
			return nil
		}
	}
	return errors.New("saved fishing potion incompatible with current pack")
}

func (s *play) restoreSkillState(parent context.Context, now time.Time) error {
	if s.game.db == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(parent, 3*time.Second)
	defer cancel()
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	raw, err := q.TakeSkillState(ctx, storage.TakeSkillStateParams{OwnerName: s.user, CharacterID: s.selected.ObjectID})
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	// Publish only after both claims commit. Failed entry must not re-save a partial state.
	staged := &play{game: s.game, user: s.user, selected: s.selected}
	if err == nil {
		var rows []savedSkill
		if err = json.Unmarshal(raw, &rows); err != nil {
			return err
		}
		if err = staged.resumeSkills(rows, now); err != nil {
			return err
		}
	}
	if err = staged.resumeFishing(ctx, q, now); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	s.pausedServitors = staged.pausedServitors
	s.raidPenalty = staged.raidPenalty
	s.boosts, s.potion = staged.boosts, staged.potion
	s.skillReuse, s.timestamps = staged.skillReuse, staged.timestamps
	return nil
}
