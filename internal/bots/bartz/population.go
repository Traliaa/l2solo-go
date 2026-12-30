package bartz

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
)

const RosterSize = 1000

// Profile describes a roster slot, independent of login order. Base is the HF5
// starting class ID, not an instruction to create an Interlude character.
type Profile struct {
	Index, Base, Kind     int
	Name, Job, Duty, Role string
	Female, Bow           bool
}

var rosterName = regexp.MustCompile(`^[A-Za-z]{3,16}$`)

// HF5 ClassId values at level 2, grouped by the starting class.
var baseClasses = map[string]int{
	"gladiator": 0, "warlord": 0, "paladin": 0, "darkAvenger": 0, "treasureHunter": 0, "hawkeye": 0,
	"sorceror": 10, "necromancer": 10, "warlock": 10, "bishop": 10, "prophet": 10,
	"templeKnight": 18, "swordSinger": 18, "plainsWalker": 18, "silverRanger": 18,
	"spellsinger": 25, "elementalSummoner": 25, "elder": 25,
	"shillienKnight": 31, "bladedancer": 31, "abyssWalker": 31, "phantomRanger": 31,
	"spellhowler": 38, "phantomSummoner": 38, "shillenElder": 38,
	"destroyer": 44, "tyrant": 44, "overlord": 49, "warcryer": 49,
	"bountyHunter": 53, "warsmith": 53,
	"berserker": 123, "maleSoulbreaker": 123,
	"femaleSoulbreaker": 124, "arbalester": 124, "inspector": 124,
}

// Population.teams, in leader / party seat order for the legacy fixed preset.
var fixedTeams = [8][9]string{
	{"Darian", "Elmina", "Runael", "Aldren", "Zerion", "Melira", "Kedrin", "Tormir", "Branor"},
	{"Mirodan", "Serenna", "Nerissa", "Velisse", "Draeven", "Liora", "Veyra", "Lunessa", "Selvia"},
	{"Rivella", "Anette", "Varkun", "Aelith", "Draxen", "Sylvia", "Venaro", "Harlen", "Sylar"},
	{"Zaroth", "Celine", "Gorran", "Nariel", "Kairon", "Evelis", "Grothar", "Dornak", "Taisia"},
	{"Leoran", "Mirael", "Akhor", "Lilwen", "Zethar", "Alessa", "Varion", "Keldor", "Elvira"},
	{"Draymor", "Rosella", "Tarkun", "Silene", "Zarkan", "Aivana", "Ashen", "Nyris", "Vaelis"},
	{"Morvain", "Helene", "Darok", "Aluria", "Varex", "Illyra", "Ragnor", "Kairus", "Malver"},
	{"Valtar", "Estelle", "Thorgal", "Elenna", "Draxis", "Liriel", "Fiora", "Theodor", "Lythia"},
}

func partyRole(job string) string {
	switch job {
	case "paladin", "darkAvenger", "templeKnight", "shillienKnight":
		return "TANK"
	case "bishop":
		return "HEAL"
	case "warcryer", "overlord", "prophet":
		return "BUFF"
	case "shillenElder", "elder":
		return "RECHARGE"
	case "bladedancer":
		return "BD"
	case "swordSinger":
		return "SWS"
	default:
		return "DAMAGE"
	}
}

// LoadPopulation validates the complete Bartz roster.txt before applying the
// launcher limit. Rhythm.init ranks all slots so a limit change preserves plans.
func LoadPopulation(r io.Reader, seed int64, limit int, fixed bool) ([]Profile, error) {
	all := make([]Profile, 0, RosterSize)
	seen := make(map[string]int, RosterSize)
	var artisans, ranks []int
	scan := bufio.NewScanner(r)
	for scan.Scan() {
		i := len(all)
		fields := strings.Fields(scan.Text())
		if i >= RosterSize || len(fields) != 3 || !rosterName.MatchString(fields[0]) {
			return nil, fmt.Errorf("invalid Bartz roster row %d", i+1)
		}
		name, job, duty := fields[0], fields[1], fields[2]
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			return nil, fmt.Errorf("duplicate Bartz name on row %d", i+1)
		}
		seen[key] = i
		base, ok := baseClasses[job]
		if !ok {
			return nil, fmt.Errorf("invalid HF5 profession on row %d", i+1)
		}
		if !fixed {
			duty = "WANDER"
		}
		all = append(all, Profile{
			Index: i, Name: name, Job: job, Duty: duty, Role: partyRole(job), Base: base,
			Female: base == 124 || base != 123 && i%2 == 1,
			Bow:    job == "hawkeye" || job == "silverRanger" || job == "phantomRanger",
		})
		if base == 53 {
			artisans = append(artisans, i)
		} else {
			ranks = append(ranks, i)
		}
	}
	if err := scan.Err(); err != nil {
		return nil, err
	}
	if len(all) != RosterSize || len(artisans) < 50 {
		return nil, fmt.Errorf("expected %d Bartz profiles including at least 50 dwarves", RosterSize)
	}
	for n, team := range fixedTeams {
		duty := fmt.Sprintf("CP%d", n+1)
		for _, name := range team {
			i, ok := seen[strings.ToLower(name)]
			if !ok || all[i].Name != name || fixed && all[i].Duty != duty {
				return nil, fmt.Errorf("invalid Bartz roster for %s member %s", duty, name)
			}
		}
	}
	rng := newRosterRandom(seed)
	rng.shuffle(artisans)
	ranks = append(ranks, artisans[50:]...)
	rng.shuffle(ranks)
	ranks = append(ranks, artisans[:50]...)
	for rank, index := range ranks {
		all[index].Kind = Kind(rank)
	}
	n := min(RosterSize, max(0, limit))
	return all[:n:n], nil
}

// ArrivalOrder shuffles only login slots. For a fresh login queue use a
// separate startup seed, independent of the persistent world seed.
func ArrivalOrder(count int, fixed bool, seed int64) []int {
	order := make([]int, min(RosterSize, max(0, count)))
	for i := range order {
		order[i] = i
	}
	if !fixed {
		newRosterRandom(seed).shuffle(order)
	}
	return order
}

// java.util.Random and Collections.shuffle, distinct from DayPlan's SplittableRandom.
type rosterRandom uint64

const (
	rosterMultiplier = 0x5deece66d
	rosterMask       = (1 << 48) - 1
)

func newRosterRandom(seed int64) *rosterRandom {
	r := rosterRandom((uint64(seed) ^ rosterMultiplier) & rosterMask)
	return &r
}

func (r *rosterRandom) nextInt(bound int) int {
	for {
		*r = (*r*rosterMultiplier + 11) & rosterMask
		bits := int(*r >> 17)
		if bound&(bound-1) == 0 {
			return int(int64(bound) * int64(bits) >> 31)
		}
		v := bits % bound
		if int32(bits-v+(bound-1)) >= 0 {
			return v
		}
	}
}

func (r *rosterRandom) shuffle(order []int) {
	for i := len(order); i > 1; i-- {
		j := r.nextInt(i)
		order[i-1], order[j] = order[j], order[i-1]
	}
}
