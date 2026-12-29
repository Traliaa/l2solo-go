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
	"strings"
	"sync"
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
	indexEffects      sync.Once
	effectIndex       map[[2]int32]herbEffect
	stopContest       func()
	animations        animationHub
	spirits           dutySpirits
	catches           map[*npc]*catchTimer
	distanceBowDamage bool // Player.ini 0.1.27 defaults to false.
	rates             liveRates
	chat              map[*participant]chan packet
	ground            lootStore
	db                *sql.DB
	gamePack
	reference time.Time
	ln        net.Listener
	q         *storage.Queries
	server    storage.InterludeServersRow
	mu        sync.Mutex
	pending   map[string]pass
	active    map[string]bool
}

func ListenGame(ctx context.Context, bind string, db *sql.DB, row storage.InterludeServersRow, geoDir, root string) (*Game, error) {
	q := storage.New(db)
	pack, err := loadGamePack(root, geoDir)
	if err != nil {
		return nil, err
	}
	if pack.report.JSONNPCs != 0 {
		host, _, err := net.SplitHostPort(bind)
		if err != nil || !net.ParseIP(host).IsLoopback() {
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
	ln, err := net.Listen("tcp4", bind)
	if err != nil {
		return nil, err
	}
	if row.ID > 0 && row.ID <= 255 && int(row.Port) == ln.Addr().(*net.TCPAddr).Port {
		g := &Game{db: db, gamePack: pack, reference: midnight(time.Now()), ln: ln, q: q, server: row, pending: make(map[string]pass), active: make(map[string]bool)}
		if pack.fishing != nil && pack.fishing.angling != nil && pack.fishing.angling.contest {
			if err := g.startContest(ctx); err != nil {
				_ = ln.Close()
				return nil, errors.New("fishing championship unavailable, check migration 029")
			}
		}
		return g, nil
	}
	_ = ln.Close()
	return nil, errors.New("expected one game server with matching port")
}

func (g *Game) Close() {
	if g.ln != nil {
		_ = g.ln.Close()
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
	g.mu.Lock()
	defer g.mu.Unlock()
	v, ok := g.pending[user]
	if !ok || !time.Now().Before(v.expires) || subtle.ConstantTimeCompare(key, v.key[:]) != 1 {
		return nil
	}
	delete(g.pending, user)
	g.active[user] = true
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
	dir := g.take(user, key[:16])
	if dir == nil {
		return errPacket
	}
	defer func() { g.mu.Lock(); delete(g.active, user); g.mu.Unlock() }()
	trace.stage = "characters"
	session := play{ctx: ctx, stream: s, game: g, dir: dir, user: user, id: int32(le.Uint32(key[4:]))}
	defer func() {
		if err := session.saveSkillState(ctx, time.Now()); err != nil {
			slog.Warn("skill state save failed", "object_id", session.selected.ObjectID)
		}
		session.leave()
		_ = session.savePosition(ctx)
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

// Only the single-owner local world can defer these effects. Network
// sessions always persist and publish each command synchronously.
type pulseWrites struct {
	at time.Time
	// The last immutable movement segment in this local pulse.
	segment []point
	kills   []pendingKill
	potions []pendingPotion
	pickups []pendingPickup
}
type pendingPickup struct {
	s    *play
	drop *pile
}
type pendingKill struct {
	target *npc
	shares []share
	settle func(error) error
}
type pendingPotion struct {
	s    *play
	item *held
	at   time.Time
}
type play struct {
	spectator   spectator
	writes      *pulseWrites
	knight      *route402
	duty        *dutyRoute
	spiritCount int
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
	target       int32
	bags         map[int32]bag
	*stream
	game     *Game
	dir      *login.Directory
	user     string
	id       int32
	checked  time.Time
	chars    []storage.InterludeCharacter
	selected *storage.InterludeCharacter
	inside   bool
	move     motion
	walking  bool
}

func (s *play) check(ctx context.Context) error {
	q, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	rows, err := s.dir.Servers(q)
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
	if err := s.loadBags(q); err != nil {
		return err
	}
	return s.send(s.game.classes.selection(chars, s.id, s.bags))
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
	if s.inside {
		if b[0] == 0x6d && s.actor != nil {
			if s.fishingSession != nil && s.health <= 0 {
				if err := s.endFish(false, nil, time.Now()); err != nil {
					return err
				}
			}
			return s.restartTown(b)
		}
		if s.actor != nil && s.health <= 0 && b[0] != 0x46 && b[0] != 0x0f {
			return s.send(packet{37})
		}
		if s.controlled(s.commandTime(), false) {
			switch b[0] {
			case 4, 10, 0x37, 0x2f, 0x14, 0x11, 1, 0x45:
				return s.send(packet{37})
			}
		}
		if s.fishingSession != nil && !s.fishingCommand(b) {
			return s.send(packet{37})
		}
		switch b[0] {
		case 0x63:
			return s.send(s.journal.list())
		case 0x64:
			return s.abortStory(b)
		case 0xd0:
			if len(b) == 3 && le.Uint16(b[1:]) == 0x1f {
				return s.fishingBoard(nil, false, time.Now())
			}
			return s.toggleShot(b)
		case 0xa7:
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
		case 0x38:
			return s.say(b[1:])
		case 0x21:
			return s.bypass(b[1:])
		case 4, 10, 0x37, 0x2f:
			return s.action(b, s.commandTime())
		case 0x9d:
			return s.send(s.coolTimes(time.Now()))
		case 0x46:
			if err := s.saveSkillState(ctx, time.Now()); err != nil {
				return err
			}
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
			s.observed = nil
			s.target = 0
			s.selected = nil
			if err := s.send(packet{0x5f}.ints(1)); err != nil {
				return err
			}
			return s.list(ctx)
		case 0x0f:
			return s.send(s.bag().list(1))
		case 0xac, 0xad, 0xae, 0xaf:
			return s.recipeRequest(b)
		case 0x11, 0x14:
			return s.changeGear(ctx, b)
		case 0x3f:
			return s.send(s.base().skillList())
		case 0x1c, 0x45:
			if b[0] == 0x45 && len(b) == 10 && le.Uint32(b[1:]) == 19 && s.pet.id != 0 {
				return s.dismissPet()
			}
			if b[0] == 0x45 && len(b) == 10 && le.Uint32(b[1:]) == 0 {
				return s.rest(time.Now(), nil)
			}
			return s.send(s.changeSpeed(b, time.Now()))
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
					s.pending = nil
					if err := s.send(packet{0x49}.ints(s.selected.ObjectID)); err != nil {
						return err
					}
				}
			}
			return s.send(s.movement(b, s.commandTime())...)
		case 0x30:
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
		if err := s.resumeStories(ctx); err != nil {
			return err
		}
		if err := s.resumeDuty(ctx); err != nil {
			return err
		}
		if err := s.resumeKnight(ctx); err != nil {
			return err
		}
		if err := s.resumeTraining(ctx); err != nil {
			return err
		}
		if err := s.resumeTutorial(ctx); err != nil {
			return err
		}
		if err := s.restoreSkillState(ctx, time.Now()); err != nil {
			return err
		}
		slog.Info("Interlude EnterWorld", "object_id", s.selected.ObjectID)
		out := []packet{s.info(), s.bag().list(0), packet{0x45}.ints(0), s.base().skillList(), s.journal.list(), location(*s.selected)}
		now := time.Now()
		out = append(out, s.coolTimes(now))
		if !s.potion.next.IsZero() {
			out = append(out, s.potion.regenPacket())
		}
		if len(s.boosts) > 0 {
			out = append(out, s.effects(now))
		}
		return s.send(out...)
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
		return s.send(s.game.classes.selected(*s.selected, s.id, gameMinutes(s.game.reference, time.Now())))
	case 3:
		return errPacket
	}
	return nil
}
