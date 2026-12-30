package interlude

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"l2solo/internal/storage"
)

func checkBoonEnchant(t *testing.T, p gamePack) {
	t.Run("wrath", func(t *testing.T) { checkBoonPurchase(t, p, 89, 320, 10) })
	t.Run("festival", func(t *testing.T) { checkBoonPurchase(t, p, 117, 302, 9) })
	t.Run("aggression", func(t *testing.T) { checkBoonPurchase(t, p, 90, 28, 49) })
	t.Run("deflect", func(t *testing.T) { checkBoonPurchase(t, p, 90, 112, 4) })
	for _, id := range []int32{1077, 1085, 1086} {
		base := secondBoon(id).ranks
		for _, class := range []int32{17, 97, 98, 105, 112} {
			eligible := class == 98 || class == 112 && id == 1077
			s := play{game: &Game{gamePack: p}, selected: &character{ClassID: class}}
			s.learned = []skillDefinition{{ID: id, DisplayLevel: base, Attack: &attackSkill{}}}
			if n := len(s.summonOptions()); eligible && n != 2 || !eligible && n != 0 {
				t.Fatal("class eligibility", class, id, n)
			}
			if !eligible {
				continue
			}
			t.Run(fmt.Sprintf("%d_%d", class, id), func(t *testing.T) { checkBoonPurchase(t, p, class, id, base) })
		}
		for _, start := range []int32{101, 141} {
			for i := int32(0); i < 30; i++ {
				rank := start + i
				r := p.fighterRanks[[2]int32{id, rank}]
				if r == nil || r.price.Base != base || r.attack.rank != rank || !r.attack.peerShield() || r.attack.magicLevel != 76+i/3 {
					t.Fatal("invalid rank", id, rank, r)
				}
				w := &r.attack
				initial, cost := int32(10), int32(38)
				if id == 1085 {
					initial, cost = 9, 35
				}
				duration := 20 * time.Minute
				if start == 101 {
					duration += time.Duration(i+1) * 40 * time.Second
				} else {
					if w.cost >= cost || w.initial >= initial || w.cost <= 0 || w.initial <= 0 {
						t.Fatal("cost", id, rank, w)
					}
					if i == 29 && (id == 1085 && (w.cost != 17 || w.initial != 4) || id != 1085 && (w.cost != 19 || w.initial != 5)) {
						t.Fatal("cost endpoint", id)
					}
					initial, cost = w.initial, w.cost
				}
				if w.modifier.duration != duration || w.initial != initial || w.cost != cost {
					t.Fatal("route", id, rank, w)
				}
				if i == 0 && (r.price.SP != 306000 || r.price.XP != 3060000 || r.price.Rates != [5]int32{82, 92, 97, 97, 97}) || i == 29 && (r.price.SP != 2597000 || r.price.XP != 25970000 || r.price.Rates != [5]int32{0, 0, 0, 1, 1}) {
					t.Fatal("price", r.price)
				}
				if i == 0 || i == 29 {
					d := skillDefinition{ID: id, DisplayID: id, DisplayLevel: rank, Attack: w, MagicKind: "1"}
					checkEnchantedCast(t, d)
				}
			}
		}
	}
}
func checkEnchantedCast(t *testing.T, d skillDefinition) {
	t.Helper()
	checkServitorBoon(t, d)
	s, _ := shieldPair(t, d, 32)
	s.target = s.actor.id
	castShield(t, s, time.Now())
	if len(s.pending) != 1 {
		t.Fatal("missing cast", d.ID)
	}
	tickShield(t, s, s.ready)
	h := s.boosts[d.ID]
	w := d.Attack
	if h.level != w.rank || h.amount != w.modifier.factor || !h.until.Equal(s.ready.Add(w.modifier.duration)) || s.mp != 80-w.cost-w.initial {
		t.Fatal("cast", h, s.mp)
	}
}

func checkBoonPurchase(t *testing.T, p gamePack, class, id, base int32) {
	ctx, open, db, c := quest404Database(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	pos := p.classes[0].points[0]
	xp, sp := p.experience.ToLevel[79]+100000000, int32(5000000)
	_, err := db.ExecContext(ctx, "UPDATE interlude_characters SET xp=$2,sp=$3,class_id=$4,pos_x=$5,pos_y=$6,pos_z=$7 WHERE object_id=$1", c.id, xp, sp, class, pos.x, pos.y, pos.z)
	must(err)
	_, err = db.ExecContext(ctx, "INSERT INTO interlude_training(character_id,skill_id,skill_level) VALUES($1,$2,$3)", c.id, id, base)
	must(err)
	var s *play
	defer func() {
		if s != nil {
			s.leave()
		}
	}()
	login := func() {
		if s != nil {
			s.leave()
		}
		conn := open()
		g := &Game{db: conn, q: storage.New(conn), gamePack: p, reference: time.Now()}
		s = &play{ctx: ctx, user: c.owner, game: g, stream: &stream{Conn: &packetSink{}}}
		must(s.list(ctx))
		must(s.process(ctx, packet{13}.ints(0)))
		must(s.process(ctx, packet{3}))
		visitClassTeacher(t, s)
		careerVisit(t, s, s.pageSource.data.ID)
		must(s.process(ctx, packet{0x21}.text(fmt.Sprintf("npc_%d_EnchantSkillList", s.pageSource.id))))
		if s.trainer != s.pageSource.id {
			t.Fatal("menu")
		}
	}
	login()
	verify := func(rank, books int32) skillDefinition {
		t.Helper()
		i := slices.IndexFunc(s.learned, func(d skillDefinition) bool { return d.ID == id && d.DisplayLevel == rank })
		if i < 0 || s.selected.Sp != sp || s.selected.Xp != xp || s.count(6622) != books {
			t.Fatal("state", rank, i, s.selected.Sp, s.selected.Xp, s.count(6622))
		}
		return s.learned[i]
	}
	req := func(op uint16, rank int32) packet { return packet{0xd0}.short(op).ints(id, rank) }
	attempt := func(rank int32, roll int) {
		t.Helper()
		must(s.process(ctx, req(6, rank)))
		if s.summonQuote == nil || s.summonQuote.Rank != rank {
			t.Fatal("quote", rank)
		}
		must(s.enchantRequest(req(7, rank), func(int) int { return roll }))
		must(s.process(ctx, req(7, rank)))
	}
	s.selected.Xp = p.experience.ToLevel[75]
	must(s.process(ctx, req(6, 101)))
	if s.summonQuote != nil {
		t.Fatal("enchant below level 76")
	}
	s.selected.Xp = xp
	attempt(101, 0)
	verify(base, 0)
	_, err = db.ExecContext(ctx, "INSERT INTO interlude_items(character_id,item_id,quantity) VALUES ($1,6622,3)", c.id)
	must(err)
	must(s.loadBags(ctx))
	s.selected.Sp = 0
	attempt(101, 0)
	s.selected.Sp = sp
	s.selected.Xp = p.experience.ToLevel[79]
	attempt(101, 0)
	s.selected.Xp = xp
	verify(base, 3)
	setRank := func(rank int32) {
		_, err := db.ExecContext(ctx, "UPDATE interlude_training SET skill_level=$3 WHERE character_id=$1 AND skill_id=$2", c.id, id, rank)
		must(err)
	}
	setRank(base - 1)
	attempt(101, 0)
	setRank(base)
	login()
	verify(base, 3)
	attempt(101, 97)
	verify(base, 2)
	attempt(101, 96)
	sp -= 306000
	xp -= 3060000
	login()
	checkRestored := func(rank, books int32) {
		t.Helper()
		d := verify(rank, books)
		if id == 302 || id == 320 {
			if d.Attack == nil || d.Attack.rank != rank || d.Cost != d.Attack.cost {
				t.Fatal("area rank restore", id, rank)
			}
			checkAreaEnchantCast(t, d)
			return
		}
		if id == 28 {
			checkSingleThreat(t, d)
			return
		}
		if id == 112 {
			checkFighterSelf(t, d)
		} else {
			checkEnchantedCast(t, d)
		}
		now := time.Now()
		if !s.applyModifier(now, d.Attack.buff(now)) {
			t.Fatal("apply before logout")
		}
		must(s.process(ctx, packet{0x46}))
		s = nil
		login()
		verify(rank, books)
		h := s.boosts[id]
		if h.level != rank || h.shieldScale != d.Modifier.shieldScale || h.amount != d.Modifier.factor || h.duration != d.Modifier.duration || h.until.Before(now.Add(h.duration-time.Second)) {
			t.Fatal("active enchant restore", h)
		}
	}
	checkRestored(101, 1)
	for _, bad := range []int32{101, 103, 141} {
		must(s.process(ctx, req(6, bad)))
		if s.summonQuote != nil {
			t.Fatal("illegal route", bad)
		}
	}
	attempt(102, 99)
	verify(base, 1)
	attempt(141, 0)
	sp -= 306000
	xp -= 3060000
	login()
	checkRestored(141, 0)
	next := p.fighterRanks[[2]int32{id, 142}].price
	attempt(142, 0)
	xp -= next.XP
	sp -= next.SP
	login()
	verify(142, 0)
}
