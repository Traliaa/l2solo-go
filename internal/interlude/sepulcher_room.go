// CT0 FourSepulchers.java and FourSepulchers.xml, ed70be1.
package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"l2solo/internal/storage"
)

var tombStarts = [4]point{{181632, -85587, -7218}, {179963, -88978, -7218}, {173217, -86132, -7218}, {175608, -82296, -7218}}
var tombBoxes = [4]point{{182074, -85579, -7216}, {180375, -88968, -7216}, {173218, -85703, -7216}, {175601, -81905, -7216}}

type tombSpawn struct {
	Hall    int   `xml:"sepulcherId,attr"`
	Wave    int   `xml:"wave,attr"`
	ID      int32 `xml:"npcId,attr"`
	X       int32 `xml:"x,attr"`
	Y       int32 `xml:"y,attr"`
	Z       int32 `xml:"z,attr"`
	Heading int32 `xml:"heading,attr"`
}

func (v tombSpawn) at() point { return point{v.X, v.Y, v.Z} }

func (p *gamePack) loadFirstRoom(root string, d *dwarfPack) error {
	var doc struct {
		Rows []tombSpawn `xml:"spawn"`
	}
	if err := readExtraDefinition(root, "scripts/ai/areas/ImperialTomb/FourSepulchers/FourSepulchers.xml", &doc); err != nil {
		return err
	}
	for _, v := range doc.Rows {
		if v.Wave < 1 || v.Wave > 8 {
			return fmt.Errorf("invalid tomb wave %d", v.Wave)
		}
		i := v.Hall - 1
		if i < 0 || i >= 4 || !d.sepulchers[i].includes(v.at()) || v.Heading < 0 || v.Heading > 65535 {
			return fmt.Errorf("invalid sepulcher spawn %+v", v)
		}
		if v.Wave > 2 {
			d.waves[i][v.Wave] = append(d.waves[i][v.Wave], v)
			continue
		}
		if v.Wave == 2 {
			if v.ID != 18141 {
				return fmt.Errorf("invalid beetle %d", v.ID)
			}
			d.secondRoom[i] = append(d.secondRoom[i], v)
			continue
		}
		d.firstRoom[i] = append(d.firstRoom[i], v)
	}
	for i, wave := range d.firstRoom {
		if err := d.validateWaves(i); err != nil {
			return err
		}
		counts := map[int32]int{}
		for _, v := range wave {
			counts[v.ID]++
		}
		if len(d.secondRoom[i]) != 10 || !d.sepulchers[i].includes(tombSecondBoxes[i]) || len(wave) != 15 || counts[18120] != 1 || counts[18132] != 4 || counts[18133] != 4 || counts[18137] != 6 || !d.sepulchers[i].includes(tombStarts[i]) || !d.sepulchers[i].includes(tombBoxes[i]) {
			return fmt.Errorf("invalid first room %d", i+1)
		}
	}
	for _, batch := range []string{"18100-18199.xml", "18200-18299.xml", "25300-25399.xml", "31400-31499.xml"} {
		defs, err := readXMLNPCBatch(filepath.Join(root, "data/stats/npcs", batch))
		if err != nil {
			return err
		}
		for _, def := range defs {
			switch def.ID {
			case 18150, 18158, 18166, 18171, 18177, 18185, 18187, 18195, 18196, 18197, 18198, 18199, 18212, 18220, 18221, 18222, 18223, 18226, 18227, 18232, 18256, 25339, 25342, 25346, 25349, 18120, 18132, 18133, 18137, 18141:
				// Devices and treasure chests need not pay XP or SP.
				a := def.Stats.Attack
				if (def.ID == 18120 || def.ID == 18132 || def.ID == 18133 || def.ID == 18137 || def.ID == 18141) && (def.Reward.XP <= 0 || def.Reward.SP <= 0) {
					return fmt.Errorf("missing tomb reward %d", def.ID)
				}
				if def.Type != "Monster" || (def.Level != 81 && !(def.ID == 18256 && def.Level == 85)) || !finitePositive(def.Stats.HP.Value) || !finitePositive(def.Stats.Defence.Magic) || !finitePositive(def.Stats.Defence.Physical) || !finitePositive(a.Power) || a.Speed <= 0 {
					return fmt.Errorf("invalid tomb monster %d", def.ID)
				}
				def.armed, err = p.monsterArmed(root, def.Equipment.RightHand)
				if err != nil {
					return err
				}
			case 31452, 31467, 31468:
				if def.Type != "Folk" {
					return fmt.Errorf("invalid tomb chest %d", def.ID)
				}
			default:
				continue
			}
			d.summons[def.ID] = def
		}
	}
	for _, id := range []int32{18120, 18132, 18133, 18137, 18141, 18158, 31452, 31467, 31468} {
		if d.summons[id] == nil {
			return fmt.Errorf("missing tomb npc %d", id)
		}
	}
	for _, waves := range d.waves {
		for _, wave := range waves {
			for _, v := range wave {
				if d.summons[v.ID] == nil {
					return fmt.Errorf("missing wave NPC %d", v.ID)
				}
			}
		}
	}
	return nil
}

// Membership is immutable for a visit. Dead is a mask in XML spawn order.
// Store timestamps and the actual key chest position, never live pointers.
type tombRecord struct {
	Late    tombWaves
	Second  tombSecond
	Members []int32
	Opens   int64
	Opened  bool
	Dead    uint16
	Key     *[3]int32
	Taken   bool
}
type tombRoom struct {
	spawnRound         int
	beetles            [10]*npc
	gateUntil          [6]atomic.Int64
	fleeAt             time.Time
	lateMobs           [9][60]*npc
	executioner, ghost *npc
	members            []int32
	zone               territory
	mu                 sync.Mutex
	hall               int
	until              time.Time
	rev                int
	state              tombRecord
	pending            map[*participant]point
	box, key           *npc
	mobs               [15]*npc
}

func newTombVisit(id int32, now time.Time) tombVisit {
	// Java delays by a whole number of minutes, retaining seconds.
	opens := now.Add(time.Duration(60-now.UTC().Minute()) * time.Minute)
	until := now.Add(50 * time.Minute).Truncate(time.Millisecond)
	r := &tombRoom{hall: int(id - 31921), until: until, pending: map[*participant]point{}, state: tombRecord{Opens: opens.UnixMilli()}}
	return tombVisit{manager: id, expires: until, room: r}
}

func (e *tombEntry) publish(r *tombRoom) {
	e.mu.Lock()
	defer e.mu.Unlock()
	r.members = slices.Clone(r.state.Members)
	e.rooms[r.hall] = r
}

func (g *Game) tombLanding(i int) (point, error) {
	origin := tombStarts[i]
	if g.geo == nil {
		return point{}, errRefused
	}
	if _, ok := g.geo.entrySurface(origin); !ok {
		return point{}, errRefused
	}
	for range 32 {
		at := point{origin.x + rand.Int32N(161) - 80, origin.y + rand.Int32N(161) - 80, origin.z}
		if distance3(origin, at) > 80 || !g.geo.canMoveToTarget(origin, at, geoPolicy{avoidObstructed: true, pathfinding: true}) {
			continue
		}
		if z, ok := g.geo.entrySurface(at); ok {
			at.z = z.z
			if g.dwarves.sepulchers[i].includes(at) {
				return at, nil
			}
		}
	}
	return origin, nil
}

func (g *Game) stageTomb(ctx context.Context, q *storage.Queries, v tombVisit) error {
	r := v.room
	if r == nil || v.tx == nil || len(v.actors) == 0 || g.server.ID <= 0 || r.hall < 0 || r.hall >= 4 || int(v.manager) != 31921+r.hall || !v.expires.Equal(r.until) {
		return errRefused
	}
	for _, a := range v.actors {
		at, err := g.tombLanding(r.hall)
		if err != nil {
			return err
		}
		r.zone = g.dwarves.sepulchers[r.hall]
		r.pending[a] = at
		r.state.Members = append(r.state.Members, a.id)
		n, err := q.SaveInterludePosition(ctx, storage.SaveInterludePositionParams{OwnerName: a.owner, ObjectID: a.id, PosX: at.x, PosY: at.y, PosZ: at.z})
		if err != nil {
			return err
		}
		if n != 1 {
			return errRefused
		}
	}
	if !r.valid(g.dwarves) {
		return errRefused
	}
	raw, err := json.Marshal(r.state)
	if err != nil {
		return err
	}
	// Only admission is serialized per world. Check all four durable rosters
	// after acquiring the lock, including visits held by a previous process.
	if _, err = v.tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(620, $1::integer)", g.server.ID); err != nil {
		return err
	}
	res, err := v.tx.ExecContext(ctx, `INSERT INTO public.four_sepulchers AS f(server_id,manager,expires_ms,visit)
 SELECT $1,$2,$3,$4::jsonb WHERE NOT EXISTS (
 SELECT FROM public.four_sepulchers x WHERE x.server_id=$1 AND x.expires_ms>extract(epoch FROM clock_timestamp())*1000
 AND (x.manager=$2 OR EXISTS (SELECT FROM jsonb_array_elements(x.visit->'Members') m(id)
 WHERE ($4::jsonb->'Members') @> jsonb_build_array(m.id))))
 ON CONFLICT(server_id,manager) DO UPDATE SET expires_ms=excluded.expires_ms,visit=excluded.visit,revision=0
 WHERE f.expires_ms<=extract(epoch FROM clock_timestamp())*1000`, g.server.ID, v.manager, r.until.UnixMilli(), string(raw))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errTombTaken
	}
	return nil
}

func (g *Game) initTombs(ctx context.Context, now time.Time) (err error) {
	if g.dwarves == nil || len(g.dwarves.managers) != 4 || len(g.dwarves.gatePages) != 20 || len(g.dwarves.ghostPages) != 6 {
		return nil
	}
	for i := range 4 {
		if err := g.dwarves.validateWaves(i); err != nil {
			return err
		}
	}
	e := &g.sepulcherEntry
	rows, err := g.db.QueryContext(ctx, `SELECT manager,expires_ms,revision,visit FROM public.four_sepulchers
 WHERE server_id=$1 AND expires_ms>$2 ORDER BY manager`, g.server.ID, now.UnixMilli())
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var manager int32
		var end int64
		var raw []byte
		r := &tombRoom{}
		if err := rows.Scan(&manager, &end, &r.rev, &raw); err != nil {
			return err
		}
		r.hall = int(manager - 31921)
		r.until = time.UnixMilli(end)
		if err := json.Unmarshal(raw, &r.state); err != nil {
			return err
		}
		if !r.valid(g.dwarves) || e.claim(now, r.visit()) == nil {
			return errors.New("invalid or conflicting tomb visit")
		}
		r.zone = g.dwarves.sepulchers[r.hall]
		e.publish(r)
		g.syncTombNPCs(r, now)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	e.stage = g.stageTomb
	return nil
}
func (r *tombRoom) visit() tombVisit {
	v := tombVisit{manager: int32(r.hall + 31921), expires: r.until}
	for _, id := range r.state.Members {
		v.actors = append(v.actors, &participant{id: id})
	}
	return v
}
func (r *tombRoom) valid(d *dwarfPack) bool {
	st := r.state
	if r.hall < 0 || r.hall >= 4 || len(st.Members) == 0 || len(st.Members) > 9 || st.Opens <= 0 || st.Opens >= r.until.UnixMilli() || st.Dead >= 1<<15 || !st.Opened && st.Dead != 0 || st.Taken && st.Key == nil {
		return false
	}
	start := r.until.Add(-50 * time.Minute)
	if start.UTC().Minute() < 55 || st.Opens != start.Add(time.Duration(60-start.UTC().Minute())*time.Minute).UnixMilli() || len(d.firstRoom[r.hall]) != 15 {
		return false
	}
	for i, id := range st.Members {
		if id <= 0 || slices.Contains(st.Members[:i], id) {
			return false
		}
	}
	for i, v := range d.firstRoom[r.hall] {
		if v.ID == 18120 && (st.Dead&(1<<i) != 0) != (st.Key != nil) {
			return false
		}
	}
	if !st.validSecond(r.until, d, r.hall) || !st.validLate(r.until, d, r.hall) {
		return false
	}
	return st.Key == nil || d.sepulchers[r.hall].includes(point{st.Key[0], st.Key[1], st.Key[2]})
}

// Per-hall lock held by caller. CAS rejects a delayed event from an older
// visit even if another party now occupies this hall.
func (r *tombRoom) save(ctx context.Context, tx *sql.Tx, server int32, next tombRecord) error {
	raw, err := json.Marshal(next)
	if err != nil {
		return err
	}
	res, err := tx.ExecContext(ctx, `UPDATE public.four_sepulchers SET revision=revision+1,visit=$1::jsonb
 WHERE server_id=$2 AND manager=$3 AND revision=$4 AND expires_ms=$5
 AND expires_ms>extract(epoch FROM clock_timestamp())*1000`, string(raw), server, 31921+r.hall, r.rev, r.until.UnixMilli())
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errRefused
	}
	return nil
}

func (g *Game) tombCommitted(parent context.Context, v tombVisit) (bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), 2*time.Second)
	defer cancel()
	tx, err := g.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(620, $1::integer)", g.server.ID); err != nil {
		return false, err
	}
	raw, err := json.Marshal(v.room.state.Members)
	if err != nil {
		return false, err
	}
	var committed bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT FROM public.four_sepulchers
 WHERE server_id=$1 AND manager=$2 AND expires_ms=$3 AND visit->'Members'=$4::jsonb)`,
		g.server.ID, v.manager, v.expires.UnixMilli(), string(raw)).Scan(&committed)
	return committed, err
}
