package interlude

import (
	"fmt"
	"l2solo/internal/gamedata"
	"os"
	"path/filepath"
	"slices"

	"l2solo/internal/interlude/profession"
)

func firstFighterSkill(class, skill int32) bool {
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
		first := id == 1 || id == 45 || id == 47 || id == 4 || id == 7 || id == 22 || id == 35
		if !first && !profession.IsAdvanced(int(id)) {
			continue
		}
		parent := profession.Parent(int(id))
		if profession.IsAdvanced(parent) {
			parent = profession.Parent(parent)
		}
		if ranks := parents[parent]; len(ranks) > 0 {
			for _, lesson := range ranks {
				if !slices.ContainsFunc(t.training, func(v skillLearn) bool {
					return v.ID == lesson.ID && v.Level == lesson.Level
				}) {
					t.training = append(t.training, lesson)
				}
			}
		}
		for i := range t.training {
			v := &t.training[i]
			if first && !firstFighterSkill(id, v.ID) {
				continue
			}
			if (v.Def.ID != 0 && passiveLayouts[v.ID] == "") || !v.NPC || v.Auto || v.Cost <= 0 {
				continue
			}
			switch v.ID {
			case 1040, 1068, 1164, 1304, 1275, 146, 150, 249, 250, 251, 252, 253, 1001, 328, 329:
			default:
				if !fighterSelf(v.ID) && !elementalSpell(v.ID) && !starterAttack(v.ID) && !professionToggle(v.ID) && passiveLayouts[v.ID] == "" {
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
// template loader. Complete the chain on advanced classes only.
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
			if (src.id == 1 || src.id == 45) && v.ID != 216 || src.id == 4 && v.ID != 28 && v.ID != 92 {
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
			if passiveLayouts[v.ID] != "" || elementalSpell(v.ID) || advancedModifier(v.ID) {
				if v.Required < 20 || v.Required >= 40 || v.Auto || !v.NPC || v.Cost <= 0 {
					return nil, fmt.Errorf("unexpected lesson %d/%d for %s", v.ID, v.Level, src.name)
				}
				out[src.id] = append(out[src.id], v)
			}
		}
	}
	return out, nil
}
