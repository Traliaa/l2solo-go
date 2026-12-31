package interlude

import (
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"math/rand/v2"
	"time"
	"unicode"
	"unicode/utf16"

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
	for _, v := range utf16.Encode([]rune(s)) {
		p = le.AppendUint16(p, v)
	}
	return append(p, 0, 0)
}

func (p packet) doubles(v ...float64) packet {
	for _, n := range v {
		p = le.AppendUint64(p, math.Float64bits(n))
	}
	return p
}

// NewCharacter lists the nine starting classes in this exact order.
var starters = []template{
	{race: 0, class: 0}, {race: 0, class: 10}, {race: 1, class: 18}, {race: 1, class: 25},
	{race: 2, class: 31}, {race: 2, class: 38}, {race: 3, class: 44}, {race: 3, class: 49}, {race: 4, class: 53},
}

func starter(class int32) (template, bool) {
	for _, v := range starters {
		if v.class == class {
			return v, true
		}
	}
	return template{}, false
}

func (r roster) templates() packet {
	p := packet{0x17}.ints(int32(len(starters)))
	for _, base := range starters {
		t := r[base.class]
		p = p.ints(t.race, t.class)
		for _, n := range []int32{t.str, t.dex, t.con, t.intel, t.wit, t.men} {
			p = p.ints(70, n, 10)
		}
	}
	return p
}

// CharacterCreate and StringUtil.isAlphaNumeric validate Java char values
// (UTF-16 code units). A surrogate is not itself a letter or digit.
const characterOK int32 = -1

func parseCharacter(b []byte) (storage.CreateInterludeCharacterParams, int32) {
	var a storage.CreateInterludeCharacterParams
	var name [16]rune
	n := 0
	for {
		if len(b) < 2 {
			return a, 0
		}
		v := rune(le.Uint16(b))
		b = b[2:]
		if v == 0 {
			break
		}
		if n == len(name) {
			return a, 3
		}
		name[n] = v
		n++
	}
	if n == 0 {
		return a, 3
	}
	for _, v := range name[:n] {
		if !unicode.IsLetter(v) && !unicode.IsDigit(v) {
			return a, 4
		}
	}
	if len(b) < 48 {
		return a, 0
	}
	field := func(i int) int32 { return int32(le.Uint32(b[4*i:])) }
	// The server determines race from the selected class, not the client.
	a.Name = string(name[:n])
	if field(1) != 0 {
		a.Sex = 1
	}
	a.ClassID = field(2)
	a.Hair, a.Color, a.Face = int32(int8(field(9))), int32(int8(field(10))), int32(int8(field(11)))
	if _, ok := starter(a.ClassID); !ok || a.Hair < 0 || a.Hair > 4+2*a.Sex || a.Color < 0 || a.Color > 3 || a.Face < 0 || a.Face > 2 {
		return a, 0
	}
	return a, characterOK
}

// The selection packet uses list indexes, while storage keeps stable slots.
// An account can have gaps. Never renumber existing characters.
func freeCharacterSlot(chars []character) int32 {
	var used [7]bool
	for _, c := range chars {
		if c.Slot < 0 || c.Slot >= int32(len(used)) || used[c.Slot] {
			return -1
		}
		used[c.Slot] = true
	}
	for i, taken := range used {
		if !taken {
			return int32(i)
		}
	}
	return -1
}

func (s *play) create(ctx context.Context, b []byte) error {
	fail := func(n int32) error { return s.send(packet{0x1a}.ints(n)) }
	a, reason := parseCharacter(b)
	if reason != characterOK {
		return fail(reason)
	}
	a.Slot = freeCharacterSlot(s.chars)
	if a.Slot < 0 {
		return fail(1)
	}
	points := s.game.classes[a.ClassID].points
	if len(points) == 0 {
		return fail(0)
	}
	spawn := points[rand.IntN(len(points))]
	a.PosX, a.PosY, a.PosZ = spawn.x, spawn.y, spawn.z
	a.OwnerName = s.user
	q, stop := context.WithTimeout(ctx, 3*time.Second)
	defer stop()
	bar, err := json.Marshal(starterShortcuts(s.game.classes[a.ClassID]))
	if err != nil {
		return fail(0)
	}
	a.StarterBar = bar
	n, err := s.game.q.CreateInterludeCharacter(q, a)
	if err != nil {
		slog.Warn("CT0 character creation unavailable")
		return fail(0)
	}
	if n == 0 {
		return fail(2)
	}
	slog.Info("CT0 character created", "class", a.ClassID, "x", a.PosX, "y", a.PosY, "z", a.PosZ)
	if err = s.send(packet{0x19}.ints(1)); err != nil {
		return err
	}
	return s.list(ctx)
}

type character = storage.InterludeCharacter

func (r roster) selection(chars []character, id int32, bags map[int32]bag) packet {
	return r.selectionWithBase(chars, id, bags, nil)
}

// Current and maximum resources occupy separate fields in the list.
func (t template) selectionVitals(p packet, c character) packet {
	hp, mp := t.hp, t.mp
	if c.CurrentHp.Valid {
		hp = c.CurrentHp.Float64
	}
	if c.CurrentMp.Valid {
		mp = c.CurrentMp.Float64
	}
	return p.doubles(hp, mp)
}

func (r roster) selectionWithBase(chars []character, id int32, bags map[int32]bag, bases map[int32]int32) packet {
	p := packet{0x13}.ints(int32(len(chars)))
	for i, c := range chars {
		t := r[c.ClassID].atXP(c.Xp)
		var active int32
		if i == len(chars)-1 {
			active = 1
		}
		base := c.ClassID
		if v, ok := bases[c.ObjectID]; ok {
			base = v
		}
		p = p.text(c.Name).ints(c.ObjectID).text(c.OwnerName).ints(id, 0, 0, c.Sex, r[base].race, base, 1, 0, 0, 0)
		p = t.selectionVitals(p, c).ints(c.Sp, int32(c.Xp), int32(c.Xp>>32), t.level, 0).zero(9 * 4)
		p = bags[c.ObjectID].doll(p)
		p = p.ints(c.Hair, c.Color, c.Face).doubles(t.hp, t.mp).ints(0, c.ClassID, active).bytes(bags[c.ObjectID].weaponGlow()).ints(0)
	}
	return p
}

func (r roster) selected(c character, id, minutes int32) packet {
	return r.selectedWithBase(c, id, minutes, 0)
}
func (r roster) selectedWithBase(c character, id, minutes, base int32) packet {
	t := r[c.ClassID].atXP(c.Xp)
	if base != 0 {
		t.race = r[base].race
	}
	p := packet{0x15}.text(c.Name).ints(c.ObjectID).text("").ints(id, 0, 0, c.Sex, t.race, c.ClassID, 1, c.PosX, c.PosY, c.PosZ)
	p = t.selectionVitals(p, c).ints(c.Sp, int32(c.Xp), int32(c.Xp>>32), t.level, 0, 0, t.intel, t.str, t.con, t.men, t.dex, t.wit)
	return p.zero(32*4).ints(minutes, 0, c.ClassID).zero(12 * 4)
}

func (r roster) userInfo(c character, b bag) packet {
	t, load, weapon := b.attributes(r[c.ClassID].atXP(c.Xp))
	return t.playerInfo(c, b, int32(t.hp), int32(t.mp), load, weapon, 0, 0, 0)
}
func (t template) playerInfo(c character, b bag, hp, mp, load, weapon int32, store, craft, match byte) packet {
	p := packet{4}.ints(c.PosX, c.PosY, c.PosZ, 0, c.ObjectID).text(c.Name)
	base := c.ClassID
	if t.originalClass != 0 {
		base = t.originalClass
	}
	p = p.ints(t.race, c.Sex, base, t.level, int32(c.Xp), int32(c.Xp>>32), t.str, t.dex, t.con, t.intel, t.wit, t.men, int32(t.hp), hp, int32(t.mp), mp, c.Sp, load, t.maxLoad, weapon)
	// 17 object IDs, 17 display IDs, then 17 augmentation slots.
	p = b.doll(p).zero(17*4).ints(t.pAtk, t.pSpeed, t.pDef, t.evasion, t.accuracy, t.crit, t.mAtk, t.mSpeed, t.pSpeed, t.mDef, 0, 0)
	fr, fw := flySpeeds(t.mount, t.run, t.walk)
	p = p.ints(t.run, t.walk, t.swimRun, t.swimWalk, 0, 0, fr, fw).doubles(t.mods.dexAt(t.dex), t.atkSpeedRatio, t.radius[c.Sex], t.height[c.Sex])
	p = p.ints(c.Hair, c.Color, c.Face, 0).text("").ints(t.clanID, 0, t.allyID, t.allyCrest, t.relation).bytes(mountKind(t.mount), store, craft)
	p = p.ints(c.PkKills, 0).zero(2).bytes(match).zero(4+1).ints(0, 0, mountDisplay(t.mount)).bytes(80, 0)
	p = p.ints(c.ClassID, 0, int32(t.cp), t.currentCP).bytes(b.weaponGlow()).zero(1+4).bytes(t.noble, t.hero, 0).ints(0, 0, 0, 0xffffff)
	return p.bytes(1).ints(0, 0, 0xffff77, 0)
}

func location(c character) packet {
	return packet{0x61}.ints(c.ObjectID, c.PosX, c.PosY, c.PosZ, c.Heading)
}
