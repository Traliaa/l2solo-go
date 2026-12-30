// CT0 Spawn, MinionList, AttackableAI and RaidBossSpawnManager. See NOTICE.
package interlude

import (
	"fmt"
	"math"
	"sync/atomic"
	"time"
)

type raidPrivateList struct {
	Name    string `xml:"name,attr"`
	Members []struct {
		ID    int32 `xml:"id,attr"`
		Count int   `xml:"count,attr"`
	} `xml:"npc"`
}

// Populated by the caller from raidboss_spawnlist, in seconds.
type raidSpawn struct {
	id, x, y, z, heading, delay, jitter, hp, mp int32
}

// Membership is immutable. When both locks are required the boss is always first.
type raidParty struct {
	loot          atomic.Pointer[bartzRaidLoot]
	nightStart    atomic.Int64
	dawnCheck     atomic.Int64
	down          atomic.Bool
	boss          *npc
	guards        []*npc
	minMS, spanMS int32
}

// Register an isolated encounter before building the skill index. No automatic
// import of the private raid spawn table into the starter world.
func (p *gamePack) addRaid(row raidSpawn, defs map[int32]*npcData, roll func(int32) int32) (*raidParty, error) {
	d := defs[row.id]
	if d == nil || d.Type != "RaidBoss" || row.hp <= 0 || row.mp < 0 || row.delay <= 0 || row.jitter < 0 || int64(row.delay)+int64(row.jitter) > math.MaxInt32/1000 || d.Radius.Value < 0 || d.Radius.Value > 170 || p.npcs == nil {
		return nil, fmt.Errorf("invalid raid spawn %d", row.id)
	}
	for _, v := range d.Params {
		if v.Name == "SummonPrivateRate" {
			return nil, fmt.Errorf("scripted raid %d", row.id)
		}
	}
	create := func(data *npcData, at point) *npc {
		hp := int32(float64(float32(data.Stats.HP.Value)) * p.mods.conAt(data.Stats.Con))
		return &npc{data: data, point: at, heading: row.heading, maxHP: hp, hp: hp}
	}
	b := create(d, point{row.x, row.y, row.z})
	if b.hp <= 0 || p.mods == nil {
		return nil, fmt.Errorf("invalid boss stats %d", row.id)
	}
	b.hp = min(b.maxHP, row.hp)
	b.magic = &monsterMagic{mp: min(float64(row.mp), d.maxMonsterMP(p.mods))}
	low := max(1, row.delay-row.jitter) * 1000
	r := &raidParty{boss: b, minMS: low, spanMS: (row.delay+row.jitter)*1000 - low + 1}
	counts := map[int32]int{}
	for _, list := range d.Privates {
		if list.Name != "Privates" {
			continue
		}
		for _, ref := range list.Members {
			gd := defs[ref.ID]
			if gd == nil || gd.Type != "Monster" || ref.Count < 1 || ref.Count > 10000 {
				return nil, fmt.Errorf("invalid raid guard %d", ref.ID)
			}
			for counts[ref.ID] < ref.Count {
				g := create(gd, r.offset(roll))
				if g.hp <= 0 {
					return nil, fmt.Errorf("invalid guard HP %d", gd.ID)
				}
				g.respawn = raidGuardDelay(gd.ID)
				r.guards = append(r.guards, g)
				counts[ref.ID]++
			}
		}
	}
	for i, n := range append([]*npc{b}, r.guards...) {
		n.spawnSlot = fmt.Sprintf("raid/%d/%d/%d/%d/%d", row.id, row.x, row.y, row.z, i)
		n.raid = r
		n.id = 0x20000000 + int32(p.report.NPCs)
		p.report.NPCs++
		p.report.Monsters++
		p.mobiles = append(p.mobiles, n)
		k := cellID(n.point)
		p.npcs[k] = append(p.npcs[k], n)
	}
	return r, nil
}

// NPC.ini CustomMinionsRespawnTime takes precedence over the raid default.
// Attackable.doDie does not use the Privates respawnTime attribute.
func raidGuardDelay(id int32) time.Duration {
	switch id {
	case 22450, 22424, 22425, 22426, 22427, 22428, 22429, 22430, 22432, 22433, 22434, 22435, 22436, 25596:
		return 30 * time.Second
	case 22371:
		return 120 * time.Second
	case 22543, 25545, 25605, 25606, 25607, 25608:
		return 0
	}
	return 300 * time.Second
}
func (r *raidParty) offset(roll func(int32) int32) point {
	return raidOffset(r.boss.location(), int32(r.boss.data.Radius.Value)+30, 200, roll)
}
func raidOffset(at point, m, limit int32, roll func(int32) int32) point {
	x := 2*m + roll(limit*2+1-2*m)
	radius := x + roll(limit*2+1-x)
	y := int32(math.Sqrt(float64(radius*radius - x*x)))
	shift := func(v int32) int32 {
		if v > limit+m {
			return v - limit
		}
		return m - v
	}
	at.x += shift(x)
	at.y += shift(y)
	return at
}
func (r *raidParty) assist(caller *npc, a *participant) {
	b := r.boss
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.hp <= 0 || b.resolving || a == nil {
		return
	}
	add := func(n *npc, v int64, force bool) {
		if n.hp <= 0 || n.resolving || n == caller || !force && n.enemy() != nil {
			return
		}
		if n.hate == nil {
			n.hate = map[*participant]int64{}
		}
		if n.homePath != nil {
			n.homePath, n.homeLegs = nil, nil
			n.step = time.Time{}
			n.travel = 0
		}
		n.hate[a] += v
	}
	add(b, 1, false)
	for _, g := range r.guards {
		g.mu.Lock()
		if caller == b {
			add(g, 100, true)
		} else {
			add(g, 10, false)
		}
		g.mu.Unlock()
	}
}

func (r *raidParty) deathLocked(n *npc, now time.Time, roll func(int32) int32) {
	if n != r.boss {
		if !r.down.Load() && n.respawn > 0 {
			n.revive = now.Add(n.respawn)
		}
		return
	}
	r.hideUntil(now.Add(time.Duration(r.minMS+roll(r.spanMS)) * time.Millisecond))
}
func (r *raidParty) hideUntil(deadline time.Time) {
	r.down.Store(true)
	r.boss.revive = deadline
	for _, g := range r.guards {
		g.mu.Lock()
		g.hp = 0
		g.revive = time.Time{}
		if !g.resolving {
			g.battle = battle{}
		}
		g.mu.Unlock()
	}
}

func (r *raidParty) refresh(n *npc, now time.Time, roll func(int32) int32) {
	b := r.boss
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.resolving {
		return
	}
	reset := func(g *npc) {
		g.battle = battle{}
		g.hp = g.maxHP
		g.revive = time.Time{}
		at := r.offset(roll)
		g.moved.Store(&at)
		g.heading = b.heading
		if b.turned {
			g.heading = b.facing
		}
		if len(b.hate) > 0 {
			g.hate = map[*participant]int64{}
			for a, v := range b.hate {
				if a.here.Load() != nil {
					g.hate[a] = v
				}
			}
		}
	}
	if b.hp == 0 {
		if b.revive.IsZero() || now.Before(b.revive) {
			return
		}
		for _, g := range r.guards {
			g.mu.Lock()
			pending := g.resolving
			g.mu.Unlock()
			if pending {
				return
			}
		}
		b.battle = battle{}
		b.moved.Store(nil)
		b.hp = b.maxHP
		b.revive = time.Time{}
		for _, g := range r.guards {
			g.mu.Lock()
			reset(g)
			g.mu.Unlock()
		}
		r.down.Store(false)
	} else if n != b {
		n.mu.Lock()
		defer n.mu.Unlock()
		if n.hp == 0 && !n.resolving && !n.revive.IsZero() && !now.Before(n.revive) {
			reset(n)
		}
	}
}
