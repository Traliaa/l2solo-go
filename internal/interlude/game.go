package interlude

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/time/rate"
	"l2solo/internal/login"
	"l2solo/internal/storage"
)

type pass struct {
	key     [16]byte
	expires time.Time
	dir     *login.Directory
}

type Game struct {
	athrea athreaWorld
	forest forestWorld

	autoLoot      bool
	dialogue      chan botQuestion
	stopPetDecay  func()
	siege         castleClock
	gmPractice    bool
	olympiadLimit int32
	matchmaking
	sepulcherEntry    tombEntry
	partyGuard        sync.RWMutex // publishes all membership changes before a kill is split
	wolves            wolfWorld
	duels             duelRegistry
	indexEffects      sync.Once
	effectIndex       map[[2]int32]herbEffect
	stopContest       func()
	allyMu            sync.RWMutex // Membership commits and publication precede the next invite or chat snapshot.
	animations        animationHub
	spirits           dutySpirits
	catches           map[*npc]*catchTimer
	visibility        peerIndex
	distanceBowDamage bool // Player.ini 0.1.27 defaults to false.
	rates             liveRates
	chat              map[*participant]chan packet
	guildRecruitAfter map[int32]time.Time         // Game.mu, leader and volunteer cooldowns
	guildPromises     map[int32]bartzGuildPromise // Game.mu, keyed by volunteer ID
	ground            lootStore
	db                *sql.DB
	gamePack
	reference     time.Time
	ln            net.Listener
	q             *storage.Queries
	server        storage.InterludeServersRow
	mu            sync.Mutex
	botSaveFailed atomic.Bool
	controls      *sql.DB
	connections   map[*worldConnection]struct{}
	pending       map[string]pass
	active        map[string]bool
}

func ListenGame(ctx context.Context, bind string, db *sql.DB, row storage.InterludeServersRow, geoDir, root string) (*Game, error) {
	q := storage.New(db)
	pack, err := loadGamePack(root, geoDir)
	if err != nil {
		return nil, err
	}
	if pack.report.JSONNPCs != 0 || pack.advanced != nil {
		host, _, err := net.SplitHostPort(bind)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			if pack.advanced != nil {
				return nil, errors.New("advanced trials require a loopback game address")
			}
			return nil, errors.New("local NPC JSON requires a loopback game address")
		}
	}
	if pack.geo == nil {
		slog.Warn("CT0 movement disabled: no geodata")
	}
	slog.Info("CT0 data loaded", "summary", pack.report)
	probe, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	if _, err := q.InterludeCharacters(probe, ""); err != nil {
		return nil, errors.New("character schema unavailable")
	}
	if ok, err := q.SkillStateAccess(probe); err != nil || !ok {
		return nil, errors.New("skill storage unavailable, check migration 031 and game role")
	}
	if pack.careers != nil {
		if ok, e := q.ProfessionStorageAccess(probe); e != nil || !ok {
			return nil, errors.New("profession storage unavailable, check migration 063 and game role")
		}
	}
	if pack.gludio != nil || pack.careers != nil {
		if ok, e := q.PetStorageAccess(probe); e != nil || !ok {
			return nil, errors.New("pet storage unavailable, check migrations 054 and 055 and game role")
		}
	}
	if pack.dwarves != nil && pack.dwarves.destiny {
		if ok, err := q.ClassStorageAccess(probe); err != nil || !ok {
			return nil, errors.New("subclass storage unavailable, check migration 049 and game role")
		}
	}
	if err := pack.restoreRaids(probe, q, time.Now()); err != nil {
		return nil, err
	}
	if pack.kits != nil {
		if _, err := q.ListInterludeItems(probe, ""); err != nil {
			return nil, errors.New("inventory schema unavailable, check migration 011")
		}
	}
	if pack.fishing != nil && pack.fishing.angling != nil {
		if ok, err := q.FishingPotionAccess(probe); err != nil || !ok {
			return nil, errors.New("fishing potion storage unavailable, check migration 030 and game role")
		}
	}
	limit, err := olympiadLimit()
	if err != nil {
		return nil, err
	}
	ln, err := net.Listen("tcp4", bind)
	if err != nil {
		return nil, err
	}
	if row.ID > 0 && row.ID <= 255 && int(row.Port) == ln.Addr().(*net.TCPAddr).Port {
		g := &Game{autoLoot: true, gmPractice: os.Getenv("CT0_GM_MATCH_TEST") == "1" && ln.Addr().(*net.TCPAddr).IP.IsLoopback(), olympiadLimit: limit, db: db, gamePack: pack, reference: midnight(time.Now()), ln: ln, q: q, server: row, pending: make(map[string]pass), active: make(map[string]bool)}
		if err := g.initTombs(probe, time.Now()); err != nil {
			_ = ln.Close()
			return nil, err
		}
		if pack.fishing != nil && pack.fishing.angling != nil && pack.fishing.angling.contest {
			if err := g.startContest(ctx); err != nil {
				_ = ln.Close()
				return nil, errors.New("fishing championship unavailable, check migration 029")
			}
		}
		if pack.careers != nil {
			if err := g.loadFallenPets(ctx); err != nil {
				g.Close()
				return nil, err
			}
			g.startWolfDecay(ctx)
		} else if pack.gludio != nil {
			g.startPetDecay(ctx)
		}
		return g, nil
	}
	_ = ln.Close()
	return nil, errors.New("expected one game server with matching port")
}

func (g *Game) Close() {
	if g.wolves.stop != nil {
		g.wolves.stop()
	}
	if g.ln != nil {
		_ = g.ln.Close()
	}
	if g.stopPetDecay != nil {
		g.stopPetDecay()
	}
	if g.stopContest != nil {
		g.stopContest()
	}
}

func (g *Game) matches(row storage.InterludeServersRow) bool { return row == g.server }

func (g *Game) available(rows []storage.InterludeServersRow, id byte) bool {
	for _, r := range rows {
		if r.ID == int32(id) && g.matches(r) {
			return true
		}
	}
	return false
}

func (g *Game) Issue(user string, d *login.Directory, loginKey []byte) []byte {
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for k, v := range g.pending {
		if !now.Before(v.expires) {
			delete(g.pending, k)
		}
	}
	if len(g.pending) >= 1024 || g.active[user] {
		return []byte{6, 0x10}
	}
	b := make([]byte, 9)
	b[0] = 7
	rand.Read(b[1:])
	v := pass{dir: d, expires: now.Add(time.Minute)}
	// AuthLogin reverses the two PlayOk words.
	copy(v.key[:4], b[5:])
	copy(v.key[4:8], b[1:5])
	copy(v.key[8:], loginKey)
	g.pending[user] = v
	return b
}

func (g *Game) take(user string, key []byte) *login.Directory {
	return g.redeem(user, key, nil)
}
func (g *Game) redeem(user string, key []byte, client *worldConnection) *login.Directory {
	g.mu.Lock()
	defer g.mu.Unlock()
	v, ok := g.pending[user]
	if !ok || !time.Now().Before(v.expires) || subtle.ConstantTimeCompare(key, v.key[:]) != 1 {
		return nil
	}
	delete(g.pending, user)
	g.active[user] = true
	if client != nil {
		if g.connections == nil {
			g.connections = make(map[*worldConnection]struct{})
		}
		g.connections[client] = struct{}{}
	}
	return v.dir
}

type gameKey [16]byte

func (k *gameKey) apply(b []byte, encrypt bool) {
	var prev byte
	for i, x := range b {
		b[i] = x ^ prev ^ k[i&15]
		prev = x
		if encrypt {
			prev = b[i]
		}
	}
	le.PutUint32(k[8:], le.Uint32(k[8:])+uint32(len(b)))
}

type stream struct {
	net.Conn
	in, out gameKey
}

func (s *stream) read() ([]byte, error) { return s.readFrom(s) }
func (s *stream) readFrom(reader io.Reader) ([]byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(reader, h[:]); err != nil {
		return nil, err
	}
	n := int(le.Uint16(h[:])) - 2
	if n < 1 || n > 8192 {
		return nil, errPacket
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(reader, b); err != nil {
		return nil, err
	}
	if s.in[15] != 0 {
		s.in.apply(b, false)
	}
	return b, nil
}

func (s *stream) send(msgs ...packet) error {
	for _, msg := range msgs {
		frame := le.AppendUint16(nil, uint16(len(msg)+2))
		frame = append(frame, msg...)
		if s.out[15] != 0 {
			s.out.apply(frame[2:], true)
		}
		if _, err := s.Write(frame); err != nil {
			return err
		}
	}
	return nil
}

func readName(b []byte) (string, []byte) {
	var buf [16]byte
	for i := 0; i <= len(buf) && len(b) >= 2; i++ {
		if b[1] != 0 || b[0] > 127 {
			break
		}
		if b[0] == 0 {
			return string(buf[:i]), b[2:]
		}
		if i == len(buf) {
			break
		}
		buf[i] = b[0]
		b = b[2:]
	}
	return "", nil
}

func (g *Game) handle(ctx context.Context, c net.Conn, trace *connectionTrace) error {
	trace.stage = "revision"
	s := &stream{Conn: c}
	if err := s.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return err
	}
	b, err := s.read()
	if err != nil {
		return err
	}
	if len(b) < 5 || b[0] != 0 || le.Uint32(b[1:]) != 746 {
		return errPacket
	}
	k := gameKey{8: 0xc8, 0x27, 0x93, 0x01, 0xa1, 0x6c, 0x31, 0x97}
	rand.Read(k[:8])
	msg := append(packet{0, 1}, k[:8]...)
	if err = s.send(msg.ints(1, 1).bytes(1).ints(0)); err != nil {
		return err
	}
	s.in, s.out = k, k
	trace.stage = "game_auth"
	b, err = s.read()
	if err != nil {
		return err
	}
	if b[0] != 8 {
		return errPacket
	}
	name, key := readName(b[1:])
	user := strings.ToLower(name)
	if len(key) < 16 {
		return errPacket
	}
	trace.stage = "ticket"
	client := &worldConnection{conn: c, done: make(chan struct{})}
	dir := g.redeem(user, key[:16], client)
	if dir == nil {
		return errPacket
	}
	defer g.releaseClient(user, client)
	trace.stage = "characters"
	session := play{ctx: ctx, stream: s, game: g, dir: dir, user: user, id: int32(le.Uint32(key[4:]))}
	defer func() {
		if err := session.saveSkillState(ctx, time.Now()); err != nil {
			client.failed = true
			slog.Warn("skill state save failed", "object_id", session.selected.ObjectID)
		}
		session.leave()
		if session.savePosition(ctx) != nil {
			client.failed = true
		}
	}()
	if err = session.check(ctx); err != nil {
		return err
	}
	if err = session.list(ctx); err != nil {
		return err
	}
	limit := rate.NewLimiter(30, 60)
	for {
		idle := time.Now().Add(3 * time.Minute)
		if err = s.SetDeadline(idle); err != nil {
			return err
		}
		b, err = s.readFrom(routeReader{&session, idle})
		if err != nil {
			return err
		}
		if !limit.Allow() {
			return errPacket
		}
		if b[0] == 9 {
			if err = session.savePosition(ctx); err != nil {
				return err
			}
			return s.send(packet{0x7e})
		}
		if time.Since(session.checked) > 15*time.Second || b[0] == 11 || b[0] == 13 || b[0] == 3 {
			if err = session.check(ctx); err != nil {
				return err
			}
		}
		if err = session.process(ctx, b); err != nil {
			return err
		}
		if err = session.syncNPCs(); err != nil {
			return err
		}
		if session.inside {
			trace.stage = "world"
		} else {
			trace.stage = "characters"
		}
	}
}

// Installed only on the local hunter's decision loop.
type soloControl struct {
	partyLoot func(*play, *partyRoster, *pile) bool
	chat      func(*play, packet) error
	target    *npc
}

// Only the single-owner local world can defer these effects. Network
// sessions always persist and publish each command synchronously.
type pulseWrites struct {
	solo *soloControl
	at   time.Time
	// The last immutable movement segment in this local pulse.
	segment []point
	kills   []pendingKill
	potions []pendingPotion
	pickups []pendingPickup
}
type pendingKill struct {
	target *npc
	shares []share
	settle func(error) error
	drops  []*pile
	corpse *spoilRecord
}
type pendingPotion struct {
	s    *play
	item *held
	at   time.Time
}
type play struct {
	shadowDue   map[int32]time.Time
	shadowRetry time.Time
	// Optional session-local draw source for reproducible combat simulations.
	// Live sessions keep the standard random source. No network configuration.
	combatRoll   func(int32) int32
	dropRoll     func() float64
	oathOffer    *sealRun
	hidingNPC    *npc
	forestActive bool
	digUntil     time.Time
	forestNight  bool
	guide        forestGuide
	baseClasses  map[int32]int32
	enchantDraw  func() float64
	career       *career
	spectator    spectator
	writes       *pulseWrites
	knight       *route402
	duty         *dutyRoute
	spiritCount  int
	social
	observed map[int32]point
	ctx      context.Context
	life
	auto         *npc
	hp           map[int32]int32
	pending      []impact
	ready, reuse time.Time
	bowReady     time.Time
	autoNext     time.Time
	mp           int32
	cell         point
	visible      map[int32]*npc
	arrival      *npcArrival
	target       int32
	bags         map[int32]bag
	*stream
	game            *Game
	worldBot        bool
	qaPilot         bool
	qaRestSeat      bool
	qaShop          qaShopRun
	qaCrystal       qaCrystalRun
	qaPair          qaPairState
	qaTravel        qaTravel
	qaMiss          *qaCommand
	huntWalk        huntWalk
	maestroAccepted bool
	sagaAlly        bool
	wisdomAlert     int32
	botBook         []int32
	bazaar          botBazaar
	botQuarry       *npc
	sweepUntil      time.Time
	errand          *storage.BotErrand
	nextUnload      time.Time
	nextSupply      time.Time
	shotUse         [3]huntConsumption
	localMapBot     bool // Local simulation only. Does not grant world bot gameplay privileges.
	dir             *login.Directory
	user            string
	id              int32
	checked         time.Time
	chars           []storage.InterludeCharacter
	selected        *storage.InterludeCharacter
	inside          bool
	move            motion
	walking         bool
}

func (s *play) check(ctx context.Context) error {
	q, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	rows, err := checkDirectory(q, s.inside, s.dir.Servers)
	if err != nil || !s.game.available(rows, byte(s.game.server.ID)) {
		return login.ErrDenied
	}
	s.checked = time.Now()
	return nil
}

func (s *play) list(ctx context.Context) error {
	q, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	chars, err := s.game.q.InterludeCharacters(q, s.user)
	if err != nil {
		slog.Warn("CT0 character query failed")
		return err
	}
	s.chars = chars
	if (s.dir != nil || s.worldBot) && s.game.kits != nil {
		if err := s.game.resumeSolo(q, s.user); err != nil {
			return err
		}
	}
	if err := s.loadBags(q); err != nil {
		return err
	}
	if s.game.dwarves != nil && s.game.dwarves.destiny {
		rows, e := s.game.q.AccountBaseClasses(q, s.user)
		if e != nil {
			return e
		}
		s.baseClasses = make(map[int32]int32, len(rows))
		for _, r := range rows {
			s.baseClasses[r.CharacterID] = r.ClassID
		}
	}
	return s.send(s.game.classes.selectionWithBase(chars, s.id, s.bags, s.baseClasses))
}

// Local actions share a single timestamp even when database work makes
// the owner loop slower than the simulated clock.
func (s *play) commandTime() time.Time {
	if s.writes != nil && !s.writes.at.IsZero() {
		return s.writes.at
	}
	return time.Now()
}

func (s *play) process(ctx context.Context, b []byte) error {
	return s.processAt(ctx, b, time.Time{})
}

// Keep bot actions on the same clock as movement, attack reuse and impacts.
func (s *play) processAt(ctx context.Context, b []byte, at time.Time) error {
	if s.inside {
		// Consume before early returns (death, trade, fishing or a malformed
		// reply). Position reports and read-only requests can interleave.
		window := s.warehouse
		if window != nil {
			switch b[0] {
			case 0x48, 0x0f, 0x38, 0x3f, 0x9d, 0x63:
			default:
				s.warehouse = nil
			}
		}
		if err := s.syncMatch(); err != nil {
			return err
		}
		if err := s.syncPartyLoot(); err != nil {
			return err
		}
		// CT0 ValidatePosition ignores the old map while teleporting.
		// Creature.moveToLocation also rejects input until Appearing.
		if a := s.arrival; a != nil && !a.ready && s.commandTime().Before(a.deadline) {
			switch b[0] {
			case 0x48:
				return nil
			case 0x01:
				return s.send(packet{37})
			}
		}
		// Release a rotation even when a new state blocks other actions.
		if b[0] == 0x4b {
			return s.finishRotation(b)
		}
		if b[0] == 0x88 {
			return s.requestAllyCrest(b)
		}
		// CT0 RequestShowMiniMap is a view request even during a shop or
		// fishing session. Seven Signs is not scheduled, use period zero.
		if b[0] == 0xcd {
			if len(b) != 1 {
				return s.send(packet{37})
			}
			return s.send(packet{0x9d}.ints(1665).bytes(0))
		}
		if b[0] == 0x6d && s.actor != nil {
			if s.fishingSession != nil && s.health <= 0 {
				if err := s.endFish(false, nil, time.Now()); err != nil {
					return err
				}
			}
			return s.restartTown(b)
		}
		if s.actor != nil && s.health <= 0 && b[0] == 0xc5 && s.reviveOffer {
			return s.answerBlessing(b)
		}
		if s.actor != nil && s.health <= 0 && b[0] == 0xc5 && s.partyOffer != nil {
			return s.answerPartyRaise(b)
		}
		// CT0 Appearing completes an outstanding teleport even if the player
		// died during map loading. Keep all other dead-player restrictions.
		appearing := s.arrival != nil && len(b) == 1 && b[0] == 0x30
		if s.actor != nil && s.health <= 0 && b[0] != 0x46 && b[0] != 0x0f && !appearing {
			return s.rejectInventory(b, "dead")
		}
		if s.actor != nil && s.actor.goods != nil {
			switch b[0] {
			case 0x15, 0x44, 0x16, 0x17:
				return s.tradeButton(b)
			}
			// While the offer window is open only the trade protocol and
			// read-only controls may run. Leave and restart cancel on exit.
			s.game.mu.Lock()
			trading := s.actor.deal != nil && s.actor.deal.accepted
			s.game.mu.Unlock()
			if trading {
				switch b[0] {
				case 0x46, 0x0f, 0x38, 0x30, 0x3f, 0x9d, 0x57, 0x48:
				default:
					return s.rejectInventory(b, "trade")
				}
			}
			if s.store != nil {
				switch b[0] {
				case 0x76, 0x93, 0x77, 0x94, 0x73, 0x90:
					return s.storeCommand(b)
				case 0x1d:
					if len(b) == 5 && le.Uint32(b[1:]) == 1 {
						return s.closePrivate()
					}
					return s.send(packet{37})
				case 0x45:
					if len(b) == 10 && le.Uint32(b[1:]) == 0 {
						return s.closePrivate()
					}
					return s.send(packet{37})
				case 0x46, 0x0f, 0x38, 0x30, 0x3f, 0x9d, 0x57:
				default:
					return s.rejectInventory(b, "store")
				}
			}
		}
		if b[0] == 0x45 && len(b) == 10 && le.Uint32(b[1:]) == 37 || b[0] >= 0xb1 && b[0] <= 0xb3 {
			return s.manage(b)
		}
		if s.stall != nil {
			switch b[0] {
			case 0x45:
				if len(b) == 10 && le.Uint32(b[1:]) == 0 {
					return s.closeShop()
				}
				return s.send(packet{37})
			case 0x46, 0x0f, 0x38, 0x30, 0x48, 0x3f, 0x9d:
			default:
				return s.rejectInventory(b, "workshop")
			}
		}
		if b[0] >= 0xb5 && b[0] <= 0xb7 {
			return s.order(b)
		}
		if s.career != nil {
			if b[0] == 0xc5 {
				return s.answerWolfRevival(b, s.commandTime())
			}
			if s.career.revival.body != nil {
				switch b[0] {
				case 1, 0x37:
					if err := s.cancelWolfRevival(); err != nil {
						return err
					}
				case 4, 10, 0x2f, 0x14, 0x11, 0x45:
					return s.send(packet{37})
				}
			}
		}
		// A cancelled escape must not leave the player locked until the old deadline.
		if len(s.pending) == 1 && s.pending[0].spell != nil && (s.pending[0].spell.id == 2214 || s.pending[0].spell.id == 2013) {
			switch b[0] {
			case 1, 0x37:
				s.ready = time.Time{}
			case 4, 10, 0x2f, 0x21, 0x45:
				return s.send(packet{37})
			}
		}
		if s.controlled(s.commandTime(), false) {
			switch b[0] {
			case 4, 10, 0x37, 0x2f, 0x58, 0x14, 0x11, 1, 0x45:
				return s.send(packet{37})
			}
		}
		if s.fishingSession != nil && !s.fishingCommand(b) {
			return s.rejectInventory(b, "fishing")
		}
		switch b[0] {
		case 0x31, 0x32:
			return s.answerWarehouse(window, b)
		case 0x72:
			return s.crystallize(b)
		case 0x12, 0x59:
			return s.removeGoods(b)
		case 0x73, 0x74, 0x76, 0x77, 0x79, 0x90, 0x91, 0x93, 0x94, 0x96:
			return s.storeCommand(b)
		case 0x1b, 0x1d, 0x4a:
			return s.actionButton(b)
		case 0x57:
			if len(b) != 5 {
				return s.send(packet{37})
			}
			return s.community("_bbshome")
		case 0xc1, 0xc2:
			return s.macroRequest(ctx, b)
		case 0x33, 0x35:
			return s.shortcutRequest(ctx, b)
		case 0x3c:
			if len(b) != 1 {
				return errPacket
			}
			return s.sendRoster()
		case 0x24:
			return s.socialRequest(b)
		case 0x87:
			return s.setAllyCrest(b)
		case 0x82, 0x83, 0x84, 0x85, 0x86, 0x8e:
			return s.allianceRequest(b)
		case 0x25, 0x26, 0xa4, 0xa5:
			return s.clanRequest(b)
		case 0x29, 0x2a, 0x2b, 0x2c:
			if !s.game.partyRequest(s.actor, b, s.commandTime()) {
				return s.send(packet{37})
			}
			return nil
		case 0x6f, 0x70, 0x71, 0xaa:
			return s.matchRequest(ctx, b)
		case 0x63:
			return s.send(s.journal.list())
		case 0x64:
			return s.abortStory(b)
		case 0xd0:
			if len(b) >= 3 && le.Uint16(b[1:]) == 0x19 && s.game.dwarves != nil && s.game.dwarves.pages[118] != nil {
				return s.setAcademyMaster(b[3:])
			}
			if len(b) >= 3 && le.Uint16(b[1:]) == 0x2f {
				if len(b) != 24 {
					return errPacket
				}
				if s.controlled(s.commandTime(), false) || s.career != nil && s.career.revival.body != nil {
					return s.send(packet{37})
				}
				center := point{int32(le.Uint32(b[3:])), int32(le.Uint32(b[7:])), int32(le.Uint32(b[11:]))}
				return s.skillAction(append(packet{0x2f}, b[15:]...), s.commandTime(), &center)
			}
			if len(b) >= 3 && (le.Uint16(b[1:]) == 6 || le.Uint16(b[1:]) == 7) {
				return s.summonEnchant(b)
			}
			if len(b) >= 3 {
				switch le.Uint16(b[1:]) {
				case 1, 2, 3, 13, 14, 15, 20, 21, 22, 23, 38:
					return s.matchRequest(ctx, b)
				}
			}
			if len(b) >= 3 && le.Uint16(b[1:]) == 4 {
				if !s.game.partyRequest(s.actor, b, s.commandTime()) {
					return s.send(packet{37})
				}
				return nil
			}
			if len(b) == 3 && le.Uint16(b[1:]) == 0x1f {
				return s.fishingBoard(nil, false, time.Now())
			}
			return s.toggleShot(b)
		case 0xa7:
			if s.shadowVendor != 0 {
				return s.shadowChoose(b)
			}
			if len(b) == 13 && le.Uint32(b[1:]) == 101 {
				return s.redeemPet(b)
			}
			if len(b) == 13 && le.Uint32(b[1:]) == 1004 && s.game.repent != nil {
				return s.pushkinChoose(b)
			}
			return s.sellFish(b)
		case 0x1e, 0x1f:
			return s.trade(b)
		case 0x6b, 0x6c:
			return s.learn(b)
		case 0x7d:
			return s.tutorialHint(b)
		case 0x7b:
			if cmd, rest := readText(b[1:], 16); cmd == "TE00" && len(rest) == 0 {
				return s.send(packet{0xa3})
			}
			return s.send(packet{37})
		case 0x5b: // CT0 SendBypassBuildCmd carries the command without //.
			cmd, tail := readText(b[1:], 64)
			if cmd == "" || len(tail) != 0 || s.flood == nil || !s.flood.Allow() {
				return s.send(packet{37})
			}
			return s.gmCommand("//" + strings.ToLower(strings.TrimSpace(cmd)))
		case 0x38:
			return s.say(b[1:])
		case 0x21:
			return s.bypass(b[1:])
		case 4, 10, 0x37, 0x2f:
			if at.IsZero() {
				at = s.commandTime()
			}
			return s.action(b, at)
		case 0x9d:
			return s.send(s.coolTimes(time.Now()))
		case 0x46:
			if err := s.saveSkillState(ctx, time.Now()); err != nil {
				return err
			}
			return s.returnToSelection(ctx)
		case 0x0f:
			return s.send(s.bag().list(1))
		case 0xac, 0xad, 0xae, 0xaf:
			return s.recipeRequest(b)
		case 0x58:
			return s.requestEnchant(b)
		case 0x11, 0x14:
			return s.changeGear(ctx, b)
		case 0x3f:
			return s.send(s.base().skillList())
		case 0x8a, 0x8b, 0x8c, 0x8f:
			return s.petInventoryRequest(b)
		case 0x1c, 0x45:
			if b[0] == 0x45 && len(b) == 10 {
				switch le.Uint32(b[1:]) {
				case 10:
					return s.storeManage(1)
				case 28:
					return s.storeManage(3)
				}
			}
			if b[0] == 0x45 && len(b) == 10 && s.betrayed(s.commandTime()) {
				cmd := le.Uint32(b[1:])
				switch cmd {
				case 15, 16, 17, 19, 21, 22, 23, 32, 41, 52, 53, 54, 1000, 1003, 1004, 1005, 1006, 1039, 1040:
					return s.send(packet{0x64}.ints(1864, 0), packet{37})
				}
				if m := s.game.gludio; m != nil && m.Powers[s.pet.template.npc.ID][cmd] != nil {
					return s.send(packet{37})
				}
			}
			if b[0] == 0x45 && len(b) == 10 && s.career != nil && s.pet.id != 0 {
				a := &s.career.attack
				action := le.Uint32(b[1:])
				if action >= 1003 && action <= 1006 {
					return s.orderPetSkill(action, s.commandTime())
				}
				if action == 16 || action == 17 || action == 19 {
					pet := &s.career.pet
					if pet.fed <= 0 {
						return s.send(packet{0x64}.ints(1864, 0))
					}
					if action == 16 {
						level, _ := pet.xp.stats(s.pet.template)
						if level-s.base().level > 20 {
							return s.send(packet{0x64}.ints(1918, 0), packet{37})
						}
					}
					if action == 19 && !s.petDead() {
						if time.Now().Before(a.ready) {
							return s.send(packet{0x64}.ints(579, 0))
						}
						_, stats := pet.xp.stats(s.pet.template)
						if float32(pet.fed)/float32(stats["max_meal"])*100 < 40 {
							return s.send(packet{0x64}.ints(594, 0))
						}
					}
				}
				switch action {
				case 16:
					n := s.visible[s.target]
					if !s.duelAllowed(n, s.pet.id) || !a.hit.IsZero() || s.career.pet.cast != nil || s.commandTime().Before(s.career.pet.effects[4515]) {
						return s.send(packet{37})
					}
					if a.target != n {
						a.step = time.Time{}
						a.fraction = 0
					}
					a.target, a.pet, a.pickup = n, s.pet.id, nil
					return s.duelTick(time.Now())
				case 17, 19:
					s.career.pet.cast = nil
					a.target, a.pickup = nil, nil
					a.hit = time.Time{}
					if le.Uint32(b[1:]) == 17 {
						return s.send(packet{37})
					}
				}
			}
			if b[0] == 0x45 && len(b) == 10 && le.Uint32(b[1:]) == 19 && s.pet.id != 0 && s.career != nil {
				return s.dismissPet()
			}
			if b[0] == 0x45 && len(b) == 10 && le.Uint32(b[1:]) == 38 {
				return s.ride()
			}
			if b[0] == 0x45 && len(b) == 10 && s.pet.id != 0 {
				if s.questPet() {
					switch le.Uint32(b[1:]) {
					case 16:
						return s.dragonAttack(time.Now())
					case 17:
						s.dragonTarget = nil
						return s.send(packet{37})
					case 19:
						return s.dismissPet()
					}
				}
				if m := s.game.gludio; m != nil && s.pet.template != nil {
					if w := m.Powers[s.pet.template.npc.ID][le.Uint32(b[1:])]; w != nil {
						return s.castCompanion(w, s.commandTime())
					}
				}
				switch cmd := le.Uint32(b[1:]); cmd {
				case 15, 16, 17, 19, 21, 22, 23, 32, 41, 52, 53, 54, 1000, 1039, 1040:
					return s.commandCompanion(cmd, s.commandTime())
				}
			}
			if b[0] == 0x45 && len(b) == 10 && le.Uint32(b[1:]) == 0 {
				return s.rest(time.Now(), nil)
			}
			return s.send(s.changeSpeed(b, time.Now()))
		case 0x36:
			// CannotMoveAnymore reports a collision. Only stop a current
			// route, and use the server position, never the supplied coordinates.
			if len(b) != 17 {
				return s.send(packet{37})
			}
			if len(s.move.path) == 0 && len(s.move.remaining) == 0 {
				return s.send(location(*s.selected))
			}
			s.advance(s.commandTime())
			s.shieldWalk = nil
			s.closingOn, s.closingSpell = nil, nil
			s.approaching, s.picking = 0, 0
			return s.send(s.stopMoving())
		case 1, 0x48:
			if s.sitting && b[0] == 1 {
				return s.send(packet{37})
			}
			if b[0] == 1 {
				s.shieldWalk = nil
				s.closingOn, s.closingSpell = nil, nil
				s.approaching = 0
				s.picking = 0
				if err := s.stopAttack(); err != nil {
					return err
				}
				if len(s.pending) > 0 && (s.pending[0].spell != nil || s.pending[0].heal != nil) {
					s.cancelPendingAction()
					if err := s.send(packet{0x49}.ints(s.selected.ObjectID)); err != nil {
						return err
					}
				}
			}
			// Material routes and pickups advance on the party pulse clock.
			if at.IsZero() {
				at = s.commandTime()
			}
			return s.send(s.movement(b, at)...)
		case 0x30:
			if appearing {
				s.arrival.ready = true
			}
			s.advance(time.Now())
			return s.send(location(*s.selected))
		}
		return nil
	}
	if s.selected != nil {
		// Client 746 may request the manor list while loading the map.
		// Ignore this in-game query until EnterWorld, without admitting the player.
		if len(b) == 3 && b[0] == 0xd0 && le.Uint16(b[1:]) == 0x08 {
			return nil
		}
		if b[0] != 3 {
			return errPacket
		}
		s.inside = true
		s.enter()
		s.summonSpawnUntil = s.entered.Add(600 * time.Second)
		if err := s.resumeClan(); err != nil {
			return err
		}
		if err := s.resumeStories(ctx); err != nil {
			return err
		}
		if err := s.resumeCareer(ctx); err != nil {
			return err
		}
		if err := s.resumeKnight(ctx); err != nil {
			return err
		}
		if err := s.resumeTraining(ctx); err != nil {
			return err
		}
		if len(s.learned) > 0 {
			t := s.base()
			s.health, s.mp = t.hp, int32(t.mp)
		}
		if err := s.resumeTrial(ctx); err != nil {
			return err
		}
		if err := s.resumeTutorial(ctx); err != nil {
			return err
		}
		if err := s.restoreSkillState(ctx, time.Now()); err != nil {
			return err
		}
		s.restoreVitals()
		s.resumeShadow(time.Now())
		wolf, err := s.resumeWolf(ctx, time.Now())
		if err != nil {
			return err
		}
		macros, err := s.macroInit(ctx)
		if err != nil {
			slog.Warn("macro load failed", "character", s.selected.ObjectID, "server", s.game.server.ID)
		}
		shortcuts, err := s.shortcutInit(ctx)
		if err != nil {
			slog.Warn("shortcut load failed", "character", s.selected.ObjectID, "server", s.game.server.ID)
			shortcuts = packet{0x45}.ints(0)
		}
		slog.Info("Interlude EnterWorld", "object_id", s.selected.ObjectID)
		out := []packet{s.info(), s.bag().list(0)}
		out = append(out, macros...)
		out = append(out, shortcuts, s.base().skillList(), s.journal.list(), location(*s.selected))
		if s.health <= 0 {
			out = append(out, s.deathPacket())
		}
		if s.actor.clan.id != 0 {
			roster, e := s.rosterPackets()
			if e != nil {
				return e
			}
			out = append(out, roster...)
		}
		if s.raidPenalty > 0 {
			out = append(out, s.penaltyStatus())
		}
		now := time.Now()
		out = append(out, wolf...)
		out = append(out, s.restoreGuide(now)...)
		out = append(out, s.restoreTutorialMark()...)
		out = append(out, s.coolTimes(now))
		if !s.potion.next.IsZero() {
			out = append(out, s.potion.regenPacket())
		}
		if len(s.boosts) > 0 {
			out = append(out, s.effects(now))
		}
		if err := s.send(out...); err != nil {
			return err
		}
		if err := s.resumePet(now); err != nil {
			return err
		}
		return s.resumeServitor(now)
	}
	switch b[0] {
	case 14:
		return s.send(s.game.classes.templates())
	case 11:
		return s.create(ctx, b[1:])
	case 13:
		if len(b) < 5 {
			return errPacket
		}
		slot := le.Uint32(b[1:])
		if slot >= uint32(len(s.chars)) {
			return errPacket
		}
		s.selected = &s.chars[slot]
		if s.game.geo != nil {
			p := position(s.selected)
			z, ok := s.game.geo.entrySurface(p)
			if !ok {
				return errPacket
			}
			s.selected.PosZ = z.z
		}
		return s.send(s.game.classes.selectedWithBase(*s.selected, s.id, gameMinutes(s.game.reference, time.Now()), s.baseClasses[s.selected.ObjectID]))
	case 3:
		return errPacket
	}
	return nil
}

func (s *play) returnToSelection(ctx context.Context) error {
	s.leave()
	s.auto = nil
	s.ready = time.Time{}
	s.bowReady, s.autoNext = time.Time{}, time.Time{}
	s.reuse = time.Time{}
	s.pending = nil
	s.hp = nil
	if err := s.savePosition(ctx); err != nil {
		return err
	}
	s.walking = false
	s.inside = false
	s.visible = nil
	s.arrival = nil
	s.observed = nil
	s.target = 0
	s.energy = chargeState{}
	s.selected = nil
	if err := s.send(packet{0x5f}.ints(1)); err != nil {
		return err
	}
	return s.list(ctx)
}
