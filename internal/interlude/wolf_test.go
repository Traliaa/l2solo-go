package interlude

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func TestWolfWorld(t *testing.T) {
	root := os.Getenv("TEST_CT0_419")
	if root == "" {
		t.Skip("requires private wolf pack")
	}
	p, err := loadGamePack(root, "")
	if err != nil || p.wolf == nil {
		t.Fatal(err)
	}
	if (os.Getenv("CT0_PROFESSIONS_DIR") != "") != (p.careers != nil) {
		t.Fatal("unexpected professions mode")
	}
	if p.wolf.correct != [14]int32{4, 2, 2, 1, 3, 5, 4, 1, 5, 3, 4, 2, 4, 3} {
		t.Fatal("answer mapping", p.wolf.correct)
	}
	counts := map[int32]int{}
	for _, n := range p.mobiles {
		counts[n.data.ID]++
	}
	for id, want := range map[int32]int{20025: 78, 20034: 79, 20103: 20, 20105: 34, 20106: 24, 20108: 16, 20308: 30, 20403: 26, 20460: 22, 20466: 52, 20474: 36, 20476: 55, 20478: 48, 20508: 32} {
		if counts[id] != want {
			t.Fatal(id, counts[id])
		}
	}
	for race, class := range []int32{0, 18, 31, 44, 53} {
		t.Run(fmt.Sprint(class), func(t *testing.T) {
			ctx, open, db, c := quest404Database(t)
			must := func(err error) {
				t.Helper()
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,class_id=$3 WHERE object_id=$1", c.id, p.experience.ToLevel[15], class)
			must(err)
			var s *play
			login := func() {
				t.Helper()
				if s != nil {
					s.leave()
				}
				s = &play{game: &Game{gamePack: p, db: db, q: storage.New(db)}, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}, visible: map[int32]*npc{}}
				must(s.list(ctx))
				must(s.process(ctx, packet{13}.ints(0)))
				must(s.process(ctx, packet{3}))
				t.Cleanup(s.leave)
				if !s.inside || int(s.base().race) != race {
					t.Fatal("login", s.base().race)
				}
			}
			login()
			click := func(cmd string) { t.Helper(); must(s.process(ctx, packet{0x21}.text(cmd))) }
			answer := func(cmd string) {
				t.Helper()
				if !hasBypass(s.page, wolfScript+cmd) {
					t.Fatal(cmd, s.wolfState(), s.page)
				}
				click(wolfScript + cmd)
			}
			talk := func(id int32, steps ...string) {
				t.Helper()
				if id == 30091 {
					visitEllie(t, s)
				} else {
					visitQuestNPC(t, s, id)
				}
				click("Script")
				if id == 30091 && hasBypass(s.page, wolfScript+"talk") {
					answer("talk")
				}
				for _, step := range steps {
					answer(step)
				}
			}
			start := func() {
				t.Helper()
				talk(30731, "30731-03.htm", "task")
				if s.count(3418+int32(race)) != 1 {
					t.Fatal(s.wolfState())
				}
			}
			start()
			must(s.process(ctx, packet{0x64}.ints(419)))
			login()
			if s.wolfState() != (wolfState{}) {
				t.Fatal("cancel")
			}
			start()
			var mobs []int32
			for id, r := range wolfHunts {
				if int(r) == race {
					mobs = append(mobs, id)
				}
			}
			for i := range 51 {
				n := visitQuestNPC(t, s, mobs[i%len(mobs)])
				must(s.land(n, time.Now(), n.maxHP))
				must(s.land(n, time.Now(), n.maxHP))
				n.health(time.Now().Add(time.Hour), 0)
				if s.count(3423+int32(race)) != int32(min(50, i+1)) {
					t.Fatal("hunt", i, s.wolfState())
				}
				if i == 24 {
					login()
				}
			}
			talk(30731, "30731-12.htm")
			visitAll := func() {
				t.Helper()
				talk(30091, "30091-02.htm")
				talk(30091, "30091-02.htm")
				login()
				talk(30256, "30256-02.htm", "30256-03.htm")
				talk(30072, "30072-02.htm")
				if s.journal[419] != 9 {
					t.Fatal("visits", s.wolfState())
				}
			}
			for attempt := range 2 {
				visitAll()
				talk(30731, "test")
				asked := map[int32]bool{}
				for i := range 10 {
					state := s.wolfState()
					q := wolfQuestion(state.stage)
					if state.stage < wolfQuiz || asked[q] || strings.Contains(s.page, wolfScript+"right") {
						t.Fatal("question", state)
					}
					asked[q] = true
					if i == 4 {
						login()
						talk(30731)
						if s.wolfState() != state {
							t.Fatal("resume")
						}
					}
					choice := p.wolf.correct[q]
					if attempt == 0 && i == 0 {
						choice = choice%5 + 1
					}
					cmd := wolfAnswer(q, choice)
					if i == 9 && attempt == 1 && race == 4 && p.knightPages != nil {
						raceFinish(t, ctx, open(), db, open(), c, func(conn *sql.DB) (bool, error) {
							return c.applyWolf(ctx, conn, &p, state, wolfEvent{npc: 30731, action: cmd})
						})
						login()
					} else {
						answer(cmd)
						after := s.wolfState()
						click(wolfScript + cmd)
						if s.wolfState() != after {
							t.Fatal("replayed answer")
						}
					}
				}
				if attempt == 0 && (s.journal[419] != 2 || s.count(collarID) != 0) {
					t.Fatal("failed exam", s.wolfState())
				}
			}
			login()
			collar := s.itemObject(collarID)
			if collar == 0 || len(s.bag()) != 2 || s.wolfState() != (wolfState{}) {
				t.Fatal("reward", s.wolfState(), len(s.bag()))
			}
			use := packet{0x14}.ints(collar, 0)
			s.Conn.(*packetSink).buf.Reset()
			must(s.process(ctx, use))
			frames := peerPackets(t, s, 0xb1, 0xb2)
			id := s.pet.id
			if id == 0 || int32(le.Uint32(frames[0][5:])) != id || le.Uint32(frames[0][9:]) != 1012077 {
				t.Fatal("missing wolf")
			}
			must(s.process(ctx, use))
			if s.pet.id != id {
				t.Fatal("duplicate summon")
			}
			must(s.process(ctx, packet{0x45}.ints(19, 0).bytes(0)))
			if s.pet.id != 0 {
				t.Fatal("dismiss")
			}
			must(s.process(ctx, use))
			persistent := p.careers != nil || p.gludio != nil
			var hp int32
			if persistent {
				hp = checkStoredWolf(t, s, collar)
			}
			login()
			if s.itemObject(collarID) != collar || s.count(collarID) != 1 {
				t.Fatal("collar changed")
			}
			if persistent {
				if restored := checkStoredWolf(t, s, collar); restored != hp {
					t.Fatal("wolf HP changed", hp, restored)
				}
				checkWolfReconnect(t, s, collar, func() *play {
					s = nil // The disconnect already ran leave.
					login()
					return s
				})
			} else if s.pet.id != 0 || s.petControl != 0 {
				t.Fatal("unexpected persistent pet")
			}
		})
	}
}

// Select the expected model from the pack, never from whichever HP is positive.
func checkStoredWolf(t *testing.T, s *play, collar int32) int32 {
	t.Helper()
	if collar == 0 || s.pet.id == 0 || s.pet.dead || s.petControl != collar || s.pet.template != s.game.petFor(collarID) || !s.hasPetControl() {
		t.Fatal("invalid active wolf or collar", s.pet.id, s.petControl, collar)
	}
	r, err := s.game.q.ActivePet(s.ctx, storage.ActivePetParams{CharacterID: s.selected.ObjectID, OwnerName: s.user})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Active || r.ItemID != collarID || r.ControlID != collar || r.CharacterID != s.actor.id || r.OwnerName != s.user || r.Hp <= 0 {
		t.Fatal("invalid stored wolf", r.ControlID, r.CharacterID, r.Hp)
	}
	hp := s.companion.hp
	if s.game.careers != nil {
		if s.career == nil {
			t.Fatal("missing career")
		}
		v := s.career.pet.actor
		if v == nil || v.id != s.pet.id || v.master != s.actor || v.here.Load() == nil {
			t.Fatal("detached career pet")
		}
		hp = s.career.pet.hp
	} else if s.career != nil || s.companion.stored.ControlID != collar {
		t.Fatal("wrong companion")
	}
	if hp != r.Hp {
		t.Fatal("wolf HP differs from database", hp, r.Hp)
	}
	return hp
}

// Ellie stands behind a counter. The service handler checks proximity,
// while the generic combat approach also requires a clear shot.
func visitEllie(t *testing.T, s *play) {
	t.Helper()
	for _, group := range s.game.npcs {
		for _, n := range group {
			if n.data.ID != 30091 {
				continue
			}
			for r := int32(48); r <= 224; r += 16 {
				for _, delta := range []xy{{r, 0}, {-r, 0}, {0, r}, {0, -r}} {
					pos := point{n.x + delta.X, n.y + delta.Y, n.z}
					h, ok := s.game.geo.nearest(pos)
					if !ok || h.mask == 0 {
						continue
					}
					pos.z = h.z
					if distance3(pos, n.point) > 250 {
						continue
					}
					s.selected.PosX, s.selected.PosY, s.selected.PosZ = pos.x, pos.y, pos.z
					s.actor.here.Store(&presence{pos, s.base().level})
					if err := s.syncNPCs(); err != nil {
						t.Fatal(err)
					}
					s.target = 0
					for range 2 {
						if err := s.process(s.ctx, packet{4}.ints(n.id, pos.x, pos.y, pos.z).bytes(0)); err != nil {
							t.Fatal(err)
						}
					}
					return
				}
			}
		}
	}
	t.Fatal("no walkable floor near Ellie")
}

func TestWolfGuards(t *testing.T) {
	start := wolfEvent{npc: 30731, action: "task"}
	for _, v := range [][2]int32{{0, 14}, {-1, 15}, {5, 15}} {
		if w, _ := (wolfState{}).advance(start, v[0], v[1], nil); w != (wolfState{}) {
			t.Fatal(v, w)
		}
	}
	for _, bad := range []int32{-1, 10, wolfQuiz, wolfQuiz | wolfDrawn, wolfQuiz | 1 | 15<<14, 2 * wolfQuiz} {
		if validWolfStage(bad) {
			t.Fatal(bad)
		}
	}
	w, _ := (wolfState{}).advance(start, 0, 15, nil)
	for _, event := range []wolfEvent{{npc: 20460, action: pathKill}, {npc: 30731, action: "30731-12.htm"}, {npc: 30731, action: "test"}, {npc: 30731, action: "right"}, {npc: 30091, action: "30091-02.htm"}} {
		if got, _ := w.advance(event, 0, 15, nil); got != w {
			t.Fatal(event, got)
		}
	}
}

func TestWolfVisibility(t *testing.T) {
	owner, other := peerPair(t)
	owner.game.wolf = &wolfPack{petTemplate: petTemplate{npc: &npcData{ID: 12077, Type: "Pet"}}}
	var item held
	item.ItemID, item.ObjectID = collarID, 44
	item.EquippedSlot = -1
	owner.bags = map[int32]bag{1: {item}}
	owner.petControl = 44
	owner.pet = petView{template: &owner.game.wolf.petTemplate, id: 700, pos: position(owner.selected)}
	syncPlayers(t, owner, other)
	frames := peerPackets(t, other, 3, 0x16)
	if le.Uint32(frames[1][1:]) != 700 || le.Uint32(frames[1][5:]) != 1012077 {
		t.Fatal("wolf spawn")
	}
	owner.selected.PosX += 200
	syncPlayers(t, owner, other)
	peerPackets(t, other, 1, 0x61)
	owner.bags = nil
	syncPlayers(t, owner, other)
	frames = peerPackets(t, other, 0x12)
	if le.Uint32(frames[0][1:]) != 700 || owner.pet.id != 0 {
		t.Fatal("lost collar")
	}
	owner.bags = map[int32]bag{1: {item}}
	owner.petControl = 44
	owner.pet = petView{template: &owner.game.wolf.petTemplate, id: 701, pos: position(owner.selected)}
	syncPlayers(t, owner, other)
	peerPackets(t, other, 0x16)
	owner.leave()
	syncPlayers(t, other)
	peerPackets(t, other, 0x12, 0x12)
}

func TestWolfIncompletePack(t *testing.T) {
	root := t.TempDir()
	var p gamePack
	p.report.JSONFiles = 1
	if err := p.loadWolf(root); err != nil || p.wolf != nil {
		t.Fatal("old pack", err)
	}
	if err := os.MkdirAll(filepath.Join(root, "data", "scripts", "quests", wolfName), 0700); err != nil {
		t.Fatal(err)
	}
	if err := p.loadWolf(root); err == nil || p.wolf != nil {
		t.Fatal("incomplete pack")
	}
}
