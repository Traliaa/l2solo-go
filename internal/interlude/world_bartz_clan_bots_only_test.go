package interlude

import (
	"context"
	"errors"
	"testing"
	"time"

	"l2solo/internal/storage"
)

type fundRosterFixture struct {
	g     *Game
	rows  []storage.ClanRosterRow
	calls int
	err   error
}

func (r *fundRosterFixture) ClanRoster(_ context.Context, id int32) ([]storage.ClanRosterRow, error) {
	if !r.g.mu.TryLock() {
		return nil, errors.New("Game.mu held across roster query")
	}
	r.g.mu.Unlock()
	if id != 1 {
		return nil, errors.New("wrong clan ID")
	}
	r.calls++
	return r.rows, r.err
}

func TestBartzClanBotsOnly(t *testing.T) {
	for _, why := range []string{"two", "three", "off", "world", "fund off", "empty", "full", "no leader", "no donor", "duplicate", "same name", "wrong clan", "wrong rank", "wrong name", "human", "offline", "local", "stale presence", "two sessions", "leader relog", "donor relog", "lost clan", "new rank", "query failure"} {
		t.Run(why, func(t *testing.T) {
			w, f, _, _ := clanFundFixture(t)
			t.Setenv(clanBotsOnlyFlag, "1")
			g, l, d := w.g, f.leader.actor, f.donor.actor
			c := storage.InterludeClan{Leader: l.id, Rank: l.clan.rank, Name: l.clan.name}
			row := func(a *participant) storage.ClanRosterRow {
				return storage.ClanRosterRow{ObjectID: a.id, Name: a.name, Leader: c.Leader, Rank: c.Rank, ClanName: c.Name}
			}
			extra := &participant{id: 101, name: "Another", clan: d.clan, mapBot: true, worldHunter: true}
			extra.here.Store(&presence{})
			g.chat[extra] = make(chan packet, 1)
			q := &fundRosterFixture{g: g, rows: []storage.ClanRosterRow{row(l), row(d), row(extra)}}
			want := errRefused
			calls := 1
			switch why {
			case "two":
				q.rows = q.rows[:2]
				delete(g.chat, extra)
				want = nil
			case "three":
				want = nil
			case "off":
				t.Setenv(clanBotsOnlyFlag, "")
				q.rows = nil
				want = nil
				calls = 0
			case "world":
				g.server.ID = 2
				q.rows = nil
				want = nil
				calls = 0
			case "fund off":
				t.Setenv("L2SOLO_BARTZ_CLAN_FUND", "")
				if got, err := w.tryBartzClanFund(f.now); got != nil || err != nil || !w.clanWork.fund.IsZero() {
					t.Fatal("enabled fund", err)
				}
				return
			case "empty":
				q.rows = nil
			case "full":
				q.rows = make([]storage.ClanRosterRow, clanCapacity(c.Rank)+1)
			case "no leader":
				q.rows = q.rows[1:]
			case "no donor":
				q.rows[1] = row(extra)
				q.rows = q.rows[:2]
			case "duplicate":
				q.rows = append(q.rows, row(extra))
			case "same name":
				extra.name = l.name
				q.rows[2] = row(extra)
			case "wrong clan":
				q.rows[2].Leader++
			case "wrong rank":
				q.rows[2].Rank++
			case "wrong name":
				q.rows[2].Name = "Different"
			case "human":
				extra.mapBot = false
			case "offline":
				delete(g.chat, extra)
			case "local":
				extra.worldHunter = false
			case "stale presence":
				extra.here.Store(nil)
			case "two sessions", "leader relog", "donor relog":
				old := extra
				switch why {
				case "leader relog":
					old = l
				case "donor relog":
					old = d
				}
				other := &participant{id: old.id, name: old.name, clan: old.clan, mapBot: true, worldHunter: true}
				other.here.Store(&presence{})
				g.chat[other] = g.chat[old]
				if old != extra {
					delete(g.chat, old)
				}
			case "lost clan":
				extra.clan = clanRecord{}
			case "new rank":
				extra.clan.rank++
			case "query failure":
				q.err = context.DeadlineExceeded
				want = q.err
			}
			if err := f.checkClanBotsOnly(t.Context(), q, c); !errors.Is(err, want) || q.calls != calls {
				t.Fatal("roster check", err, q.calls)
			}
		})
	}
}

// TestWorldOneTrio on the disposable CLAN_FUND database only. The guest
// exists only in the DB roster, outside the bot party and its chat snapshot.
func checkClanBotsOnlyStorage(t *testing.T, w *worldTrio, member, guest *play, now time.Time) {
	t.Helper()
	leader := w.parties[0].members[0].actor.id
	exec := logisticsSQL(t, w)
	exec("INSERT INTO interlude_members(member,clan) VALUES($1,$2)", guest.actor.id, leader)
	if got, err := w.tryBartzClanFund(now); err != nil || got != nil || !w.clanWork.paid[member.actor.id].IsZero() || !w.clanWork.fund.Equal(now.Add(15*time.Second)) {
		t.Fatal("mixed clan deposit or skipped warehouse check", err)
	}
	var wallet, stock, count int32
	err := w.g.db.QueryRowContext(t.Context(), `SELECT quantity,
 (SELECT coalesce(sum(quantity),0) FROM interlude_warehouse_items WHERE clan_id=$2 AND item_id=57),
 (SELECT count(*) FROM interlude_members WHERE clan=$2)
 FROM interlude_items WHERE character_id=$1 AND item_id=57`, member.actor.id, leader).Scan(&wallet, &stock, &count)
	if err != nil || wallet != 100000 || stock != 0 || count != 3 || member.count(57) != wallet {
		t.Fatal("mixed clan state", err, wallet, stock, count)
	}
	exec("DELETE FROM interlude_members WHERE member=$1 AND clan=$2", guest.actor.id, leader)
	t.Log("verified outside member vetoed deposit and fee without changing membership or successful-payment cooldown")
}
