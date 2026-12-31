package interlude

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"l2solo/internal/storage"
)

// Both endpoints are session identities. Only Game.mu may change the invitation.
type allyInvitation struct {
	from, to *participant
	until    time.Time
}

func clearAllyInvite(a *participant) {
	if i := a.allyInvite; i != nil {
		i.from.allyInvite = nil
		i.to.allyInvite = nil
	}
}

func (s *play) allyDialog(cmd string) error {
	fail := func() error { return s.send(packet{37}) }
	n := s.pageSource
	if !s.ownsCharacter() || n == nil || n.data == nil || s.visible[s.target] != n || s.target != n.id || distance3(position(s.selected), n.location()) > 250 || s.managing || len(s.game.nobleSkills) == 0 || s.game.alliancePages[1] == "" {
		return fail()
	}
	switch n.data.ID {
	case 30026, 30031, 30037, 30066, 30070, 30109, 30115, 30120, 30154, 30174,
		30175, 30176, 30187, 30191, 30195, 30288, 30289, 30290, 30297, 30358,
		30373, 30462, 30474, 30498, 30499, 30500, 30503, 30504, 30505, 30508,
		30511, 30512, 30513, 30520, 30525, 30565, 30594, 30595, 30676, 30677,
		30681, 30685, 30687, 30689, 30694, 30699, 30704, 30845, 30847, 30849,
		30854, 30857, 30862, 30865, 30894, 30897, 30900, 30905, 30910, 30913,
		31269, 31272, 31276, 31279, 31285, 31288, 31314, 31317, 31321, 31324,
		31326, 31328, 31331, 31334, 31336, 31755, 31958, 31961, 31965, 31968,
		31974, 31977, 31996, 32092, 32093, 32094, 32095, 32096, 32097, 32098:
	default:
		return fail()
	}
	a := s.actor
	if hasBypass(s.page, cmd) {
		switch cmd {
		case "Script AllianceMaster", "Script AllianceMaster 9001-01.htm":
			return s.showPage(n, s.game.alliancePages[1])
		case "Script AllianceMaster 9001-02.htm", "Script AllianceMaster 9001-03.htm":
			if a.clan.id == 0 {
				return s.showPage(n, s.game.alliancePages[4])
			}
			if cmd == "Script AllianceMaster 9001-03.htm" {
				return s.showPage(n, s.game.alliancePages[3])
			}
			return s.showPage(n, s.game.alliancePages[2])
		case fmt.Sprintf("npc_%d_dissolve_ally", n.id):
			s.page = ""
			return s.allyExitRequest([]byte{0x86})
		}
	}
	prefix := fmt.Sprintf("npc_%d_create_ally ", n.id)
	name, ok := strings.CutPrefix(cmd, prefix)
	if !ok || !hasBypass(s.page, prefix+"$name") || !clanName.MatchString(name) || !a.clan.leader || a.clan.rank < 5 || a.allyID.Load() != 0 {
		return fail()
	}
	s.page = ""
	return s.commitAlliance(a, name)
}

// Lock the founding clan before counting or adding members. Every writer uses
// the same lock, including concurrent acceptances for the last available slot.
func (s *play) commitAlliance(root *participant, name string) error {
	s.game.allyMu.Lock()
	err := s.writeAlliance(root, name)
	s.game.allyMu.Unlock()
	return s.finishAlliance(root, err)
}
func (s *play) writeAlliance(root *participant, name string) error {
	g, a := s.game, s.actor
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var crest int32
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		c, err := q.LockClan(ctx, root.id)
		if err != nil {
			return err
		}
		if c.Rank < 5 {
			return errRefused
		}
		if root != a {
			guest, e := q.LockClan(ctx, a.id)
			if e != nil {
				return e
			}
			if guest.Alliance != 0 {
				return errRefused
			}
		}
		if err = checkAllyPenalty(ctx, q, root.id, a.id); err != nil {
			return err
		}
		if root == a {
			if c.Alliance != 0 {
				return errRefused
			}
			if _, err = q.FoundAlliance(ctx, storage.FoundAllianceParams{Leader: a.id, Name: name}); err != nil {
				return err
			}
		} else if c.Alliance != root.id {
			return errRefused
		}
		_, err = q.JoinAlliance(ctx, storage.JoinAllianceParams{Ally: root.id, Guest: a.id})
		if err != nil {
			return err
		}
		live, err := q.LiveClan(ctx, a.id)
		if err != nil {
			return err
		}
		crest = live.AllyCrestID
		return q.ClearAllyPenalty(ctx, a.id)
	})
	if err != nil {
		return err
	}
	g.mu.Lock()
	for member := range g.chat {
		if member.clan.id == a.id {
			member.allyID.store(root.id, crest)
			if member != a {
				member.allyRefresh.Store(true)
			}
		}
	}
	if root != a && g.chat[root] != nil {
		root.allyRefresh.Store(true)
	}
	g.mu.Unlock()
	return nil
}
func (s *play) finishAlliance(root *participant, err error) error {
	if err != nil {
		return s.allyResult(err)
	}
	a := s.actor
	s.publishPeer()
	if root != a {
		if err = s.send(packet{0x64}.ints(517, 0)); err != nil {
			return err
		}
	}
	if err = s.send(s.info()); err != nil {
		return err
	}
	return s.sendRoster()
}

func (s *play) allyPairLocked(from, to *participant) bool {
	g := s.game
	if from == nil || to == nil || from == to || g.chat[from] == nil || g.chat[to] == nil || !from.clan.leader || !to.clan.leader || from.allyID.Load() != from.id || to.allyID.Load() != 0 {
		return false
	}
	a, b := from.here.Load(), to.here.Load()
	if a == nil || b == nil {
		return false
	}
	if f := s.battlefield; f != nil && !f.retired.Load() && f.castle.Inside != nil && f.castle.Inside(a.x, a.y, a.z) && f.castle.Inside(b.x, b.y, b.z) {
		return false
	}
	return true
}

func (s *play) allianceRequest(b []byte) error {
	fail := func() error { return s.send(packet{37}) }
	if !s.ownsCharacter() || len(s.game.nobleSkills) == 0 {
		return fail()
	}
	// RequestDismissAlly checks leadership before Clan.dissolveAlly.
	// VillageMaster invokes the clan method directly.
	if b[0] == 0x86 && len(b) == 1 && !s.actor.clan.leader {
		return s.allyResult(allyRefusal(464))
	}
	if b[0] >= 0x84 && b[0] <= 0x86 {
		return s.allyExitRequest(b)
	}
	if b[0] == 0x8e && len(b) == 1 && s.boardChecks.Allow() {
		return s.allianceView("")
	}
	g, a := s.game, s.actor
	if len(b) != 5 || !a.clan.leader {
		return fail()
	}
	id := int32(le.Uint32(b[1:]))
	switch b[0] {
	case 0x82:
		if id <= 0 || a.allyID.Load() != a.id || !s.flood.Allow() {
			return fail()
		}
		return s.allyResult(s.offerAlliance(id))
	case 0x83:
		if id != 0 && id != 1 {
			return fail()
		}
		g.allyMu.Lock()
		g.mu.Lock()
		i := a.allyInvite
		if i == nil || i.to != a {
			g.mu.Unlock()
			g.allyMu.Unlock()
			return fail()
		}
		clearAllyInvite(a)
		valid := s.commandTime().Before(i.until) && s.allyPairLocked(i.from, a) && i.from.invite == nil && a.invite == nil
		if valid && id == 0 {
			g.notifyLocked(i.from, packet{0x64}.ints(477, 0))
		}
		g.mu.Unlock()
		if valid && id == 1 {
			err := s.writeAlliance(i.from, "")
			g.allyMu.Unlock()
			return s.finishAlliance(i.from, err)
		}
		g.allyMu.Unlock()
		if valid {
			return s.send(packet{0x64}.ints(478, 0))
		}
	}
	return fail()
}

func (s *play) offerAlliance(id int32) error {
	g, a := s.game, s.actor
	g.allyMu.RLock()
	defer g.allyMu.RUnlock()
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	name, err := g.q.AllyOffer(ctx, storage.AllyOfferParams{Leader: a.id, Guest: id})
	if errors.Is(err, sql.ErrNoRows) {
		return errRefused
	}
	if err != nil {
		return err
	}
	if err = checkAllyPenalty(ctx, g.q, a.id, id); err != nil {
		return err
	}
	g.mu.Lock()
	var target *participant
	for p := range g.chat {
		if p.id == id {
			target = p
			break
		}
	}
	now := s.commandTime()
	if s.allyPairLocked(a, target) {
		for _, p := range []*participant{a, target} {
			if p.allyInvite != nil && !now.Before(p.allyInvite.until) {
				clearAllyInvite(p)
			}
		}
		g.expireInvite(a, now)
		g.expireInvite(target, now)
		if a.allyInvite == nil && target.allyInvite == nil && a.invite == nil && target.invite == nil && g.notifyLocked(target, packet{0xa8}.ints(a.id).text(name)) {
			i := &allyInvitation{a, target, now.Add(15 * time.Second)}
			a.allyInvite, target.allyInvite = i, i
			g.mu.Unlock()
			return nil
		}
	}
	g.mu.Unlock()
	return errRefused
}

// Membership comes from a single database snapshot. Never route by cached
// alliance ID alone: the siege field can contain IDs from older installations.
func (s *play) allianceView(text string) error {
	a, g := s.actor, s.game
	if a.clan.id == 0 || g.db == nil {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	g.allyMu.RLock()
	rows, err := g.q.AllianceMembers(ctx, a.id)
	if err != nil {
		g.allyMu.RUnlock()
		return err
	}
	if len(rows) == 0 || rows[0].Leader != rows[0].Ally {
		g.allyMu.RUnlock()
		return s.send(packet{37})
	}
	online := make(map[int32]int32)
	members := make(map[int32]int32, len(rows))
	for _, r := range rows {
		members[r.Member] = r.Leader
	}
	if members[a.id] != a.clan.id {
		g.allyMu.RUnlock()
		return s.send(packet{37})
	}
	var msg packet
	if text != "" {
		msg = packet{0x4a}.ints(a.id, 9).text(a.name).text(text)
	}
	g.mu.Lock()
	var total int32
	for p := range g.chat {
		if leader, ok := members[p.id]; ok && leader == p.clan.id && p.here.Load() != nil {
			if msg != nil {
				g.notifyLocked(p, msg)
			}
			online[leader]++
			total++
		}
	}
	g.mu.Unlock()
	g.allyMu.RUnlock()
	if msg != nil {
		return nil
	}
	first := rows[0]
	counts := map[int32]int32{}
	for _, r := range rows {
		counts[r.Leader]++
	}
	out := packet{0xb4}.text(first.AllyName).ints(int32(len(rows)), total).text(first.ClanName).text(first.LeaderName).ints(int32(len(counts)))
	for _, r := range rows {
		if count := counts[r.Leader]; count != 0 {
			out = out.text(r.ClanName).ints(0, r.Rank).text(r.LeaderName).ints(count, online[r.Leader])
			delete(counts, r.Leader)
		}
	}
	return s.send(out)
}
