package interlude

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
	"weak"
)

func (g *Game) bartzReferralEnabled() bool {
	return g != nil && g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_REFERRAL") == "1" && g.bartzChatEnabled() && bartzMemoryEnabled()
}

func (w *worldTrio) trackBartzPeers() bool {
	return !w.qa && (w.meetupsEnabled() || w.g.bartzReferralEnabled())
}

// Only the owning world loop updates or reads this bounded list. Keep the
// evidence tied to the exact participant, never a reusable ID or name.
type bartzReferral struct {
	peer  weak.Pointer[participant]
	score int
}

func (w *worldTrio) rememberReferrals(p *huntingParty, r *bartzPullRecord, gained [3]bool) {
	for i, s := range p.members {
		for j, mate := range p.members {
			if i == j {
				continue
			}
			s.referrals = slices.DeleteFunc(s.referrals, func(v bartzReferral) bool {
				a := v.peer.Value()
				return a == nil || a.id == mate.actor.id
			})
			score := w.memory.score(s.actor.id, mate.actor.id)
			if !gained[i] || !gained[j] || r.outcome.reward() <= 0 || score <= 0 {
				continue
			}
			if len(s.referrals) >= 32 {
				s.referrals = slices.Delete(s.referrals, 0, 1)
			}
			s.referrals = append(s.referrals, bartzReferral{weak.Make(mate.actor), score})
		}
	}
}

func (s *play) referralHunter(now time.Time) bool {
	return !bartzProtected(s) && s.bartzClanFree(now) && !now.Before(s.woundedUntil) &&
		s.closingSpell == nil && s.shieldWalk == nil
}

// Relief.pickFriend uses a nine-level gap in HF. Keep CT0's shared
// hunting band, including the player's existing party if any. Only read
// public snapshots and Game.mu-protected invitations from other sessions.
func (s *play) referralLineLocked(player *participant, now time.Time) string {
	const none = "Из знакомых сейчас никого не могу посоветовать."
	lo, hi := s.actor.matchLevel(), s.actor.matchLevel()
	if group := player.roster(); group != nil {
		if len(group.members) >= 9 {
			return none
		}
		for _, a := range group.members {
			if a.roster() != group || a.matchLevel() <= 0 {
				return none
			}
			lo, hi = min(lo, a.matchLevel()), max(hi, a.matchLevel())
		}
	}
	lo, hi = min(lo, player.matchLevel()), max(hi, player.matchLevel())
	var best *participant
	var score, level int
	for _, ref := range s.referrals {
		a := ref.peer.Value()
		if a == nil || ref.score <= 0 || a.id == s.actor.id || a.id == player.id || !a.mapBot || !a.worldHunter ||
			s.game.chat[a] == nil || a.roster() != nil || a.invite != nil || a.pendingInvite.Load() || a.room != nil ||
			a.cc != nil || a.deal != nil || a.match.Load() != nil || a.offenseUntil.Load() > now.UnixNano() {
			continue
		}
		v := a.view.Load()
		if v == nil || !v.referralReady || v.dead || v.level <= 0 || a.matchLevel() != v.level || v.name != a.name ||
			max(hi, v.level)-min(lo, v.level) > bartzPartySpan {
			continue
		}
		if best == nil || ref.score > score || ref.score == score && a.id < best.id {
			best, score, level = a, ref.score, int(v.level)
		}
	}
	if best == nil {
		return none
	}
	return fmt.Sprintf("Позови %s (ур. %d). Мы уже охотились вместе.", best.name, level)
}

// MemberBook.reply. No invitation, chat broadcast, database lookup or
// read of another play's mutable state. Validate and deliver in one lock.
func (s *play) bartzReferralReply(q botQuestion, id int32, sender string) bool {
	g := s.game
	if !g.bartzReferralEnabled() || q.group != nil {
		return false
	}
	switch strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(q.text, " !?.")), " ")) {
	case "кого позвать", "кого посоветуешь":
	default:
		return false
	}
	if q.bot != s.actor || q.at.Before(s.bartzReplyAfter) || !s.referralHunter(q.at) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !s.actor.worldHunter || g.chat[s.actor] == nil || s.actor.matchLevel() <= 0 {
		return true
	}
	var player *participant
	for a := range g.chat {
		if a.id == id && a.name == sender && !a.mapBot && a != s.actor && a.matchLevel() > 0 {
			if player != nil {
				return true
			}
			player = a
		}
	}
	if player == nil || q.player != nil && q.player != player {
		return true
	}
	line := s.referralLineLocked(player, q.at)
	if g.chat[player] != nil && player.here.Load() != nil && player.id == id && player.name == sender &&
		g.partySend(player, packet{0x4a}.ints(s.actor.id, 2).text(s.actor.name).text("[Бот] "+line)) {
		s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
	}
	return true
}
