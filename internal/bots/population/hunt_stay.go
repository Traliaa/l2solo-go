// Adapted from BotDecisionService.groundLook and readyLook. Survey refers to
// a complete solo scan of the selected ground, not a partial visibility batch.
package population

type Survey struct {
	Selected, Pending bool
	// NoFight and NoFightReady are the two admitsNone verdicts, first as
	// equipped now and then with the pet and resources restored.
	NoFight, NoFightReady     bool
	PetHealWaiting, CanSummon bool
	SummonCosts               []float64
}

// Stay belongs to one bot. Reset on arrival at a different ground.
type Stay struct {
	SpotID          string
	EmptyScans      int
	Checked, Raised bool
	LastAttempt     string
}

func (h Hunter) prepare(s Survey, v Recovery) string {
	if v.Pet != nil {
		if v.petLow(0.95) {
			return "rest"
		}
		if s.PetHealWaiting {
			return "wait"
		}
		return ""
	}
	if len(s.SummonCosts) == 0 {
		return ""
	}
	if s.CanSummon {
		return "summon"
	}
	for _, cost := range s.SummonCosts {
		if cost <= v.MP {
			return "wait"
		}
	}
	if h.manaRole() || h.SelfHealWithMP {
		return "rest"
	}
	return "wait"
}

func (h Hunter) emptyScan(st *Stay, s Survey, v Recovery) Intent {
	if st.SpotID != h.CurrentSpot {
		*st = Stay{SpotID: h.CurrentSpot}
	}
	search := Intent{Action: "search", SpotID: h.CurrentSpot}
	st.EmptyScans++
	if st.EmptyScans < 3 || st.Checked || st.Raised {
		return search
	}
	st.Checked = true
	if !s.NoFight {
		st.LastAttempt = ""
		return search
	}
	if !s.NoFightReady {
		attempt := h.prepare(s, v)
		if attempt != "" && (attempt == "rest" || attempt != st.LastAttempt) {
			st.EmptyScans = 0
			st.Checked = false
			st.LastAttempt = attempt
			switch attempt {
			case "rest":
				st.LastAttempt = ""
				return Intent{Action: "rest", Seated: h.RestSeated(v)}
			case "summon":
				return Intent{Action: "summon"}
			default:
				return search
			}
		}
	}
	st.LastAttempt = ""
	st.Raised = true
	search.Replan = true
	return search
}
