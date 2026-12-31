package interlude

import (
	"context"
	"os"
	"regexp"
	"strings"
	"time"
)

const clanInterestFlag = "L2SOLO_BARTZ_CLAN_INTEREST"
const clanInterestReply = "[Бот] Да, мне интересно вступить в ваш клан."

// PlayerClan.ASK only. Imperatives (INVITE), applications and actual CT0
// pledge requests are separate actions and never follow from this message.
var clanInterestAsk = regexp.MustCompile(`^(ищешь клан|нужен клан|(вступишь|хочешь вступить|(хочешь|пойдешь)( к нам| ко мне)?) в (мой |наш )?клан)$`)

func clanInterestQuestion(text string) bool {
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(text), " !?.")), " "))
	return clanInterestAsk.MatchString(strings.ReplaceAll(key, "ё", "е"))
}

// Called under Game.mu both before the DB read and at private delivery.
// A reconnect creates a new participant, even for an identical ID and name.
func (s *play) clanInterestValidLocked(q botQuestion, c clanRecord) bool {
	g, b, h := s.game, q.bot, q.player
	if b == nil || h == nil || b != s.actor || h == b || q.group != nil || q.at.Before(s.bartzReplyAfter) ||
		g.chat[h] == nil || h.here.Load() == nil || h.mapBot || h.worldHunter || h.owner == "" || h.owner == b.owner ||
		h.clan != c || !c.leader || h.id <= 0 || h.bartzClanID() != h.id || c.rank < 0 || c.rank > 8 ||
		!b.worldHunter || g.chat[b] == nil || g.chat[b] != s.inbox || b.here.Load() == nil ||
		b.clan.id != 0 || b.clan.leader || b.deal != nil || q.at.Before(b.clanInvite.until) ||
		b.invite != nil && q.at.Before(b.invite.until) || b.inRoom.Load() ||
		!s.bartzClanFree(q.at) && !s.bartzClanRoutineLocked(q.at) {
		return false
	}
	hv, bv := h.view.Load(), b.view.Load()
	if hv == nil || hv.dead || bv == nil || bv.dead || bv.store != nil || bv.shop != nil {
		return false
	}
	return !g.guildPromisedLocked(b, q.at) || g.guildPromises[b.id].requester == h
}

// Read the founder, both owners, membership and capacity in one snapshot.
// An absent leader, stale local rank, occupied slot or SQL error fails closed.
func (s *play) clanInterestSpace(q botQuestion, c clanRecord) bool {
	h, b := q.player, q.bot
	ctx, cancel := context.WithTimeout(s.ctx, time.Second)
	defer cancel()
	var ok bool
	err := s.game.db.QueryRowContext(ctx, `
 SELECT EXISTS (
 SELECT FROM interlude_clans c
 JOIN interlude_members lm ON lm.clan=c.leader AND lm.member=c.leader
 JOIN interlude_characters h ON h.object_id=c.leader
 JOIN interlude_characters b ON b.object_id=$6 AND b.slot=0
 WHERE c.leader=$1 AND c.name=$2 AND c.rank=$3 AND h.owner_name=$4 AND h.name=$5
 AND b.owner_name=$7 AND b.name=$8
 AND NOT EXISTS (SELECT FROM interlude_members m WHERE m.member=b.object_id)
 AND (SELECT count(*) FROM interlude_members m WHERE m.clan=c.leader)<$9
 )`, h.id, c.name, c.rank, h.owner, h.name, b.id, b.owner, b.name, clanCapacity(c.rank)).Scan(&ok)
	return err == nil && ok
}

func (s *play) bartzClanInterestReply(q botQuestion, id int32, sender string) bool {
	g := s.game
	if g == nil || g.server.ID != 1 || os.Getenv(clanInterestFlag) != "1" || !clanInterestQuestion(q.text) {
		return false
	}
	if q.at.Before(s.bartzReplyAfter) || g.db == nil || s.ctx == nil || len(g.nobleSkills) == 0 {
		return true
	}
	g.mu.Lock()
	var c clanRecord
	for h := range g.chat {
		if h.id == id && h.name == sender && (q.player == nil || q.player == h) {
			q.player = h
			c = h.clan
			break
		}
	}
	target := s.auto
	valid := c.leader && s.clanInterestValidLocked(q, c)
	g.mu.Unlock()
	if !valid || !s.clanInterestSpace(q, c) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	line := clanInterestReply
	if target != nil {
		line = clanRoutineReply
	}
	if s.auto == target && s.clanInterestValidLocked(q, c) && g.partySend(q.player, packet{0x4a}.ints(q.bot.id, 2).text(q.bot.name).text(line)) {
		s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
	}
	return true
}
