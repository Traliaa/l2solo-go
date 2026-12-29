// Package quest404 models Q00404_PathOfTheHumanWizard.java from the supplied
// Living Worlds CT0 0.1.27 pack. See ../NOTICE.
package quest404

import "math"

const (
	FirstItem = 1280
	pebble    = 1287
	Proof     = 1292
)

// State is a value snapshot. Items contains only counts for IDs FirstItem
// through Proof, indexed by item ID minus FirstItem.
type State struct {
	Stage int32
	Items [Proof - FirstItem + 1]int32
}

type Kind uint8

const (
	Confirm Kind = iota + 1
	Talk
	Kill
	Abandon
)

// Event is server-side. Confirm means the validated final choice at that NPC.
// Roll is a server draw in [0,10) for a qualifying kill.
type Event struct {
	Kind         Kind
	NPC          int32
	Class, Level int32
	Roll         int
}

// Reward is the base payout before server rate adjustments.
type Reward struct {
	XP int64
	SP int32
}

type transition struct {
	kind      Kind
	npc       int32
	threshold int
	give      int32
	take      []int32
}

// Index is the current Java condition. The second pebble and exit are special.
var steps = [...]transition{
	0:  {Confirm, 30391, 0, 0, nil},
	1:  {Talk, 30411, 0, 1280, nil},
	2:  {Kill, 20359, 8, 1281, nil},
	3:  {Talk, 30411, 0, 1282, []int32{1280, 1281}},
	4:  {Talk, 30412, 0, 1283, nil},
	5:  {Confirm, 30410, 0, 1284, []int32{1283}},
	6:  {Talk, 30412, 0, 1285, []int32{1284}},
	7:  {Talk, 30413, 0, 1286, nil},
	8:  {Kill, 27030, 8, pebble, nil},
	9:  {Talk, 30413, 0, 1288, []int32{1286, pebble, pebble}},
	10: {Talk, 30409, 0, 1289, nil},
	11: {Kill, 20021, 2, 1290, nil},
	12: {Talk, 30409, 0, 1291, []int32{1289, 1290}},
	13: {Talk, 30391, 0, Proof, []int32{1282, 1285, 1288, 1291}},
}

// Hunt matches the current objective before drawing a random number.
func Hunt(stage, npc int32) bool {
	return stage >= 0 && stage < int32(len(steps)) && steps[stage].kind == Kill && steps[stage].npc == npc
}

// Advance returns the original snapshot and zero reward on refusal or miss.
// The caller must atomically compare the complete input snapshot (including
// counts at stage 8), save the result and pay out before reporting success.
func (s State) Advance(e Event) (State, Reward) {
	if s.Stage < 0 || s.Stage >= int32(len(steps)) || s.Items[Proof-FirstItem] != 0 {
		return s, Reward{}
	}
	if e.Kind == Abandon && s.Stage > 0 {
		return State{}, Reward{}
	}
	step := steps[s.Stage]
	if e.Kind != step.kind || e.NPC != step.npc {
		return s, Reward{}
	}
	if s.Stage == 0 && (e.Class != 10 || e.Level < 19) {
		return s, Reward{}
	}
	if e.Kind == Kill && (e.Roll < 0 || e.Roll >= step.threshold) {
		return s, Reward{}
	}
	for _, count := range s.Items {
		if count < 0 {
			return s, Reward{}
		}
	}
	next := s
	for _, id := range step.take {
		count := &next.Items[id-FirstItem]
		if *count == 0 {
			return s, Reward{}
		}
		*count--
	}
	if step.give == Proof {
		// Repeatable exit removes all registered items (1280..1291).
		next = State{}
		next.Items[Proof-FirstItem] = 1
		return next, Reward{XP: 3200, SP: 2020}
	}
	if step.give != 0 {
		count := &next.Items[step.give-FirstItem]
		if *count == math.MaxInt32 || step.give == pebble && *count >= 2 {
			return s, Reward{}
		}
		*count++
		if step.give == pebble && *count == 1 {
			return next, Reward{}
		}
	}
	if s.Stage == 9 {
		next.Items[pebble-FirstItem] = 0
	}
	next.Stage++
	return next, Reward{}
}

// Objective exposes the same step used to validate the next player event.
func Objective(stage int32) (Kind, int32) {
	if stage < 0 || int(stage) >= len(steps) {
		return 0, 0
	}
	v := steps[stage]
	return v.kind, v.npc
}
