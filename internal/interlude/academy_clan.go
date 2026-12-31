// Adapted from CT0 VillageMaster.createSubPledge and Clan.checkClanJoinCondition.
package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"l2solo/internal/storage"
)

const academyOpen = "Script ClanMaster 9000-12a.htm"
const academyCancel = "Script ClanMaster 9000-01.htm"

func (s *play) academyMaster(cmd string) error {
	n := s.serviceNPC()
	d := s.game.dwarves
	fail := func() error { return s.send(packet{37}) }
	if n == nil || s.pageSource != n || !s.ownsCharacter() || subclassTeacher(n) == 0 || d == nil || d.academyForm == "" || !s.actor.clan.leader || s.actor.clan.rank < 5 || s.managing {
		return fail()
	}
	if cmd == academyOpen && hasBypass(s.page, cmd) {
		return s.showPage(n, d.academyForm)
	}
	if cmd == academyCancel && hasBypass(s.page, cmd) {
		return s.talk(n, 0)
	}
	prefix := fmt.Sprintf("npc_%d_create_academy ", n.id)
	name, ok := strings.CutPrefix(cmd, prefix)
	if !ok || !hasBypass(s.page, prefix+"$name") || !clanName.MatchString(name) {
		return fail()
	}
	s.page = ""
	err := s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		c, err := q.LockClan(ctx, s.actor.id)
		if err != nil {
			return err
		}
		if c.Rank < 5 {
			return errRefused
		}
		var id int32
		return tx.QueryRowContext(ctx, "INSERT INTO interlude_academies(clan,name) VALUES($1,$2) ON CONFLICT DO NOTHING RETURNING clan", c.Leader, name).Scan(&id)
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	if err := s.sendRoster(); err != nil {
		return err
	}
	return s.talk(n, 0)
}

func academyEligible(class, level int32) bool {
	if level < 1 || level > 40 {
		return false
	}
	switch class {
	case 0, 1, 4, 7, 10, 11, 15, 18, 19, 22, 25, 26, 29, 31, 32, 35, 38, 39, 42, 44, 45, 47, 49, 50, 53, 54, 56:
		return true
	}
	return false
}

func (s *play) academyExists() (bool, error) {
	if !s.actor.clan.leader || s.actor.clan.rank < 5 || s.game.dwarves == nil || s.game.dwarves.pages[118] == nil {
		return false, nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	var found bool
	err := s.game.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM interlude_academies WHERE clan=$1)", s.actor.id).Scan(&found)
	return found, err
}

// Called with the clan row locked. Academy seats are separate from the
// 40 ordinary seats. Recheck both admission and capacity on acceptance.
func (s *play) enlistWithAcademy(ctx context.Context, q *storage.Queries, tx *sql.Tx, c storage.InterludeClan, academy bool) error {
	if c.Rank < 5 {
		return errRefused
	}
	capacity := int32(40)
	if academy {
		actor, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: s.actor.id, OwnerName: s.user})
		if err != nil {
			return err
		}
		class, ok := s.game.classes[actor.ClassID]
		if !ok || class.curve == nil || s.activeSlot != 0 || actor.ClassID != s.selected.ClassID {
			return errRefused
		}
		// An incomplete class growth table must not turn a veteran into a novice.
		if class.curve.Max > 41 && actor.Xp >= class.curve.ToLevel[41] || !academyEligible(actor.ClassID, class.atXP(actor.Xp).level) {
			return errRefused
		}
		capacity = 20
	}
	var member int32
	err := tx.QueryRowContext(ctx, `INSERT INTO interlude_members(member,clan)
 SELECT $1,$2 WHERE (NOT $3::boolean OR EXISTS(SELECT FROM interlude_academies WHERE clan=$2))
 AND (SELECT count(*) FROM interlude_members m LEFT JOIN interlude_academy a ON a.apprentice=m.member
 WHERE m.clan=$2 AND (a.apprentice IS NOT NULL)=$3)<$4
 ON CONFLICT DO NOTHING RETURNING member`, s.actor.id, c.Leader, academy, capacity).Scan(&member)
	if err != nil || !academy {
		return err
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO interlude_academy(apprentice) VALUES($1)", member)
	return err
}

func (s *play) academyRoster(ctx context.Context, clan int32) (unit string, members map[int32]bool, retErr error) {
	rows, err := s.game.db.QueryContext(ctx, `SELECT unit.name,coalesce(a.apprentice,0)
 FROM interlude_academies unit LEFT JOIN interlude_members m ON m.clan=unit.clan
 LEFT JOIN interlude_academy a ON a.apprentice=m.member WHERE unit.clan=$1`, clan)
	if err != nil {
		return "", nil, err
	}
	defer func() { retErr = errors.Join(retErr, rows.Close()) }()
	pupils := map[int32]bool{}
	var name string
	for rows.Next() {
		var id int32
		if err := rows.Scan(&name, &id); err != nil {
			return "", nil, err
		}
		if id != 0 {
			pupils[id] = true
		}
	}
	return name, pupils, rows.Err()
}
