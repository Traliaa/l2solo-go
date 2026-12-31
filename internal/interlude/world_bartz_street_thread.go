package interlude

import (
	"fmt"
	"os"
	"slices"
	"time"
)

// Street.Key and Pair, scoped to a single live walking session and the
// immutable window that the walker actually visited. No player text is kept.
type streetThread struct {
	human   *participant
	channel int32
	until   time.Time
	said    streetTopic
}

type streetTopic uint8

const (
	streetWhere streetTopic = 1 << iota
	streetPrice
	streetStock
	streetThanks
	streetStop
)

func (v *streetWalk) threadEnabled() bool {
	return v.world.streetEnabled() && v.world.g.bartzChatEnabled() && os.Getenv("L2SOLO_BARTZ_THREAD") == "1"
}

// A walk starts at most once per 15 s and lasts at most 28 s. Discard
// sessions dropped by a population refresh even if finish never ran.
func (d *streetDesk) track(v *streetWalk, now time.Time) {
	d.walks = slices.DeleteFunc(d.walks, func(prev *streetWalk) bool { return prev.walker.bazaar.street != prev || !now.Before(prev.expires) })
	if v.threadEnabled() {
		d.walks = append(d.walks, v)
	}
}

func (d *streetDesk) drop(v *streetWalk) {
	d.walks = slices.DeleteFunc(d.walks, func(prev *streetWalk) bool { return prev == v })
	v.thread = nil
	v.input = nil
}

func (v *streetWalk) freshSpeaker(h *participant, now time.Time) bool {
	w := v.world
	return v.walker.bazaar.street == v && !v.returning && now.Before(v.expires) && v.audible(h) &&
		w.streetFree(v.group, v.walker, now) && v.lot.shop.actor == v.merchant && w.squareSeller(v.walker, v.lot.shop, now) && v.lot.live()
}

func (v *streetWalk) expireThread(now time.Time) {
	t := v.thread
	if t == nil {
		return
	}
	if !v.threadEnabled() || !now.Before(t.until) || !v.freshSpeaker(t.human, now) {
		v.thread = nil
		if v.input != nil && v.input.follow != 0 {
			v.input = nil
		}
	}
}

// Street.score: an address wins. Otherwise keep a fresh interlocutor,
// then choose the closest available walker with a stable tie break.
func (v *streetWalk) speaker(q *streetInput, now time.Time) bool {
	if !v.freshSpeaker(q.human, now) {
		return false
	}
	if q.named {
		return true
	}
	target := q.human.view.Load()
	if target == nil {
		return false
	}
	best := v
	for _, other := range v.world.giranStalls.street.walks {
		if !other.freshSpeaker(q.human, now) {
			continue
		}
		if t := other.thread; t != nil && t.human == q.human && t.channel == q.channel && now.Before(t.until) {
			return other == v
		}
		if now.Before(other.spokeUntil) || now.Before(other.walker.bartzReplyAfter) {
			continue
		}
		dist := distance3(position(other.walker.selected), target.point)
		prev := distance3(position(best.walker.selected), target.point)
		if dist < prev || dist == prev && other.owner.id < best.owner.id {
			best = other
		}
	}
	return best == v
}

func streetFollows(key string) streetTopic {
	switch key {
	case "где", "где именно", "куда", "куда идти", "а где":
		return streetWhere
	case "почём", "почем", "по чем", "по чём", "цена", "какая цена", "сколько стоит":
		return streetPrice
	case "сколько", "сколько есть", "сколько осталось", "осталось", "сколько штук":
		return streetStock
	case "спасибо", "спс":
		return streetThanks
	case "стоп", "отбой", "хватит", "не надо", "не отвечай":
		return streetStop
	}
	return 0
}

func (v *streetWalk) acceptFollow(id int32, name string, ch int32, key string) bool {
	t := v.thread
	intent := streetFollows(key)
	if t == nil || intent == 0 || !v.threadEnabled() {
		return false
	}
	h := t.human
	if t.channel != ch || h.id != id || h.name != name || !v.audible(h) {
		return true
	}
	if intent == streetStop {
		v.thread = nil
		v.input = nil
		return true
	}
	if v.input == nil && t.said&intent == 0 {
		v.input = &streetInput{human: h, channel: ch, follow: intent}
	}
	return true
}

func (v *streetWalk) followLine(q *streetInput) string {
	t := v.thread
	if t == nil || t.human != q.human || t.channel != q.channel || t.said&q.follow != 0 {
		return ""
	}
	r := v.lot.row
	switch q.follow {
	case streetWhere:
		at := position(v.lot.shop.selected)
		return fmt.Sprintf("лавка %s на площади Гирана, X %d, Y %d.", v.merchant.name, at.x, at.y)
	case streetPrice:
		return fmt.Sprintf("у %s %s по %s.", v.merchant.name, v.walker.tradeLabel(r.item), tradeMoney(int64(r.price), "адене"))
	case streetStock:
		return fmt.Sprintf("у %s осталось %d шт. (%s).", v.merchant.name, r.qty, v.walker.tradeLabel(r.item))
	case streetThanks:
		return "пожалуйста, удачи!"
	}
	return ""
}

// Only a successful enqueue to the requester starts or renews a thread.
// Shared room cooldown still applies to every follow-up.
func (v *streetWalk) remember(q *streetInput, now time.Time) {
	if !v.threadEnabled() {
		return
	}
	if q.follow == streetThanks {
		v.thread = nil
		return
	}
	if q.follow == 0 {
		for _, other := range v.world.giranStalls.street.walks {
			if t := other.thread; t != nil && t.channel == q.channel && t.human == q.human {
				other.thread = nil
			}
		}
		v.thread = &streetThread{human: q.human, channel: q.channel}
	}
	v.thread.said |= q.follow
	v.thread.until = now.Add(12 * time.Second)
	if !v.pause.IsZero() {
		v.pause = now.Add(4 * time.Second)
	}
}
