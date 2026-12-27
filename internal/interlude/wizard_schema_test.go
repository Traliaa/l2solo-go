package interlude

import (
	"bytes"
	"os"
	"testing"

	"l2solo/internal/storage"
)

// Test-only roster. Schema support must not register a new starting class.
func TestWizardSchemaReconnect(t *testing.T) {
	root, dsn := os.Getenv("TEST_CT0_WIZARD"), os.Getenv("TEST_WIZARD_DB")
	if root == "" || dsn == "" {
		t.Skip("requires operator pack and disposable PostgreSQL through 016")
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := loadGamePack(root, "")
	must(err)
	w, err := p.previewHumanWizard(root)
	must(err)
	if w == nil || p.geo == nil || len(p.classes[10].points) == 0 {
		t.Fatal("missing Wizard preview, terrain or Mystic spawn")
	}
	startersBefore := p.classes.templates()
	if _, ok := p.classes[11]; ok {
		t.Fatal("Wizard already live")
	}
	p.classes[11] = *w
	if !bytes.Equal(startersBefore, p.classes.templates()) || len(p.kits[11]) != 0 {
		t.Fatal("changed starter selection")
	}
	t.Setenv("TEST_QUEST404_DB", dsn)
	ctx, open, db, c := quest404Database(t)
	pos := p.classes[10].points[0]
	xp := p.experience.ToLevel[20]
	_, err = db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,pos_x=$3,pos_y=$4,pos_z=$5 WHERE object_id=$1", c.id, xp, pos.x, pos.y, pos.z)
	must(err)
	_, err = db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES ($1,1068,1)", c.id)
	must(err)
	login := func(class int32) {
		t.Helper()
		next := open()
		g := &Game{gamePack: p, db: next, q: storage.New(next)}
		s := &play{game: g, ctx: ctx, user: c.owner, stream: &stream{Conn: &packetSink{}}}
		defer s.leave()
		must(s.list(ctx))
		if len(s.chars) != 1 || s.chars[0].ObjectID != c.id || s.chars[0].ClassID != class {
			t.Fatal("character list", class)
		}
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		base := s.base()
		if !s.inside || base.class != class || base.level != 20 || s.health <= 0 || s.selected.Xp != xp || s.selected.Sp != 17 || s.count(57) != 123 || len(s.bag()) != 1 || len(s.learned) != 1 || s.learned[0].ID != 1068 {
			t.Fatal("invalid character after reconnect", class, base.class, base.level, s.health, len(s.learned))
		}
	}
	login(10)
	// A fixture update only, never a gameplay command.
	res, err := db.ExecContext(ctx, "UPDATE interlude_characters SET class_id=11 WHERE object_id=$1 AND owner_name=$2 AND class_id=10", c.id, c.owner)
	must(err)
	n, err := res.RowsAffected()
	must(err)
	if n != 1 {
		t.Fatal("fixture update", n)
	}
	login(11)
	login(11)
}
