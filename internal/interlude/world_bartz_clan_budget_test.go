package interlude

import (
	"errors"
	"math"
	"testing"
	"time"
)

func TestBartzClanBudgetLimits(t *testing.T) {
	for _, tc := range []struct{ cash, level, want int32 }{
		{math.MinInt32, 20, 0}, {math.MaxInt32, 19, 0}, {math.MaxInt32, maximumPlayerLevel, 0},
		{21030, 20, 0}, {23430, 20, 0}, {29429, 20, 0}, {29430, 20, 1000}, {29435, 20, 1000}, {29436, 20, 1001},
		{100000, 20, 12761}, {113429, 20, 14999}, {113430, 20, 15000}, {math.MaxInt32, 20, 15000},
		{41829, 40, 0}, {41830, 40, 1000}, {74629, 80, 0}, {74630, 80, 1000}, {math.MaxInt32, 80, 15000},
	} {
		if got := bartzBudgetAmount(tc.cash, tc.level); got != tc.want || got > bartzFundAmount(tc.cash, tc.level) {
			t.Fatal(tc, got)
		}
	}
}

func TestBartzClanBudgetQuote(t *testing.T) {
	for _, why := range []string{"off", "fund", "world", "more", "less", "stale wallet", "level", "leader", "donor", "clan", "keeper", "menu"} {
		t.Run(why, func(t *testing.T) {
			w, f, m, q := clanFundFixture(t)
			s := f.donor
			if !f.permits(s, m, q) {
				t.Fatal("ordinary quote rejected")
			}
			t.Setenv(clanBudgetFlag, "1")
			if f.permits(s, m, q) {
				t.Fatal("accepted old amount")
			}
			m[0].amount = 12761
			if !f.permits(s, m, q) {
				t.Fatal("budget quote rejected")
			}
			switch why {
			case "off":
				t.Setenv(clanBudgetFlag, "")
			case "fund":
				t.Setenv("L2SOLO_BARTZ_CLAN_FUND", "")
				if got, err := w.tryBartzClanFund(f.now); got != nil || err != nil || !w.clanWork.fund.IsZero() {
					t.Fatal("started disabled fund", err)
				}
			case "world":
				w.g.server.ID = 2
			case "more":
				m[0].amount++
			case "less":
				m[0].amount--
			case "stale wallet":
				s.bag()[0].Quantity--
			case "level":
				s.selected.Xp = 2100
			case "leader":
				f.leader.worldBot = false
			case "donor":
				s.worldBot = false
			case "clan":
				s.actor.clan.id++
			case "keeper":
				delete(s.visible, f.keeper.id)
			case "menu":
				s.page = ""
			}
			if f.permits(s, m, q) {
				t.Fatal("unsafe pledge")
			}
		})
	}
}

// Called on the isolated CLAN_FUND database before the ordinary rollback
// and success cases. A stale pre-budget quote must not spend even the fee.
func checkStaleClanBudget(t *testing.T, l, b *play, n *npc, now time.Time) {
	t.Helper()
	if ok, err := b.bartzFundMenu(n, now); err != nil || !ok {
		t.Fatal("DepositC", err)
	}
	defer func() { b.page, b.pageSource = "", nil }()
	v := b.findItem(57)
	if v == nil || v.Quantity != 100000 || b.base().level != 20 {
		t.Fatal("unexpected initial budget")
	}
	f := &bartzClanPledge{l, b, n, b.actor.roster(), now}
	quote := *v
	quote.CharacterID = l.actor.id
	moves := []warehouseMove{{object: v.ObjectID, amount: 12761}}
	if !f.permits(b, moves, bag{quote}) {
		t.Fatal("expected current warehouse permission")
	}
	moves[0].amount = 27323
	if err := b.applyWarehouseTransfer(true, false, moves, bag{quote}, f); !errors.Is(err, errRefused) {
		t.Fatal("stale deposit", err)
	}
	var wallet, stock int
	err := b.game.db.QueryRowContext(t.Context(), `SELECT quantity,
 (SELECT coalesce(sum(quantity),0) FROM interlude_warehouse_items WHERE clan_id=$2 AND item_id=57)
 FROM interlude_items WHERE character_id=$1 AND item_id=57`, b.actor.id, l.actor.id).Scan(&wallet, &stock)
	if err != nil || wallet != 100000 || stock != 0 || b.count(57) != 100000 {
		t.Fatal("rejected quote charged", err, wallet, stock)
	}
}
