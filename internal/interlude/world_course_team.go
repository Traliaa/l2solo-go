package interlude

import "slices"

func fieldRole(s *play) int {
	switch s.selected.ClassID {
	case 90, 91, 99, 106, 4, 5, 6, 19, 20, 32, 33, 18, 31, 44, 53, 0:
		return 0
	case 97, 98, 15, 16, 17, 29, 42:
		return 2
	case 10:
		if s.user == "world1_trio_3" {
			return 2
		}
	case 11:
		return 1
	}
	for _, v := range s.learned {
		switch v.ID {
		case 1011, 1015, 1218:
			return 2
		}
	}
	return 1
}

// Keep admitted parties intact (including their player invitations).
// Fill vacancies from the same spawn, preferring missing roles.
func (t *worldTrio) formTeams(home point, sessions []*play, previous []*huntingParty) {
	free := make(map[*play]bool, len(sessions))
	for _, s := range sessions {
		free[s] = true
	}
	start := len(t.parties)
	for _, p := range previous {
		if p.origin != home {
			continue
		}
		previousSize := len(p.members)
		kept := p.members[:0]
		for _, s := range p.members {
			if free[s] {
				kept = append(kept, s)
				delete(free, s)
			}
		}
		clear(p.members[len(kept):])
		p.members = kept
		if len(kept) != previousSize {
			p.resetMarch()
		}
		if len(kept) == 0 {
			continue
		}
		if p.trip != nil && !slices.Contains(kept, p.trip.actor) {
			p.trip = nil
		}
		t.parties = append(t.parties, p)
	}
	fit := t.bartzPartyFit(sessions)
	clans := t.bartzClanTeam(sessions)
	remember := len(t.memory) > 0 && bartzMemoryEnabled()
	var pools [3][]*play
	for _, s := range sessions {
		if free[s] {
			r := fieldRole(s)
			pools[r] = append(pools[r], s)
		}
	}
	left := len(free)
	for i := start; left > 0; i++ {
		if i == len(t.parties) {
			t.parties = append(t.parties, &huntingParty{origin: home, home: home, campus: &t.campus})
		}
		p := t.parties[i]
		var present [3]bool
		for _, s := range p.members {
			present[fieldRole(s)] = true
		}
		for len(p.members) < 3 && left > 0 {
			pick, at := -1, 0
			for role, q := range pools {
				if len(q) == 0 {
					continue
				}
				idx := 0
				if fit != nil {
					idx = fit.candidate(p.members, q)
					if idx < 0 {
						continue
					}
				}
				if !present[role] {
					pick, at = role, idx
					break
				}
				if pick < 0 || len(q) > len(pools[pick]) {
					pick, at = role, idx
				}
			}
			if pick < 0 {
				// Start a separate team for the remaining level bands.
				break
			}
			if remember && len(p.members) > 0 && len(pools[pick]) > 1 {
				t.memory.prefer(p.members[0], pools[pick], at, fit)
				if len(p.members) == 2 && len(t.meetups) != 0 && t.meetupsEnabled() {
					t.preferMeetup(p, pools[pick], at, fit, clans)
				}
			}
			if clans != nil && len(p.members) > 0 && len(pools[pick]) > 1 {
				clans.prefer(p.members, pools[pick], at, fit)
			}
			p.resetMarch()
			p.members = append(p.members, pools[pick][at])
			if at == 0 {
				pools[pick] = pools[pick][1:]
			} else {
				pools[pick] = slices.Delete(pools[pick], at, at+1)
			}
			present[pick] = true
			left--
		}
	}
}
