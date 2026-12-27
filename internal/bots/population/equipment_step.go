package population

import "time"

// ExecutionView opts a solo actor into equipment execution. Version identifies
// a coherent inventory, wallet, equipment and station snapshot. Refresh it
// after every accepted or rejected command, including physical arrival.
type ExecutionView struct {
	Negotiation *Negotiation // current session, read-only snapshot

	Version  uint64
	Items    []Wearable
	Stacks   []CraftStack
	Stations map[int]CraftStation // by product ID
}

type executionState struct {
	version          uint64
	awaitingSnapshot bool
	lastCheck        time.Time
}

func (s SupplyView) upgrades(h Hunter) []EquipChange {
	if s.Execution == nil {
		return nil
	}
	return h.Upgrades(s.Execution.Items, s.Economy != nil && s.Economy.Gear.Caster)
}

func (s SupplyView) protectEquipment(h Hunter, p *EconomyPlan) {
	if s.Execution == nil || len(p.Sell)+len(p.List) == 0 {
		return
	}
	keep := map[int64]bool{}
	for _, c := range s.upgrades(h) {
		keep[c.Instance] = true
	}
	for _, w := range s.Execution.Items {
		if w.Worn || w.Reserved {
			keep[w.Instance] = true
		}
	}
	filter := func(lines []SaleLine) []SaleLine {
		filtered := lines[:0]
		for _, line := range lines {
			if !keep[line.Instance] {
				filtered = append(filtered, line)
			}
		}
		return filtered
	}
	p.Sell = filter(p.Sell)
	p.List = filter(p.List)
}

func (v *Visit) sendGear(s SupplyView, c Command) Command {
	v.phase = "equipment"
	v.execution.version = s.Execution.Version
	v.execution.awaitingSnapshot = true
	c.Version = v.execution.version
	c.Token = v.issue(c.Action).Token
	return c
}

// plannedMaterialAcquired and scoreSpot. Keep all ordinary viability and
// recovery filters, including the occupied-target check in BestTarget.
func (s SupplyView) gearHunt(h Hunter, a Acquisition) Intent {
	view := s.Hunt
	next := a.Next
	if a.Status != "active" || a.RequiresParty || next.Drop.Spot == "" || next.Drop.NPC <= 0 ||
		next.Total > 0 && s.Supplies.Bag[next.Item] >= next.Total {
		return h.DecideHunt(view)
	}
	view.Options.Economic = true
	if h.CurrentSpot == next.Drop.Spot {
		view.Options.PlannedTemplate = next.Drop.NPC
	}
	return h.huntFor(view, next.Drop.Spot)
}
