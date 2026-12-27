// Player-owned friendship and regular party selection from BotFriendship.
// The adapter serializes changes by player and persists the returned value.
package population

import (
	"slices"
	"time"
)

type FriendRoster struct {
	Player   int64
	Accepted map[int64]bool
	Selected []int64 // in selection order
}

func (r *FriendRoster) Request(bot int64, m *SocialMemory, now time.Time, static bool) string {
	reason := m.Friendship(bot, r.Player, now, static)
	switch reason {
	case "accepted":
		if r.Accepted == nil {
			r.Accepted = map[int64]bool{}
		}
		r.Accepted[bot] = true
	case "low_trust", "insults", "recently_abandoned":
		r.Remove(bot)
	}
	return reason
}
func (r *FriendRoster) Remove(bot int64) {
	delete(r.Accepted, bot)
	r.Selected = slices.DeleteFunc(r.Selected, func(id int64) bool { return id == bot })
}
func (r *FriendRoster) Toggle(bot int64, static bool) string {
	if bot <= 0 || r.Player <= 0 || bot == r.Player {
		return "missing_bot"
	}
	if !r.Accepted[bot] || static {
		return "not_friend"
	}
	if i := slices.Index(r.Selected, bot); i >= 0 {
		r.Selected = slices.Delete(r.Selected, i, i+1)
		return "removed"
	}
	if len(r.Selected) >= 8 {
		return "const_full"
	}
	r.Selected = append(r.Selected, bot)
	return "selected"
}

// Companions filters stale and unavailable entries without forgetting friends.
// The caller applies level, party and travel checks at invitation time.
func (r FriendRoster) Companions(available map[int64]bool) []int64 {
	var ids []int64
	for _, id := range r.Selected {
		if r.Accepted[id] && available[id] {
			ids = append(ids, id)
		}
	}
	return ids
}
