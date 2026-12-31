package interlude

import (
	"context"
	"fmt"
	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/storage"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCareerWorld(t *testing.T) {
	socket := os.Getenv("LW_TEST_SOCKET")
	if !strings.HasPrefix(socket, "/tmp/ct0-professions.") || filepath.Dir(socket) != "/tmp" || strings.ContainsAny(socket, " \t\n\\'") || os.Getenv("TEST_CT0_0127") == "" {
		t.Skip("requires isolated professions lab")
	}
	t.Setenv("TEST_QUEST404_DB", "host="+socket+" user=postgres dbname=postgres sslmode=disable")
	t.Setenv("CT0_REQUIRE_JSON", "1")
	t.Setenv("CT0_PROFESSIONS_DIR", os.Getenv("LW_TRIAL_FIXTURES"))
	t.Setenv("CT0_ADVANCED_DIR", "")
	t.Setenv("CT0_QUEST212_DIR", os.Getenv("TEST_QUEST212_PAGES"))
	t.Setenv("CT0_QUEST402_DIR", os.Getenv("TEST_QUEST402_PAGES"))
	p := professionListenerPack(t)
	if p.dwarves != nil && p.dwarves.pages[15] != nil && p.dwarves.pages[19] != nil && p.dwarves.pages[20] != nil {
		t.Run("pasture", func(t *testing.T) { checkPasture(t, p) })
	}
	t.Run("training", func(t *testing.T) { checkProfessionTraining(t, p) })
	t.Run("destroyItem", func(t *testing.T) { checkDestroyItem(t, p) })
	t.Run("partyMeat", func(t *testing.T) { checkPartyMeat(t, p) })
	t.Run("macros", func(t *testing.T) { checkMacroWorld(t, p) })
	t.Run("partyWorld", func(t *testing.T) { checkPartyWorld(t, p) })
	t.Run("petBattle", func(t *testing.T) { checkPetBattle(t, p) })
	t.Run("petCare", func(t *testing.T) { checkPetCare(t, p) })
	t.Run("petGrowth", func(t *testing.T) { checkPetGrowth(t, p) })
	t.Run("petRestart", func(t *testing.T) { checkPetRestart(t, p) })
	scenarios := []string{"foul", "loss", "petDeath", "interference", "foreignPet", "unsubscribed", "resurrection", "expiredOffer", "peerRevive", "wind", "stars", "twilight"}
	for index := 1; index <= 98+len(scenarios); index++ {
		key, name := index, fmt.Sprint(index)
		if index > 98 {
			key, name = 14, scenarios[index-99]
		}
		if key > 52 && key < 70 {
			continue
		}
		var r pr.Second
		class, level := pr.Parent(key), 40
		if key >= 70 {
			class, level = p.careers.sagas[key].From, 76
		} else {
			for _, route := range pr.Routes(class) {
				if route.Class == key {
					r = route
				}
			}
			if r.Class == 0 {
				continue
			}
		}
		t.Run(name, func(t *testing.T) {
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			ctx, open, db, c := quest404Database(t)
			pos := p.classes[0].points[0]
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=$6,pos_x=$3,pos_y=$4,pos_z=$5 WHERE object_id=$1", c.id, p.experience.ToLevel[level], pos.x, pos.y, pos.z, class)
			must(err)
			if key == 5 {
				seedTravelOverlap(t, ctx, db, c.id, p)
			}
			conn := open()
			g := &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}
			var s *play
			defer func() {
				if s != nil {
					s.leave()
				}
			}()
			login := func() {
				if s != nil {
					s.leave()
				}
				s = &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				if s.career == nil {
					t.Fatal("not in world")
				}
			}
			login()
			give := func(item, qty int) {
				t.Helper()
				must(s.exchange(func(ctx context.Context, q *storage.Queries) error { return s.give(ctx, q, int32(item), int32(qty)) }))
			}
			if key >= 70 {
				id := key
				funds := 100000
				if extra := p.careers.sagas[id].Item[11]; extra == 6480 || extra == 6482 {
					funds = 20000000
				}
				give(57, funds)
				careerSagaPath(t, s, id, func() *play { login(); return s })
				login()
				if int(s.selected.ClassID) != p.careers.sagas[id].To || s.journal[id] != -1 || s.progress(id).Bag[6622] != 1 {
					t.Fatal("saga", s.progress(id))
				}
				return
			}
			give(57, 100000)
			give(1341, 1000)
			for j, id := range r.Quests {
				mark := r.Proofs()[j]
				if id == 230 {
					petItem := int32(collarID)
					if trial, ok := hatchlingCases[name]; ok {
						petItem = trial.flute
					}
					give(int(petItem), 1)
					for _, x := range s.bag() {
						if x.ItemID == petItem {
							must(s.process(ctx, packet{0x14}.ints(x.ObjectID, 0)))
						}
					}
					if s.pet.id == 0 {
						t.Fatal("missing pet", petItem)
					}
				}
				path, err := os.ReadFile(filepath.Join(socket, fmt.Sprintf("path-%d-%d", class, id)))
				must(err)
				relogged := false
				for i, line := range strings.Split(string(path), "\n") {
					var kind, action string
					var npcID int32
					var roll, weapon int
					if n, _ := fmt.Sscan(line, &kind, &npcID, &roll, &weapon, &action); n < 4 {
						t.Fatal(line)
					}
					s.pathDraw = func(n int) int { return roll * n / 100 }
					if weapon > 0 && int(s.dutyHand()) != weapon {
						for _, v := range s.bag() {
							if int(v.ItemID) == weapon {
								must(s.process(ctx, packet{0x14}.ints(v.ObjectID, 0)))
								break
							}
						}
					}
					switch kind {
					case "onTalk", "onEvent":
						cmd := "Script " + p.careers.scripts[id]
						if kind == "onTalk" {
							if key == 5 && (id == 212 && npcID == 30311 && s.journal[6] == 2 || id == 217 && npcID == 30154 && s.journal[7] == 2) {
								checkTravelOverlap(t, s, npcID)
							}
							careerVisit(t, s, npcID)
						} else {
							cmd += " " + action
						}
						if !hasBypass(s.page, cmd) {
							t.Fatalf("step %d missing %s at %d stage %d bag %v", i, cmd, npcID, s.journal[id], s.progress(id).Bag)
						}
						must(s.process(ctx, packet{0x21}.text(cmd)))
					case "onKill", "onAttack":
						if id == 227 && npcID == 27129 && kind == "onKill" {
							checkScriptFight(t, s, 27129, 30732)
						}
						careerStrike(t, s, npcID, kind == "onKill")
						if index > 98 && npcID == 27102 && kind == "onAttack" {
							// Shared pack, separate Games. Respawn the opponent after each partial route.
							opponent := s.visible[s.target]
							defer func() {
								now := time.Now()
								opponent.health(now, opponent.maxHP)
								opponent.health(now.Add(opponent.respawn), 0)
							}()
							if name == "interference" || name == "foreignPet" {
								checkInterference(t, s, string(path), name == "foreignPet")
								return
							}
							if name == "unsubscribed" {
								checkPetDeath(t, s, opponent, 3)
								give(collarID, 1)
								checkWolfExpiry(t, s, func() *play { login(); return s }, true)
								return
							}
							if trial, ok := hatchlingCases[name]; ok {
								checkPetDeath(t, s, opponent, 3)
								login()
								if s.career.pet.xp.current != trial.after || s.career.pet.xp.before != trial.before {
									t.Fatal("hatchling XP after login")
								}
								checkPeerWolfRevival(t, s, func() *play { login(); return s })
								login()
								if s.count(trial.flute) != 1 || s.progress(230).Vars["Almors"] != 3 {
									t.Fatal("flute or duel status")
								}
								return
							}
							checkDuelRetry(t, s, name)
							switch name {
							case "peerRevive":
								checkPeerWolfRevival(t, s, func() *play { login(); return s })
								login()
								if s.count(collarID) != 1 || s.progress(230).Vars["Almors"] != 4 {
									t.Fatal("owner state after resurrection")
								}
								return
							case "expiredOffer":
								give(wolfScroll, 1)
								checkExpiredOffer(t, s)
								login()
								if s.count(collarID) != 0 || s.count(wolfScroll) != 0 || s.pet.id != 0 || s.progress(230).Vars["Almors"] != 4 {
									t.Fatal("expired wolf returned")
								}
								return
							case "resurrection":
								give(wolfScroll, 4)
								checkWolfRevival(t, s)
								login()
								if s.count(wolfScroll) != 1 || s.count(collarID) != 1 {
									t.Fatal("inventory after resurrection")
								}
							case "petDeath":
								give(collarID, 1)
								checkWolfExpiry(t, s, func() *play { login(); return s }, false)
							default:
								login()
							}
							expected := 5
							if name == "loss" || name == "petDeath" || name == "resurrection" {
								expected = 4
							}
							if s.progress(230).Vars["Almors"] != expected || s.count(3364) != 0 || s.count(3336) != 0 {
								t.Fatal("relogin", s.progress(230))
							}
							careerVisit(t, s, 30635)
							must(s.process(ctx, packet{0x21}.text("Script "+p.careers.scripts[230])))
							if s.page == "" || s.page != p.careers.pages[p.careers.scripts[230]][fmt.Sprintf("30635-%02d.htm", expected+1)] {
								t.Fatal("wrong outcome page")
							}
							return
						}
					default:
						t.Fatal(line)
					}
					if id == 227 && npcID == 27129 && kind == "onKill" && len(s.career.fights) != 0 {
						t.Fatal("fight retained after death")
					}
					if id == 229 && npcID == 27101 && kind == "onAttack" || id == 232 && action == "30643-02.htm" {
						k := careerTimer{id, "f_orc_despawn"}
						if id == 229 {
							k.name = "zeruel_despawn"
						}
						timer, ok := s.career.timers[k]
						if !ok || s.career.objects[timer.source] != id {
							t.Fatal("missing timer", k)
						}
						must(s.careerTick(timer.due.Add(-1)))
						if s.career.objects[timer.source] != id {
							t.Fatal("early despawn")
						}
						must(s.careerTick(timer.due))
						if s.career.objects[timer.source] != 0 {
							t.Fatal("still present", k)
						}
					}
					if !relogged && s.progress(id).Bag[3292] == 99 {
						login()
						if s.progress(id).Bag[3292] != 99 {
							t.Fatal("lost fangs")
						}
						relogged = true
					}
				}
				login()
				if id == 223 && !relogged || s.journal[id] != -1 || s.progress(id).Bag[mark] != 1 {
					t.Fatal("completion", s.progress(id))
				}
			}
			switch key {
			case 5, 20, 33, 46:
				proofs := r.Proofs()
				setLevel := func(level int) {
					t.Helper()
					s.leave()
					s = nil
					_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2 WHERE object_id=$1", c.id, p.experience.ToLevel[level])
					must(err)
					login()
					if int(s.base().level) != level {
						t.Fatal("wrong transfer level", s.base().level)
					}
				}
				setLevel(39)
				submitTransfer(t, s, r)
				if int(s.selected.ClassID) != class || s.page != p.careers.pages[r.Script()][r.Response(39, s.progress(0).Bag)] {
					t.Fatal("early transfer or wrong low-level page")
				}
				setLevel(40)
				// Last mark disappears in storage after the inventory snapshot.
				res, err := db.ExecContext(ctx, "DELETE FROM interlude_items WHERE character_id=$1 AND item_id=$2", c.id, proofs[2])
				must(err)
				rows, err := res.RowsAffected()
				must(err)
				if rows != 1 {
					t.Fatal("missing last mark")
				}
				submitTransfer(t, s, r)
				if int(s.selected.ClassID) != class || s.page == p.careers.pages[r.Script()][r.Response(40, s.progress(0).Bag)] {
					t.Fatal("reported success after failed debit")
				}
				login()
				if int(s.selected.ClassID) != class || s.count(8870) != 0 || s.count(int32(proofs[0])) != 1 || s.count(int32(proofs[1])) != 1 || s.count(int32(proofs[2])) != 0 {
					t.Fatal("partial transfer after reconnect")
				}
				submitTransfer(t, s, r)
				if s.page != p.careers.pages[r.Script()][r.Response(40, s.progress(0).Bag)] {
					t.Fatal("wrong missing-mark page after reconnect")
				}
				give(proofs[2], 1)
				login()
			}
			careerTransfer(t, s, r)
			login()
			if int(s.selected.ClassID) != key || s.count(8870) != 15 {
				t.Fatal("transfer", s.selected.ClassID, s.count(8870))
			}
		})
	}
}
func careerTransfer(t *testing.T, s *play, r pr.Second) {
	t.Helper()
	cmd := submitTransfer(t, s, r)
	if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
		t.Fatal(err)
	}
	for _, item := range r.Proofs() {
		if s.count(int32(item)) != 0 {
			t.Fatal("mark retained", item)
		}
	}
}

func submitTransfer(t *testing.T, s *play, r pr.Second) string {
	t.Helper()
	master := map[string]int32{"ElfHumanFighterChange2": 30109, "ElfHumanWizardChange2": 30115, "ElfHumanClericChange2": 30120, "DarkElfChange2": 30195, "OrcChange2": 30513}[r.Script()]
	careerVisit(t, s, master)
	prefix := "Script " + r.Script()
	click := func(cmd string) {
		t.Helper()
		if !hasBypass(s.page, cmd) {
			t.Fatal("missing command", cmd)
		}
		if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
			t.Fatal(err)
		}
	}
	click(prefix)
	pages := s.game.careers.pages[r.Script()]
	type link struct {
		page string
		path []string
	}
	queue := []link{{r.Entry(), nil}}
	seen := map[string]bool{}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur.page] {
			continue
		}
		seen[cur.page] = true
		for i := range 53 {
			cmd := fmt.Sprintf("%s %d", prefix, i)
			if r.Action(i) && hasBypass(pages[cur.page], cmd) {
				for _, c := range cur.path {
					click(c)
				}
				click(cmd)
				return cmd
			}
		}
		for k := range pages {
			cmd := prefix + " " + k
			if hasBypass(pages[cur.page], cmd) {
				queue = append(queue, link{k, append(append([]string{}, cur.path...), cmd)})
			}
		}
	}
	t.Fatal("no master action")
	return ""
}
func careerStrike(t *testing.T, s *play, id int32, lethal bool) {
	t.Helper()
	now := time.Now()
	try := func(n *npc) bool {
		if n.data.ID != id {
			return false
		}
		if n.health(now, 0) == 0 && n.respawn > 0 {
			n.mu.Lock()
			revive := n.revive
			n.mu.Unlock()
			n.health(revive, 0)
		}
		if n.health(now, 0) <= 0 {
			return false
		}
		a, ok := huntApproach(s.game.geo, n)
		if !ok {
			pos := n.location()
			limit := int32(160)
			if id >= 27102 && id <= 27107 {
				limit = 32
			}
			for dx := -limit; dx <= limit && !ok; dx += 16 {
				for dy := -limit; dy <= limit; dy += 16 {
					b := point{pos.x + dx, pos.y + dy, pos.z}
					h, valid := s.game.geo.nearest(b)
					if !valid || h.mask == 0 {
						continue
					}
					b.z = h.z
					if distance3(pos, b) <= 200 && s.game.geo.canSeeTarget(b, pos) {
						a, ok = b, true
						break
					}
				}
			}
		}
		if !ok {
			return false
		}
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
		s.actor.here.Store(&presence{a, s.base().level})
		if err := s.syncNPCs(); err != nil || s.visible[n.id] != n {
			t.Fatal("visibility", id, err)
		}
		damage := int32(1)
		if lethal {
			damage = n.maxHP
		}

		if id >= 27102 && id <= 27107 {
			s.pet.pos = a
			s.target = n.id
			if err := s.process(s.ctx, packet{0x45}.ints(16, 0).bytes(0)); err != nil {
				t.Fatal(err)
			}
			attack := &s.career.attack
			if attack.hit.IsZero() && !attack.ready.IsZero() {
				if err := s.careerTick(attack.ready); err != nil {
					t.Fatal(err)
				}
			}
			if attack.hit.IsZero() {
				t.Fatal("no pet attack", id, a, n.location(), n.point, s.pet.template.npc.Stats.Attack)
			}
			// Evaluate regeneration at the same instant on both sides of the tick.
			due := attack.hit
			before := due.Add(-1)
			hp := n.health(before, 0)
			if err := s.landFrom(n, now, hp, false, nil, s.pet.id+1); err != errRefused || n.health(now, 0) != hp {
				t.Fatal("foreign pet", err)
			}
			if err := s.careerTick(before); err != nil || attack.hit != due || n.health(before, 0) != hp {
				t.Fatal("early hit", err)
			}
			for range 5000 {
				if err := s.careerTick(attack.hit); err != nil {
					t.Fatal(err)
				}
				if !lethal || n.health(now, 0) == 0 {
					if err := s.process(s.ctx, packet{0x45}.ints(17, 0).bytes(0)); err != nil {
						t.Fatal(err)
					}

					return true
				}
				if err := s.careerTick(attack.ready); err != nil || attack.hit.IsZero() {
					t.Fatal("pet attack stopped", err)
				}
			}
			t.Fatal("pet did not finish duel")
		}
		if err := s.land(n, now, damage); err != nil {
			t.Fatal("land", id, err)
		}
		if lethal && len(s.trialKills) != 0 {
			// The world normally applies the committed kill XP before the
			// delayed trial checks the character level against storage.
			if award := s.actor.progress.Load(); award != nil && award.Xp > s.selected.Xp {
				if err := s.updateLife(now); err != nil {
					t.Fatal("kill XP", id, err)
				}
			}
			if err := s.trialKillTick(now.Add(2500 * time.Millisecond)); err != nil {
				t.Fatal("trial kill credit", id, err)
			}
		}
		return true
	}
	for n := range s.career.objects {
		if try(n) {
			return
		}
	}
	for _, cell := range s.game.npcs {
		for _, n := range cell {
			if try(n) {
				return
			}
		}
	}
	for n := range s.career.objects {
		t.Log("live", n.data.ID, n.location(), n.maxHP)
	}
	for _, cell := range s.game.npcs {
		for _, n := range cell {
			if n.data.ID == id {
				t.Log("static", n.location(), n.maxHP)
			}
		}
	}
	t.Fatal("no reachable monster", id, s.dutyHand())
}
func careerSagaPath(t *testing.T, s *play, id int, reload func() *play) {
	q := s.game.careers.sagas[id]
	talk := func(i int, steps ...string) {
		t.Helper()
		careerVisit(t, s, int32(q.NPC[i]))
		for _, step := range append([]string{""}, steps...) {
			cmd := strings.TrimSpace("Script " + s.game.careers.scripts[id] + " " + step)
			if !hasBypass(s.page, cmd) {
				t.Fatalf("missing %s at npc %d stage %d", cmd, q.NPC[i], s.journal[id])
			}
			if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
				t.Fatal(err)
			}
			if step == "0-2" {
				xp := s.selected.Xp
				if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil || s.selected.Xp != xp || s.count(6622) != 1 {
					t.Fatal("repeated saga reward", err)
				}
			}
		}
	}
	talk(0, "0-1", "accept")
	if id == 70 {
		if err := s.process(s.ctx, packet{0x64}.ints(int32(id))); err != nil {
			t.Fatal(err)
		}
		if s.journal[id] != 0 || s.progress(id).Bag[q.Item[10]] != 0 {
			t.Fatal("abort", s.progress(id))
		}
		talk(0, "0-1", "accept")
	}
	talk(2, "2-1")
	talk(1, "1-3")
	sagaIce(t, s)
	if q.Item[11] != 0 {
		if q.Item[11] == 7546 {
			sagaMeat(t, s)
		} else {
			sagaFish(t, s, int32(q.Item[11]))
		}
		s = reload()
		if s.count(int32(q.Item[11])) != 1 {
			t.Fatal("saga supply lost")
		}
	}
	talk(1, "1-4")
	talk(2, "2-2")
	talk(5, "5-1")
	for i := range 10 {
		careerStrike(t, s, int32(27214+i%3), true)
	}
	talk(6, "6-1")
	talk(7, "7-1")
	careerStrike(t, s, int32(q.Mob[0]), true)
	talk(7, "7-2")
	talk(3, "3-5", fmt.Sprintf("3-%d", 6+id%2))
	sagaStone(t, s, id)
	s = reload()
	if s.count(7081) != 1 {
		t.Fatal("lost stone")
	}
	talk(3, "3-8")
	if s.count(7081) != 0 || s.count(7080) != 0 || q.Item[11] != 0 && s.count(int32(q.Item[11])) != 0 {
		t.Fatal("unused saga supplies")
	}
	talk(8, "8-1")
	talk(11, "11-9")
	s.pathDraw = func(n int) int { return n - 1 }
	for range 176 {
		careerStrike(t, s, 21646, true)
	}
	careerStrike(t, s, int32(q.Mob[1]), true)
	talk(9, "9-1")
	talk(10, "10-1")
	checkScriptFight(t, s, int32(q.Mob[2]), int32(q.NPC[4]))
	for range 15 {
		careerStrike(t, s, int32(q.Mob[2]), false)
	}
	talk(4, "4-1", "4-3")
	talk(10, "10-2")
	talk(0, "0-2")
}

func careerVisit(t *testing.T, s *play, id int32) {
	t.Helper()
	for n := range s.career.objects {
		if n.data.ID != id {
			continue
		}
		a := n.location()
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = a.x, a.y, a.z
		s.actor.here.Store(&presence{a, s.base().level})
		if err := s.syncNPCs(); err != nil {
			t.Fatal(err)
		}
		s.target = 0
		for range 2 {
			if err := s.process(s.ctx, packet{4}.ints(n.id, a.x, a.y, a.z).bytes(0)); err != nil {
				t.Fatal(err)
			}
		}
		if s.pageSource != n {
			t.Fatal("temporary menu", id)
		}
		return
	}
	advancedVisit(t, s, id)
}

func checkDuelRetry(t *testing.T, s *play, scenario string) {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	n := s.visible[s.target]
	if n == nil || n.data.ID != 27102 || s.count(3361) != 1 || s.count(3353) != 1 {
		t.Fatal("not in duel", s.progress(230))
	}
	if s.career.worlds[230]["deathListener"] != nil {
		t.Fatal("NPC subscribed as player")
	}
	now := time.Now()
	must(s.land(n, now, 1))
	must(s.land(n, now, 1))
	if n.health(now, 0) != 0 || s.count(3362) != 1 || s.count(3361) != 0 || s.count(3364) != 0 || s.progress(230).Vars["Almors"] != 5 {
		t.Fatal("foul", n.health(now, 0), s.progress(230))
	}
	if scenario == "foul" {
		return
	}
	careerVisit(t, s, 30635)
	for _, choice := range []string{"", " 30635-02.htm", " 30635-04.htm"} {
		cmd := "Script " + s.game.careers.scripts[230] + choice
		if !hasBypass(s.page, cmd) {
			t.Fatal("missing retry", cmd)
		}
		must(s.process(s.ctx, packet{0x21}.text(cmd)))
	}
	if s.count(3360) != 1 || s.count(3362) != 0 || s.count(3353) != 0 {
		t.Fatal("retry", s.progress(230))
	}
	careerStrike(t, s, 27102, false)
	n = s.visible[s.target]
	if s.count(3361) != 1 || s.progress(230).Vars["Almors"] != 3 {
		t.Fatal("no rematch")
	}
	if scenario == "petDeath" || scenario == "resurrection" || scenario == "expiredOffer" || scenario == "peerRevive" {
		checkPetDeath(t, s, n, 4)
		return
	}
	// Supply a lethal incoming hit through the regular monster response tick.
	n.mu.Lock()
	n.victim, n.hit, n.amount = s.actor, now, int32(s.health)+1
	n.mu.Unlock()
	must(s.respond(n, now))
	if s.health != 0 || s.progress(230).Vars["Almors"] != 4 || s.count(3363) != 0 || s.count(3364) != 0 {
		t.Fatal("loss", s.health, s.progress(230))
	}
}
