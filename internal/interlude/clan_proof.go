// Adapted from CT0 ed70be1 Q00501_ProofOfClanAlliance. See NOTICE.
package interlude

import (
	"fmt"
	"time"
)

// All fields are integers to share the existing CT0 quest-variable store.
type trialVars struct {
	Leader, Hit                        int32
	Kurt, Lutz, Fritz                  int32
	Phase, First, Herbs, Chests, Bingo int32
	One, Two, Three                    int32
	Poison, Boxes, Due, Run            int64
}

func (v trialVars) offered(id int32) bool {
	return id != 0 && (v.One == id || v.Two == id || v.Three == id)
}

type clanTrial struct {
	notify                                       map[int32]bool
	closingRun                                   int64
	strike, shareClan, closeClan, wyrms, sisters bool
	self, leader, rank                           int32
	online, recipe, blood, busy, spawn, bingo    bool
	now                                          time.Time
	vars, member                                 trialVars
}

func clanProof(q int32) bool     { return q == 501 || q == 503 }
func (p *clanTrial) chief() bool { return p.leader != 0 && p.leader == p.self }
func allianceHerb(id int32) int32 {
	switch id {
	case 20644:
		return 3832
	case 20685:
		return 3833
	case 20576:
		return 3834
	}
	return 0
}
func (v *trialVars) withdraw(id int32) {
	var slots [3]int32
	i := 0
	for _, other := range [...]int32{v.One, v.Two, v.Three} {
		if other != 0 && other != id {
			slots[i] = other
			i++
		}
	}
	v.One, v.Two, v.Three = slots[0], slots[1], slots[2]
}

func (p *clanTrial) pledged() bool {
	return !p.chief() && p.leader != 0 && p.member.Leader == p.leader && p.member.Run != 0 && p.member.Run == p.vars.Run && p.vars.offered(p.self)
}

func (x *dwarfStep) allianceProof() {
	p := x.proof
	v := &p.vars
	if x.action == "abort" {
		x.stage = 0
		if p.chief() {
			*v = trialVars{}
		} else {
			// A symbol already handed to the leader must not open another slot.
			if v.Phase == 2 && p.pledged() && (p.member.Due > 0 || x.has(3837)) {
				v.withdraw(p.self)
			}
			p.member = trialVars{}
		}
		return
	}
	if p.leader == 0 || p.rank != 3 {
		if x.n == 30756 {
			switch {
			case !p.chief():
				x.page = "30756-05.htm"
			case p.rank < 3:
				x.page = "30756-01.htm"
			default:
				x.page = "30756-02.htm"
			}
		}
		return
	}
	if x.action == "symbol" || x.action == "sacrifice" {
		if !p.online || !p.pledged() || x.stage != 1 || v.Phase != 2 || p.member.Due == 0 {
			return
		}
		if x.action == "sacrifice" {
			if p.now.UnixMilli() >= p.member.Due-3000 && p.member.Hit == 0 {
				p.member.Hit = 1
				p.strike = true
			}
		} else if p.now.UnixMilli() >= p.member.Due && p.member.Hit == 1 {
			p.member.Due = 0
			if !x.has(3837) {
				x.swap(3837)
			}
		}
		return
	}
	if x.action == "kill" {
		if !p.online || p.now.UnixMilli() >= v.Poison || !p.chief() && (!p.pledged() || p.member.Due != 0) {
			return
		}
		if herb := allianceHerb(x.n); herb != 0 && v.Phase == 3 {
			bit := int32(1) << (herb - 3832)
			if v.Herbs&bit == 0 && !x.has(3832) && !x.has(3833) && !x.has(3834) && x.roll(10) == 1 {
				if v.Herbs == 0 {
					v.First = herb
				}
				v.Herbs |= bit
				x.swap(herb)
			}
		}
		if x.n >= 27173 && x.n <= 27177 && v.Phase == 4 && v.Chests < 16 && p.now.UnixMilli() < v.Boxes {
			if v.Bingo < 4 && (v.Chests-v.Bingo == 12 || x.roll(4) == 0) {
				v.Bingo++
				p.bingo = true
			}
			v.Chests++
		}
		return
	}
	if x.action != "talk" && x.action != "cure" {
		x.page = x.action
	}
	switch x.n {
	case 30756:
		switch {
		case !p.chief():
			x.page = "30756-05.htm"
		case x.stage == 0 && x.has(3874):
			x.page = "30756-03.htm"
		case x.stage == 0 && x.action == "30756-07.htm":
			x.stage = 1
			*v = trialVars{Phase: 1, Run: p.now.UnixNano()}
		case x.stage == 0:
			if x.action == "talk" {
				x.page = "30756-04.htm"
			}
		case x.stage == 4 && v.Phase == 6 && x.has(3873) && !x.has(3874) && x.action == "talk":
			x.stage = 0
			x.repeatAward = true
			x.sp = 120000
			x.swap(3874)
			x.page = "30756-09.htm"
			*v = trialVars{Poison: v.Poison}
		default:
			x.page = "30756-10.htm"
		}
	case 30757:
		switch {
		case !p.online || v.Phase != 2:
			x.page = "30757-06.htm"
		case p.chief():
			x.page = "30757-01a.htm"
		case v.offered(p.self):
			x.page = "30757-01b.htm"
		case v.Three != 0:
			x.page = "30757-06.htm"
		case x.level < 40:
			x.page = "30757-02.htm"
		case x.action == "30757-03.htm" && !x.has(3837):
			for _, slot := range []*int32{&v.One, &v.Two, &v.Three} {
				if *slot == 0 {
					*slot = p.self
					break
				}
			}
			x.stage = 1
			p.member = trialVars{Leader: p.leader, Run: v.Run}
			if x.roll(10) > 5 {
				x.swap(3837)
				x.page = "30757-04.htm"
			} else {
				p.member.Due = p.now.Add(4 * time.Second).UnixMilli()
			}
		case x.action == "talk":
			x.page = "30757-01.htm"
		}
	case 30759:
		if !p.chief() {
			x.page = "30759-12.htm"
			return
		}
		switch {
		case x.stage == 1 && !x.has(3837):
			if x.action == "30759-03.htm" {
				x.stage = 2
				v.Phase = 2
			} else if x.action == "talk" {
				x.page = "30759-01.htm"
			}
		case x.stage == 2:
			if x.count(3837) < 3 || v.Three == 0 {
				x.page = "30759-05.htm"
			} else if x.action == "30759-07.htm" {
				x.swap(-3837, -3837, -3837, 3872)
				x.stage = 3
				v.Phase = 3
				v.Poison = p.now.Add(4200 * time.Second).UnixMilli()
			} else if x.action == "talk" {
				x.page = "30759-06.htm"
			}
		case x.stage == 3 && p.now.UnixMilli() >= v.Poison:
			x.stage = 1
			*v = trialVars{Phase: 1, Run: p.now.UnixNano()}
			x.clear(3872)
			x.page = "30759-09.htm"
		case x.stage == 3 && v.Phase == 5 && (x.has(3832) || x.has(3833) || x.has(3834) || x.has(3835)):
			// Java uses hasAtLeastOneQuestItem here, even though the dialogue lists four.
			x.clear(3872, 3832, 3833, 3834, 3835)
			x.swap(3873, 3889)
			x.stage = 4
			v.Phase = 6
			x.page = "30759-08.htm"
		case x.stage == 3:
			x.page = "30759-10.htm"
		case x.stage == 4:
			x.page = "30759-11.htm"
		}
	case 30758:
		if !p.online || p.now.UnixMilli() >= v.Poison || !p.chief() && (!p.pledged() || p.member.Due != 0) {
			x.page = ""
			return
		}
		ready := v.Phase == 3 && p.recipe && !p.blood && v.Herbs == 7 && x.has(v.First)
		switch {
		case v.Phase == 4 && v.Bingo == 4 && x.action == "talk":
			x.swap(3835)
			v.Phase = 5
			x.page = "30758-08.htm"
		case v.Phase == 5:
			x.page = "30758-09.htm"
		case x.action == "30758-03.htm" && (ready || v.Phase == 4):
			if p.busy || p.now.UnixMilli() < v.Boxes || x.count(57) < 10000 {
				x.page = "30758-03a.htm"
				return
			}
			x.delta[57] = -10000
			v.Phase = 4
			v.Chests, v.Bingo = 0, 0
			v.Boxes = p.now.Add(5 * time.Minute).UnixMilli()
			p.spawn = true
		case v.Phase == 4 && x.action == "30758-07.htm":
			if x.count(57) < 10000 {
				x.page = "30758-06.htm"
			} else if !p.busy && p.now.UnixMilli() >= v.Boxes {
				x.delta[57] = -10000
			}
		case v.Phase == 4:
			x.page = "30758-05.htm"
		case ready && x.action == "talk":
			x.page = "30758-01.htm"
		}
	}
}
func proofPage(n, page int32) string {
	if page == 0 {
		return ""
	}
	return fmt.Sprintf("%d-%02d.htm", n, page)
}

// CT0 maps 20282 and 20285 in Java but places neither in the shipped XML.
var proofMobs = map[int32][]int32{503: {20243, 20137, 20654, 20656, 20668, 27181}, 501: {20644, 20685, 20576}}
var proofSummons = map[int32][]int32{503: {27178, 27179, 27180, 30758, 30759, 30765}, 501: {27173, 27174, 27175, 27176, 27177}}
var proofItems = map[int32][]int32{503: {3838, 3839, 3840, 3841, 3842, 3843, 3844, 3845, 3846, 3847, 3866, 3867, 3868, 3869, 3870, 3871}, 501: {3832, 3833, 3834, 3835, 3836, 3837, 3872, 3873, 3874, 3889}}
var athreaPoints = []point{
	{102273, 103433, -3512}, {102190, 103379, -3524}, {102107, 103325, -3533}, {102024, 103271, -3500},
	{102327, 103350, -3511}, {102244, 103296, -3518}, {102161, 103242, -3529}, {102078, 103188, -3500},
	{102381, 103267, -3538}, {102298, 103213, -3532}, {102215, 103159, -3520}, {102132, 103105, -3513},
	{102435, 103184, -3515}, {102352, 103130, -3522}, {102269, 103076, -3533}, {102186, 103022, -3541},
}
