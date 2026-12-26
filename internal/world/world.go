// Package world runs a small shared grid with durable, server-controlled positions.
package world

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"l2solo/internal/storage"
)

var validName = regexp.MustCompile("^[a-z][a-z0-9_]{2,19}$")

type Reply struct {
	Creatures  []storage.VisibleCreaturesRow `json:"creatures,omitempty"`
	Defeated   string                        `json:"defeated,omitempty"`
	Error      string                        `json:"error,omitempty"`
	Characters *[]storage.AvatarsRow         `json:"characters,omitempty"`
	Self       *storage.AvatarsRow           `json:"self,omitempty"`
	Nearby     []storage.NearbyRow           `json:"nearby,omitempty"`
}

var steps = map[string][2]int32{"north": {0, 1}, "south": {0, -1}, "east": {1, 0}, "west": {-1, 0}}

// Act locks the session before reading its selection. A replacement login
// therefore cannot race an earlier connection's move or disconnect.
func Act(ctx context.Context, db *sql.DB, digest []byte, line string) (Reply, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return Reply{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := storage.New(tx)
	s, err := q.RenewWorld(ctx, digest)
	if errors.Is(err, sql.ErrNoRows) {
		return Reply{Error: "expired"}, nil
	}
	if err != nil {
		return Reply{}, err
	}
	reply, err := apply(ctx, q, s, digest, line)
	if err != nil || reply.Error != "" {
		return reply, err
	}
	return reply, tx.Commit()
}

func apply(ctx context.Context, q *storage.Queries, s storage.RenewWorldRow, digest []byte, line string) (Reply, error) {
	op, arg, _ := strings.Cut(line, " ")
	switch op {
	case "list":
		if arg != "" {
			return Reply{Error: "command"}, nil
		}
		rows, err := q.Avatars(ctx, s.Username)
		return Reply{Characters: &rows}, err
	case "create", "enter":
		if s.CurrentName != "" {
			return Reply{Error: "already_entered"}, nil
		}
		if !validName.MatchString(arg) {
			return Reply{Error: "name"}, nil
		}
		if op == "create" {
			n, err := q.NewAvatar(ctx, storage.NewAvatarParams{OwnerName: s.Username, Name: arg})
			if err != nil {
				return Reply{}, err
			}
			if n == 0 {
				return Reply{Error: "taken_or_full"}, nil
			}
			rows, err := q.Avatars(ctx, s.Username)
			return Reply{Characters: &rows}, err
		}
		n, err := q.EnterWorld(ctx, storage.EnterWorldParams{Digest: digest, Chosen: arg})
		if err != nil {
			return Reply{}, err
		}
		if n == 0 {
			return Reply{Error: "not_owned"}, nil
		}
		s.CurrentName = arg
	case "move":
		d, ok := steps[arg]
		if !ok || s.CurrentName == "" {
			return Reply{Error: "invalid_move"}, nil
		}
		v, err := q.StepAvatar(ctx, storage.StepAvatarParams{OwnerName: s.Username, Name: s.CurrentName, Dx: d[0], Dy: d[1]})
		if errors.Is(err, sql.ErrNoRows) {
			return Reply{Error: "boundary"}, nil
		}
		if err != nil {
			return Reply{}, err
		}
		return view(ctx, q, storage.AvatarsRow(v))
	case "attack", "rest":
		if s.CurrentName == "" {
			return Reply{Error: "not_entered"}, nil
		}
		if op == "attack" {
			return attack(ctx, q, s, arg)
		}
		if arg != "" {
			return Reply{Error: "command"}, nil
		}
		v, err := q.RestAtCamp(ctx, storage.RestAtCampParams{Name: s.CurrentName, OwnerName: s.Username})
		if errors.Is(err, sql.ErrNoRows) {
			return Reply{Error: "not_at_camp"}, nil
		}
		if err != nil {
			return Reply{}, err
		}
		return view(ctx, q, storage.AvatarsRow(v))
	case "look":
		if arg != "" || s.CurrentName == "" {
			return Reply{Error: "not_entered"}, nil
		}
	default:
		return Reply{Error: "command"}, nil
	}
	rows, err := q.Avatars(ctx, s.Username)
	if err != nil {
		return Reply{}, err
	}
	for _, v := range rows {
		if v.Name == s.CurrentName {
			return view(ctx, q, v)
		}
	}
	return Reply{Error: "not_owned"}, nil
}

func view(ctx context.Context, q *storage.Queries, v storage.AvatarsRow) (Reply, error) {
	nearby, err := q.Nearby(ctx, storage.NearbyParams{Self: v.Name, Cx: v.X, Cy: v.Y})
	if err != nil {
		return Reply{}, err
	}
	creatures, err := q.VisibleCreatures(ctx, storage.VisibleCreaturesParams{Cx: v.X, Cy: v.Y})
	return Reply{Self: &v, Nearby: nearby, Creatures: creatures}, err
}

// The creature revision identifies the exact hit the player saw. Both the
// strike and its consequences commit together inside Act.
func attack(ctx context.Context, q *storage.Queries, s storage.RenewWorldRow, arg string) (Reply, error) {
	name, version, _ := strings.Cut(arg, " ")
	rev, err := strconv.ParseInt(version, 10, 64)
	if err != nil || rev < 1 || !validName.MatchString(name) {
		return Reply{Error: "invalid_attack"}, nil
	}
	won, err := q.Strike(ctx, storage.StrikeParams{Hero: s.CurrentName, Player: s.Username, Target: name, Expected: rev})
	if errors.Is(err, sql.ErrNoRows) {
		return Reply{Error: "target_unavailable"}, nil
	}
	if err != nil {
		return Reply{}, err
	}
	v, err := q.ResolveStrike(ctx, storage.ResolveStrikeParams{Name: s.CurrentName, OwnerName: s.Username, Won: won})
	if err != nil {
		return Reply{}, err
	}
	r, err := view(ctx, q, storage.AvatarsRow(v))
	if won {
		r.Defeated = name
	}
	return r, err
}
