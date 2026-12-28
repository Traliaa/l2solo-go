// CT0 Weapon, Creature.canUseRangeWeapon and doAttackHitByBow. See NOTICE.
package interlude

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"l2solo/internal/gamedata"
)

type bowStats struct {
	mp, chance, reduced, reuse int32
}

func (b *bowStats) load(item gamedata.Item) error {
	for _, v := range item.Sets {
		switch v.Key {
		case "mp_consume", "reuse_delay":
			value, err := strconv.ParseUint(v.Value, 10, 31)
			if err != nil {
				return fmt.Errorf("invalid %s for bow %d", v.Key, item.ID)
			}
			if v.Key == "mp_consume" {
				b.mp = int32(value)
			} else {
				b.reuse = int32(value)
			}
		case "reduced_mp_consume":
			chance, cost, _ := strings.Cut(v.Value, ",")
			pct, e1 := strconv.ParseUint(chance, 10, 7)
			reduced, e2 := strconv.ParseUint(cost, 10, 31)
			if e1 != nil || e2 != nil || pct > 100 {
				return fmt.Errorf("invalid reduced MP for bow %d", item.ID)
			}
			b.chance, b.reduced = int32(pct), int32(reduced)
		}
	}
	// The gauge encodes the period and reuse as a signed millisecond count.
	if b.cycle(1)/time.Millisecond > 1<<31-1 {
		return fmt.Errorf("invalid reuse for bow %d", item.ID)
	}
	return nil
}

func (b bowStats) cost(roll func(int32) int32) int32 {
	if b.reduced > 0 && roll(100) < b.chance {
		return b.reduced
	}
	return b.mp
}

func (b bowStats) cycle(speed int32) time.Duration {
	speed = max(1, speed)
	period := 500000 / speed
	reuse := int64(b.reuse) * 333 / int64(speed)
	return time.Duration(int64(period)+reuse) * time.Millisecond
}

// The AI wakes at the exact end of the gauge. Manual shots check game ticks.
func (s *play) prepareBow(now time.Time, bow held, speed int32, roll func(int32) int32) (bool, error) {
	arrow := s.bag().arrowFor(bow.def.grade)
	if arrow == nil {
		if err := s.stopAttack(); err != nil {
			return false, err
		}
		return false, s.send(packet{37}, packet{0x64}.ints(112, 0))
	}
	if now.Before(s.bowReady) {
		return false, s.send(packet{37})
	}
	cost := bow.def.archery.cost(roll)
	if s.mp < cost {
		if s.auto != nil {
			s.autoNext = now.Add(time.Second)
		}
		return false, s.send(packet{0x64}.ints(24, 0), packet{37})
	}
	// A stale inventory must not consume MP or start a cooldown.
	if err := s.consumeArrow(bow, arrow); err != nil {
		if !errors.Is(err, errRefused) {
			return false, err
		}
		if err := s.stopAttack(); err != nil {
			return false, err
		}
		return false, s.send(packet{37})
	}
	s.mp -= cost
	duration := bow.def.archery.cycle(speed)
	const tick = 100 * time.Millisecond
	s.bowReady = now.Truncate(tick).Add(duration.Truncate(tick))
	s.autoNext = now.Add(duration)
	ms := int32(duration / time.Millisecond)
	out := []packet{s.bag().list(0)}
	if cost > 0 {
		out = append(out, s.mana())
	}
	out = append(out, packet{0x64}.ints(41, 0), packet{0x6d}.ints(1, ms, ms))
	return true, s.send(out...)
}

// CT0 uses the 3D distance at launch. Java's integer compound assignment
// truncates again after the multiplier, without another minimum damage floor.
func rangedBowDamage(damage int32, from, to point) int32 {
	dx, dy, dz := float64(to.x)-float64(from.x), float64(to.y)-float64(from.y), float64(to.z)-float64(from.z)
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	return int32(min(math.MaxInt32, float64(damage)*(distance/4000+0.8)))
}
