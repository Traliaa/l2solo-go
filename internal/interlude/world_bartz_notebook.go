package interlude

import (
	"container/list"
	"context"
	"encoding/json"
	"log/slog"
	"time"
)

// Like LeaderMemory.MAX, bound both the live cache and the persisted history.
// Only the world-one loop that owns the trio lock may write this table.
const bartzMemoryLimit = 32000

type bartzNotebook struct {
	order      list.List
	index      map[bartzPair]*list.Element
	dirty      map[bartzPair]int64
	revision   int64
	persistent bool
	next       time.Time
}

func (w *worldTrio) initNotebook() {
	w.memory = make(bartzMemory)
	w.notebook = &bartzNotebook{index: make(map[bartzPair]*list.Element), dirty: make(map[bartzPair]int64)}
}

func (w *worldTrio) rememberPartner(key bartzPair, o bartzOutcome) {
	if !w.memory.learn(key.leader, key.member, o) {
		return
	}
	b := w.notebook
	if e := b.index[key]; e != nil {
		b.order.MoveToBack(e)
	} else {
		if b.order.Len() >= bartzMemoryLimit {
			stale := b.order.Remove(b.order.Front()).(bartzPair)
			delete(b.index, stale)
			delete(b.dirty, stale)
			delete(w.memory, stale)
		}
		b.index[key] = b.order.PushBack(key)
	}
	b.revision++
	if b.persistent {
		b.dirty[key] = b.revision
	}
}

func (w *worldTrio) syncBartzMemory(ctx context.Context, now time.Time) {
	if w.notebook == nil {
		if w.qa || w.g.server.ID != 1 || !bartzMemoryEnabled() {
			return
		}
		w.initNotebook()
		if err := w.readBartzMemory(ctx); err != nil {
			// A missing optional table must never block world entry.
			w.initNotebook()
			slog.Warn("Bartz party memory limited to this session", "error", err)
		}
		w.notebook.next = now.Add(30 * time.Second)
		return
	}
	if !now.Before(w.notebook.next) {
		w.notebook.next = now.Add(30 * time.Second)
		w.flushBartzMemory(ctx)
	}
}

func (w *worldTrio) readBartzMemory(ctx context.Context) (err error) {
	rows, err := w.conn.QueryContext(ctx, "SELECT leader,member,samples,average,revision FROM public.bartz_party_memory ORDER BY revision DESC LIMIT $1", bartzMemoryLimit)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := rows.Close(); err == nil {
			err = closeErr
		}
	}()
	b := w.notebook
	for rows.Next() {
		var key bartzPair
		var stat bartzStat
		var rev int64
		if err = rows.Scan(&key.leader, &key.member, &stat.n, &stat.avg, &rev); err != nil {
			return err
		}
		b.revision = max(b.revision, rev)
		b.index[key] = b.order.PushFront(key)
		w.memory[key] = stat
	}
	if err = rows.Err(); err != nil {
		return err
	}
	b.persistent = true
	return nil
}

func (w *worldTrio) flushBartzMemory(ctx context.Context) {
	b := w.notebook
	if len(b.dirty) == 0 {
		return
	}
	q, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	if err := w.writeBartzMemory(q); err != nil {
		slog.Warn("Bartz memory save deferred", "error", err)
		return
	}
	clear(b.dirty)
}

func (w *worldTrio) writeBartzMemory(ctx context.Context) error {
	type record struct {
		Leader, Member, Samples int32
		Average                 float64
		Revision                int64
	}
	batch := make([]record, 0, len(w.notebook.dirty))
	for key, rev := range w.notebook.dirty {
		s := w.memory[key]
		batch = append(batch, record{key.leader, key.member, s.n, s.avg, rev})
	}
	data, err := json.Marshal(batch)
	if err != nil {
		return err
	}
	tx, err := w.conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `INSERT INTO public.bartz_party_memory(leader,member,samples,average,revision)
 SELECT r.* FROM jsonb_to_recordset($1::jsonb) AS r("Leader" integer,"Member" integer,"Samples" integer,"Average" float8,"Revision" bigint)
 JOIN public.interlude_characters l ON l.object_id=r."Leader"
 JOIN public.interlude_characters m ON m.object_id=r."Member"
 ON CONFLICT (leader,member) DO UPDATE SET samples=excluded.samples,average=excluded.average,revision=excluded.revision`, string(data))
	if err != nil {
		return err
	}
	if w.notebook.revision > bartzMemoryLimit {
		_, err = tx.ExecContext(ctx, `DELETE FROM public.bartz_party_memory WHERE (leader,member) IN
 (SELECT leader,member FROM public.bartz_party_memory ORDER BY revision DESC OFFSET $1)`, bartzMemoryLimit)
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}
