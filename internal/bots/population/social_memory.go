// Player relationships adapted from L2Solo a09aef1 InteractionMemoryPolicy,
// CombatHelpPolicy, OpponentAidPolicy and RelationshipLayers.
package population

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"reflect"
	"regexp"
	"slices"
	"sync"
	"time"
)

type Feelings struct{ Affinity, Trust, Hostility, Fear, Familiarity float64 }

var socialWeights = map[string]Feelings{
	"hunted_together": {2, 1, 0, 0, 1}, "helped_in_combat": {3, 4, -1, 0, 1},
	"healed": {2, 2, 0, 0, 1}, "resurrected": {4, 5, -2, 0, 2}, "resources_received": {2, 3, 0, 0, 1},
	"mob_contested": {-2, -1, 3, 0, 1}, "attacked": {-4, -4, 6, 2, 1}, "killed": {-8, -8, 12, 6, 2},
	"aided_opponent": {-3, -3, 4, 0, 1}, "invite_attempt": {0, 0, 0, 0, 1}, "party_formed": {2, 2, 0, 0, 2},
	"party_refused": {0, 0, 0, 0, 1}, "party_dismissed": {-1, -1, 0, 0, 0}, "party_kicked": {-3, -3, 3, 0, 0},
	"party_wiped": {-2, -2, 0, 0, 1}, "chat": {0, 0, 0, 0, 1}, "supported_party": {1, 1, 0, 0, 1},
	"trade_completed": {1, 1, 0, 0, 1}, "gave_useful_loot": {3, 3, 0, 0, 0}, "ignored_loot_request": {-1, -1, 1, 0, 0},
	"insulted": {-3, -3, 3, 0, 0}, "crafted_for": {3, 4, 0, 0, 1}, "buff_service": {2, 3, 0, 0, 1},
	"gift": {2, 3, 0, 0, 1}, "loot_taken": {-2, -2, 0, 0, 1},
}

const socialWeek = int64(7 * 24 * time.Hour / time.Millisecond)

var socialKey = regexp.MustCompile("^[a-zA-Z0-9:_.-]{1,96}$")

type SocialTraits struct{ Loyalty, Resilience float64 }
type Interaction struct {
	Key, Type       string
	Bot, Player, At int64    // character IDs and Unix milliseconds, never names
	Hours           float64  // loss or received value expressed in hunting hours
	PlayedHours     *float64 // nil selects wall time
	Traits          *SocialTraits
}
type SocialReason struct {
	Type string
	At   int64
}
type relationRow struct {
	Feelings
	At, AbandonedAt, LastInvite               int64
	Reasons                                   []SocialReason
	Counts                                    map[string]int64
	Last                                      map[string]int64
	GameAt                                    *float64
	Traits                                    *SocialTraits
	Grudge, Gratitude, Fast, FastAt, FastSpan float64
}
type socialData struct {
	Version                      int
	Owner, Revision, ReplayFloor int64
	Players                      map[int64]relationRow
	Recent                       []Interaction
}

// SocialMemory is for a single non-service bot. Player records, unlike NPC
// peers, remain outside the bounded ordinary-character pool.
type SocialMemory struct {
	mu   sync.RWMutex
	data socialData
}

func NewSocialMemory(owner int64) *SocialMemory {
	if owner <= 0 {
		return nil
	}
	return &SocialMemory{data: socialData{Version: 1, Owner: owner, ReplayFloor: -1, Players: map[int64]relationRow{}}}
}
func (t *SocialTraits) durations() (fast, middle, long float64) {
	l, r := .5, .5
	if t != nil {
		l = min(1, max(0, t.Loyalty))
		r = min(1, max(0, t.Resilience))
	}
	return .25 + (1-r)*.75, 24 + l*24, (7 + l*7) * 24 / (.5 + r)
}
func socialDecay(delta, span float64) float64 { return math.Exp2(-max(0, delta) / span) }
func (r relationRow) read(at int64, played *float64) relationRow {
	_, mid, long := r.Traits.durations()
	factor := socialDecay(float64(at-r.At), float64(socialWeek))
	game := 0.0
	if r.GameAt != nil {
		game = *r.GameAt
	}
	clock := game
	if played != nil {
		clock = *played
		if r.GameAt != nil {
			factor = socialDecay(clock-game, long)
		}
	}
	r.Affinity *= factor
	r.Trust *= factor
	r.Hostility *= factor
	r.Fear *= factor
	r.Familiarity *= factor
	r.Grudge *= socialDecay(clock-game, mid)
	r.Gratitude *= socialDecay(clock-game, mid)
	if r.FastSpan > 0 {
		r.Fast *= socialDecay(clock-r.FastAt, r.FastSpan)
	}
	return r
}
func limitedSocial(kind string) bool {
	switch kind {
	case "hunted_together", "healed", "resurrected", "helped_in_combat", "aided_opponent":
		return true
	}
	return false
}
func negativeSocial(kind string) bool {
	switch kind {
	case "mob_contested", "loot_taken", "attacked", "killed", "aided_opponent", "party_kicked", "party_wiped", "ignored_loot_request", "insulted":
		return true
	}
	return false
}
func (e Interaction) valid(owner int64) bool {
	_, known := socialWeights[e.Type]
	finite := func(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }
	return known && socialKey.MatchString(e.Key) && owner > 0 && e.Bot == owner && e.Player > 0 && e.Player != owner && e.At >= 0 && e.Hours >= 0 && finite(e.Hours) &&
		(e.PlayedHours == nil || *e.PlayedHours >= 0 && finite(*e.PlayedHours)) &&
		(e.Traits == nil || finite(e.Traits.Loyalty) && finite(e.Traits.Resilience))
}
func updateRelation(old relationRow, e Interaction) relationRow {
	at := max(old.At, e.At)
	r := old.read(at, e.PlayedHours)
	weight := socialWeights[e.Type]
	f := socialDecay(float64(at-e.At), float64(socialWeek))
	r.At = at
	r.Affinity = min(100, max(-100, r.Affinity+weight.Affinity*f))
	r.Trust = min(100, max(-100, r.Trust+weight.Trust*f))
	r.Hostility = min(100, max(0, r.Hostility+weight.Hostility*f))
	r.Fear = min(100, max(0, r.Fear+weight.Fear*f))
	r.Familiarity = min(100, max(0, r.Familiarity+weight.Familiarity*f))
	if r.Counts == nil {
		r.Counts = map[string]int64{}
		r.Last = map[string]int64{}
	}
	r.Counts[e.Type]++
	if e.Type == "invite_attempt" {
		r.LastInvite = max(r.LastInvite, e.At)
	}
	if limitedSocial(e.Type) {
		r.Last[e.Type] = e.At
	}
	if e.Type == "party_kicked" || e.Type == "party_dismissed" {
		r.AbandonedAt = e.At
	}
	r.Reasons = append([]SocialReason{{e.Type, e.At}}, old.Reasons...)
	slices.SortStableFunc(r.Reasons, func(a, b SocialReason) int { return cmp.Compare(b.At, a.At) })
	r.Reasons = r.Reasons[:min(3, len(r.Reasons))]
	loss := e.Hours
	if !negativeSocial(e.Type) {
		loss = -loss
	}
	r.FastSpan, _, _ = e.Traits.durations()
	r.FastAt = old.FastAt
	if e.PlayedHours != nil {
		r.FastAt = max(r.FastAt, *e.PlayedHours)
		game := *e.PlayedHours
		if old.GameAt != nil {
			game = max(game, *old.GameAt)
		}
		r.GameAt = &game
		if e.Traits != nil {
			r.Traits = e.Traits
		}
		r.Grudge += max(0, loss)
		r.Gratitude += max(0, -loss)
	} else {
		r.GameAt = nil
		r.Traits = nil
		r.Grudge = 0
		r.Gratitude = 0
	}
	r.Fast = old.Fast*socialDecay(r.FastAt-old.FastAt, r.FastSpan) + loss
	return r
}

// Record takes an authoritative event. Stable keys make network retries safe.
// Do not credit a proposed trade or a requested action before settlement.
func (m *SocialMemory) Record(now time.Time, e Interaction) string {
	if m == nil {
		return "unloaded"
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	d := &m.data
	at := now.UnixMilli()
	if !e.valid(d.Owner) || at < 0 {
		return "invalid_event"
	}
	for _, prev := range d.Recent {
		if prev.Key == e.Key {
			if reflect.DeepEqual(prev, e) {
				return "duplicate"
			}
			return "key_collision"
		}
	}
	if e.At > at {
		return "future_event"
	}
	if e.At <= d.ReplayFloor || e.At < at-socialWeek {
		return "expired_event"
	}
	old := d.Players[e.Player]
	if last, ok := old.Last[e.Type]; ok && e.At-last < 1800000 {
		return "rate_limited"
	}
	if e.Traits != nil {
		t := *e.Traits
		e.Traits = &t
	}
	if e.PlayedHours != nil {
		h := *e.PlayedHours
		e.PlayedHours = &h
	}
	d.Players[e.Player] = updateRelation(old, e)
	d.Revision++
	d.Recent = append(d.Recent, e)
	slices.SortStableFunc(d.Recent, func(a, b Interaction) int { return cmp.Compare(b.At, a.At) })
	d.ReplayFloor = max(d.ReplayFloor, at-socialWeek-1)
	if len(d.Recent) > 128 {
		d.ReplayFloor = max(d.ReplayFloor, d.Recent[128].At)
	}
	for len(d.Recent) > 0 && d.Recent[len(d.Recent)-1].At <= d.ReplayFloor {
		d.Recent = d.Recent[:len(d.Recent)-1]
	}
	return "applied"
}

func (m *SocialMemory) Save() ([]byte, error) {
	if m == nil {
		return nil, errors.New("social memory unloaded")
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return json.Marshal(m.data)
}
func LoadSocialMemory(owner int64, raw []byte) (*SocialMemory, error) {
	var d socialData
	bad := errors.New("invalid social snapshot")
	if err := json.Unmarshal(raw, &d); err != nil {
		return nil, err
	}
	if d.Version != 1 || owner <= 0 || d.Owner != owner || d.Revision < 0 || d.ReplayFloor < -1 || len(d.Recent) > 128 || d.Players == nil {
		return nil, bad
	}
	seen := map[string]bool{}
	for _, e := range d.Recent {
		if d.Players[e.Player].Counts[e.Type] == 0 || e.At > d.Players[e.Player].At || !e.valid(owner) || seen[e.Key] || e.At <= d.ReplayFloor {
			return nil, bad
		}
		seen[e.Key] = true
	}
	var total int64
	for id, r := range d.Players {
		if r.LastInvite < 0 || r.LastInvite > r.At || r.AbandonedAt < 0 || r.AbandonedAt > r.At || r.Grudge < 0 || r.Gratitude < 0 || r.FastAt < 0 || r.FastSpan <= 0 || (r.GameAt != nil && *r.GameAt < 0) || len(r.Reasons) == 0 || r.Reasons[0].At != r.At {
			return nil, bad
		}
		if id <= 0 || id == owner || r.At < 0 || r.Counts == nil || r.Last == nil || len(r.Reasons) > 3 ||
			math.Abs(r.Trust) > 100 || math.Abs(r.Affinity) > 100 || r.Hostility < 0 || r.Hostility > 100 || r.Fear < 0 || r.Fear > 100 || r.Familiarity < 0 || r.Familiarity > 100 {
			return nil, bad
		}
		for kind, n := range r.Counts {

			if _, ok := socialWeights[kind]; !ok || n <= 0 || n > d.Revision-total {
				return nil, bad
			}
			total += n
		}
		for kind, at := range r.Last {
			if !limitedSocial(kind) || at < 0 || at > r.At {
				return nil, bad
			}
		}
		for _, why := range r.Reasons {
			if _, ok := socialWeights[why.Type]; !ok || why.At < 0 || why.At > r.At {
				return nil, bad
			}
		}
	}
	if total != d.Revision {
		return nil, bad
	}
	return &SocialMemory{data: d}, nil
}

type SocialSnapshot struct {
	Feelings
	Bot, Player, Revision, AbandonedAt, LastInvite int64
	Ready, Known                                   bool
	Grudge, Gratitude, Irritation                  float64
	Counts                                         map[string]int64
	Reasons                                        []SocialReason
}

func (m *SocialMemory) Snapshot(owner, player int64, now time.Time, played *float64) SocialSnapshot {
	s := SocialSnapshot{Bot: owner, Player: player}
	if m == nil || player <= 0 || player == owner || now.UnixMilli() < 0 || (played != nil && (*played < 0 || math.IsNaN(*played) || math.IsInf(*played, 0))) {
		return s
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.data.Owner != owner || owner <= 0 {
		return s
	}
	s.Ready = true
	s.Revision = m.data.Revision
	row, ok := m.data.Players[player]
	if !ok {
		return s
	}
	r := row.read(now.UnixMilli(), played)
	s.Known = true
	s.Feelings = r.Feelings
	s.AbandonedAt = r.AbandonedAt
	s.LastInvite = r.LastInvite
	s.Grudge, s.Gratitude, s.Irritation = r.Grudge, r.Gratitude, r.Fast
	s.Counts = maps.Clone(r.Counts)
	s.Reasons = slices.Clone(r.Reasons)
	return s
}
