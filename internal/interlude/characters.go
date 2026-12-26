package interlude

import (
	"context"
	"log/slog"
	"math"
	"regexp"
	"time"

	"l2solo/internal/storage"
)

// Packet layouts follow the supplied CT0 network/serverpackets (see NOTICE).
type packet []byte

func (p packet) ints(v ...int32) packet {
	for _, n := range v {
		p = le.AppendUint32(p, uint32(n))
	}
	return p
}

func (p packet) bytes(v ...byte) packet { return append(p, v...) }

func (p packet) zero(n int) packet { return append(p, make([]byte, n)...) }

func (p packet) text(s string) packet {
	for i := 0; i < len(s); i++ {
		p = append(p, s[i], 0)
	}
	return append(p, 0, 0)
}

func (p packet) doubles(v ...float64) packet {
	for _, n := range v {
		p = le.AppendUint64(p, math.Float64bits(n))
	}
	return p
}

type template struct{ race, class, str, dex, con, intel, wit, men int32 }

// Level-one preview defaults. The source archive omits data/stats/players/templates.
var starters = []template{
	{0, 0, 40, 30, 43, 21, 11, 25}, {0, 10, 22, 21, 27, 41, 20, 39},
	{1, 18, 36, 35, 36, 23, 14, 26}, {1, 25, 21, 24, 25, 37, 23, 40},
	{2, 31, 41, 34, 32, 25, 12, 26}, {2, 38, 23, 23, 24, 44, 19, 37},
	{3, 44, 40, 26, 47, 18, 12, 27}, {3, 49, 27, 24, 31, 31, 15, 42},
	{4, 53, 39, 29, 45, 20, 10, 27},
}

func starter(class int32) (template, bool) {
	for _, v := range starters {
		if v.class == class {
			return v, true
		}
	}
	return template{}, false
}

func templates() packet {
	p := packet{0x17}.ints(int32(len(starters)))
	for _, t := range starters {
		p = p.ints(t.race, t.class)
		for _, n := range []int32{t.str, t.dex, t.con, t.intel, t.wit, t.men} {
			p = p.ints(70, n, 10)
		}
	}
	return p
}

var validCharacter = regexp.MustCompile("^[A-Za-z][A-Za-z0-9]{2,15}$")

func parseCharacter(b []byte) (storage.CreateInterludeCharacterParams, bool) {
	name, data := readName(b)
	var a storage.CreateInterludeCharacterParams
	if !validCharacter.MatchString(name) || len(data) < 48 {
		return a, false
	}
	field := func(i int) int32 { return int32(le.Uint32(data[4*i:])) }
	a.Name, a.Sex, a.ClassID = name, field(1), field(2)
	a.Hair, a.Color, a.Face = field(9), field(10), field(11)
	t, ok := starter(a.ClassID)
	return a, ok && t.race == field(0) && a.Sex >= 0 && a.Sex <= 1 && a.Hair >= 0 && a.Hair <= 4+2*a.Sex && a.Color >= 0 && a.Color <= 3 && a.Face >= 0 && a.Face <= 2
}

func (s *play) create(ctx context.Context, b []byte) error {
	fail := func(n int32) error { return s.send(packet{0x1a}.ints(n)) }
	a, ok := parseCharacter(b)
	if !ok {
		return fail(4)
	}
	if len(s.chars) >= 7 {
		return fail(1)
	}
	a.OwnerName = s.user
	a.Slot = int32(len(s.chars))
	q, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	n, err := s.game.q.CreateInterludeCharacter(q, a)
	if err != nil {
		slog.Warn("CT0 character creation unavailable")
		return fail(0)
	}
	if n == 0 {
		return fail(2)
	}
	if err = s.send(packet{0x19}.ints(1)); err != nil {
		return err
	}
	return s.list(ctx)
}

// Talking Island village. A client cannot supply coordinates or stats.
const (
	spawnX = -84141
	spawnY = 244623
	spawnZ = -3729
	hp     = 100
	mp     = 60
)

type character = storage.InterludeCharacter

func selection(chars []character, id int32) packet {
	p := packet{0x13}.ints(int32(len(chars)))
	for i, c := range chars {
		t, _ := starter(c.ClassID)
		var active int32
		if i == len(chars)-1 {
			active = 1
		}
		p = p.text(c.Name).ints(c.ObjectID).text(c.OwnerName).ints(id, 0, 0, c.Sex, t.race, c.ClassID, 1, 0, 0, 0)
		p = p.doubles(hp, mp).ints(0, 0, 0, 1, 0).zero(9*4 + 34*4)
		p = p.ints(c.Hair, c.Color, c.Face).doubles(hp, mp).ints(0, c.ClassID, active).bytes(0).ints(0)
	}
	return p
}

func selected(c character, id int32) packet {
	t, _ := starter(c.ClassID)
	p := packet{0x15}.text(c.Name).ints(c.ObjectID).text("").ints(id, 0, 0, c.Sex, t.race, c.ClassID, 1, spawnX, spawnY, spawnZ)
	p = p.doubles(hp, mp).ints(0, 0, 0, 1, 0, 0, t.intel, t.str, t.con, t.men, t.dex, t.wit)
	return p.zero(32*4).ints(720, 0, c.ClassID).zero(12 * 4)
}

func userInfo(c character) packet {
	t, _ := starter(c.ClassID)
	p := packet{4}.ints(spawnX, spawnY, spawnZ, 0, c.ObjectID).text(c.Name)
	p = p.ints(t.race, c.Sex, c.ClassID, 1, 0, 0, t.str, t.dex, t.con, t.intel, t.wit, t.men, hp, hp, mp, mp, 0, 0, 69000, 20)
	// 17 object IDs, 17 display IDs, then 17 augmentation slots.
	p = p.zero(51*4).ints(4, 330, 10, 30, 30, 40, 3, 300, 330, 10, 0, 0)
	p = p.ints(115, 70, 50, 30, 0, 0, 0, 0).doubles(1, 1, 9, 23)
	p = p.ints(c.Hair, c.Color, c.Face, 0).text("").zero(5*4 + 3)
	p = p.ints(0, 0).zero(2+1+4+1).ints(0, 0, 0).bytes(80, 0)
	p = p.ints(c.ClassID, 0, 50, 50).zero(2+4+3).ints(0, 0, 0, 0xffffff)
	return p.bytes(1).ints(0, 0, 0xffff77, 0)
}

func items() packet { return packet{0x1b, 0, 0, 0, 0} }

func skills() packet { return packet{0x58}.ints(0) }

func location(c character) packet { return packet{0x61}.ints(c.ObjectID, spawnX, spawnY, spawnZ, 0) }
