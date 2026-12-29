package profession

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"regexp"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"l2solo/internal/storage"
)

// Only the isolated cluster created by scripts/professions/check.sh has the
// extended class predicate and scratch table for quest-specific counters.
type lab struct {
	t     *testing.T
	db    *sql.DB
	ctx   context.Context
	id    int32
	owner string
	xp    int64
	sp    int
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func openLab(t *testing.T, class int, xp int64, bag map[int]int) *lab {
	socket := os.Getenv("LW_TEST_SOCKET")
	if socket == "" {
		return nil
	}
	if !regexp.MustCompile(`^/tmp/ct0-professions\.[a-zA-Z0-9]{8}$`).MatchString(socket) {
		t.Fatal("not a disposable cluster")
	}
	db, err := sql.Open("pgx", "host="+socket+" user=postgres dbname=postgres sslmode=disable")
	must(t, err)
	t.Cleanup(func() { must(t, db.Close()) })
	ctx := t.Context()
	var seq int
	must(t, db.QueryRowContext(ctx, "SELECT count(*) FROM trial_test_vars").Scan(&seq))
	l := &lab{t: t, ctx: ctx, db: db, owner: fmt.Sprintf("trial%d", seq), xp: xp}
	_, err = db.ExecContext(ctx, "INSERT INTO player_accounts(username,password_hash,disabled) VALUES ($1,'fixture',true)", l.owner)
	must(t, err)
	must(t, db.QueryRowContext(ctx, "INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,xp,sp) VALUES ($1,0,$1,$2,0,0,0,0,$3,0) RETURNING object_id", l.owner, class, xp).Scan(&l.id))
	_, err = db.ExecContext(ctx, "INSERT INTO interlude_bags(character_id) VALUES ($1)", l.id)
	must(t, err)
	for item, n := range bag {
		_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", l.id, item, n)
		must(t, err)
	}
	return l
}
func (l *lab) save(id int, before Progress, after Transition) {
	if l == nil {
		return
	}
	t, ctx := l.t, l.ctx
	t.Helper()
	tx, err := l.db.BeginTx(ctx, nil)
	must(t, err)
	defer func() { _ = tx.Rollback() }()
	q := storage.New(tx)
	_, err = q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: l.id, OwnerName: l.owner})
	must(t, err)
	var rows int64
	if before.Stage == 0 {
		rows, err = q.BeginCharacterQuest(ctx, storage.BeginCharacterQuestParams{ObjectID: l.id, OwnerName: l.owner, QuestID: int32(id)})
		if err == nil && rows == 1 && id == 222 && after.Stage == 2 {
			rows, err = q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{ObjectID: l.id, OwnerName: l.owner, QuestID: 222, PreviousStage: 1, NextStage: 2})
		} else if after.Stage != 1 {
			t.Fatalf("bad start %d: %d", id, after.Stage)
		}
	} else {
		rows, err = q.AdvanceCharacterQuest(ctx, storage.AdvanceCharacterQuestParams{ObjectID: l.id, OwnerName: l.owner, QuestID: int32(id), PreviousStage: int32(before.Stage), NextStage: int32(after.Stage)})
	}
	must(t, err)
	if rows != 1 {
		t.Fatal("stale stage", id, before.Stage, after.Stage)
	}
	ids := maps.Clone(before.Bag)
	maps.Copy(ids, after.Bag)
	for item := range ids {
		a, b := before.Bag[item], after.Bag[item]
		if a == b {
			continue
		}
		var res sql.Result
		switch {
		case a == 0:
			res, err = tx.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,$3)", l.id, item, b)
		case b == 0:
			res, err = tx.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2 AND quantity=$3", l.id, item, a)
		default:
			res, err = tx.ExecContext(ctx, "UPDATE interlude_items SET quantity=$4 WHERE character_id=$1 AND item_id=$2 AND quantity=$3", l.id, item, a, b)
		}
		must(t, err)
		rows, err = res.RowsAffected()
		must(t, err)
		if rows != 1 {
			t.Fatal("stale inventory", item)
		}
	}
	data, err := json.Marshal(after.Vars)
	must(t, err)
	_, err = tx.ExecContext(ctx, "INSERT INTO trial_test_vars VALUES ($1,$2,$3) ON CONFLICT(character_id,quest_id) DO UPDATE SET vars=excluded.vars", l.id, id, data)
	must(t, err)
	if id >= 70 && id <= 98 && after.Stage == -1 {
		c := classes[id-70]
		rows, err = q.PromoteFighter(ctx, storage.PromoteFighterParams{ObjectID: l.id, OwnerName: l.owner, PreviousClass: int32(c[0]), NextClass: int32(c[1]), MinXp: 931275828})
		must(t, err)
		if rows != 1 {
			t.Fatal("saga promotion refused")
		}
	}
	if after.XP != 0 || after.SP != 0 {
		_, err = q.AwardInterlude(ctx, storage.AwardInterludeParams{ObjectID: l.id, OwnerName: l.owner, GainXp: int64(after.XP), GainSp: int32(after.SP)})
		must(t, err)
	}
	must(t, tx.Commit())
	l.xp += int64(after.XP)
	l.sp += after.SP
	if after.Stage != before.Stage {
		var stage int
		var raw []byte
		must(t, l.db.QueryRowContext(ctx, "SELECT stage,vars FROM interlude_quests JOIN trial_test_vars USING(character_id,quest_id) WHERE character_id=$1 AND quest_id=$2", l.id, id).Scan(&stage, &raw))
		var vars map[string]int
		must(t, json.Unmarshal(raw, &vars))
		if stage != after.Stage || !maps.Equal(vars, after.Vars) {
			t.Fatal("bad restored state")
		}
		l.checkBag(after.Bag)
	}
}
func (l *lab) checkBag(bag map[int]int) {
	rows, err := storage.New(l.db).ListInterludeItems(l.ctx, l.owner)
	must(l.t, err)
	got := map[int]int{}
	for _, v := range rows {
		got[int(v.ItemID)] += int(v.Quantity)
	}
	if !maps.Equal(got, bag) {
		l.t.Fatal("restored bag", got, bag)
	}
}
func (l *lab) promote(r Second, bag map[int]int) {
	if l == nil {
		return
	}
	t, ctx := l.t, l.ctx
	attempt := func() bool {
		tx, err := l.db.BeginTx(ctx, nil)
		must(t, err)
		defer func() { _ = tx.Rollback() }()
		q := storage.New(tx)
		n, err := q.PromoteFighter(ctx, storage.PromoteFighterParams{ObjectID: l.id, OwnerName: l.owner, PreviousClass: int32(r.Parent), NextClass: int32(r.Class), MinXp: 15422851})
		must(t, err)
		if n == 0 {
			return false
		}
		for _, item := range r.Proofs() {
			n, err = q.ConsumeFighterProof(ctx, storage.ConsumeFighterProofParams{ObjectID: l.id, OwnerName: l.owner, ItemID: int32(item)})
			must(t, err)
			if n != 1 {
				t.Fatal("proof", item)
			}
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,8870,15)", l.id)
		must(t, err)
		must(t, tx.Commit())
		return true
	}
	if !attempt() || attempt() {
		t.Fatal("transfer replay")
	}
	l.db.SetMaxIdleConns(0)
	var class, sp int
	var xp int64
	must(t, l.db.QueryRowContext(ctx, "SELECT class_id,xp,sp FROM interlude_characters WHERE object_id=$1", l.id).Scan(&class, &xp, &sp))
	if class != r.Class || xp != l.xp || sp != l.sp {
		t.Fatal("restored character", class, xp, sp)
	}
	expected := maps.Clone(bag)
	for _, id := range r.Proofs() {
		delete(expected, id)
	}
	expected[8870] = 15
	l.checkBag(expected)
}

func (l *lab) prerequisite(item int) {
	if l == nil {
		return
	}
	_, err := l.db.ExecContext(l.ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,$2,1)", l.id, item)
	must(l.t, err)
}
