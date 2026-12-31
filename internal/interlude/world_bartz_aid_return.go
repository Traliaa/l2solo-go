package interlude

import (
	"os"
	"slices"
	"strings"
	"time"
	"weak"
)

const aidReturnFlag = "L2SOLO_BARTZ_AID_RETURN"

type aidReturnRequest struct {
	group weak.Pointer[partyRoster]
	at    time.Time
}

// A short-lived choice is local to the current aid pass. It never keeps
// the player or an obsolete roster alive across ticks.
type aidReturnChoice struct {
	rank    int
	roster  *partyRoster
	request time.Time
}

func (g *Game) aidReturnEnabled() bool {
	return g.aidMemoryEnabled() && bartzAidEnabled() && os.Getenv(aidReturnFlag) == "1"
}

// Say2, party only. Bind to the actual sender, never parse another name.
// Game.mu guards both the saved snapshot and the one outstanding request.
func (s *play) noteAidReturnLocked(r *partyRoster, text string, now time.Time) {
	h := s.actor
	if !s.game.aidReturnEnabled() || s.qaPilot || s.worldBot || s.localMapBot || !s.ownsCharacter() || h.mapBot || h.worldHunter || h.standing == nil || h.standing.saved == nil || h.standing.saved.actor != h || s.inbox == nil || s.game.chat[h] != s.inbox || r == nil || h.roster() != r || r.channelPool || h.cc != nil || !slices.Contains(r.members, h) {
		return
	}
	switch strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(text, " !?.")), " ")) {
	case "хил", "хил меня", "хиль меня", "полечи меня", "вылечи меня", "heal me":
		h.standing.aidRequest = aidReturnRequest{group: weak.Make(r), at: now}
	}
}

// Only break a tie in ordinary triage, after critical HP, aggro and the
// existing class-adjusted score. No Rumors or friends-of-friends.
func (s *play) aidReturnChoice(r *partyRoster, h *participant, now time.Time) aidReturnChoice {
	g, b := s.game, s.actor
	if !g.aidReturnEnabled() || s.qaPilot || s.localMapBot || !s.worldBot || !s.ownsCharacter() || !b.mapBot || h == nil || h.mapBot || h.id <= 0 || b.id <= 0 || h.owner == "" || h.owner == b.owner || r == nil || r.channelPool {
		return aidReturnChoice{}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !b.worldHunter || h.worldHunter || g.chat[h] == nil || s.inbox == nil || g.chat[b] != s.inbox || b.here.Load() == nil || h.here.Load() == nil || b.cc != nil || h.cc != nil || h.roster() != r || b.roster() != r || !slices.Contains(r.members, h) || !slices.Contains(r.members, b) || h.standing == nil {
		return aidReturnChoice{}
	}
	l := h.standing.saved.link(h, b.id, now)
	if l.aids <= 0 || l.value(now) <= 0 {
		return aidReturnChoice{}
	}
	req := h.standing.aidRequest
	if req.group.Value() == r && !now.Before(req.at) && now.Sub(req.at) < 8*time.Second {
		return aidReturnChoice{rank: 2, roster: r, request: req.at}
	}
	return aidReturnChoice{rank: 1, roster: r}
}

func (c aidReturnChoice) valid(s *play, h *participant, now time.Time) bool {
	if c.rank == 0 {
		return true
	}
	v := h.view.Load()
	return v.selectable(position(s.selected)) && v.hp > 0 && v.maxHP > 0 && float64(v.hp)/float64(v.maxHP) < .81 && !h.awaitingHeal() && c.matches(s.aidReturnChoice(c.roster, h, now))
}

func (c aidReturnChoice) consume(g *Game, h *participant) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if h.standing != nil && h.standing.aidRequest.at.Equal(c.request) && h.standing.aidRequest.group.Value() == c.roster {
		h.standing.aidRequest = aidReturnRequest{}
	}
}

func (c aidReturnChoice) matches(other aidReturnChoice) bool {
	return c.rank == other.rank && c.roster == other.roster && c.request.Equal(other.request)
}
