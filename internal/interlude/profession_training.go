package interlude

import (
	"fmt"
	"l2solo/internal/gamedata"
	"os"
	"path/filepath"
	"slices"

	"l2solo/internal/interlude/profession"
)

// These class trees come from loadWarsmith, outside the saga routes.
func advancedDwarf(class int32) bool {
	return class == 55 || class == 57 || class == 117 || class == 118
}

func dwarfCombatSkill(id int32) bool {
	switch id {
	case 34, 36, 100, 245, 248, 260, 302, 320, 328, 329, 339, 340, 347, 362, 422, 424, 440:
		return true
	}
	return passiveLayouts[id] != ""
}

func firstCaster(class int32) bool {
	switch class {
	case 11, 15, 26, 29, 39, 42, 50:
		return true
	}
	return false
}

func firstProfession(class int32) bool {
	switch class {
	case 1, 4, 7, 19, 22, 32, 35, 45, 47, 54, 56:
		return true
	}
	return firstCaster(class)
}

// The class tree supplies membership. Restrict the first tier to NPC ranks
// with reviewed passive layouts, before the second transfer at level 40.
func firstPassive(v *skillLearn) bool {
	return passiveLayouts[v.ID] != "" && v.Required >= 20 && v.Required < 40 && v.Level > 0 && v.NPC && !v.Auto && v.Cost > 0 && len(v.Books) == 0
}

func firstKnight(class int32) bool {
	return class == 4 || class == 19 || class == 32
}

// These chains continue the starter tree or introduce a wizard's elemental attack.
// Costs and required character levels come from the owning class tree.
func firstMysticSpell(class, skill, rank int32) bool {
	switch skill {
	case 1181:
		return (class == 11 || class == 26 || class == 39) && rank >= 1 && rank <= 3
	case 1274:
		return (class == 11 || class == 26) && rank >= 1 && rank <= 4
	case 1220, 1175, 1178:
		return rank >= 1 && rank <= 8 && (class == 11 && skill == 1220 || class == 26 && skill == 1175 || class == 39 && skill == 1178)
	case 1184:
		return (class == 11 || class == 26 || class == 39) && rank >= 5 && rank <= 6
	case 1147:
		return (class == 11 || class == 39) && rank >= 3 && rank <= 6
	case 1090:
		return class == 50 && rank >= 3 && rank <= 6
	case 1011, 1015:
		return (class == 15 || class == 29 || class == 42) && (skill == 1011 && rank >= 7 && rank <= 18 || skill == 1015 && rank >= 4 && rank <= 15)
	}
	return false
}

func firstCombatSkill(class, skill, rank int32) bool {
	if firstMysticSpell(class, skill, rank) {
		return true
	}
	switch skill {
	case 34:
		return rank == 1 && (class == 45 || class == 54 || class == 56)
	case 121:
		return class == 45 && rank == 1
	case 45:
		return class == 4 && rank >= 1 && rank <= 9
	case 92:
		return class == 4 && rank >= 1 && rank <= 15
	case 58:
		return class == 19 && rank >= 4 && rank <= 18
	case 70:
		return class == 4 && rank >= 1 && rank <= 13 || class == 32 && rank >= 3 && rank <= 16
	case 1229, 1105:
		return class == 50 && rank >= 1 && rank <= 4
	case 1016:
		return (class == 15 || class == 29 || class == 42) && rank >= 1 && rank <= 2
	case 1126:
		return (class == 11 || class == 26 || class == 39) && rank >= 1 && rank <= 6
	case 1013:
		return (class == 29 || class == 42) && rank >= 1 && rank <= 4
	case 302:
		return class == 54 && rank >= 1 && rank <= 2
	case 248:
		return class == 56 && rank == 1
	case 15:
		return (class == 19 || class == 22) && rank >= 1 && rank <= 15
	case 1151:
		return (class == 11 || class == 39) && rank >= 1 && rank <= 2
	case 1172:
		return (class == 11 || class == 26 || class == 39) && rank >= 1 && rank <= 8
	case 1031:
		return (class == 15 || class == 29 || class == 42) && rank >= 1 && rank <= 8
	case 255:
		return (class == 1 || class == 45) && rank >= 1 && rank <= 15
	case 223:
		return (class == 32 || class == 35) && rank >= 1 && rank <= 12
	case 312:
		return (class == 1 || class == 7 || class == 22 || class == 35 || class == 45) && rank >= 1 && rank <= 5
	}
	if skill == 1069 || skill == 1201 {
		if rank < 1 || rank > 9 {
			return false
		}
		switch class {
		case 15, 29, 42:
			return true
		case 11, 26, 39:
			return skill == 1069
		}
		return false
	}
	if skill == 245 && (class == 54 || class == 56) {
		return rank >= 1 && rank <= 15
	}
	if skill == 112 {
		return firstKnight(class) && rank >= 1 && rank <= 2
	}
	if skill == 100 {
		return rank >= 1 && (class == 50 && rank <= 12 || (class == 1 || class == 45 || class == 54 || class == 56) && rank <= 15)
	}
	if skill == 28 {
		return firstKnight(class) && rank >= 1 && rank <= 12
	}
	switch class {
	case 4:
		return skill == 82
	case 7, 22, 35:
		return skill == 99 || skill == 111 || class == 7 && skill == 4
	case 1, 45:
		return class == 1 && skill == 75 || class == 45 && (skill == 94 || skill == 139 || skill == 176) || skill == 287 || skill == 245 || class == 1 && skill == 78
	case 47:
		return skill == 76 || skill == 83 || skill == 95 || skill == 50 || skill == 54 || skill == 284
	}
	return false
}

// Only ranks from the first class's own XML tree can be bought before transfer.
func firstBoonRank(class, id, rank int32) bool {
	if id == 77 || id == 91 {
		return rank == 2 && (class == 19 || class == 32)
	}
	if id == 1040 || id == 1068 {
		return rank == 2 && (class == 15 || class == 29 || class == 42)
	}
	switch class {
	case 15:
		return id == 1085 && (rank == 1 || rank == 2) || (id == 1077 || id == 1191) && rank == 1
	case 26:
		return id == 1182 && rank == 1
	case 29:
		return id == 1087 && rank == 1
	case 42:
		return (id == 1077 || id == 1059 || id == 1189 || id == 1268) && rank == 1
	}
	return false
}

// Resolve only effects with an executable handler. Keep prices, prerequisites
// and books from the tree of the owning class, including inherited ranks.
func (p *gamePack) bindProfessionTraining(root string) error {
	layouts, err := readPassiveLayouts(root)
	if err != nil {
		return err
	}
	parents, err := inheritedProfessionLessons(root)
	if err != nil {
		return err
	}
	fields := map[int32]*fieldSpec{}
	ops := map[int32]spiritXML{}
	forceChecked := map[int32]bool{}
	batches := map[int32]map[int32]skillDefinition{}
	for id, t := range p.classes {
		firstMystic := firstCaster(id)
		first := firstProfession(id)
		dwarf := advancedDwarf(id)
		if !first && !dwarf && !profession.IsAdvanced(int(id)) {
			continue
		}
		parent := profession.Parent(int(id))
		if profession.IsAdvanced(parent) {
			parent = profession.Parent(parent)
		}
		if firstMystic {
			parent = int(id)
			t.training = slices.Clone(t.training)
		}
		if ranks := parents[parent]; len(ranks) > 0 {
			for _, lesson := range ranks {
				if firstMystic && !firstCombatSkill(id, lesson.ID, lesson.Level) && !firstPassive(&lesson) && !firstBoonRank(id, lesson.ID, lesson.Level) {
					continue
				}
				if !slices.ContainsFunc(t.training, func(v skillLearn) bool {
					return v.ID == lesson.ID && v.Level == lesson.Level
				}) {
					t.training = append(t.training, lesson)
				}
			}
		}
		for i := range t.training {
			v := &t.training[i]
			if dwarf && !dwarfCombatSkill(v.ID) {
				continue
			}
			if first && !firstPassive(v) && !firstCombatSkill(id, v.ID, v.Level) && !firstBoonRank(id, v.ID, v.Level) {
				continue
			}
			if (v.Def.ID != 0 && passiveLayouts[v.ID] == "") || !v.NPC || v.Auto || v.Cost <= 0 {
				continue
			}
			switch v.ID {
			case 1016, 248, 1275, 146, 150, 249, 250, 251, 252, 253, 1001, 328, 329:
			default:
				if !advancedModifier(v.ID) && !fighterSelf(v.ID) && !elementalSpell(v.ID) && !starterAttack(v.ID) && !professionToggle(v.ID) && passiveLayouts[v.ID] == "" {
					continue
				}
			}
			lo := v.ID / 100 * 100
			if batches[lo] == nil {
				var b struct {
					Skills []skillDefinition `xml:"skill"`
				}
				if err := readDataXML(filepath.Join(root, "data/stats/skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99)), &b); err != nil {
					return err
				}
				batches[lo] = map[int32]skillDefinition{}
				for _, d := range b.Skills {
					if batches[lo][d.ID].ID != 0 {
						return fmt.Errorf("duplicate skill %d", d.ID)
					}
					batches[lo][d.ID] = d
				}
			}
			d := batches[lo][v.ID]
			if d.ID != v.ID || d.Mode == "" {
				return fmt.Errorf("missing profession skill %d", v.ID)
			}
			d.DisplayID, d.DisplayLevel = v.ID, v.Level
			if d.ID == 1016 {
				if err := d.bindPlayerRevival(); err != nil {
					return err
				}
			}
			if d.ID == 262 || d.ID == 1218 || d.ID == 1275 {
				if d.Mode != "A1" || d.TargetKind != "ONE" || d.MagicKind != "1" || d.OverHit == "true" || d.Conditions.Using.Kind != "" {
					return fmt.Errorf("unsupported spell %d", d.ID)
				}
			}
			if advancedModifier(d.ID) {
				d.Modifier, err = d.attackModifier(v.Level)
				if err != nil {
					return err
				}
			}
			if advancedModifier(d.ID) || fighterSelf(d.ID) || elementalSpell(d.ID) || starterAttack(d.ID) || d.ID == 1275 {
				if d.ID == 445 {
					if err := validateMirage(root); err != nil {
						return err
					}
				}
				if partyForce(d.ID) && !forceChecked[d.ID] {
					if err := validateForce(root, d.ID); err != nil {
						return err
					}
					forceChecked[d.ID] = true
				}
				if detectWeakness(d.ID) && p.weakness == nil {
					p.weakness, err = loadWeakness(root)
					if err != nil {
						return err
					}
				}
				if fighterSpirit(d.ID) || protection(d.ID) || careerChant(d.ID) || memberBlessing(d.ID) || d.ID == 1338 || servitorBuff(d.ID) || d.ID == 341 {
					if ops[d.ID].ID == 0 {
						if err := loadSpiritOps(root, lo, ops); err != nil {
							return err
						}
					}
					entry := ops[d.ID]
					d.spirit = &entry
					batches[lo][d.ID] = d
				}
				a, err := d.resolveAttack(v.Level)
				if err != nil {
					return fmt.Errorf("profession %d skill %d/%d: %w", id, d.ID, v.Level, err)
				}
				if fieldMagic(a.id) {
					if fields[a.id] == nil {
						fields[a.id], err = loadField(root, d.Effects[0].FieldNPC)
						if err != nil {
							return err
						}
					}
					a.field = fields[a.id]
				}
				if a.consumeID != 0 {
					if _, ok := p.defs[a.consumeID]; !ok {
						item, err := p.readItem(root, a.consumeID)
						if err != nil {
							return err
						}
						p.defs[a.consumeID] = item
					}
				}
				d.Attack = a
			}
			if err := d.resolve(); err != nil {
				return fmt.Errorf("profession %d skill %d/%d: %w", id, d.ID, v.Level, err)
			}
			if passiveLayouts[d.ID] != "" {
				if err := d.bindPassive(layouts[d.ID]); err != nil {
					return fmt.Errorf("class %d skill %d/%d: %w", id, d.ID, v.Level, err)
				}
			}
			for _, book := range v.Books {
				if book.Count <= 0 {
					return fmt.Errorf("invalid book for skill %d", d.ID)
				}
				if _, ok := p.defs[book.ID]; !ok {
					item, err := p.readItem(root, book.ID)
					if err != nil {
						return err
					}
					p.defs[book.ID] = item
				}
			}
			v.Def = d
		}
		p.classes[id] = t
	}
	return p.loadStrikeRanks(root, batches)
}

// Copy the computed trait multipliers into peer views for area attacks.
// DefenceTrait stores products as Java floats, including Wisdom with War Frenzy.
type professionTraits struct {
	immune, prophecy                        bool
	victory                                 bool
	resistance, power                       elements
	debuff                                  int32
	reactions                               skillReactions
	mirrorPhys, mirrorMagic                 int32
	lion, criticalDamage                    float64
	cancel, fire, fireRes                   int32
	reflect                                 int32
	magic                                   float64
	wisdom, health, shock, paralysis, sleep float64
}

func (r *professionTraits) applyStance(v *stanceSpec) {
	if v.shock != 0 {
		r.shock = float64(float32(max(1, r.shock)) * float32(v.shock))
	}
	if v.paralysis != 0 {
		r.paralysis = v.paralysis
	}
	if v.sleep != 0 {
		r.sleep = float64(float32(max(1, r.wisdom)) * float32(v.sleep))
	}
}
func (t template) professionResistance(trait string) float64 {
	var defence float64
	switch trait {
	case "SHOCK":
		defence = t.traits.shock
	case "PARALYZE":
		defence = t.traits.paralysis
	case "SLEEP":
		defence = max(t.traits.sleep, t.traits.wisdom)
	case "HOLD", "DERANGEMENT":
		defence = t.traits.wisdom
	case "POISON", "BLEED":
		defence = t.traits.health
	}
	if t.traits.lion != 0 && (trait == "HOLD" || trait == "PARALYZE" || trait == "SLEEP" || trait == "SHOCK") {
		defence = float64(float32(max(1, defence)) * float32(t.traits.lion))
	}
	if defence == 0 {
		return 1
	}
	return max(.05, min(2, 2-defence))
}

// These first professions inherit only starter lessons in the legacy
// template loader. Resolve their own lessons and the ranks inherited by advanced classes.
func inheritedProfessionLessons(root string) (map[int][]skillLearn, error) {
	out := map[int][]skillLearn{}
	for _, src := range []struct {
		id, parent int
		name       string
	}{
		{1, 0, "Warrior"}, {4, 0, "HumanKnight"}, {45, 44, "OrcRaider"}, {7, 0, "Rogue"}, {19, 18, "ElvenKnight"}, {22, 18, "ElvenScout"}, {32, 31, "PalusKnight"}, {35, 31, "Assassin"}, {11, 10, "HumanWizard"}, {15, 10, "Cleric"}, {26, 25, "ElvenWizard"}, {29, 25, "ElvenOracle"}, {39, 38, "DarkWizard"}, {42, 38, "ShillienOracle"}, {50, 49, "OrcShaman"},
	} {
		dir := "extra"
		if src.id == 11 {
			dir = "data"
		}
		raw, err := os.ReadFile(filepath.Join(root, dir, "stats/players/skillTrees/1stClass", src.name+".xml.json"))
		if err != nil {
			return nil, err
		}
		var doc struct {
			Trees []struct {
				Type   string       `xml:"type,attr"`
				Class  int          `xml:"classId,attr"`
				Parent int          `xml:"parentClassId,attr"`
				Skills []skillLearn `xml:"skill"`
			} `xml:"skillTree"`
		}
		if err = gamedata.DecodeDefinition(raw, &doc); err != nil {
			return nil, err
		}
		if len(doc.Trees) != 1 || doc.Trees[0].Type != "classSkillTree" || doc.Trees[0].Class != src.id || doc.Trees[0].Parent != src.parent {
			return nil, fmt.Errorf("unexpected tree %s", src.name)
		}
		for _, v := range doc.Trees[0].Skills {
			if (src.id == 1 || src.id == 45) && v.ID != 216 && v.ID != 255 || src.id == 4 && v.ID != 28 && v.ID != 45 && v.ID != 92 {
				continue
			}
			if src.id == 7 && v.ID != 101 {
				continue
			}
			if (src.id == 32 || src.id == 35) && v.ID != 101 {
				if v.ID != 2 && v.ID != 105 && v.ID != 115 && v.ID != 129 && v.ID != 223 && v.ID != 28 {
					continue
				}
			}
			if (src.id == 19 || src.id == 22) && v.ID != 102 && v.ID != 101 && v.ID != 15 && v.ID != 28 {
				continue
			}
			if src.id == 4 && v.ID == 45 || firstMysticSpell(int32(src.id), v.ID, v.Level) || v.ID == 1016 || v.ID == 1013 || passiveLayouts[v.ID] != "" || elementalSpell(v.ID) || advancedModifier(v.ID) {
				if v.Required < 20 || v.Required >= 40 || v.Auto || !v.NPC || v.Cost <= 0 {
					return nil, fmt.Errorf("unexpected lesson %d/%d for %s", v.ID, v.Level, src.name)
				}
				out[src.id] = append(out[src.id], v)
			}
		}
	}
	return out, nil
}
