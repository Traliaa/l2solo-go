package interlude

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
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
	ln      net.Listener
	q       *storage.Queries
	server  storage.InterludeServersRow
	mu      sync.Mutex
	pending map[string]pass
	active  map[string]bool
}

func ListenGame(ctx context.Context, bind string, q *storage.Queries, rows []storage.InterludeServersRow) (*Game, error) {
	probe, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	if _, err := q.InterludeCharacters(probe, ""); err != nil {
		return nil, errors.New("character schema unavailable")
	}
	ln, err := net.Listen("tcp4", bind)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		if row.ID == 1 && int(row.Port) == ln.Addr().(*net.TCPAddr).Port {
			return &Game{ln: ln, q: q, server: row, pending: make(map[string]pass), active: make(map[string]bool)}, nil
		}
	}
	_ = ln.Close()
	return nil, errors.New("server 1 missing or port mismatch")
}

func (g *Game) Close() { _ = g.ln.Close() }

func (g *Game) matches(row storage.InterludeServersRow) bool { return row == g.server }

func (g *Game) available(rows []storage.InterludeServersRow, id byte) bool {
	for _, r := range rows {
		if r.ID == int32(id) && g.matches(r) {
			return true
		}
	}
	return false
}

func (g *Game) issue(user string, d *login.Directory, loginKey []byte) []byte {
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

func (s *stream) read() ([]byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(s, h[:]); err != nil {
		return nil, err
	}
	n := int(le.Uint16(h[:])) - 2
	if n < 1 || n > 8192 {
		return nil, errPacket
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(s, b); err != nil {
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

func (g *Game) handle(ctx context.Context, c net.Conn) error {
	s := &stream{Conn: c}
	if err := s.SetDeadline(time.Now().Add(20 * time.Second)); err != nil {
		return err
	}
	b, err := s.read()
	if err != nil || len(b) < 5 || b[0] != 0 || le.Uint32(b[1:]) != 746 {
		return errPacket
	}
	k := gameKey{8: 0xc8, 0x27, 0x93, 0x01, 0xa1, 0x6c, 0x31, 0x97}
	rand.Read(k[:8])
	msg := append(packet{0, 1}, k[:8]...)
	if err = s.send(msg.ints(1, 1).bytes(1).ints(0)); err != nil {
		return err
	}
	s.in, s.out = k, k
	b, err = s.read()
	if err != nil || b[0] != 8 {
		return errPacket
	}
	name, key := readName(b[1:])
	user := strings.ToLower(name)
	if len(key) < 16 {
		return errPacket
	}
	dir := g.take(user, key[:16])
	if dir == nil {
		return errPacket
	}
	defer func() { g.mu.Lock(); delete(g.active, user); g.mu.Unlock() }()
	session := play{stream: s, game: g, dir: dir, user: user, id: int32(le.Uint32(key[4:]))}
	if err = session.check(ctx); err != nil {
		return err
	}
	if err = session.list(ctx); err != nil {
		return err
	}
	limit := rate.NewLimiter(30, 60)
	for {
		if err = s.SetDeadline(time.Now().Add(3 * time.Minute)); err != nil {
			return err
		}
		b, err = s.read()
		if err != nil {
			return err
		}
		if !limit.Allow() {
			return errPacket
		}
		if b[0] == 9 {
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
	}
}

type play struct {
	*stream
	game     *Game
	dir      *login.Directory
	user     string
	id       int32
	checked  time.Time
	chars    []storage.InterludeCharacter
	selected *storage.InterludeCharacter
	inside   bool
}

func (s *play) check(ctx context.Context) error {
	q, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	rows, err := s.dir.Servers(q)
	if err != nil || !s.game.available(rows, 1) {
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
	return s.send(selection(chars, s.id))
}

func (s *play) process(ctx context.Context, b []byte) error {
	if s.inside {
		switch b[0] {
		case 0x46:
			s.inside = false
			s.selected = nil
			if err := s.send(packet{0x5f}.ints(1)); err != nil {
				return err
			}
			return s.list(ctx)
		case 0x0f:
			return s.send(items())
		case 0x3f:
			return s.send(skills())
		case 1:
			return s.send(packet{0x25}, location(*s.selected))
		case 0x30:
			return s.send(location(*s.selected))
		}
		return nil
	}
	if s.selected != nil {
		if b[0] != 3 {
			return errPacket
		}
		s.inside = true
		slog.Info("Interlude EnterWorld", "object_id", s.selected.ObjectID)
		return s.send(userInfo(*s.selected), items(), packet{0x45}.ints(0), skills(), packet{0x80, 0, 0}, location(*s.selected))
	}
	switch b[0] {
	case 14:
		return s.send(templates())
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
		return s.send(selected(*s.selected, s.id))
	case 3:
		return errPacket
	}
	return nil
}
