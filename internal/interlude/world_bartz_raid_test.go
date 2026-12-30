package interlude

import (
	"testing"
	"time"
)

func raidHunters(t *testing.T, guards bool) (*huntingParty, *play, *play, *play, *raidParty) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_RAID", "1")
	p, tank, medic := spacingPair(t)
	g := tank.game
	g.server.ID = 1
	g.npcs = cells{}
	c := g.classes[0]
	c.hp, c.mp, c.reach, c.pAtk, c.pDef = 100, 100, 100, 50, 100
	c.curve = &experienceData{Max: 31, ToLevel: make([]int64, 31)}
	c.gains = map[int]levelGain{}
	for i := 2; i <= 30; i++ {
		c.curve.ToLevel[i] = int64(i)
		c.gains[i] = levelGain{HP: 100, MP: 100}
	}
	for _, id := range []int32{4, 15, 11} {
		c.class = id
		g.classes[id] = c
	}
	tank.selected.ClassID, medic.selected.ClassID = 4, 15
	medic.learned = []skillDefinition{aidRank(1011)}
	damage := &play{inside: true, worldBot: true, ctx: t.Context(), game: g, selected: &character{ObjectID: 3, Name: "Three", ClassID: 11, PosX: spawnX, PosY: spawnY, PosZ: spawnZ}, stream: &stream{Conn: &packetSink{}}}
	damage.enter()
	t.Cleanup(damage.leave)
	p.members = []*play{damage, medic, tank}
	group := &partyRoster{members: []*participant{damage.actor, medic.actor, tank.actor}, cursor: &lootCursor{}}
	t.Cleanup(func() {
		for _, s := range p.members {
			s.actor.party.Store(nil)
		}
	})
	b := &npcData{Type: "RaidBoss", ID: 25038, Level: 20}
	b.Stats.HP.Value = 10000
	b.Stats.Defence.Physical = 50
	b.Stats.Attack.Speed = 300
	guard := *b
	guard.Type, guard.ID = "Monster", 25039
	if guards {
		list := raidPrivateList{Name: "Privates"}
		list.Members = append(list.Members, struct {
			ID    int32 `xml:"id,attr"`
			Count int   `xml:"count,attr"`
		}{25039, 1})
		b.Privates = []raidPrivateList{list}
	}
	r, err := g.addRaid(raidSpawn{id: b.ID, x: spawnX + 36, y: spawnY, z: spawnZ, hp: 10000, delay: 1800}, map[int32]*npcData{b.ID: b, guard.ID: &guard}, func(int32) int32 { return 0 })
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.members {
		s.actor.party.Store(group)
		s.selected.Xp = 20
		s.health, s.mp = 100, 100
		s.publishPeer()
		if err := s.syncNPCs(); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range p.members {
		if err := s.syncPeers(); err != nil {
			t.Fatal(err)
		}
	}
	return p, tank, medic, damage, r
}

func TestBartzRaidStart(t *testing.T) {
	for _, mode := range []string{"off", "qa", "guest", "missing", "wrong class", "untrained", "heal reuse", "hp", "mp", "low", "high", "edge", "penalty", "apart", "hidden", "height", "far", "claimed", "foreign", "channel", "down", "quest", "solo", "ready"} {
		t.Run(mode, func(t *testing.T) {
			p, tank, medic, dps, r := raidHunters(t, true)
			now := time.Now()
			want := false
			switch mode {
			case "off":
				t.Setenv("L2SOLO_BARTZ_RAID", "")
			case "qa":
				dps.qaPilot = true
			case "guest":
				medic.actor.mapBot = false
			case "missing":
				dps.actor.party.Store(nil)
			case "wrong class":
				tank.selected.ClassID = 11
			case "untrained":
				medic.learned = nil
			case "heal reuse":
				medic.startReuse(1011, 1, now, 1800)
			case "hp":
				dps.health = 89
			case "mp":
				medic.mp = 49
			case "low":
				dps.selected.Xp = 19
			case "high":
				tank.selected.Xp = 29
			case "edge":
				dps.selected.Xp = 28
				tank.health = 90
				medic.mp = 50
				want = true
			case "penalty":
				tank.raidPenalty = 1
			case "apart":
				dps.selected.PosX += 451
			case "hidden":
				delete(dps.visible, r.guards[0].id)
			case "height":
				r.boss.z += 151
			case "far":
				r.boss.x = spawnX + 701
			case "claimed":
				p.claims = huntClaims{r.boss: &huntingParty{}}
			case "foreign":
				r.guards[0].damage = map[*participant]int64{{id: 99}: 1}
			case "channel":
				r.boss.rights.channel = &commandChannel{}
			case "down":
				r.down.Store(true)
			case "quest":
				p.trip = &courseTrip{actor: tank}
			case "solo":
				defer func(all []*play) { p.members = all }(p.members)
				p.members = p.members[:1]
			case "ready":
				want = true
			}
			busy, err := p.bartzRaidPulse(now)
			if err != nil || busy != want || (tank.auto != nil) != want || dps.auto != nil || medic.auto != nil {
				t.Fatal("pull", busy, tank.target, err)
			}
		})
	}
}

func TestBartzRaidFollowAndResume(t *testing.T) {
	p, tank, medic, _, r := raidHunters(t, false)
	now := time.Now()
	if err := p.pulse(now); err != nil || tank.auto != r.boss {
		t.Fatal("missing pull", err)
	}
	medic.selected.PosX -= 500
	if busy, err := p.bartzRaidPulse(now); err != nil || !busy || len(medic.move.path) == 0 {
		t.Fatal("healer did not follow", busy, err)
	}
	r.boss.health(now, r.boss.hp)
	if busy, err := p.bartzRaidPulse(now); err != nil || busy || len(medic.move.path) != 0 || tank.auto != nil {
		t.Fatal("did not stop after boss death", busy, err)
	}
	medic.selected.PosX = spawnX
	n := &npc{id: 71, point: p.home, data: &npcData{Type: "Monster", Level: 20, ID: 20001}, hp: 100, maxHP: 100}
	n.data.Stats.Defence.Physical = 50
	n.data.Reward.XP = 100
	for _, s := range p.members {
		s.visible[n.id] = n
	}
	if err := p.pulse(now.Add(3 * time.Second)); err != nil || p.focus != n || tank.auto != n {
		t.Fatal("ordinary hunt did not resume", err, tank.target)
	}
}

func TestBartzRaidNoChannelOrPlayerPull(t *testing.T) {
	p, tank, _, dps, r := raidHunters(t, false)
	now := time.Now()
	dps.actor.looters.Store(&channelView{})
	if busy, err := p.bartzRaidPulse(now); err != nil || busy {
		t.Fatal("channel participant", err)
	}
	dps.actor.looters.Store(nil)
	tank.peers[90] = knownPeer{actor: &participant{id: 90}, view: &peerView{assistTarget: r.boss}}
	if busy, err := p.bartzRaidPulse(now); err != nil || busy {
		t.Fatal("human attack already launched", err)
	}
}

func TestBartzRaidGuardAndHeal(t *testing.T) {
	p, tank, medic, dps, r := raidHunters(t, true)
	now := time.Now()
	guard := r.guards[0]
	if err := p.pulse(now); err != nil || p.focus != r.boss || tank.auto != guard || len(tank.pending) != 1 || dps.auto != nil {
		t.Fatal("expected guard pull by tank", err, tank.target)
	}
	if err := tank.land(guard, now, 10); err != nil {
		t.Fatal(err)
	}
	tank.health = 50
	tank.publishPeer()
	if err := p.pulse(now); err != nil || dps.auto != guard || medic.target != tank.actor.id || len(medic.pending) != 1 || medic.pending[0].spell == nil || medic.pending[0].spell.id != 1011 {
		t.Fatal("assist or heal missing", err, dps.target, medic.target, len(medic.pending))
	}
	guard.health(now, guard.hp)
	if busy, err := p.bartzRaidPulse(now); err != nil || !busy || p.raid.target != r.boss {
		t.Fatal("did not switch to boss", err)
	}
	r.boss.health(now, r.boss.hp)
	if busy, err := p.bartzRaidPulse(now); err != nil || busy || p.focus != nil || p.raid.boss != nil || !now.Before(p.raid.retry) {
		t.Fatal("completion", busy, err)
	}
}

func TestBartzRaidAbort(t *testing.T) {
	for _, mode := range []string{"loss", "leash", "guest", "changed", "foreign", "timeout", "no hit", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			p, tank, medic, dps, r := raidHunters(t, false)
			now := time.Now()
			if busy, err := p.bartzRaidPulse(now); err != nil || !busy || tank.auto != r.boss {
				t.Fatal("start", err)
			}
			switch mode {
			case "loss":
				medic.health = 0
			case "leash":
				dps.selected.PosX += 1300
			case "guest":
				dps.actor.mapBot = false
			case "changed":
				dps.actor.party.Store(nil)
			case "foreign":
				r.boss.hate = map[*participant]int64{tank.actor: 100, {id: 99}: 1}
			case "timeout":
				now = now.Add(5 * time.Minute)
			case "no hit":
				now = now.Add(20 * time.Second)
			case "disabled":
				t.Setenv("L2SOLO_BARTZ_RAID", "")
			}
			if busy, err := p.bartzRaidPulse(now); err != nil || busy || p.focus != nil || tank.auto != nil || len(tank.pending) > 0 || !now.Before(p.raid.retry) {
				t.Fatal("did not release", err, busy)
			}
			medic.health = 100
			if busy, err := p.bartzRaidPulse(now.Add(30 * time.Second)); err != nil || busy {
				t.Fatal("early retry", err)
			}
		})
	}
}
