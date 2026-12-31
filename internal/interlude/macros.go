package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"l2solo/internal/storage"
)

const (
	firstMacroID = 1000
	maxMacros    = 24
	invalidMacro = 810
)

// Commands are client data. In particular, text commands never enter the
// chat, GM, bypass or skill dispatchers on the server.
type clientMacro struct {
	ID                         int32
	Name, Description, Acronym string
	Icon                       byte
	Commands                   []macroCommand
}

type macroCommand struct {
	Kind     byte
	Argument int32
	Detail   byte
	Text     string
}

// RequestMakeMacro counts UTF-16 code units, including spaces but not NULs.
func parseMacro(b packet) (clientMacro, int32) {
	var m clientMacro
	if len(b) < 5 || b[0] != 0xc1 {
		return m, invalidMacro
	}
	m.ID = int32(le.Uint32(b[1:]))
	if m.ID != 0 && m.ID < firstMacroID {
		return m, invalidMacro
	}
	m.Name, b = readText(b[5:], 40)
	if b == nil {
		return m, invalidMacro
	}
	if strings.TrimSpace(m.Name) == "" {
		return m, 838
	}
	before := len(b)
	m.Description, b = readText(b, 80)
	if b == nil {
		return m, invalidMacro
	}
	if before-len(b) > 2*33 {
		return m, 837
	}
	m.Acronym, b = readText(b, 4)
	if len(b) < 2 || b[1] > 12 {
		return m, invalidMacro
	}
	m.Icon = b[0]
	count := int(b[1])
	b = b[2:]
	remaining := 255
	for range count {
		if len(b) < 7 || b[1] > 6 {
			return m, invalidMacro
		}
		// The client entry byte is advisory. SendMacroList renumbers from one.
		cmd := macroCommand{Kind: b[1], Argument: int32(le.Uint32(b[2:])), Detail: b[6]}
		before = len(b) - 7
		cmd.Text, b = readText(b[7:], remaining)
		if b == nil {
			return m, invalidMacro
		}
		remaining -= (before-len(b))/2 - 1
		m.Commands = append(m.Commands, cmd)
	}
	if len(b) != 0 {
		return m, invalidMacro
	}
	return m, 0
}

type macroBook struct {
	next    int32
	entries []clientMacro
}

func (book macroBook) index(id int32) int {
	return slices.IndexFunc(book.entries, func(m clientMacro) bool { return m.ID == id })
}

func (book *macroBook) put(m clientMacro) int32 {
	for _, other := range book.entries {
		if other.ID != m.ID && strings.EqualFold(other.Name, m.Name) {
			return 839
		}
	}
	if m.ID == 0 {
		if len(book.entries) >= maxMacros || book.next == math.MaxInt32 {
			return 797
		}
		m.ID = book.next
		book.next++
		book.entries = append(book.entries, m)
	} else {
		i := book.index(m.ID)
		if i < 0 {
			return invalidMacro
		}
		book.entries[i] = m
	}
	return 0
}

func (s *play) macroList(book macroBook) []packet {
	s.macroRevision = max(1, s.macroRevision) + 1
	header := func(present byte) packet {
		return packet{0xe7}.ints(s.macroRevision).bytes(0, byte(len(book.entries)), present)
	}
	if len(book.entries) == 0 {
		return []packet{header(0)}
	}
	out := make([]packet, 0, len(book.entries))
	for _, m := range book.entries {
		p := header(1).ints(m.ID).text(m.Name).text(m.Description).text(m.Acronym).bytes(m.Icon, byte(len(m.Commands)))
		for i, c := range m.Commands {
			p = p.bytes(byte(i+1), c.Kind).ints(c.Argument).bytes(c.Detail).text(c.Text)
		}
		out = append(out, p)
	}
	return out
}

// A partially imported record must never invalidate a network frame or
// turn a malformed identifier into a different shortcut target.
func (book macroBook) valid() bool {
	if len(book.entries) > maxMacros || book.next < firstMacroID {
		return false
	}
	validText := func(text string, limit int) bool {
		return len(text) <= 4*limit && len(utf16.Encode([]rune(text))) <= limit && strings.IndexFunc(text, func(r rune) bool { return r == utf8.RuneError || unicode.IsControl(r) }) < 0
	}
	for i, m := range book.entries {
		if m.ID < firstMacroID || m.ID >= book.next || book.index(m.ID) != i || len(m.Commands) > 12 || strings.TrimSpace(m.Name) == "" || !validText(m.Name, 40) || !validText(m.Description, 32) || !validText(m.Acronym, 4) {
			return false
		}
		remaining := 255
		for _, cmd := range m.Commands {
			if cmd.Kind > 6 || !validText(cmd.Text, remaining) {
				return false
			}
			remaining -= len(utf16.Encode([]rune(cmd.Text)))
		}
	}
	return true
}

func (s *play) readMacros(ctx context.Context, q *storage.Queries) (macroBook, error) {
	row, err := q.ReadMacros(ctx, storage.ReadMacrosParams{CharacterID: s.selected.ObjectID, OwnerName: s.user})
	if errors.Is(err, sql.ErrNoRows) {
		return macroBook{next: firstMacroID}, nil
	}
	if err != nil {
		return macroBook{}, err
	}
	book := macroBook{next: row.NextID}
	if err = json.Unmarshal(row.Entries, &book.entries); err != nil {
		return macroBook{}, err
	}
	if !book.valid() {
		return macroBook{}, errors.New("invalid saved macros")
	}
	return book, nil
}

// Lock the character before reading even an empty book. All macro edits,
// deletes and shortcut bindings take this lock in the same order.
func (s *play) changeMacros(ctx context.Context, change func(*storage.Queries, *macroBook) error) (macroBook, error) {
	if !s.ownsCharacter() || s.worldBot || s.localMapBot || s.game.db == nil || s.game.q == nil {
		return macroBook{}, errRefused
	}
	tx, err := s.game.db.BeginTx(ctx, nil)
	if err != nil {
		return macroBook{}, err
	}
	defer func() { _ = tx.Rollback() }()
	q := s.game.q.WithTx(tx)
	if _, err = q.LockQuestActor(ctx, storage.LockQuestActorParams{OwnerName: s.user, ObjectID: s.selected.ObjectID}); err != nil {
		return macroBook{}, err
	}
	book, err := s.readMacros(ctx, q)
	if err != nil {
		return macroBook{}, err
	}
	if err = change(q, &book); err != nil {
		return macroBook{}, err
	}
	return book, tx.Commit()
}

func (s *play) macroRequest(parent context.Context, b packet) error {
	fail := func(id int32) error { return s.send(packet{0x64}.ints(id, 0)) }
	var m clientMacro
	var msg int32
	if len(b) == 0 {
		return fail(invalidMacro)
	}
	remove := b[0] == 0xc2
	if remove {
		if len(b) != 5 {
			return fail(invalidMacro)
		}
		m.ID = int32(le.Uint32(b[1:]))
		if m.ID < firstMacroID {
			return fail(invalidMacro)
		}
	} else {
		m, msg = parseMacro(b)
		if msg != 0 {
			return fail(msg)
		}
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	book, err := s.changeMacros(ctx, func(q *storage.Queries, book *macroBook) error {
		id := s.selected.ObjectID
		if remove {
			i := book.index(m.ID)
			if i < 0 {
				return nil
			}
			book.entries = slices.Delete(book.entries, i, i+1)
			if err := q.DeleteMacroShortcuts(ctx, storage.DeleteMacroShortcutsParams{CharacterID: id, OwnerName: s.user, TargetID: m.ID}); err != nil {
				return err
			}
		} else if msg = book.put(m); msg != 0 {
			return errRefused
		}
		data, err := json.Marshal(book.entries)
		if err != nil {
			return err
		}
		n, err := q.SaveMacros(ctx, storage.SaveMacrosParams{CharacterID: id, OwnerName: s.user, NextID: book.next, Entries: data})
		if err == nil && n != 1 {
			return errRefused
		}
		return err
	})
	if msg != 0 {
		return fail(msg)
	}
	if err != nil {
		if !errors.Is(err, errRefused) {
			slog.Warn("macro update failed", "server", s.game.server.ID)
		}
		return s.send(packet{37})
	}
	out := s.macroList(book)
	if remove {
		bar, err := s.shortcutInit(parent)
		if err != nil {
			slog.Warn("macro shortcut refresh failed", "character", s.selected.ObjectID, "server", s.game.server.ID)
		} else {
			out = append(out, bar)
		}
	}
	return s.send(out...)
}

func (s *play) macroInit(parent context.Context) ([]packet, error) {
	if s.game.q == nil || s.worldBot || s.localMapBot {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	book, err := s.readMacros(ctx, s.game.q)
	if err != nil {
		return nil, err
	}
	return s.macroList(book), nil
}
