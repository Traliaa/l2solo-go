package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"l2solo/internal/storage"
	"regexp"
	"strings"
	"time"
)

type clanRecord struct {
	id, rank int32
	leader   bool
	name     string
}

var clanRaiseCosts = [...]struct{ sp, item, count int32 }{{20000, 57, 650000}, {100000, 57, 2500000}, {350000, 1419, 1}, {1000000, 3874, 1}, {2500000, 3870, 1}}

func clanCapacity(rank int32) int32 {
	return [...]int32{10, 15, 20, 30, 40}[min(4, max(0, rank))]
}

var clanName = regexp.MustCompile("^[A-Za-z0-9]{2,16}$")

func (s *play) resumeClan() error {
	if len(s.game.nobleSkills) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	s.game.allyMu.RLock()
	defer s.game.allyMu.RUnlock()
	c, err := s.game.q.LiveClan(ctx, s.actor.id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	s.game.mu.Lock()
	if s.actor.clan.id != c.Leader {
		s.clanQuestions = bartzClanQuestions{}
		s.clanGrowth = bartzClanGrowth{}
		s.actor.clanUpdate.Store(nil)
	}
	prior := s.actor.clan.id
	s.actor.allyID.store(c.Alliance, c.AllyCrestID)
	s.actor.clan = clanRecord{c.Leader, c.Rank, c.Leader == s.actor.id, c.Name}
	s.game.mu.Unlock()
	if c.Imperium && c.Rank >= 5 && c.Reputation >= 0 {
		return s.send(imperiumList())
	}
	if prior != 0 && (prior != c.Leader || c.Imperium) {
		return s.send(extended(0x39).ints(0))
	}
	return nil
}
func (s *play) clanMenu(html string) string {
	c := s.actor.clan
	link := "<br>Clan " + c.name
	if c.id == 0 {
		link = `<br><edit var="cl" width=120><a action="bypass -h ClanCreate $cl">Create clan</a>`
	} else if c.leader && c.rank < 5 {
		link = fmt.Sprintf(`<br>%s lv.%d <a action="bypass -h ClanRaise %d">Raise level</a>`, c.name, c.rank, c.rank)
	}
	if c.leader && c.rank >= 5 {
		link = fmt.Sprintf(`<br><a action="bypass -h npc_%%objectId%%_learn_clan_skills">Clan %s</a>`, c.name)
		if s.game.dwarves != nil && s.game.dwarves.academyLink != "" {
			link += "<br>" + s.game.dwarves.academyLink
		}
	}
	return strings.Replace(html, "</body>", link+"</body>", 1)
}
func (s *play) clanMaster(cmd string) error {
	n := s.pageSource
	if !s.ownsCharacter() || n == nil || s.visible[s.target] != n || subclassTeacher(n) == 0 || distance3(position(s.selected), n.location()) > 250 || s.base().level < 10 || s.managing || len(s.game.nobleSkills) == 0 {
		return s.send(packet{37})
	}
	id, c := s.actor.id, s.actor.clan
	var sp int32
	create := strings.HasPrefix(cmd, "ClanCreate ")
	name := strings.TrimPrefix(cmd, "ClanCreate ")
	if create {
		if c.id != 0 || !clanName.MatchString(name) || !strings.Contains(s.page, "ClanCreate $cl") {
			return s.send(packet{37})
		}
	} else if !c.leader || c.rank >= 5 || cmd != fmt.Sprintf("ClanRaise %d", c.rank) || !hasBypass(s.page, cmd) {
		return s.send(packet{37})
	}
	s.page = ""
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		if create {
			if _, e := q.FoundClan(ctx, storage.FoundClanParams{Leader: id, Name: name}); e != nil {
				return e
			}
			_, e := q.Enlist(ctx, storage.EnlistParams{Member: id, Clan: id, Capacity: 10})
			return e
		}
		cost := clanRaiseCosts[c.rank]
		if s.worldBot && s.game.bartzClanGrowthEnabled() {
			live, err := q.LiveClan(ctx, id)
			if err != nil {
				return err
			}
			if live.Leader != id || live.Name != c.name || live.Rank != c.rank || !s.bartzClanFunded(c.rank) {
				return errRefused
			}
		}
		if _, e := q.RaiseClan(ctx, storage.RaiseClanParams{Leader: id, Rank: c.rank}); e != nil {
			return e
		}
		var e error
		sp, e = q.PayClanSP(ctx, storage.PayClanSPParams{ObjectID: id, Cost: cost.sp})
		if e != nil {
			return e
		}
		if s.count(cost.item) < cost.count {
			return errRefused
		}
		return s.spend(ctx, q, s.findItem(cost.item), cost.count)
	})
	if err != nil {
		return s.exchangeResult(err)
	}
	if !create {
		s.applyClanSP(sp)
	}
	if err = s.resumeClan(); err != nil {
		return err
	}
	s.publishPeer()
	return s.send(s.info(), s.base().skillList(), s.bag().list(0), packet{0x4a}.ints(0, 0).text("Clan").text(fmt.Sprintf("%s level %d", s.actor.clan.name, s.actor.clan.rank)))
}

func (s *play) applyClanSP(sp int32) {
	s.selected.Sp = sp
	if prior := s.actor.progress.Load(); prior != nil && prior.Sp > sp {
		s.actor.progress.CompareAndSwap(prior, nil)
	}
}

// Called under Game.mu. An invitation belongs to the original live
// participant, not a later session of the same character.
func (g *Game) validClanInvite(i clanInvitation, now time.Time) bool {
	return i.clan && i.from != nil && g.chat[i.from] != nil && i.from.clan.leader &&
		i.from.clan.id == i.from.id && (!i.academy || i.from.clan.rank >= 5) && now.Before(i.until)
}

func (s *play) clanRequest(b []byte) error {
	fail := func() error { return s.send(packet{37}) }
	if len(s.game.nobleSkills) == 0 || !s.ownsCharacter() {
		return fail()
	}
	a, g := s.actor, s.game
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var err error
	switch b[0] {
	case 0x25:
		if len(b) != 5 || le.Uint32(b[1:]) > 1 || a.clan.id != 0 {
			return fail()
		}
		g.mu.Lock()
		i := a.clanInvite
		valid := g.validClanInvite(i, s.commandTime())
		if s.worldBot {
			r := a.roster()
			valid = valid && s.clanGrowth.inviter == i.from && i.from.worldHunter && i.from.mapBot &&
				r != nil && len(r.members) == 3 && r == i.from.roster() && r.members[0] == i.from
		}
		if valid {
			a.clanInvite = clanInvitation{}
		}
		g.mu.Unlock()
		if !valid || le.Uint32(b[1:]) == 0 {
			return fail()
		}
		err = s.exchangeTx(func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
			c, e := q.LockClan(ctx, i.from.id)
			if e != nil {
				return e
			}
			if s.worldBot {
				live, err := q.LiveClan(ctx, i.from.id)
				if err != nil {
					return err
				}
				if live.Leader != c.Leader || live.Name != c.Name {
					return errRefused
				}
			}
			g.mu.Lock()
			valid := g.validClanInvite(i, s.commandTime())
			g.mu.Unlock()
			if !valid {
				return errRefused
			}
			if i.academy || c.Rank >= 5 && s.game.dwarves != nil && s.game.dwarves.pages[118] != nil {
				return s.enlistWithAcademy(ctx, q, tx, c, i.academy)
			}
			_, e = q.Enlist(ctx, storage.EnlistParams{Member: a.id, Clan: c.Leader, Capacity: clanCapacity(c.Rank)})
			return e
		})
	case 0x26:
		if len(b) != 1 || a.clan.leader {
			return fail()
		}
		if g.dwarves != nil && (g.dwarves.pages[501] != nil || g.dwarves.pages[503] != nil) {
			err = s.leaveProofClan()
		} else {
			_, err = g.q.LeaveClan(ctx, a.id)
		}
	case 0xa5:
		if len(b) != 13 || le.Uint32(b[1:]) != 1 || !a.clan.leader || g.gludio == nil || le.Uint32(b[9:]) > 1 {
			return fail()
		}
		owner := sql.NullInt32{Int32: a.id, Valid: true}
		clan := int32(le.Uint32(b[5:]))
		if le.Uint32(b[9:]) == 1 {
			_, err = g.q.ApproveDefender(ctx, storage.ApproveDefenderParams{Lord: owner, Clan: clan})
		} else {
			_, err = g.q.RejectDefender(ctx, storage.RejectDefenderParams{Lord: owner, Clan: clan})
		}
	case 0xa4:
		if len(b) != 13 || !a.clan.leader || le.Uint32(b[5:]) > 1 || le.Uint32(b[9:]) > 1 {
			return fail()
		}
		castle := int32(le.Uint32(b[1:]))
		if castle != 1 || g.gludio == nil {
			return fail()
		}
		if le.Uint32(b[9:]) == 1 && le.Uint32(b[5:]) == 0 {
			_, err = g.q.ApplyDefender(ctx, a.id)
		} else if le.Uint32(b[9:]) == 1 {
			_, err = g.q.RegisterCastle(ctx, storage.RegisterCastleParams{Castle: castle, Leader: a.id})
		} else {
			_, err = g.q.WithdrawCastle(ctx, storage.WithdrawCastleParams{Castle: castle, Clan: a.id})
		}
	}
	if errors.Is(err, sql.ErrNoRows) || errors.Is(err, errRefused) {
		return fail()
	}
	if err != nil {
		return err
	}
	if err = s.resumeClan(); err != nil {
		return err
	}
	s.publishPeer()
	return s.send(s.info())
}

func (s *play) rosterPackets() ([]packet, error) {
	g := s.game
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	rows, e := g.q.ClanRoster(ctx, s.actor.clan.id)
	if e != nil {
		return nil, e
	}
	if len(rows) == 0 {
		return []packet{{0x82}}, nil
	}
	c := rows[0]
	var academy string
	var pupils map[int32]bool
	count := int32(len(rows))
	if c.Rank >= 5 && g.dwarves != nil && g.dwarves.pages[118] != nil {
		academy, pupils, e = s.academyRoster(ctx, c.Leader)
		if e != nil {
			return nil, e
		}
		for _, m := range rows {
			if pupils[m.ObjectID] {
				count--
			}
		}
	}
	p := packet{0x53}.ints(0, c.Leader, 0).text(c.ClanName).text(c.Name).ints(0, c.Rank, 0, 0, 0, c.Reputation, 0, 0, c.Alliance).text(c.AllyName).ints(c.AllyCrestID, 0, count)
	online := map[int32]int32{}
	g.mu.Lock()
	for a := range g.chat {
		if a.clan.id == c.Leader {
			online[a.id] = a.id
		}
	}
	g.mu.Unlock()
	out := []packet{nil}
	if academy != "" {
		out = append(out, extended(0x3f).ints(1, -1).text(academy).text(""))
	}
	for _, m := range rows {
		t := g.classes[m.ClassID].atXP(m.Xp)
		if pupils[m.ObjectID] {
			out = append(out, packet{0x55}.text(m.Name).ints(t.level, m.ClassID, 0, 1, online[m.ObjectID], -1))
			continue
		}
		p = p.text(m.Name).ints(t.level, m.ClassID, m.Sex, t.race, online[m.ObjectID], 0)
	}
	out[0] = p
	return out, nil
}
func (s *play) sendRoster() error {
	if s.actor.clan.id == 0 {
		return s.send(packet{0x82})
	}
	p, e := s.rosterPackets()
	if e != nil {
		return e
	}
	return s.send(p...)
}
