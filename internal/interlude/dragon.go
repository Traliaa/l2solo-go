package interlude

import (
	"context"
	"database/sql"
	"time"
)

// Damage belongs to a control item, never to the next pet summoned by the same owner.
type dragonHit struct {
	control, level             int32
	initial, cap, damage, gain int64
}

func (h dragonHit) awardDragon(ctx context.Context, tx *sql.Tx, owner int32) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO interlude_dragons(control_id,xp)
 SELECT object_id, LEAST($3::bigint+$4::bigint,$5::bigint) FROM interlude_items
 WHERE character_id=$1 AND object_id=$2 AND (item_id BETWEEN 3500 AND 3502 OR item_id BETWEEN 4422 AND 4424)
 ON CONFLICT(control_id) DO UPDATE SET xp=LEAST(interlude_dragons.xp+$4::bigint,$5::bigint)`, owner, h.control, h.initial, h.gain, h.cap)
	return err
}

func (s *play) refreshDragon() error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var xp int64
	err := s.game.db.QueryRowContext(ctx, `SELECT COALESCE(d.xp,0) FROM interlude_items i LEFT JOIN interlude_dragons d ON d.control_id=i.object_id WHERE i.character_id=$1 AND i.object_id=$2`, s.actor.id, s.petControl).Scan(&xp)
	if err != nil {
		return err
	}
	t := s.pet.template
	s.pet.xp = max(xp, int64(t.stats["exp"]))
	level := t.npc.Level
	for level < 80 && s.pet.xp >= int64(t.levels[level]["next"]) {
		level++
	}
	s.pet.level = level
	return nil
}

func (s *play) dragonAttack(now time.Time) error {
	if !s.ownsCharacter() || s.sinEater() || s.pet.level == 0 || s.sitting || s.fishingSession != nil {
		return s.send(packet{37})
	}
	n := s.visible[s.target]
	if n == nil || !n.monster() || n.raid != nil || n.id != s.target || n.data.Reward.XP <= 0 && !fairyTree(n.data.ID) && n.data.ID != 27189 {
		return s.send(packet{37})
	}
	s.dragonTarget = n
	return s.dragonTick(now)
}
func (s *play) dragonTick(now time.Time) error {
	if s.pet.level == 0 {
		return nil
	}
	if !s.ownsCharacter() || !s.hasPetControl() {
		s.dragonTarget = nil
		return nil
	}
	if s.actor.petChanged.Swap(false) {
		if err := s.refreshDragon(); err != nil {
			return err
		}
		if err := s.send(s.petInfo()); err != nil {
			return err
		}
	}
	n := s.dragonTarget
	if n == nil || now.Before(s.dragonReady) {
		return nil
	}
	a, b := s.pet.pos, n.location()
	if s.sitting || s.fishingSession != nil || s.visible[n.id] != n || s.target != n.id || distance3(position(s.selected), b) > 250 || distance3(a, b) > 130+n.data.Radius.Value || !s.game.geo.canSeeTarget(a, b) || n.health(now, 0) <= 0 {
		s.dragonTarget = nil
		return s.send(packet{37})
	}
	t := s.pet.template
	stats := t.levels[s.pet.level]
	period := 500000 / max(1, t.npc.Stats.Attack.Speed)
	s.dragonReady = now.Add(time.Duration(period) * time.Millisecond)
	chance := hitRate(accuracy(t.npc.Stats.Dex, s.pet.level, t.npc.Stats.Attack.Hit), accuracy(n.data.Stats.Dex, n.data.Level, 0), 100)
	damage, flag := int32(0), byte(0x80)
	if s.pathRoll(1000) < chance {
		damage = autoPhysicalDamage(76 * float64(stats["org_pattack"]) / n.data.Stats.Defence.Physical)
		flag = 0
	}
	msg := packet{5}.ints(s.pet.id, n.id, damage).bytes(flag).ints(a.x, a.y, a.z).short(0).ints(b.x, b.y, b.z)
	if err := s.send(msg); err != nil {
		return err
	}
	s.observeAttack(n, a, b, msg)
	if damage == 0 {
		return nil
	}
	var applied int32
	hit := dragonHit{control: s.petControl, level: s.pet.level, initial: int64(t.stats["exp"]), cap: int64(t.levels[80]["next"]) - 1}
	if err := s.landWithDragon(n, now, damage, false, &applied, hit); err != nil {
		return err
	}
	if applied > 0 && fairyTree(n.data.ID) && adventureCondition(s.journal[421]) == 2 && s.pathRoll(100) == 0 {
		return s.runAdventure(n, pathHit)
	}
	return nil
}
