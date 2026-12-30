package interlude

import (
	"context"
	"maps"
	"os"
	"strings"
	"time"
)

const guildRecruitFlag = "L2SOLO_BARTZ_GUILD_RECRUIT"
const guildRecruitReply = "[Бот] Готов помочь с маркой для развития клана."

func (g *Game) bartzGuildRecruitEnabled() bool {
	return g != nil && g.server.ID == 1 && os.Getenv(guildRecruitFlag) == "1"
}

func guildRecruitQuestion(text string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(text), " !?.")), " "), "набор на марку")
}

// GuildLife.authority: in CT0 the clan ID is the founder's character ID.
// There is no separate clan join penalty clock or delegated recruitment
// right in this server. Never infer permission to invite, enlist or trade.
func (s *play) guildLeaderLocked(clan clanRecord, now time.Time) bool {
	a := s.actor
	return s.game.bartzGuildRecruitEnabled() && len(s.game.nobleSkills) > 0 && s.clanSenderLocked(clan.id) && s.ownsCharacter() &&
		a.clan == clan && clan.leader && a.id == clan.id && clan.rank == 2 && clanRaiseCosts[2].item == 1419 && s.count(1419) == 0 &&
		a.deal == nil && s.store == nil && s.stall == nil && s.auto == nil && len(s.pending) == 0 && !now.Before(s.woundedUntil) && a.offenseUntil.Load() <= now.UnixNano()
}

func (g *Game) guildCandidateLocked(a *participant, now time.Time) bool {
	if a == nil || a.id <= 0 || !a.mapBot || !a.worldHunter || g.chat[a] == nil || a.here.Load() == nil || a.owner == "" ||
		a.clan.id != 0 || a.clan.leader || a.roster() != nil || a.deal != nil || a.inRoom.Load() || a.match.Load() != nil || a.pendingInvite.Load() ||
		a.invite != nil && now.Before(a.invite.until) || now.Before(a.clanInvite.until) || now.Before(g.guildRecruitAfter[a.id]) || a.offenseUntil.Load() > now.UnixNano() {
		return false
	}
	v := a.view.Load()
	return v != nil && v.guildVolunteer && !v.dead && !v.moving && v.shop == nil && v.store == nil && v.monsterTarget == nil && v.assistTarget == nil
}

// GuildRecruit.score. CT0 does not publish persona or trust. Prefer real
// marks, then a suitable level near 62, with a bonus inside 1800 units.
func guildCandidateScore(level, class int32, mark bool, distance float64) (int32, bool) {
	if level < 1 || level > maximumPlayerLevel {
		return 0, false
	}
	if !mark {
		if level < 56 || level > 68 {
			return 0, false
		}
		switch classFamily(class) {
		case 15, 16, 17, 29, 30, 42, 43:
			return 0, false
		}
	}
	score := -3 * int32(absDelta(level, 62))
	if mark {
		score += 1000
	}
	if distance <= 1800 {
		score += 15
	}
	return score, true
}

type guildVolunteer struct {
	actor *participant
	class int32
	mark  bool
}

// This one read sees membership, rank, capacity, both owners and marks in
// one PostgreSQL snapshot. Only bot IDs from this world's chat are queried.
// It does not expose a player's bag to a bot or hold Game.mu during SQL.
func (s *play) guildVolunteers(ctx context.Context, c clanRecord, online map[int32]*participant) (candidates []guildVolunteer, err error) {
	ids := make([]int32, 0, len(online))
	for id := range online {
		ids = append(ids, id)
	}
	rows, err := s.game.db.QueryContext(ctx, `
 SELECT b.object_id,b.owner_name,b.name,b.class_id,
 EXISTS(SELECT FROM interlude_items i WHERE i.character_id=b.object_id AND i.item_id=1419 AND i.quantity>0 AND i.equipped_slot=-1)
 FROM interlude_characters b
 JOIN interlude_clans c ON c.leader=$1 AND c.name=$2 AND c.rank=2
 JOIN interlude_members lm ON lm.clan=c.leader AND lm.member=c.leader
 JOIN interlude_characters h ON h.object_id=c.leader AND h.owner_name=$3 AND h.name=$4
 WHERE b.object_id=ANY($5::integer[]) AND b.slot=0 AND b.owner_name<>h.owner_name
 AND NOT EXISTS(SELECT FROM interlude_members m WHERE m.member=b.object_id)
 AND NOT EXISTS(SELECT FROM interlude_items i WHERE i.character_id=c.leader AND i.item_id=1419 AND i.quantity>0)
 AND (SELECT count(*) FROM interlude_members m WHERE m.clan=c.leader)<$6`, c.id, c.name, s.user, s.selected.Name, ids, clanCapacity(c.rank))
	if err != nil {
		return nil, err
	}
	defer func() {
		if closeErr := rows.Close(); err == nil && closeErr != nil {
			candidates, err = nil, closeErr
		}
	}()
	for rows.Next() {
		var id int32
		var owner, name string
		var candidate guildVolunteer
		if err := rows.Scan(&id, &owner, &name, &candidate.class, &candidate.mark); err != nil {
			return nil, err
		}
		a := online[id]
		if a != nil && a.owner == owner && a.name == name {
			candidate.actor = a
			candidates = append(candidates, candidate)
		}
	}
	return candidates, rows.Err()
}

func (s *play) guildReplyLocked(c clanRecord, candidates []guildVolunteer, now time.Time) bool {
	g := s.game
	if !s.guildLeaderLocked(c, now) {
		return false
	}
	origin := s.actor.here.Load()
	if origin == nil {
		return false
	}
	var best *participant
	var high int32
	for _, candidate := range candidates {
		a := candidate.actor
		if !g.guildCandidateLocked(a, now) || a.matchClass() != candidate.class {
			continue
		}
		at := a.here.Load()
		if at == nil {
			continue
		}
		score, ok := guildCandidateScore(at.level, candidate.class, candidate.mark, distance3(origin.point, at.point))
		if ok && (best == nil || score > high || score == high && a.id < best.id) {
			best, high = a, score
		}
	}
	if best == nil || !g.notifyLocked(s.actor, packet{0x4a}.ints(best.id, 2).text(best.name).text(guildRecruitReply)) {
		return false
	}
	g.guildRecruitAfter[best.id] = now.Add(time.Minute)
	g.promiseGuildHelpLocked(best, s.actor, now)
	return true
}

func (g *Game) beginGuildSearchLocked(id int32, now time.Time) bool {
	if now.Before(g.guildRecruitAfter[id]) {
		return false
	}
	if g.guildRecruitAfter == nil {
		g.guildRecruitAfter = make(map[int32]time.Time)
	}
	maps.DeleteFunc(g.guildRecruitAfter, func(_ int32, until time.Time) bool { return !now.Before(until) })
	g.cleanGuildPromisesLocked(now)
	// Limit failed lookups too. A full clan cannot force repeated DB scans.
	g.guildRecruitAfter[id] = now.Add(time.Minute)
	return true
}

func (s *play) bartzGuildRecruit(now time.Time) {
	g := s.game
	if g == nil || g.db == nil || s.ctx == nil {
		return
	}
	g.mu.Lock()
	c := s.actor.clan
	if !s.guildLeaderLocked(c, now) || !g.beginGuildSearchLocked(c.id, now) {
		g.mu.Unlock()
		return
	}
	online := make(map[int32]*participant)
	for a := range g.chat {
		if g.guildCandidateLocked(a, now) {
			online[a.id] = a
		}
	}
	g.mu.Unlock()
	if len(online) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	candidates, err := s.guildVolunteers(ctx, c, online)
	if err != nil || len(candidates) == 0 {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	s.guildReplyLocked(c, candidates, now)
}
