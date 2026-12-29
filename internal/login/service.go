// Package login provides player authentication independently of the admin SSO.
package login

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/time/rate"
	"l2solo/internal/storage"
)

var (
	ErrDenied    = errors.New("login refused")
	ErrSession   = errors.New("invalid session or unavailable server")
	ErrBusy      = errors.New("login service busy")
	ErrDuplicate = errors.New("account already exists")
	validName    = regexp.MustCompile("^[A-Za-z0-9_]{3,32}$")
)

type Service struct {
	q       *storage.Queries
	dummy   []byte
	limit   *rate.Limiter
	workers chan struct{}
}

func New(db *sql.DB) (*Service, error) {
	if db == nil {
		return nil, errors.New("database required")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(rand.Text()), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	return &Service{q: storage.New(db), dummy: hash, limit: rate.NewLimiter(10, 20), workers: make(chan struct{}, 2)}, nil
}

func (s *Service) acquire(ctx context.Context, user string, password []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validName.MatchString(user) || len(password) < 8 || len(password) > 72 {
		return ErrDenied
	}
	if !s.limit.Allow() {
		return ErrBusy
	}
	select {
	case s.workers <- struct{}{}:
		return nil
	default:
		return ErrBusy
	}
}

func (s *Service) Register(ctx context.Context, user string, password []byte) error {
	return s.RegisterBy(ctx, user, password, "cli")
}

func (s *Service) RegisterBy(ctx context.Context, user string, password []byte, actor string) error {
	return s.register(ctx, s.q, user, password, actor)
}

// RegisterIn lets a caller link a new account within the same transaction.
func (s *Service) RegisterIn(ctx context.Context, tx *sql.Tx, user string, password []byte, actor string) error {
	return s.register(ctx, s.q.WithTx(tx), user, password, actor)
}

func (s *Service) register(ctx context.Context, q *storage.Queries, user string, password []byte, actor string) error {
	if err := s.acquire(ctx, user, password); err != nil {
		return err
	}
	defer func() { <-s.workers }()
	hash, err := bcrypt.GenerateFromPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	n, err := q.CreatePlayer(ctx, storage.CreatePlayerParams{Actor: actor, Username: strings.ToLower(user), PasswordHash: string(hash)})
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrDuplicate
	}
	return nil
}

func digest(key string) []byte {
	d := sha256.Sum256([]byte(key))
	return d[:]
}

type Session struct {
	Key     string `json:"-"`
	Servers []storage.ListServersRow
}

// Authenticate replaces the previous session only after a successful password
// check. No transaction or database connection is held while bcrypt runs.
func (s *Service) Authenticate(ctx context.Context, user string, password []byte) (Session, error) {
	account, err := s.verify(ctx, user, password)
	user = strings.ToLower(user)
	if err != nil {
		return Session{}, err
	}
	servers, err := s.q.ListServers(ctx)
	if err != nil {
		return Session{}, err
	}
	key := rand.Text()
	n, err := s.q.IssueLogin(ctx, storage.IssueLoginParams{Username: user, Revision: account.Revision, PasswordHash: account.PasswordHash, Digest: digest(key)})
	if err != nil {
		return Session{}, err
	}
	if n != 1 {
		return Session{}, ErrDenied
	}
	return Session{Key: key, Servers: servers}, nil
}

// Select consumes a login key and creates a short-lived server-bound ticket.
func (s *Service) Select(ctx context.Context, key string, id int32) (string, error) {
	if key == "" || id <= 0 {
		return "", ErrSession
	}
	ticket := rand.Text()
	n, err := s.q.SelectServer(ctx, storage.SelectServerParams{Target: id, OldDigest: digest(key), NewDigest: digest(ticket)})
	if err != nil {
		return "", err
	}
	if n != 1 {
		return "", ErrSession
	}
	return ticket, nil
}

func (s *Service) Redeem(ctx context.Context, ticket string, id int32) (string, error) {
	if ticket == "" || id <= 0 {
		return "", ErrSession
	}
	name, err := s.q.Redeem(ctx, storage.RedeemParams{Target: id, Digest: digest(ticket)})
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrSession
	}
	return name, err
}

func (s *Service) verify(ctx context.Context, user string, password []byte) (storage.ReserveAttemptRow, error) {
	if err := s.acquire(ctx, user, password); err != nil {
		return storage.ReserveAttemptRow{}, err
	}
	defer func() { <-s.workers }()

	account, err := s.q.ReserveAttempt(ctx, strings.ToLower(user))
	if errors.Is(err, sql.ErrNoRows) {
		// Use the same amount of password work for absent and disabled accounts.
		_ = bcrypt.CompareHashAndPassword(s.dummy, password)
		return storage.ReserveAttemptRow{}, ErrDenied
	}
	if err != nil {
		return storage.ReserveAttemptRow{}, err
	}
	if err = bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), password); err != nil {
		return storage.ReserveAttemptRow{}, ErrDenied
	}
	return account, nil
}

// Directory is connection-scoped and never grants entry to a game server.
type Directory struct {
	q        *storage.Queries
	identity storage.DirectoryAccessParams
}

func (s *Service) OpenDirectory(ctx context.Context, user string, password []byte) (*Directory, error) {
	account, err := s.verify(ctx, user, password)
	user = strings.ToLower(user)
	if err != nil {
		return nil, err
	}
	return &Directory{q: s.q, identity: storage.DirectoryAccessParams{Username: user, Revision: account.Revision}}, nil
}

func (d *Directory) Servers(ctx context.Context) ([]storage.InterludeServersRow, error) {
	allowed, err := d.q.DirectoryAccess(ctx, d.identity)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrDenied
	}
	return d.q.InterludeServers(ctx)
}

// Identity is sent only over the private login-to-world pipe.
func (d *Directory) Identity() storage.DirectoryAccessParams { return d.identity }

// ResumeDirectory rechecks the account revision before issuing a play ticket.
// The game also checks it again on redemption and throughout the session.
func ResumeDirectory(ctx context.Context, db *sql.DB, identity storage.DirectoryAccessParams) (*Directory, error) {
	q := storage.New(db)
	allowed, err := q.DirectoryAccess(ctx, identity)
	if err != nil {
		return nil, err
	}
	if !allowed {
		return nil, ErrDenied
	}
	return &Directory{q: q, identity: identity}, nil
}
