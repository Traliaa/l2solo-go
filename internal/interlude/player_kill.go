package interlude

import (
	"context"
	"math"
	"math/rand/v2"
	"time"
)

// Player.onKillUpdatePvPKarma, CT0 0.1.27. These are server facts at
// death, never fields decoded from a client packet. Only player victims.
type pkContext struct {
	cursedWeapon, olympiad, bothDueling, bothSieging, eitherPvPZone bool
	mutualWar, eitherAcademy, victimFlagged                         bool
	attackerKarma, victimKarma                                      int32
	targetPvPZone                                                   bool
	factionsEnabled, bothGood, bothEvil                             bool
}

func (c pkContext) counts() bool {
	if c.cursedWeapon || c.olympiad || c.bothDueling || c.bothSieging || c.eitherPvPZone ||
		c.victimFlagged || c.victimKarma > 0 || (c.mutualWar && !c.eitherAcademy) {
		return false
	}
	return !c.factionsEnabled || c.bothGood || c.bothEvil
}

// settlePlayerHit runs only on the victim's session loop, after combat has
// validated the attack and resolved final HP damage. The actor and life
// generation belong to the original target, including for delayed hits.
func (s *play) settlePlayerHit(attacker, victim *participant, generation uint64, damage float64, facts pkContext) error {
	if victim == nil || victim != s.actor || !s.inside || s.health <= 0 || attacker == nil || attacker.id == victim.id ||
		damage <= 0 || math.IsNaN(damage) || math.IsInf(damage, 0) {
		return nil
	}
	s.game.mu.Lock()
	_, connected := s.game.chat[attacker]
	s.game.mu.Unlock()
	if !connected {
		return nil
	}
	view := victim.view.Load()
	if view == nil || view.dead || view.generation != generation {
		return nil
	}
	now := s.commandTime()
	if source := attacker.view.Load(); source != nil && facts.guideBlocks(source.level, view.level, source.guideProtectionEnd > now.UnixNano(), now.Before(s.boosts[guideBlessingID].until)) {
		return nil
	}
	if s.invincible(now) {
		return nil
	}
	if damage >= s.health && facts.counts() {
		ctx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
		defer cancel()
		var id int32
		err := s.game.db.QueryRowContext(ctx, `UPDATE interlude_characters SET pk_kills=pk_kills+1
    WHERE object_id=$1 AND owner_name=$2 RETURNING object_id`, attacker.id, attacker.owner).Scan(&id)
		if err != nil {
			return err
		}
		// A concurrent penance transaction may already have reduced the count.
		// Read the latest value on the attacker's loop instead of pushing a stale one.
		attacker.pkChanged.Store(true)
	}
	if damage >= 1 {
		s.triggerMirage(attacker, now, rand.IntN)
	}
	before := s.health
	out := s.takeDamageAt(damage, now)
	if s.health < before && s.worldBot {
		s.bartzFieldHit(attacker, facts, now)
	}
	if damage > 0 {
		out = append(out, s.farmRetaliate(attacker, now)...)
		out = append(out, s.farmRescue(now)...)
	}
	s.publishPeer()
	return s.send(out...)
}

func (s *play) refreshPK() error {
	ctx, cancel := context.WithTimeout(s.ctx, 4*time.Second)
	defer cancel()
	var pk int32
	if err := s.game.db.QueryRowContext(ctx, "SELECT pk_kills FROM interlude_characters WHERE object_id=$1 AND owner_name=$2", s.actor.id, s.user).Scan(&pk); err != nil {
		return err
	}
	s.selected.PkKills = pk
	return s.send(s.info())
}
