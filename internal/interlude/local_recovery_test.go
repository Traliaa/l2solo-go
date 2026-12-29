//go:build localdev && botworldtest

package interlude

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

const recoveryDB = "TEST_BOT_RECOVERY_DB"
const recoveryPhase = "L2SOLO_TEST_HUNT_PHASE"

func recoverySize() int {
	switch os.Getenv("TEST_BOT_RECOVERY_SIZE") {
	case "5000":
		return 5000
	case "24":
		return 24
	default:
		return 9
	}
}
func recoveryTeam(i, groups int) int {
	if i >= groups*3 {
		return i - groups*3
	}
	return i / 3
}

// Crash only the dedicated test subprocess. Do not run cleanup handlers
// or publish the result of the interrupted transaction in memory.
type commitCrash struct {
	phase string
	armed bool
}
type commitKey struct{}

func (c *commitCrash) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	if c.armed && strings.EqualFold(d.SQL, "commit") {
		if c.phase == "before" {
			os.Exit(81)
		}
		return context.WithValue(ctx, commitKey{}, true)
	}
	return ctx
}
func (c *commitCrash) TraceQueryEnd(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryEndData) {
	if c.phase == "after" && ctx.Value(commitKey{}) == true && d.Err == nil {
		os.Exit(82)
	}
}

func TestBotHuntRecovery(t *testing.T) {
	if phase := os.Getenv(recoveryPhase); phase != "" {
		runRecoveredHunt(t, phase)
		return
	}
	db := botWorldDB(t, recoveryDB)
	size := recoverySize()
	g := huntFixture(t, db, size/3+size%3, false)()
	placeHuntTeams(t, g, size/3)
	if _, err := db.ExecContext(t.Context(), "CREATE TABLE local_hunt_checkpoint (id boolean PRIMARY KEY CHECK(id), state bytea NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Minute)
	defer cancel()
	// Restart on the same database, with no fixture reseed or manual repair.
	for _, step := range []struct {
		phase string
		code  int
	}{{"after", 82}, {"before", 81}, {"checkpoint", 83}, {"resume", 0}} {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestBotHuntRecovery$", "-test.v")
		cmd.Env = append(os.Environ(), recoveryPhase+"="+step.phase)
		out, err := cmd.CombinedOutput()
		if ctx.Err() != nil || cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != step.code || step.code == 0 && (err != nil || !bytes.Contains(out, []byte("HUNT_RESUMED"))) {
			t.Fatalf("phase=%s err=%v output=%s", step.phase, err, out[max(0, len(out)-2048):])
		}
		t.Logf("phase=%s exit=%d", step.phase, step.code)
		if step.code == 0 {
			t.Log(string(out[max(0, len(out)-1700):]))
		}
	}
}

func runRecoveredHunt(t *testing.T, phase string) {
	t.Helper()
	ctx := t.Context()
	crash := &commitCrash{phase: phase}
	db := openBotWorldDB(t, recoveryDB, crash)
	g := huntFixture(t, db, 0, false)()
	size := recoverySize()
	recoveryGroups := size / 3
	configureHunt(g, recoveryGroups)
	w := localWorld{game: g, parties: make([]botParty, recoveryGroups)}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(w.enter(ctx))
	for i := range size % 3 {
		must(w.enterMember(ctx, &w.parties[i], fmt.Sprintf("localbot%ddps", recoveryGroups+i+1), "dps"))
	}
	if len(w.owned) != size || len(w.owners) != len(w.owned) {
		t.Fatal("missing or duplicate session")
	}
	if phase != "resume" {
		for i, s := range w.owned {
			want := int32(1)
			if phase == "after" {
				want = 0
			}
			// A pre-COMMIT pickup survives in the durable journal, unlike the new kill and potion.
			money := 7 * want
			if phase == "checkpoint" {
				money += 7
			}
			if s.selected.Xp != 100*int64(want) || s.selected.Sp != 10*want || s.count(57) != money || s.count(1060) != 20-want || position(s.selected) != g.mobiles[2*recoveryTeam(i, recoveryGroups)].point {
				t.Fatalf("checkpoint mismatch %s xp=%d sp=%d money=%d potions=%d", s.user, s.selected.Xp, s.selected.Sp, s.count(57), s.count(1060))
			}
		}
	}
	now := time.Now()
	if phase == "checkpoint" {
		for tick := 1; tick <= 300; tick++ {
			now = now.Add(100 * time.Millisecond)
			must(w.pulse(now))
			if tick%150 == 0 {
				state, err := w.captureHunt(now)
				must(err)
				_, err = db.ExecContext(ctx, "INSERT INTO local_hunt_checkpoint(id,state) VALUES(true,$1) ON CONFLICT(id) DO UPDATE SET state=excluded.state", state)
				must(err)
			}
		}
		os.Exit(83)
	}
	if phase == "resume" {
		var state []byte
		must(db.QueryRowContext(ctx, "SELECT state FROM local_hunt_checkpoint WHERE id").Scan(&state))
		var saved huntCheckpoint
		must(json.Unmarshal(state, &saved))
		// A stale inventory must not revive already collected drops.
		saved.Players[0].Coins++
		stale, err := json.Marshal(saved)
		must(err)
		if _, err = w.restoreHunt(stale); err != errCheckpoint {
			t.Fatal("stale snapshot accepted")
		}
		saved.Players[0].Coins--
		now, err = w.restoreHunt(state)
		must(err)
		restored, err := w.captureHunt(now)
		must(err)
		if !bytes.Equal(state, restored) {
			t.Fatal("restored hunt differs from checkpoint")
		}
		dead, combat, focused := 0, 0, 0
		for _, m := range saved.Monsters {
			if m.HP == 0 {
				dead++
			}
			if len(m.Hate) > 0 {
				combat++
			}
		}
		for _, p := range saved.Parties {
			if p.Focus != 0 {
				focused++
			}
		}
		t.Logf("restored bytes=%d mobs=%d dead=%d engaged=%d focused=%d drops=%d", len(state), len(saved.Monsters), dead, combat, focused, len(saved.Drops))

		fallen := make([]bool, len(saved.Monsters))
		for i, m := range saved.Monsters {
			fallen[i] = m.HP == 0
		}
		var kills int64
		targeted := make([]bool, recoveryGroups)
		for tick := 1; tick <= 3000; tick++ {
			now = now.Add(100 * time.Millisecond)
			must(w.pulse(now))
			for i, m := range g.mobiles {
				if !fallen[i] && m.hp == 0 {
					kills++
				}
				fallen[i] = m.hp == 0
			}
			for i := range w.parties {
				if w.parties[i].focus != nil {
					targeted[i] = true
				}
			}
			if tick%600 == 0 {
				xp, coins := make([]bool, recoveryGroups), make([]bool, recoveryGroups)
				for i, s := range w.owned {
					team := recoveryTeam(i, recoveryGroups)
					prev := saved.Players[i]
					progress := s.actor.progress.Load()
					if s.selected.Xp > prev.XP || progress != nil && progress.Xp > prev.XP {
						xp[team] = true
					}
					if s.count(57) > prev.Coins {
						coins[team] = true
					}
				}
				var targets, earned, looted, both int
				for i := range w.parties {
					if targeted[i] {
						targets++
					}
					if xp[i] {
						earned++
					}
					if coins[i] {
						looted++
					}
					if xp[i] && coins[i] {
						both++
					}
				}
				t.Logf("resume_tick=%d targeted=%d xp=%d loot=%d both=%d", tick, targets, earned, looted, both)
				if both == recoveryGroups {
					break
				}
			}
		}
		oldGround, newGround := int64(0), int64(0)
		for _, p := range saved.Drops {
			oldGround += int64(p.Count)
		}
		for _, p := range g.ground.items {
			newGround += int64(p.count)
		}
		users := w.owned
		must(w.close(ctx))
		gains := make([]int64, recoveryGroups)
		money := make([]int64, recoveryGroups)
		for i, s := range users {
			team := recoveryTeam(i, recoveryGroups)
			rows, e := g.q.InterludeCharacters(ctx, s.user)
			must(e)
			if len(rows) != 1 || rows[0].Xp < saved.Players[i].XP || rows[0].Sp < saved.Players[i].SP {
				t.Fatal("lost progress", s.user)
			}
			gains[team] += rows[0].Xp - saved.Players[i].XP
			items, e := g.q.ListInterludeItems(ctx, s.user)
			must(e)
			var adena int64
			for _, item := range items {
				if item.ItemID == 57 {
					adena += int64(item.Quantity)
				}
			}
			if adena < int64(saved.Players[i].Coins) || adena != int64(s.count(57)) {
				t.Fatal("recovered adena mismatch", s.user)
			}
			money[team] += adena - int64(saved.Players[i].Coins)
		}
		resumed := 0
		var collected int64
		for i := range recoveryGroups {
			collected += money[i]
			if gains[i] > 0 && money[i] > 0 {
				resumed++
			}
		}
		if collected+newGround+w.expiredAdena-saved.Expired != oldGround+7*kills {
			t.Fatal("unbalanced resumed loot", collected, oldGround, newGround, kills)
		}
		t.Logf("kills=%d collected=%d starting_ground=%d ending_ground=%d", kills, collected, oldGround, newGround)
		t.Logf("sessions=%d groups=%d new_xp_and_loot=%d", size, recoveryGroups, resumed)
		if resumed != recoveryGroups {
			t.Fatalf("only %d of %d groups resumed hunting", resumed, recoveryGroups)
		}
		if len(g.active)+len(g.chat)+db.Stats().InUse != 0 {
			t.Fatal("resources retained")
		}
		fmt.Println("HUNT_RESUMED")
		return
	}
	if phase != "before" && phase != "after" {
		t.Fatal("unexpected phase")
	}
	// Force identical mixed batches at two crash boundaries. Each participant
	// lands a lethal hit, consumes one potion and picks up a reserved pile.
	b := &w.writes
	b.at = now
	g.ground.items = map[int32]*pile{}
	for i, s := range w.owned {
		s.writes = b
		at := position(s.selected)
		for _, item := range s.bag() {
			if item.ItemID == 1060 {
				must(s.process(ctx, packet{0x14}.ints(item.ObjectID, 0)))
			}
		}
		n := &npc{point: at, hp: 10, maxHP: 10, data: &npcData{Type: "Monster", Level: 1}}
		n.data.Reward.XP, n.data.Reward.SP = 100, 10
		must(s.land(n, now, 10))
		id := int32(900000 + i)
		g.ground.items[id] = &pile{id: id, point: at, item: 57, count: 7, owner: s.actor.id, at: now, duration: time.Minute}
		must(s.pick(id, now))
		s.writes = nil
	}
	if len(b.kills) != len(w.owned) || len(b.pickups) != len(w.owned) || len(b.potions) != len(w.owned) {
		t.Fatal("incomplete crash batch")
	}
	crash.armed = true
	must(b.flush(ctx, g, 15*time.Second))
	t.Fatal("missed crash boundary")
}
