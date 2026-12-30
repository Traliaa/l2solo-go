package interlude

import (
	"testing"
	"time"
)

func checkSupportRanks(t *testing.T, p gamePack) {
	s := play{game: &Game{gamePack: p}}
	for _, tc := range []struct{ class, id, rank, level, sp int32 }{
		{15, 1016, 1, 20, 3300}, {15, 1016, 2, 30, 13000}, {29, 1016, 2, 30, 12000}, {42, 1016, 2, 30, 12000},
		{16, 1016, 2, 30, 13000}, {16, 1016, 4, 48, 63000}, {30, 1016, 4, 48, 67000},
		{15, 1040, 2, 25, 6900}, {29, 1040, 2, 25, 6500}, {42, 1040, 2, 25, 6500}, {17, 1040, 2, 25, 6900},
		{15, 1068, 2, 20, 3300}, {29, 1068, 2, 20, 3300}, {42, 1068, 2, 20, 3300}, {43, 1068, 3, 40, 39000},
		{11, 1126, 1, 25, 2800}, {26, 1126, 1, 25, 3100}, {39, 1126, 1, 25, 2900}, {14, 1126, 6, 35, 8800}, {14, 1126, 7, 40, 16000},
		{50, 1229, 1, 20, 2900}, {52, 1229, 7, 48, 63000}, {50, 1105, 1, 20, 2900}, {51, 1105, 5, 40, 22000}, {52, 1105, 5, 40, 27000},
		{42, 1268, 1, 30, 12000}, {43, 1268, 2, 44, 44000}, {17, 1045, 1, 44, 39000}, {17, 1045, 2, 48, 63000}, {52, 1251, 1, 48, 63000},
	} {
		cls := p.classes[tc.class]
		offers := func(lvl, prev int32) []skillLearn {
			cls.level = lvl
			var result []skillLearn
			for _, v := range s.lessons(cls, map[int32]int32{tc.id: prev}) {
				if v.ID == tc.id && v.Level == tc.rank {
					result = append(result, v)
				}
			}
			return result
		}
		rows := offers(tc.level, tc.rank-1)
		if len(rows) != 1 || rows[0].Cost != tc.sp || rows[0].Required != tc.level || !combatBook(rows[0]) || len(offers(tc.level-1, tc.rank-1)) != 0 || len(offers(tc.level, tc.rank)) != 0 || tc.rank > 1 && len(offers(tc.level, tc.rank-2)) != 0 {
			t.Fatal(tc, len(rows))
		}
		v := rows[0]
		if supportLesson(4, v) {
			t.Fatal("unrelated class", tc)
		}
		if tc.rank == 1 {
			v.Books = nil
			if supportLesson(tc.class, v) {
				t.Fatal("missing book", tc)
			}
		}
		if tc.id == 1016 && tc.rank == 1 && (v.Def.Bonus != 0 || v.Def.Initial != 12 || v.Def.Cost != 47) {
			t.Fatal("first revival", tc)
		}
		if tc.id == 1229 || tc.id == 1251 {
			now := time.Now()
			b := v.Def.Attack.buff(now)
			if tc.id == 1229 && (b.period != 666*time.Millisecond || b.amount != map[int32]float64{1: 12, 7: 35}[tc.rank]) || tc.id == 1251 && (b.stat != "pAtkSpd" || b.amount != 1.15) {
				t.Fatal(tc, b)
			}
		}
	}
}

func TestPlayerRevivalConsent(t *testing.T) {
	for _, mode := range []string{"accept", "decline", "miss", "mp", "unrelated", "match", "late match", "range", "escape", "foreign", "siege"} {
		t.Run(mode, func(t *testing.T) {
			d := skillDefinition{ID: 1016, DisplayID: 1016, DisplayLevel: 1, Mode: "A1", MagicKind: "1", TargetKind: "PC_BODY", RawRange: "400", Hit: 6000, Delay: 120000, Cost: 47, Initial: 12}
			a, b := shieldPair(t, d, 32)
			if mode == "unrelated" {
				a.actor.party.Store(&partyRoster{members: []*participant{a.actor}})
				b.actor.party.Store(&partyRoster{members: []*participant{b.actor}})
				defer a.actor.party.Store(nil)
				defer b.actor.party.Store(nil)
			}
			if mode == "range" {
				b.selected.PosX = a.selected.PosX + 400
			}
			b.health = 0
			b.actor.here.Store(nil)
			b.publishPeer()
			syncPlayers(t, a)
			clickPlayer(t, a, b.actor.id)
			if mode == "foreign" {
				_, other := peerPair(t)
				other.health = 0
				other.publishPeer()
				if a.selectableBody(other.actor, other.actor.view.Load()) {
					t.Fatal("cross-world target")
				}
				return
			}
			if mode == "siege" {
				b.battlefield = &NobleField{castle: CastleField{Inside: func(x, y, z int32) bool { return true }}}
				b.publishPeer()
				if a.selectableBody(b.actor, b.actor.view.Load()) {
					t.Fatal("unregistered siege target")
				}
				return
			}
			a.mp = 59
			if mode == "mp" {
				a.mp--
			}
			now := time.Now()
			castShield(t, a, now)
			if mode == "range" {
				if len(a.pending) > 0 || a.mp != 59 {
					t.Fatal("cast at range boundary")
				}
				return
			}
			if mode == "mp" {
				if len(a.pending) > 0 || a.mp != 58 {
					t.Fatal("spent without MP")
				}
				return
			}
			if len(a.pending) != 1 || a.mp != 47 {
				t.Fatal("start", len(a.pending), a.mp)
			}
			castShield(t, a, now)
			if mode == "unrelated" {
				a.actor.party.Store(nil)
			}
			if mode == "escape" {
				a.selected.PosX = b.selected.PosX + 900
			}
			if mode == "match" {
				b.actor.match.Store(&matchSeat{opponent: a.actor})
				defer b.actor.match.Store(nil)
			}
			if mode == "miss" {
				b.selected.PosX += 1000
				b.publishPeer()
			}
			tickShield(t, a, a.ready)
			if mode == "match" {
				if b.actor.raise.Load() != nil || a.mp != 47 {
					t.Fatal("delivery during match")
				}
				return
			}
			tickShield(t, b, a.ready)
			if mode == "miss" || mode == "escape" {
				if b.partyOffer != nil || a.mp != 47 {
					t.Fatal("stale target")
				}
				return
			}
			if b.partyOffer == nil || a.mp != 0 || b.health != 0 {
				t.Fatal("offer", a.mp, b.health)
			}
			if mode == "unrelated" {
				b.actor.party.Store(nil)
			}
			if mode == "late match" {
				b.actor.match.Store(&matchSeat{opponent: a.actor})
				defer b.actor.match.Store(nil)
			}
			reply := int32(1)
			if mode == "decline" {
				reply = 0
			}
			request := int32(b.partyOffer.request)
			for _, answer := range []int32{reply, 1} {
				if err := b.process(t.Context(), packet{0xc5}.ints(revivePrompt, answer, request)); err != nil {
					t.Fatal(err)
				}
			}
			if (b.health > 0) != (mode == "accept" || mode == "unrelated") {
				t.Fatal("consent", b.health)
			}
		})
	}
}

func TestSupportBuffCaps(t *testing.T) {
	now := time.Now()
	b := map[int32]herbEffect{1045: {amount: 1.15}, 1268: {amount: 6, until: now.Add(time.Second)}, 1357: {until: now.Add(time.Minute)}}
	cls := template{hp: 100}
	cls.chantCaps(b)
	if int(cls.hp+.5) != 115 || meleeAbsorption(b, now, 19, 19) != 2 || meleeAbsorption(b, now.Add(time.Second), 19, 19) != 0 {
		t.Fatal(cls.hp)
	}
}

// A positive XML restore percentage is not proof of an XP debit. Neither a
// level change nor a second death establishes a refundable amount.
func TestPlayerRevivalWithoutDeathDebit(t *testing.T) {
	for _, mode := range []string{"accept", "decline", "levelChange", "nextLife", "reenter"} {
		t.Run(mode, func(t *testing.T) {
			d := skillDefinition{ID: 1016, DisplayID: 1016, DisplayLevel: 4, Mode: "A1", MagicKind: "1", TargetKind: "PC_BODY", RawRange: "400", Hit: 6000, Delay: 120000, Cost: 121, Initial: 31, Bonus: 40}
			a, b := shieldPair(t, d, 32)
			cls := b.game.classes[0]
			cls.mp = 200
			cls.curve = &experienceData{Max: 4, ToLevel: []int64{0, 0, 68, 200}}
			cls.gains = map[int]levelGain{2: {HP: 120, MP: 200}, 3: {HP: 145, MP: 200}}
			b.game.classes[0] = cls
			a.mp = 200
			b.selected.Xp = 200
			now := time.Now()
			die := func() {
				b.takeDamageAt(b.health, now)
				b.publishPeer()
				if b.health != 0 {
					t.Fatal("expected death")
				}
			}
			die()
			if b.selected.Xp != 200 {
				t.Fatal("unexpected XP debit")
			}
			syncPlayers(t, a)
			clickPlayer(t, a, b.actor.id)
			castShield(t, a, now)
			if len(a.pending) != 1 || a.pending[0].support == nil {
				t.Fatal("missing cast")
			}
			tickShield(t, a, a.ready)
			if err := b.receivePartyRaise(a.ready); err != nil || b.partyOffer == nil {
				t.Fatal("missing offer", err)
			}
			offer := b.partyOffer
			yes := int32(1)
			switch mode {
			case "decline":
				yes = 0
			case "levelChange":
				b.selected.Xp = 180
			case "nextLife":
				b.restoreLife(100, 3)
				b.publishPeer()
				die()
				if offer.valid(b.actor) {
					t.Fatal("previous generation still valid")
				}
			case "reenter":
				b.leave()
				b.enter()
				die()
				if b.partyOffer != nil || b.actor.raise.Load() != nil {
					t.Fatal("offer survived re-entry")
				}
			}
			xp, level := b.selected.Xp, b.base().level
			if mode == "levelChange" && level != 2 {
				t.Fatal("level fixture")
			}
			for _, answer := range []int32{yes, 1} {
				if err := b.answerPartyRaise(packet{0xc5}.ints(revivePrompt, answer, int32(offer.request))); err != nil {
					t.Fatal(err)
				}
				if b.selected.Xp != xp || b.base().level != level {
					t.Fatal("unearned XP", b.selected.Xp, b.base().level)
				}
				if (b.health > 0) != (mode == "accept" || mode == "levelChange") {
					t.Fatal("invalid consent", b.health)
				}
			}
		})
	}
}

func TestRevivalCasterLogout(t *testing.T) {
	d := skillDefinition{ID: 1016, DisplayID: 1016, DisplayLevel: 1, Mode: "A1", MagicKind: "1", TargetKind: "PC_BODY", RawRange: "400", Hit: 6000, Delay: 120000, Cost: 47, Initial: 12}
	a, b := shieldPair(t, d, 32)
	b.takeDamageAt(b.health, time.Now())
	b.publishPeer()
	cast := func(at time.Time) uint32 {
		syncPlayers(t, a)
		clickPlayer(t, a, b.actor.id)
		castShield(t, a, at)
		if len(a.pending) != 1 {
			t.Fatal("missing cast")
		}
		tickShield(t, a, a.ready)
		if err := b.receivePartyRaise(a.ready); err != nil || b.partyOffer == nil || b.partyOffer.request == 0 {
			t.Fatal("missing prompt", err)
		}
		return b.partyOffer.request
	}
	now := time.Now()
	old := cast(now)
	a.leave()
	a.enter()
	a.learned = []skillDefinition{d}
	a.publishPeer()
	next := cast(now.Add(10 * time.Second))
	if old == next {
		t.Fatal("stale dialog")
	}
	for _, id := range []uint32{old, 0} {
		if err := b.answerPartyRaise(packet{0xc5}.ints(revivePrompt, 0, int32(id))); err != nil || b.partyOffer == nil || b.actor.raise.Load() != b.partyOffer || b.partyOffer.request != next {
			t.Fatal("stale refusal removed replacement", err)
		}
	}
	for _, id := range []uint32{old, 0, next} {
		if err := b.answerPartyRaise(packet{0xc5}.ints(revivePrompt, 1, int32(id))); err != nil {
			t.Fatal(err)
		}
		if (b.health > 0) != (id == next) {
			t.Fatal("wrong consent")
		}
	}
}

func TestRevivalReplacedBeforeDialogRefresh(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 32)
	b.takeDamageAt(b.health, time.Now())
	b.publishPeer()
	old := &partyRaise{caster: a.actor, until: time.Now().Add(time.Minute), generation: b.actor.view.Load().generation}
	next := *old
	next.request = 7
	b.partyOffer = old
	b.actor.raise.Store(&next)
	if !old.valid(b.actor) {
		t.Fatal("invalid fixture")
	}
	for _, answer := range []int32{0, 1} {
		if err := b.answerPartyRaise(packet{0xc5}.ints(revivePrompt, answer, 0)); err != nil || b.actor.raise.Load() != &next || b.health != 0 {
			t.Fatal("old answer consumed replacement", err)
		}
	}
}

func TestLegacyRaiseRejectsPreviousBlessing(t *testing.T) {
	a, b := shieldPair(t, skillDefinition{}, 32)
	now := time.Now()
	b.boosts = map[int32]herbEffect{1410: {id: 1410, until: now.Add(time.Minute)}}
	b.takeDamageAt(b.health, now)
	old := int32(b.blessingRequest)
	if old == 0 || !b.reviveOffer {
		t.Fatal("missing blessing")
	}
	if err := b.answerBlessing(packet{0xc5}.ints(revivePrompt, 0, old)); err != nil {
		t.Fatal(err)
	}
	b.publishPeer()
	r := &partyRoster{members: []*participant{a.actor, b.actor}}
	a.actor.party.Store(r)
	b.actor.party.Store(r)
	defer a.actor.party.Store(nil)
	defer b.actor.party.Store(nil)
	o := &partyRaise{caster: a.actor, group: r, until: now.Add(time.Minute), generation: b.actor.view.Load().generation}
	if !b.actor.deliverRaise(o) {
		t.Fatal("missing legacy offer")
	}
	if err := b.receivePartyRaise(now); err != nil {
		t.Fatal(err)
	}
	for _, request := range []int32{old, 0} {
		if err := b.process(t.Context(), packet{0xc5}.ints(revivePrompt, 1, request)); err != nil || (b.health > 0) != (request == 0) {
			t.Fatal("misrouted reply", request, err)
		}
	}
}

func TestResurrectionSiegeBothSources(t *testing.T) {
	for _, request := range []uint32{0, 7} {
		for _, role := range []string{"outsider", "attacker", "defender", "before display", "before consent", "published before consent"} {
			t.Run(role, func(t *testing.T) {
				a, b := peerPair(t)
				now := time.Now()
				party := &partyRoster{members: []*participant{a.actor, b.actor}}
				a.actor.party.Store(party)
				b.actor.party.Store(party)
				defer a.actor.party.Store(nil)
				defer b.actor.party.Store(nil)
				a.publishPeer()
				b.health = 0
				f := &NobleField{castle: CastleField{Inside: func(x, y, z int32) bool { return true }, Attackers: map[int32]bool{10: true}, Defenders: map[int32]bool{20: true}}}
				b.actor.clan.id = 30
				switch role {
				case "attacker":
					b.actor.clan.id = 10
					b.battlefield = f
				case "defender":
					b.actor.clan.id = 20
					b.battlefield = f
				case "outsider":
					b.battlefield = f
				}
				b.publishPeer()
				o := &partyRaise{request: request, caster: a.actor, group: party, generation: b.actor.view.Load().generation, until: now.Add(time.Minute)}
				delivered := b.actor.deliverRaise(o)
				if role == "outsider" {
					if delivered || b.actor.raise.Load() != nil {
						t.Fatal("siege bypass", request)
					}
					return
				}
				if !delivered {
					t.Fatal("unexpected refusal", request)
				}
				if role == "before display" {
					b.battlefield = f
				}
				if err := b.receivePartyRaise(now); err != nil {
					t.Fatal(err)
				}
				if role == "before display" {
					if b.partyOffer != nil {
						t.Fatal("displayed blocked offer", request)
					}
					return
				}
				if b.partyOffer != o {
					t.Fatal("missing offer", request)
				}
				if role == "before consent" || role == "published before consent" {
					b.battlefield = f
				}
				if role == "published before consent" {
					b.publishPeer()
					if o.valid(b.actor) {
						t.Fatal("stale offer still valid", request)
					}
				}
				if err := b.answerPartyRaise(packet{0xc5}.ints(revivePrompt, 1, int32(request))); err != nil {
					t.Fatal(err)
				}
				if (b.health > 0) != (role == "attacker" || role == "defender") {
					t.Fatal("consent", request, b.health)
				}
			})
		}
	}
}
