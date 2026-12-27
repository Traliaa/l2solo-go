// Ordinary background hunts from L2Solo a09aef1 PartyHuntingAssembly,
// PartyHuntingTarget, PartyRewardMath, BackgroundPartyAffinity and SharedHuntActivity.
package population

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
)

var expBonus = [...]float64{1, 1.30, 1.39, 1.50, 1.54, 1.58, 1.63, 1.67, 1.71}

func levelWeight(level int) float64 { l := float64(max(1, level)); return l * l }
func cutoff(sum float64, n int) float64 {
	if n < 2 {
		return 0
	}
	return sum * (1 - 1/(1+expBonus[n-1]-expBonus[n-2]))
}
func (p Party) sharesWith(level int) bool {
	sum, lowest := levelWeight(level), level
	for _, b := range p {
		sum += levelWeight(b.Level)
		lowest = min(lowest, b.Level)
	}
	return len(p) < 9 && levelWeight(lowest) >= cutoff(sum, len(p)+1)
}

type KillReward struct{ Exp, SP int64 }

// Rewards rounds each confirmed kill separately, before individual rate modifiers.
func (p Party) Rewards(kills []KillReward) map[int64]KillReward {
	if len(p) < 2 || len(p) > 9 {
		return nil
	}
	sum := 0.
	for _, b := range p {
		sum += levelWeight(b.Level)
	}
	limit := cutoff(sum, len(p))
	weights := map[int64]float64{}
	total := 0.
	for _, b := range p {
		w := levelWeight(b.Level)
		if w >= limit {
			weights[b.ID] = w
			total += w
		}
	}
	out := map[int64]KillReward{}
	for id, w := range weights {
		share := func(n int64) int64 {
			return int64(math.Round(float64(max(0, n)) * expBonus[len(weights)-1] * (w / total)))
		}
		var reward KillReward
		for _, k := range kills {
			reward.Exp += share(k.Exp)
			reward.SP += share(k.SP)
		}
		out[id] = reward
	}
	return out
}

type PartyPosition struct {
	X, Y, Z                       float64
	Inside, Cold, Travel, Meeting bool
	Activity                      string
	Arrival, LastHot              int64
}
type HuntAssembly struct {
	Until  int64
	Absent []int64
}

func (p Party) Assemble(pos map[int64]PartyPosition, at int64) HuntAssembly {
	var result HuntAssembly
	var first *PartyPosition
	for _, b := range p {
		v := pos[b.ID]
		if v.Cold && v.Arrival > at {
			result.Until = max(result.Until, v.Arrival)
			continue
		}
		placed := v.Cold && v.Inside && !v.Travel && (v.Activity == "grouped" || v.Activity == "hunting")
		if placed && first == nil {
			first = &v
		}
		if !placed || math.Hypot(v.X-first.X, v.Y-first.Y) > 900 || math.Abs(v.Z-first.Z) > 200 {
			result.Absent = append(result.Absent, b.ID)
		}
	}
	return result
}

type PartyGoal struct {
	Spot                                        string
	ObjectiveNPC, AcquisitionNPC, LeaderPlanNPC int // active plans only
	ClanHelp                                    bool
}

func (g PartyGoal) Target() int {
	if g.ClanHelp || g.ObjectiveNPC > 0 {
		return g.ObjectiveNPC
	}
	if g.AcquisitionNPC > 0 {
		return g.AcquisitionNPC
	}
	return g.LeaderPlanNPC
}

// Pull returns one target for the entire party. The adapter supplies the
// shared spot's candidates with party matchup and path eligibility.
func (p Party) Pull(g PartyGoal, pos map[int64]PartyPosition, at int64, mobs []Mob) (RankedTarget, bool) {
	if len(p) < 2 || len(p) > 9 || g.Spot == "" {
		return RankedTarget{}, false
	}
	a := p.Assemble(pos, at)
	if a.Until > 0 || len(a.Absent) > 0 {
		return RankedTarget{}, false
	}
	for _, b := range p {
		if pos[b.ID].Meeting {
			return RankedTarget{}, false
		}
	}
	leader := p.Leader().Hunter
	leader.CurrentSpot = g.Spot
	local := make([]Mob, 0, len(mobs))
	for _, m := range mobs {
		if m.SpotID == g.Spot {
			local = append(local, m)
		}
	}
	return leader.BestTarget(local, HuntOptions{FreeOnly: true, PlannedTemplate: g.Target()})
}

func (h PartyHistory) record(id int64, p Party, at int64) PartyHistory {
	next := maps.Clone(h)
	if next == nil {
		next = PartyHistory{}
	}
	for _, b := range p {
		if b.ID != id {
			next[b.ID] = PartyBond{next[b.ID].Runs + 1, at}
		}
	}
	if len(next) <= 16 {
		return next
	}
	ids := slices.Collect(maps.Keys(next))
	slices.SortFunc(ids, func(i, j int64) int {
		a, b := next[i], next[j]
		return cmp.Or(cmp.Compare(b.Runs, a.Runs), cmp.Compare(b.LastGroupedAt, a.LastGroupedAt), cmp.Compare(i, j))
	})
	slices.SortFunc(ids[8:], func(i, j int64) int {
		a, b := next[i], next[j]
		return cmp.Or(cmp.Compare(b.LastGroupedAt, a.LastGroupedAt), cmp.Compare(b.Runs, a.Runs), cmp.Compare(i, j))
	})
	for _, peer := range ids[16:] {
		delete(next, peer)
	}
	return next
}

type HuntRound struct {
	Sequence, At, ElapsedMS, CombatMS int64
	Losses                            bool
	Kills                             []KillReward
}
type HuntProgress struct {
	Sequence, At int64
	Roster       string
	Pending      map[string]int64
}
type HuntCredit struct{ Source, Target, DurationMS int64 }
type HuntResult struct {
	Progress HuntProgress
	Rewards  map[int64]KillReward
	History  map[int64]PartyHistory
	Credits  []HuntCredit
}

// Resolve produces a patch for a confirmed ordinary round. Commit it with
// the progress cursor, rewards and social events in one adapter transaction.
// Only owners with loaded social memory can credit shared hunts.
func (p Party) Resolve(prev HuntProgress, pos map[int64]PartyPosition, r HuntRound) (HuntResult, bool) {
	if len(p) < 2 || len(p) > 9 || r.Sequence <= prev.Sequence || r.At < prev.At || r.At < 0 {
		return HuntResult{}, false
	}
	a := p.Assemble(pos, r.At)
	if a.Until > 0 || len(a.Absent) > 0 {
		return HuntResult{}, false
	}
	ids := map[int64]int64{}
	for _, b := range p {
		if b.ID <= 0 || pos[b.ID].Meeting {
			return HuntResult{}, false
		}
		ids[b.ID] = pos[b.ID].LastHot
	}
	if len(ids) != len(p) {
		return HuntResult{}, false
	}
	progress := HuntProgress{Sequence: r.Sequence, At: r.At, Roster: fmt.Sprint(ids), Pending: map[string]int64{}}
	if prev.Roster == progress.Roster && r.At-prev.At <= 2700000 {
		maps.Copy(progress.Pending, prev.Pending)
	}
	out := HuntResult{Progress: progress, Rewards: p.Rewards(r.Kills), History: map[int64]PartyHistory{}}
	ms := max(0, min(r.ElapsedMS, r.CombatMS, 135000))
	if r.Losses {
		ms = 0
	}
	for _, b := range p {
		out.History[b.ID] = b.History.record(b.ID, p, r.At)
		for _, peer := range p {
			if peer.ID == b.ID {
				continue
			}
			key := fmt.Sprintf("%d:%d", b.ID, peer.ID)
			duration := min(3600000, progress.Pending[key]+ms)
			progress.Pending[key] = duration
			last, known := b.LastHunt[peer.ID]
			if !r.Losses && len(r.Kills) > 0 && len(out.Credits) < 64 && b.SocialReady && (!known || r.At-last >= 1800000) {
				out.Credits = append(out.Credits, HuntCredit{b.ID, peer.ID, duration})
				delete(progress.Pending, key)
			}
		}
	}
	return out, true
}

// NextParty projects a committed round onto the same assessment snapshot.
// Reload fresh assessments for the next clock tick to include time decay.
func (r HuntResult) NextParty(before Party) Party {
	next := slices.Clone(before)
	for i, b := range next {
		next[i].History = maps.Clone(r.History[b.ID])
		next[i].Memory = maps.Clone(b.Memory)
		next[i].LastHunt = maps.Clone(b.LastHunt)
		for _, credit := range r.Credits {
			if credit.Source != b.ID {
				continue
			}
			if next[i].Memory == nil {
				next[i].Memory = map[int64]Feelings{}
			}
			if next[i].LastHunt == nil {
				next[i].LastHunt = map[int64]int64{}
			}
			next[i].LastHunt[credit.Target] = r.Progress.At
			old := relationRow{Feelings: b.Memory[credit.Target], At: r.Progress.At}
			next[i].Memory[credit.Target] = updateRelation(old, Interaction{Type: "hunted_together", At: r.Progress.At}).Feelings
		}
	}
	return next
}
