package interlude

import (
	"context"
	"l2solo/internal/storage"
	"time"
)

func siegeGuard(b map[int32]herbEffect) bool { return b[1326].id != 0 || b[1327].id != 0 }
func (s *play) recoverHP(limit, amount float64) float64 {
	if siegeGuard(s.boosts) {
		limit *= .7
	}
	return max(s.health, min(limit, s.health+amount))
}

func (s *play) penaltyStatus() packet {
	return packet{0xf3}.ints(s.energy.level, 0, 0, 0, 0, 0, s.raidPenalty)
}
func penaltyRow(rank int32) savedSkill {
	return savedSkill{skillStamp: skillStamp{ID: 5076, Rank: rank}}
}

// CT0 Player.calculateDeathPenaltyBuffLevel, raid kills only. Player checks the
// remaining effects after Playable.doDie. The penalty is independent of XP.
func (s *play) damageFrom(n *npc, damage float64, now time.Time, roll func(int32) int32) []packet {
	if s.invincible(now) {
		return nil
	}
	damage, pet := s.transferPain(damage)
	if s.health > 0 && damage >= s.health && n.raid != nil && s.raidPenalty < 15 && s.seat == nil && (!now.Before(s.boosts[1325].until) || !now.Before(s.boosts[1323].until)) && len(s.game.nobleSkills) > 0 {
		f, _ := s.fieldRole()
		if !s.inSiege(f) && s.base().level > 9 && roll(100) < 20 && !s.gmAllowed() {
			s.raidPenalty++
		}
	}
	// PlayerStatus reports the amount after transfer, before the HP cap.
	if n.data != nil && int32(damage) > 0 {
		pet = append(pet, packet{0x64}.ints(36, 2, 0).text(n.data.Name).ints(1, int32(damage)))
	}
	out := append(pet, s.monsterDamage(damage, now, roll)...)
	if s.health == 0 && s.raidPenalty > 0 {
		out = append(out, s.penaltyStatus())
	}
	return out
}
func (s *play) applyRaidPenalty(t *template) {
	i := s.raidPenalty
	if i <= 0 || i > 15 {
		return
	}
	attack := [...]float64{1, .9, .81, .73, .66, .6, .55, .51, .47, .44, .41, .38, .35, .32, .28, .25}[i]
	defence := [...]float64{1, .91, .83, .77, .72, .68, .65, .62, .59, .56, .53, .5, .47, .44, .42, .4}[i]
	accuracy := [...]int32{0, 5, 9, 13, 17, 21, 25, 29, 33, 37, 40, 42, 44, 46, 48, 50}[i]
	t.attack *= attack
	t.magic *= attack
	t.defence *= defence
	t.pAtk = int32(float64(t.pAtk) * attack)
	t.mAtk = int32(float64(t.mAtk) * attack)
	t.pSpeed = int32(float64(t.pSpeed) * attack)
	t.mSpeed = int32(float64(t.mSpeed) * attack)
	t.pDef = int32(float64(t.pDef) * defence)
	t.mDef = int32(float64(t.mDef) * defence)
	t.accuracy -= accuracy
	t.evasion -= accuracy
	t.run = s.penaltyRun(t.run)
}
func (s *play) penaltyRun(speed int32) int32 {
	return speed * [...]int32{100, 95, 90, 87, 83, 80, 77, 74, 71, 68, 66, 64, 63, 62, 61, 60}[s.raidPenalty] / 100
}

// Recovery (2286). This branch has only non-chaotic player characters.
func (s *play) recoverPenalty(v *held, now time.Time) error {
	limits := [...]int32{1, 20, 40, 52, 61, 76, 86}
	i := v.ItemID - 8594
	level := s.base().level
	if !s.ownsCharacter() || s.raidPenalty == 0 || i < 0 || i >= 6 || level < limits[i] || level >= limits[i+1] || now.Before(s.recoveryReady) || s.managing || s.stall != nil || s.seat != nil && s.seat.olympiad {
		return s.send(packet{37})
	}
	if err := s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.spend(ctx, q, v, 1) }); err != nil {
		return s.exchangeResult(err)
	}
	s.raidPenalty--
	s.recoveryReady = now.Add(10 * time.Second)
	s.publishPeer()
	return s.send(s.penaltyStatus(), s.bag().list(0), s.info())
}
