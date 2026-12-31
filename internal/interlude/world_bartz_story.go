package interlude

import (
	"os"
	"slices"
	"sync/atomic"
	"time"
	"weak"
)

const storyFlag = "L2SOLO_BARTZ_STORY"
const storyLine = "[Бот] Когда мне понадобилась помощь, меня выручили."

// Order receipts independently of simulated world time and PM timestamps.
// The sequence stores no identities. Only the current session uses it.
var storySequence atomic.Uint64

// Game.mu protects both independent, session-only opt-ins. The public
// line never includes the subject, heal type, count, score or PM text.
type storyConsent struct {
	share, listen         bool
	shareFrom, listenFrom uint64
	next                  time.Time
}

func (g *Game) storyEnabled() bool {
	return g.rumorsEnabled() && g.bartzChatEnabled() && os.Getenv(rumorNetFlag) == "1" && os.Getenv(storyFlag) == "1"
}

func (w *worldTrio) storyBotLocked(h *participant, s *play, now time.Time) bool {
	if s == nil || s.game != w.g || s.qaPilot || s.localMapBot || !s.worldBot || !s.ownsCharacter() || !s.partyReady(now) || s.auto != nil || s.closingOn != nil || s.arrival != nil || s.store != nil || s.stall != nil || s.controlled(now, false) || now.Before(s.bartzReplyAfter) || now.Before(s.trioReplyAfter) || now.Before(s.orderReplyAfter) {
		return false
	}
	b := s.actor
	if s.inbox == nil || w.g.chat[b] != s.inbox || !w.g.rumorContactLocked(h, b) || !w.rumorEligible(b, now) {
		return false
	}
	v := b.view.Load()
	return v != nil && !v.moving && v.point == position(s.selected)
}

func (w *worldTrio) storyListenerLocked(h, a, b, p *participant, from, to point, now time.Time) bool {
	if p == h || p.mapBot || p.worldHunter || p.standing == nil || !p.standing.story.listen || now.Before(p.standing.story.next) ||
		p.owner == "" || p.owner == h.owner || p.owner == a.owner || p.owner == b.owner || p.here.Load() == nil || p.match.Load() != nil || p.field.Load() != nil || p.deal != nil || p.cc != nil {
		return false
	}
	v := p.view.Load()
	return v != nil && v.store == nil && v.shop == nil && absDelta(from.z, v.z) <= 100 && absDelta(to.z, v.z) <= 100 && neighbourNear(w.g, from, v) && neighbourNear(w.g, to, v)
}

// RumorNet.publicStory, invoked before the ordinary silent routing roll.
// Use the same receipt and timers as a private relay. Stage it on a copy
// so congestion or an empty audience can never consume a public delivery.
func (w *worldTrio) publicStoryLocked(h *participant, r *rumorTale, i int, now time.Time) bool {
	if !w.rumorNetEnabled() || !w.g.storyEnabled() || h == nil || h.standing == nil || !h.standing.story.share || !slices.Contains(h.standing.tales, r) || now.Before(r.publicAfter) || !w.rumorPathLocked(h, r, i, now) {
		return false
	}
	e := r.ears[i]
	if r.storyID == 0 || r.storyID < h.standing.story.shareFrom || e.hops != 0 || !e.ready(now) || len(r.ears) >= 32 {
		return false
	}
	a := e.bot.Value()
	var sender *play
	for _, s := range w.members {
		if s != nil && s.actor == a {
			sender = s
			break
		}
	}
	if !w.storyBotLocked(h, sender, now) {
		return false
	}
	from := position(sender.selected)
	for j := 0; j < min(len(w.members), rumorWindow); j++ {
		s := w.members[(e.route.offset+j)%len(w.members)]
		if !w.storyBotLocked(h, s, now) {
			continue
		}
		b := s.actor
		if !r.unusedAccount(b) || !w.rumorAllowed(h, a, b) {
			continue
		}
		friends := w.meetupsEnabled() && w.meetupLinked(a, b)
		var clan int32
		if !friends {
			clan = rumorClan(a, b)
			if clan == 0 {
				continue
			}
		}
		to := position(s.selected)
		if absDelta(from.z, to.z) > 100 || !neighbourNear(w.g, from, b.view.Load()) {
			continue
		}
		staged := *r
		staged.ears = slices.Clone(r.ears)
		if !staged.tell(a, b, friends, clan != 0, now) {
			continue
		}
		msg := packet{0x4a}.ints(a.id, 0).text(a.name).text(storyLine)
		sent := false
		for p, inbox := range w.g.chat {
			if inbox != nil && w.storyListenerLocked(h, a, b, p, from, to, now) && r.storyID >= p.standing.story.listenFrom && w.g.partySend(p, msg) {
				p.standing.story.next = now.Add(10 * time.Minute)
				sent = true
			}
		}
		if !sent {
			return false
		}
		staged.ears[len(staged.ears)-1].route = rumorRoute{via: weak.Make(a), clan: clan}
		staged.publicAfter = now.Add(10 * time.Minute)
		*r = staged
		w.rumors.net.delivered(a, b, now)
		sender.bartzReplyAfter = now.Add(1500 * time.Millisecond)
		return true
	}
	return false
}
