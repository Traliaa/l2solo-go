package interlude

import (
	"testing"
	"time"
)

// A pending swing retains its original victim even across an AI retarget.
func fundGuardMob(d *play, other *participant) *npc {
	n := &npc{id: 810022, hp: 100, maxHP: 100, point: position(d.selected), data: &npcData{Type: "Monster", ID: 20101, Level: 20}}
	n.x += 1400
	n.victim = d.actor
	n.attackTarget = other.id
	n.hate = map[*participant]int64{d.actor: 1, other: 2}
	d.visible[n.id] = n
	return n
}

func TestBartzClanGuardBoundary(t *testing.T) {
	_, f, m, q := clanFundFixture(t)
	d := f.donor
	other := &participant{id: 999}
	other.here.Store(&presence{})
	n := fundGuardMob(d, other)
	t.Setenv(clanGuardFlag, "")
	if !f.permits(d, m, q) {
		t.Fatal("disabled guard changed existing permit")
	}
	t.Setenv(clanGuardFlag, "1")
	if f.permits(d, m, q) || n.attackTarget != other.id || n.victim != d.actor || n.hate[d.actor] != 1 {
		t.Fatal("pending swing or mutated threat")
	}
	n.z++
	if !f.permits(d, m, q) {
		t.Fatal("outside 1400 in 3D")
	}
	n.z--
	n.hp = 0
	if !f.permits(d, m, q) {
		t.Fatal("dead threat")
	}
	n.hp = 100
	n.victim = other
	if !f.permits(d, m, q) {
		t.Fatal("unrelated swing")
	}
	n.mu.Lock()
	ok := f.permits(d, m, q)
	n.mu.Unlock()
	if ok {
		t.Fatal("uncertain threat")
	}
}

func TestBartzClanGuardPermit(t *testing.T) {
	t.Setenv(clanGuardFlag, "1")
	for _, why := range []string{"intent", "hate", "leader", "spell", "guard", "flame", "pk", "pk refresh", "duel", "siege", "channel", "invite", "plan", "moving", "casting", "craft", "disconnected"} {
		t.Run(why, func(t *testing.T) {
			w, f, m, q := clanFundFixture(t)
			d, l := f.donor, f.leader
			if !f.permits(d, m, q) {
				t.Fatal("initial permit")
			}
			other := &participant{id: 999}
			other.here.Store(&presence{})
			n := fundGuardMob(d, other)
			n.victim = nil
			n.point = position(l.selected)
			switch why {
			case "intent":
				n.attackTarget = d.actor.id
			case "hate":
				n.hate[d.actor] = 3
			case "leader":
				n.victim = l.actor
				delete(d.visible, n.id)
				l.visible[n.id] = n
			case "spell":
				n.magic = &monsterMagic{target: d.actor}
			case "guard":
				n.castleGuard = true
				n.focus.owner = d.actor
			case "flame":
				n.castleGuard = true
				n.casting = &guardCast{targets: map[*participant]flameVictim{d.actor: {}}}
			case "pk":
				d.selected.PkKills = 1
			case "pk refresh":
				l.actor.pkChanged.Store(true)
			case "duel":
				l.seat = &matchSeat{}
			case "siege":
				d.actor.field.Store(&NobleField{})
			case "channel":
				f.roster.members[2].cc = &commandChannel{}
			case "invite":
				l.actor.invite = &invitation{until: f.now.Add(time.Second)}
			case "plan":
				f.roster.members[2].pendingInvite.Store(true)
			case "moving":
				d.move.clickTail = []point{{}}
			case "casting":
				l.closingSpell = &attackSkill{}
			case "craft":
				d.quote = &workshop{}
			case "disconnected":
				delete(w.g.chat, d.actor)
			}
			if f.permits(d, m, q) || d.count(57) != 100000 {
				t.Fatal("permit survived changed state")
			}
		})
	}
}

// TestWorldOneTrio on the disposable CLAN_FUND DB. The regular rollback,
// retry, single deposit and cooldown checks run immediately after this.
func checkClanFundGuard(t *testing.T, w *worldTrio, d, guest *play, now time.Time) {
	t.Helper()
	n := fundGuardMob(d, guest.actor)
	defer delete(d.visible, n.id)
	n.hit = now.Add(500 * time.Millisecond)
	n.amount = 20
	p := w.parties[0]
	if w.bartzClanParty(p, now, false) != p.members[0] {
		t.Fatal("retarget should pass the ordinary hate check")
	}
	target, page := d.target, d.pageSource
	if got, err := w.tryBartzClanFund(now); err != nil || got != nil || !w.clanWork.fund.Equal(now.Add(5*time.Second)) || !w.clanWork.paid[d.actor.id].IsZero() {
		t.Fatal("pending hit failed to defer deposit", err)
	}
	if d.target != target || d.pageSource != page || d.count(57) != 100000 || n.victim != d.actor || n.attackTarget != guest.actor.id || n.amount != 20 {
		t.Fatal("guard side effects")
	}
	var wallet, stock int
	err := w.g.db.QueryRowContext(t.Context(), `SELECT quantity,(SELECT coalesce(sum(quantity),0) FROM interlude_warehouse_items WHERE clan_id=$2 AND item_id=57)
 FROM interlude_items WHERE character_id=$1 AND item_id=57`, d.actor.id, p.members[0].actor.id).Scan(&wallet, &stock)
	if err != nil || wallet != 100000 || stock != 0 {
		t.Fatal("guard charged fee or deposit", err, wallet, stock)
	}
	t.Log("verified retargeted swing deferred deposit without fee, keeper visit or contribution cooldown")
}
