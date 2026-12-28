package siegepreview

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
)

// ClassProgression.lineage, including the third professions in ID order.
var parents = [...]int{
	-1, 0, 1, 1, 0, 4, 4, 0, 7, 7,
	-1, 10, 11, 11, 11, 10, 15, 15, -1, 18,
	19, 19, 18, 22, 22, -1, 25, 26, 26, 25,
	29, -1, 31, 32, 32, 31, 35, 35, -1, 38,
	39, 39, 38, 42, -1, 44, 45, 44, 47, -1,
	49, 50, 50, -1, 53, 54, 53, 56,
	88: 2, 3, 5, 6, 9, 8, 12, 13, 14, 16, 17, 20, 21, 23, 24, 27, 28, 30, 33, 34, 36, 37, 40, 41, 43, 46, 48, 51, 52, 55, 57,
}

func lineage(id int) []int {
	if id < 0 || id >= len(parents) || id >= 58 && id < 88 {
		return nil
	}
	var chain []int
	for k := id; k >= 0; k = parents[k] {
		chain = append(chain, k)
	}
	slices.Reverse(chain)
	return chain
}

type rank struct{ Level, PLevel int }
type course struct {
	SelfID int
	Levels []rank
}
type Academy struct {
	petRoutes
	companionCatalog
	classes    map[int]classTemplate
	shields    map[int]equipmentStats
	passives   map[int]passive
	passiveIDs []int
	tree       map[int][]course
	defined    map[[2]int]bool
	book       Book
	weapons    map[int]Weapon
}

// TrainingTerrain keeps the immutable datapack outside each JSONB world.
type TrainingTerrain struct {
	Terrain
	*Academy
}

func ReadAcademy(data fs.FS) (*Academy, error) {
	a := &Academy{tree: map[int][]course{}, defined: map[[2]int]bool{}, weapons: map[int]Weapon{}}
	read := func(path string, dst any) error {
		b, err := fs.ReadFile(data, path)
		if err != nil {
			return err
		}
		return json.Unmarshal(b, dst)
	}
	var trees []struct {
		ClassID int
		Skills  []course
	}
	if err := read("Skills/Tree/tree.json", &trees); err != nil {
		return nil, err
	}
	for _, tree := range trees {
		if _, ok := a.tree[tree.ClassID]; !ok {
			a.tree[tree.ClassID] = tree.Skills
		}
	}
	for _, path := range []string{"Skills/Active/active.json", "Skills/Passive/passive.json", "Skills/Switch/switch.json"} {
		var rows []course
		if err := read(path, &rows); err != nil {
			return nil, err
		}
		for _, row := range rows {
			for _, r := range row.Levels {
				a.defined[[2]int{row.SelfID, r.Level}] = true
			}
		}
	}
	file, err := data.Open("Skills/Active/active.json")
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	a.book, err = ReadSkills(file)
	if err != nil {
		return nil, err
	}
	var items []struct {
		SelfID   int
		Template struct{ Kind string }
		Etc      Weapon
		Stats    equipmentStats
	}
	if err = read("Items/Weapons/weapons.json", &items); err != nil {
		return nil, err
	}
	for _, item := range items {
		w := item.Etc
		w.Kind = item.Template.Kind
		if w.Slot == 14 && w.Kind == "Weapon.Blunt" {
			w.Kind = "Weapon.BigBlunt"
		}
		w.Stats = item.Stats
		a.weapons[item.SelfID] = w
	}
	if err := a.loadStats(read); err != nil {
		return nil, err
	}
	if err := a.loadCompanions(read); err != nil {
		return nil, err
	}
	if err := a.loadMaterials(read); err != nil {
		return nil, err
	}
	if err := a.loadPetRoutes(read); err != nil {
		return nil, err
	}
	return a, nil
}

type Training struct {
	Armor                Armor
	ClassID, WeaponID    int
	Known                map[int]int
	LastClass, LastLevel int
	CompanionRules       bool
}

func (a *Academy) train(u *Fighter, level int) error {
	t := u.Training
	if t == nil {
		return nil
	}
	id := t.ClassID
	if id < 0 || id >= len(parents) || id >= 58 && id < 88 || level < 1 {
		return fmt.Errorf("invalid class %d or level %d", id, level)
	}
	weapon, ok := a.weapons[t.WeaponID]
	if !ok && t.WeaponID != 0 {
		return fmt.Errorf("unknown weapon %d", t.WeaponID)
	}
	u.Weapon = weapon
	if t.LastClass == id && t.LastLevel == level && t.Known != nil && t.CompanionRules {
		return nil
	}
	u.BaseClass = id
	if id >= 88 {
		u.BaseClass = parents[id]
	}
	if t.Known == nil {
		t.Known = map[int]int{}
	}
	var order []int
	ranks := map[int]map[int]int{}
	for _, class := range lineage(id) {
		for _, entry := range a.tree[class] {
			key := entry.SelfID
			if ranks[key] == nil {
				order = append(order, key)
				ranks[key] = map[int]int{}
			}
			for _, r := range entry.Levels {
				ranks[key][r.Level] = r.PLevel
			}
		}
	}
	u.Skills = nil
	u.Calls = nil
	u.PainRank = 0
	for _, key := range order {
		for n, required := range ranks[key] {
			if required <= level && n > t.Known[key] && a.defined[[2]int{key, n}] {
				t.Known[key] = n
			}
		}
		if x, ok := a.calls[[2]int{key, t.Known[key]}]; ok && x.Spell.Kind == "cubic" {
			u.Calls = append(u.Calls, x)
		}
		if u.BaseClass == 14 || u.BaseClass == 28 || u.BaseClass == 41 || u.BaseClass == 13 {
			if key == 1262 {
				u.PainRank = min(5, t.Known[key])
			}
			if x, ok := a.calls[[2]int{key, t.Known[key]}]; ok && x.Spell.Kind != "cubic" && (key == 1127 || (u.BaseClass == 13) == (x.Spell.Kind == "corpse")) {
				u.Calls = append(u.Calls, x)
			}
		}
		if s, ok := a.book[[2]int{key, t.Known[key]}]; ok {
			u.Skills = append(u.Skills, s)
		}
	}
	t.LastClass, t.LastLevel = id, level
	t.CompanionRules = true
	return nil
}

func (t TrainingTerrain) prepare(u *Fighter, level int) error {
	if t.Academy == nil {
		return fmt.Errorf("missing skill catalog")
	}
	if err := t.train(u, level); err != nil {
		return err
	}
	return t.recalculate(u, level)
}
