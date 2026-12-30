// Adapted from CT0 0.1.27 Q00212_TrialOfDuty. See NOTICE.
package interlude

import (
	"errors"
	"math/rand/v2"
	"strings"
	"time"

	q "l2solo/internal/interlude/quest212"
)

const dutyScript = "Script Q00212_TrialOfDuty "

type dutyKill struct {
	due   time.Time
	npc   int32
	where point
}
type dutyRoute struct {
	state     q.Opening
	owner     string
	character int32
	source    *npc
	page      string
	pending   []dutyKill
	advanced  []advancedDeath
	draw      func(int) int
}

func newDutyRoute(s *play, v q.Opening) *dutyRoute {
	return &dutyRoute{state: v, owner: s.user, character: s.selected.ObjectID, draw: rand.IntN}
}
func (r *dutyRoute) owns(s *play) bool {
	return r != nil && s.duty == r && s.inside && s.actor != nil && s.selected != nil && r.owner == s.user && s.actor.owner == r.owner && s.actor.id == r.character && s.selected.ObjectID == r.character
}

func (s *play) dutyDialog(cmd string) (bool, error) {
	r := s.duty
	if cmd != "Script" && !strings.HasPrefix(cmd, dutyScript) {
		return false, nil
	}
	n := s.serviceNPC()
	if n == nil {
		return false, nil
	}
	id := n.data.ID
	switch id {
	case q.Aron:
		if r.state.Stage == q.Created || r.state.Completed {
			return false, nil
		}
	case q.Hannavalt, q.Kiel, q.Talianus, q.Silvershadow, q.Dustin, q.Collin:
	default:
		return false, nil
	}
	reject := func() (bool, error) { return true, s.send(packet{37}) }
	if !r.owns(s) || n != r.source || !strings.Contains(s.page, `"bypass `+cmd+`"`) {
		return reject()
	}
	if id == q.Dustin && cmd == dutyScript+"talk" {
		cmd = "Script"
	}
	e := dutyEvent{npc: id}
	if cmd != "Script" {
		e.current, e.next = r.page, strings.TrimPrefix(cmd, dutyScript)
		if e.current == "" || e.next == "" || s.page != s.game.duty.pages[e.current] {
			return reject()
		}
	}
	v, o := e.apply(r.state, s.selected.ClassID, s.base().level, 0)
	if r.state.Completed {
		o = q.Outcome{AlreadyCompleted: true}
	}
	if v != r.state {
		var expires time.Time
		if o.DespawnSpeaker {
			var ok bool
			expires, ok = s.game.spirits.claim(n, time.Now())
			if !ok {
				return reject()
			}
		}
		if err := s.applyDuty(e, v, o); err != nil {
			if o.DespawnSpeaker && r.state != v {
				s.game.spirits.restore(n, expires)
			}
			if errors.Is(err, errRefused) {
				s.page = ""
				return reject()
			}
			return true, err
		}
	}
	r.page = o.Page
	html := s.game.duty.pages[o.Page]
	if o.AlreadyCompleted {
		html = s.game.stories["alreadycompleted"]
	} else if html == "" {
		html = s.game.stories["noquest"]
	}
	return true, s.showPage(n, html)
}

func (s *play) applyDuty(e dutyEvent, next q.Opening, o q.Outcome) error {
	swordEquipped := s.dutyHand() == q.OldSword
	if err := s.commitDuty(e, next, o); err != nil {
		return err
	}
	var msgs []packet
	if (o.Swords < 0 || e.abort) && swordEquipped {
		for _, id := range s.shots.auto {
			if id != 0 {
				msgs = append(msgs, autoShot(id, 0))
			}
		}
		s.shots = shots{}
	}
	if next.Completed || e.abort {
		kept := s.duty.pending[:0]
		for _, k := range s.duty.pending {
			if trialSummon(k.npc) || trialField(k.npc) {
				kept = append(kept, k)
			}
		}
		s.duty.pending = kept
	}
	msgs = append(msgs, s.bag().list(0), s.journal.list(), s.info())
	if o.SocialAction != 0 {
		msg := packet{0x2d}.ints(s.selected.ObjectID, o.SocialAction)
		s.game.broadcast(s.actor, position(s.selected), msg)
		msgs = append(msgs, msg)
	}
	sound := "middle"
	switch {
	case e.abort:
		sound = ""
	case o.FinishSound:
		sound = "finish"
	case next.Stage == q.MeetAron:
		sound = "accept"
	case e.kill && (o.Fragments > 0 || o.Articles > 0 && next.Stage == q.CollectArticles || o.Skulls > 0 || o.Ribs > 0):
		sound = "itemget"
	case e.kill && o.Reports > 0:
		sound = ""
	}
	if sound != "" {
		msgs = append(msgs, packet{0x98}.ints(0).text("ItemSound.quest_"+sound).zero(24))
	}
	return s.send(msgs...)
}

func (s *play) abandonDuty() error {
	r := s.duty
	if !r.owns(s) || r.state.Stage == q.Created || s.health <= 0 {
		return s.send(packet{37})
	}
	r.source = nil
	s.page = ""
	e := dutyEvent{abort: true}
	v, o := e.apply(r.state, 0, 0, 0)
	err := s.applyDuty(e, v, o)
	if errors.Is(err, errRefused) {
		return s.send(packet{37})
	}
	return err
}
func (s *play) dutyHand() int32 {
	for _, x := range s.bag() {
		if x.EquippedSlot == 7 {
			return x.ItemID
		}
	}
	return 0
}

func (s *play) dutyTick(now time.Time) error {
	r := s.duty
	if !r.owns(s) {
		return nil
	}
	for len(r.advanced) > 0 && !now.Before(r.advanced[0].due) {
		k := r.advanced[0]
		r.advanced = r.advanced[1:]
		if err := s.advancedKill(k); err != nil {
			return err
		}
	}
	for len(r.pending) > 0 && !now.Before(r.pending[0].due) {
		k := r.pending[0]
		r.pending = r.pending[1:]
		if s.game.report.PaladinTrials && (trialSummon(k.npc) || trialField(k.npc)) {
			if err := s.trialKill(k); err != nil {
				return err
			}
			continue
		}
		e := dutyEvent{npc: k.npc, kill: true}
		switch {
		case r.state.Stage == q.HuntHerod && (k.npc == 20190 || k.npc == 20191):
			e.roll = int32(r.draw(10))
		case (r.state.Stage == q.SeekTalianus || r.state.Stage == q.SpeakToTalianus) && k.npc == 20144:
			e.roll = int32(r.draw(100))
		case r.state.Stage == q.CollectRemains && k.npc == 20270:
			e.roll = int32(r.draw(2))
		}
		next, o := e.apply(r.state, 0, 0, s.dutyHand())
		if next != r.state {
			if err := s.applyDuty(e, next, o); err != nil {
				return err
			}
		}
		if o.Spawn != 0 {
			s.game.spawnDuty(o, k.where, now)
			if o.Spawn == q.Herod {
				if err := s.send(packet{0x98}.ints(0).text("ItemSound.quest_before_battle").zero(24)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
