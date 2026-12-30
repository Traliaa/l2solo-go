package interlude

import (
	"os"
	"testing"
	"time"
)

func escortEnemy(p *huntingParty, id, dx int32, victim *play) *npc {
	n := &npc{id: id, point: position(p.members[0].selected), data: &npcData{Type: "Monster", ID: 20101, Level: 20}, hp: 300, maxHP: 300}
	n.data.Reward.XP = 500
	n.x += dx
	if victim != nil {
		n.hate = map[*participant]int64{victim.actor: 45}
	}
	for _, s := range p.members {
		s.visible[n.id] = n
	}
	return n
}

func escortFixture(t *testing.T) (*worldTrio, *huntingParty, *npc, *npc, time.Time) {
	t.Helper()
	t.Setenv(clanExpeditionFlag, "1")
	t.Setenv(clanEscortFlag, "1")
	w, p, l := clanPlanFixture(t)
	now := time.Now()
	original := escortEnemy(p, 71, 300, nil)
	w.launchClanRun(p, l, original, now)
	return w, p, original, escortEnemy(p, 72, 200, p.members[1]), now
}

func TestBartzClanEscortPriority(t *testing.T) {
	w, p, original, attacker, now := escortFixture(t)
	escortEnemy(p, 73, 80, p.members[0])
	p.members[1].health = .4 * p.members[1].base().hp
	w.cancelBartzClanExpedition(now)
	if p.focus != attacker || w.claims[attacker] != p || w.claims[original] != nil || p.response.last != attacker {
		t.Fatal("wounded ally")
	}
	w.cancelBartzClanExpedition(now.Add(13 * time.Second))
	if w.clanPlans.run != nil || w.claims[attacker] != nil || p.focus != nil {
		t.Fatal("expired guard")
	}
}

func TestBartzClanEscortSafety(t *testing.T) {
	for _, reason := range []string{"off", "no hate", "foreign hate", "player damage", "pending swing", "spoil", "raid", "tower", "guard", "owned", "level", "far", "height", "invisible", "claim", "engaged", "under attack", "covered", "healer", "no party"} {
		t.Run(reason, func(t *testing.T) {
			w, p, original, n, now := escortFixture(t)
			outsider := &participant{id: 902}
			switch reason {
			case "off":
				t.Setenv(clanEscortFlag, "")
			case "no hate":
				n.hate = nil
				p.members[1].target = n.id
			case "foreign hate":
				n.hate[outsider] = 1
			case "player damage":
				n.damage = map[*participant]int64{outsider: 1}
			case "pending swing":
				n.victim = outsider
			case "spoil":
				n.spoil = &spoilClaim{owner: outsider.id}
			case "raid":
				n.raid = &raidParty{}
			case "tower":
				n.castleTower = true
			case "guard":
				n.castleGuard = true
			case "owned":
				n.dwarfOwner = 4
			case "level":
				n.data.Level = 22
			case "far":
				n.x += 700
			case "height":
				n.z += 151
			case "invisible":
				delete(p.members[2].visible, n.id)
			case "claim":
				w.claims[n] = &huntingParty{}
			case "engaged":
				p.members[0].auto = original
			case "under attack":
				original.hate = map[*participant]int64{p.members[0].actor: 18}
			case "covered":
				p.coverMob, p.coverUntil = n, now.Add(time.Second)
			case "healer":
				p.members[1].selected.ClassID = 15
			case "no party":
				w.clanPlans.run = nil
			}
			w.cancelBartzClanExpedition(now)
			if p.focus != original || w.claims[original] != p || w.claims[n] == p {
				t.Fatal(reason)
			}
		})
	}
}

func TestBartzClanEscortResume(t *testing.T) {
	for _, reason := range []string{"return", "taken", "player", "membership", "leader", "timeout", "new focus", "world", "flag"} {
		t.Run(reason, func(t *testing.T) {
			w, p, original, n, now := escortFixture(t)
			w.cancelBartzClanExpedition(now)
			if p.focus != n {
				t.Fatal("missing guard")
			}
			n.hp = 0
			other := &huntingParty{}
			switch reason {
			case "taken":
				w.claims[original] = other
			case "player":
				original.damage = map[*participant]int64{{id: 900}: 1}
			case "membership":
				p.members[2].actor.clan = clanRecord{}
			case "leader":
				p.members[0].actor.clan.leader = false
			case "timeout":
				now = now.Add(45 * time.Second)
			case "new focus":
				p.focus = &npc{id: 903}
			case "world":
				w.g.server.ID = 2
			case "flag":
				t.Setenv(clanEscortFlag, "")
			}
			w.cancelBartzClanExpedition(now.Add(time.Second))
			if w.claims[n] != nil {
				t.Fatal("stale claim")
			}
			if reason == "return" {
				if p.focus != original || w.claims[original] != p || w.clanPlans.run == nil || w.clanPlans.run.escort != nil {
					t.Fatal("return")
				}
			} else if w.clanPlans.run != nil || p.focus == original || w.claims[original] == p {
				t.Fatal("invalid return")
			}
			if reason == "taken" && w.claims[original] != other {
				t.Fatal("foreign claim lost")
			}
			if reason == "new focus" && (p.focus == nil || p.focus.id != 903) {
				t.Fatal("external focus lost")
			}
		})
	}
}

// Called after the real PostgreSQL roster and ownership checks in
// testClanPlansStorage. Keep the enclosing hunt and its original deadline.
func testClanEscortStorage(t *testing.T, w *worldTrio, guest *play, original *npc, now time.Time) {
	t.Helper()
	if os.Getenv("TEST_TRIO_ESCORT") != "1" {
		return
	}
	t.Setenv(clanEscortFlag, "1")
	p := w.parties[0]
	b := p.members[1]
	hp := b.health
	b.health = b.base().hp * .45
	defer func() { b.health = hp }()
	n := escortEnemy(p, 810026, 160, b)
	n.damage = map[*participant]int64{guest.actor: 8}
	step := func() {
		now = now.Add(time.Second)
		w.beginHunts()
		if _, err := w.tryBartzClanExpedition(now); err != nil {
			t.Fatal(err)
		}
	}
	step()
	if p.focus != original || w.claims[original] != p || w.claims[n] != nil {
		t.Fatal("entered player fight")
	}
	delete(n.damage, guest.actor)
	step()
	if p.focus != n || w.claims[n] != p || w.claims[original] != nil || w.clanPlans.run == nil || w.clanPlans.run.target != original {
		t.Fatal("escort switch")
	}
	n.hp = 0
	step()
	if p.focus != original || w.claims[original] != p || w.claims[n] != nil || w.clanPlans.run == nil {
		t.Fatal("expedition resume")
	}
	t.Log("verified CT0 clan escort with live clan roster, foreign damage veto, focus and claim recovery")
}
