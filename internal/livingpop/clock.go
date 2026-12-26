// Copyright (c) 2013 L2jMobius
// SPDX-License-Identifier: GPL-3.0-or-later
// Ported from Living Worlds 485ebb43 LivingClock.
package livingpop

import (
	"sync"
	"time"
)

// Clock keeps Java millisecond units. In accelerated mode the resolver
// advances simulation time explicitly; wall time does not multiply.
type Clock struct {
	mu          sync.Mutex
	wall        func() int64
	speed       int
	offset, sim int64
}

func NewClock() *Clock { return &Clock{speed: 1, wall: func() int64 { return time.Now().UnixMilli() }} }
func (c *Clock) current() int64 {
	if c.speed > 1 {
		return c.sim
	}
	return c.wall() + c.offset
}
func (c *Clock) Now() int64 { c.mu.Lock(); defer c.mu.Unlock(); return c.current() }
func (c *Clock) Speed() int { c.mu.Lock(); defer c.mu.Unlock(); return c.speed }
func (c *Clock) SetSpeed(speed int) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	wanted := max(1, min(100, speed))
	if wanted != c.speed {
		at := c.current()
		if wanted > 1 {
			c.sim = at
		} else {
			c.offset = at - c.wall()
		}
		c.speed = wanted
	}
	return c.speed
}
func (c *Clock) Step(ms int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.speed > 1 {
		c.sim += max(0, ms)
	}
}
func (c *Clock) Offset() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.current() - c.wall()
}
func (c *Clock) Restore(offset int64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	at := max(c.current(), c.wall()+offset)
	if c.speed > 1 {
		c.sim = at
	} else {
		c.offset = at - c.wall()
	}
}
