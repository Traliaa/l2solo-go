package interlude

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"l2solo/internal/storage"
)

// Enforce the persisted academy roster, never infer an apprentice from level,
// party membership or an ordinary clan invitation.
const oathPairSQL = `SELECT a.apprentice,a.sponsor FROM interlude_academy a
JOIN interlude_members pupil ON pupil.member=a.apprentice
JOIN interlude_members tutor ON tutor.member=a.sponsor AND tutor.clan=pupil.clan
JOIN interlude_academies unit ON unit.clan=pupil.clan
JOIN interlude_clans c ON c.leader=unit.clan AND c.rank>=5
WHERE pupil.member<>pupil.clan AND pupil.clan=$1 AND NOT EXISTS(SELECT FROM interlude_academy other WHERE other.apprentice=a.sponsor) AND `

func (s *play) oathPartner(ctx context.Context, db storage.DBTX, asTutor, lock bool) (int32, error) {
	if s.actor.clan.id == 0 {
		return 0, nil
	}
	stmt := oathPairSQL + "a.apprentice=$2"
	if asTutor {
		stmt = oathPairSQL + "a.sponsor=$2"
	}
	if lock {
		stmt += " FOR SHARE OF a"
	}
	var pupil, tutor int32
	err := db.QueryRowContext(ctx, stmt, s.actor.clan.id, s.actor.id).Scan(&pupil, &tutor)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if asTutor {
		return pupil, err
	}
	return tutor, err
}

func (g *Game) oathOnline(id int32) *participant {
	if id == 0 {
		return nil
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for p := range g.chat {
		if p.id == id && p.here.Load() != nil {
			return p
		}
	}
	return nil
}

func (s *play) oathStep(x *dwarfStep, n *npc) error {
	return s.runDwarfWith(x, func(fn func(context.Context, *storage.Queries) error) error {
		return s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
			if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: s.actor.id, OwnerName: s.user}); err != nil {
				return err
			}
			id, err := s.oathPartner(ctx, tx, false, true)
			if err != nil {
				return err
			}
			x.oath.sponsor = id != 0
			if p := s.game.oathOnline(id); p != nil {
				x.oath.near = questInRange(p, n)
			}
			return fn(ctx, q)
		})
	})
}

func (s *play) oathTalk(n *npc, action string) error {
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	id, err := s.oathPartner(ctx, s.game.db, true, false)
	if err != nil {
		return err
	}
	p := s.game.oathOnline(id)
	offer := s.oathOffer
	s.oathOffer = nil
	if p == nil {
		return s.send(packet{37})
	}
	show := func(file string) error { return s.showPage(n, s.game.dwarves.pages[118][file]) }
	if !questInRange(p, n) {
		return show("30298-09.html")
	}
	run := p.oath.Load()
	if run == nil {
		return show("30298-14.html")
	}
	if run.ready.Load() || oathCondition(run.stage) == 6 {
		return show("30298-12.html")
	}
	cost := oathCrystals(run.stage)
	if cost == 0 {
		return show("30298-14.html")
	}
	if action == "sponsor" {
		s.oathOffer = run
		return show("30298-08.html")
	}
	if action != "30298-10.html" || offer != run {
		return s.send(packet{37})
	}
	page := "30298-10.html"
	err = s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		if err := lockQuestPair(ctx, q, s.actor, p); err != nil {
			return err
		}
		pupil, err := s.oathPartner(ctx, tx, true, true)
		if err != nil {
			return err
		}
		if pupil != p.id || p.oath.Load() != run || run.ready.Load() || !questInRange(p, n) {
			return errRefused
		}
		bag, err := q.LockMarketBag(ctx, s.actor.id)
		if err != nil {
			return err
		}
		var available int64
		for _, v := range bag {
			if v.ItemID == 1458 && v.EquippedSlot < 0 {
				available += int64(v.Quantity)
			}
		}
		if available < int64(cost) {
			page = "30298-11.html"
			if cost == 771 {
				page = "30298-11a.html"
			}
			return nil
		}
		changed, err := q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{ObjectID: p.id, OwnerName: p.owner, QuestID: 118, PreviousStage: run.stage, NextStage: (run.stage-2)*100 + 6})
		if err != nil {
			return err
		}
		if changed != 1 {
			return errRefused
		}
		left := cost
		for _, v := range bag {
			if v.ItemID == 1458 && v.EquippedSlot < 0 && left > 0 {
				take := min(left, v.Quantity)
				if err := s.spend(ctx, q, &held{InterludeItem: v}, take); err != nil {
					return err
				}
				left -= take
			}
		}
		if left != 0 {
			return errRefused
		}
		return nil
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	if page == "30298-10.html" {
		run.ready.Store(true)
		run.dirty.Store(true)
		p.lootDirty.Store(true)
		s.actor.lootDirty.Store(true)
		if err := s.syncPartyLoot(); err != nil {
			return err
		}
	}
	return show(page)
}

// CT0 RequestPledgeSetAcademyMaster. Only the leader has clan-management
// privileges in this branch. Either name order is valid.
func (s *play) setAcademyMaster(b []byte) error {
	fail := func() error { return s.send(packet{37}) }
	if !s.ownsCharacter() || !s.actor.clan.leader || s.actor.clan.id != s.actor.id || len(b) < 8 || le.Uint32(b) > 1 {
		return fail()
	}
	one, rest := readText(b[4:], 16)
	two, rest := readText(rest, 16)
	if one == "" || two == "" || one == two || len(rest) != 0 {
		return fail()
	}
	assign := le.Uint32(b) == 1
	err := s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		c, err := q.LockClan(ctx, s.actor.id)
		if err != nil {
			return err
		}
		if c.Rank < 5 {
			return errRefused
		}
		var id int32
		return tx.QueryRowContext(ctx, `UPDATE interlude_academy a SET sponsor=CASE WHEN $4::boolean THEN t.member ELSE NULL END
 FROM interlude_members m JOIN interlude_characters mc ON mc.object_id=m.member
 JOIN interlude_members t ON t.clan=m.clan AND t.member<>m.member
 JOIN interlude_characters tc ON tc.object_id=t.member
 WHERE m.clan=$1 AND EXISTS(SELECT FROM interlude_academies WHERE clan=m.clan) AND m.member=a.apprentice AND m.member<>m.clan
 AND ((mc.name=$2 AND tc.name=$3) OR (mc.name=$3 AND tc.name=$2))
 AND NOT EXISTS (SELECT FROM interlude_academy z WHERE z.apprentice=t.member)
 AND (($4 AND a.sponsor IS NULL AND NOT EXISTS(SELECT FROM interlude_academy z WHERE z.sponsor=t.member)) OR (NOT $4 AND a.sponsor=t.member))
 RETURNING a.apprentice`, s.actor.id, one, two, assign).Scan(&id)
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	return s.send(s.info())
}
