package interlude

// Living Worlds CT0 CharacterCreate, SkillTreeData.getAvailableSkills and
// SkillList for a new level-one character with no learned skills. See NOTICE.
import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type skillLearn struct {
	Def   skillDefinition `xml:"-"`
	Cost  int32           `xml:"levelUpSp,attr"`
	Books []struct {
		ID    int32 `xml:"id,attr"`
		Count int32 `xml:"count,attr"`
	} `xml:"item"`
	ID       int32 `xml:"skillId,attr"`
	Level    int32 `xml:"skillLevel,attr"`
	Required int32 `xml:"getLevel,attr"`
	Auto     bool  `xml:"autoGet,attr"`
	NPC      bool  `xml:"learnedByNpc,attr"`
}

func (s skillLearn) initial() bool {
	const divineInspiration = 1405
	return s.ID != divineInspiration && s.Level == 1 && s.Required <= 1 && (s.Auto || s.NPC)
}

type skillDefinition struct {
	EnchantCostEffects []rankEffect `xml:"enchant2effects>effect"`
	spirit             *spiritXML
	EnchantPower       []rankChange `xml:"enchant1"`
	EnchantCost        []rankChange `xml:"enchant2"`
	EnchantEffects     []rankEffect `xml:"enchant1effects>effect"`
	EffectPoints       string       `xml:"effectPoint"`
	PvPOnly            string       `xml:"isPvPOnly"`
	BlockedOlympiad    string       `xml:"blockedInOlympiad"`
	ChannelID          string       `xml:"channelingSkillId"`
	ChannelCost        string       `xml:"mpPerChanneling"`
	ChannelPeriod      string       `xml:"channelingTickInterval"`
	ChannelDelay       string       `xml:"channelingTickInitialDelay"`
	StaticReuse        string       `xml:"staticReuse"`
	SelfEffects        []struct {
		Name   string `xml:"name,attr"`
		Charge string `xml:"charge"`
		Mul    []struct {
			Stat  string `xml:"stat,attr"`
			Value string `xml:",chardata"`
		} `xml:"mul"`
		Sub struct {
			Stat  string `xml:"stat,attr"`
			Value string `xml:",chardata"`
		} `xml:"sub"`
		Add []struct {
			Stat  string `xml:"stat,attr"`
			Value string `xml:",chardata"`
		} `xml:"add"`
	} `xml:"selfEffects>effect"`
	ChannelEffects []struct {
		Name string `xml:"name,attr"`
	} `xml:"channelingEffects>effect"`
	HPConsume    string `xml:"hpConsume"`
	Reagent      string `xml:"itemConsumeId"`
	ReagentCount string `xml:"itemConsumeCount"`
	passive      []passiveOp
	Trait        string `xml:"trait"`
	disabled     bool
	Wake         string `xml:"removedOnDamage"`
	ElementPower string `xml:"elementPower"`
	stance       *stanceSpec
	block        blockModifier
	DirectHP     string          `xml:"dmgDirectlyToHp"`
	Blow         string          `xml:"blowChance"`
	Activation   string          `xml:"activateRate"`
	LevelBonus   string          `xml:"lvlBonusRate"`
	Property     string          `xml:"basicProperty"`
	MagicKind    string          `xml:"isMagic"`
	TargetKind   string          `xml:"targetType"`
	Modifier     *attackModifier `xml:"-"`
	Ranks        string          `xml:"levels,attr"`
	Group        string          `xml:"abnormalType"`
	Priority     string          `xml:"abnormalLevel"`
	Lifetime     string          `xml:"abnormalTime"`
	CanDispel    string          `xml:"canBeDispeled"`
	Debuff       string          `xml:"isDebuff"`

	ArmorCasting, ArmorSpeed, ArmorRegen float64 `xml:"-"`
	RawMagic                             string  `xml:"magicLevel"`
	RawPower                             string  `xml:"power"`
	Element                              string  `xml:"element"`
	AffectLimit                          string  `xml:"affectLimit"`
	AreaRange                            string  `xml:"affectRange"`
	RawRange                             string  `xml:"castRange"`
	RawCool                              string  `xml:"coolTime"`
	RawEffectRange                       string  `xml:"effectRange"`
	BaseCritRate                         string  `xml:"baseCritRate"`
	IgnoreShield                         string  `xml:"ignoreShld"`
	OverHit                              string  `xml:"overHit"`
	NextAttack                           string  `xml:"nextActionAttack"`
	ChargeConsume                        string  `xml:"chargeConsume"`
	Conditions                           struct {
		And struct {
			Using struct {
				Kind string `xml:"kind,attr"`
			} `xml:"using"`
			Player struct {
				Charges string `xml:"Charges,attr"`
			} `xml:"player"`
		} `xml:"and"`
		Not struct {
			Target struct {
				Active string `xml:"active_skill_id,attr"`
			} `xml:"target"`
			Player struct {
				ZoneIDs string `xml:"insideZoneId,attr"`
				Charges string `xml:"Charges,attr"`
			} `xml:"player"`
		} `xml:"not"`
		Target struct {
			Race string `xml:"race,attr"`
		} `xml:"target"`
		Player struct {
			CallPC  string `xml:"callPc,attr"`
			HP      string `xml:"hp,attr"`
			Charges string `xml:"Charges,attr"`
			Seed    string `xml:"elementSeed,attr"`
			Seeds   string `xml:"elementSeeds,attr"`
			Active  string `xml:"active_effect_id_lvl,attr"`
		} `xml:"player"`
		Using struct {
			Kind string `xml:"kind,attr"`
		} `xml:"using"`
	} `xml:"conditions"`

	MagicFactor, MagicBonus, PoleSpeed, PolePenalty float64       `xml:"-"`
	Bonus, Drain, Factor, Evasion                   float64       `xml:"-"`
	Period                                          time.Duration `xml:"-"`
	Hit, Delay, Initial, Cost                       int32         `xml:"-"`
	RawHit                                          string        `xml:"hitTime"`
	RawDelay                                        string        `xml:"reuseDelay"`
	RawInitial                                      string        `xml:"mpInitialConsume"`
	RawCost                                         string        `xml:"mpConsume"`
	Tables                                          []struct {
		Name   string `xml:"name,attr"`
		Values string `xml:",chardata"`
	} `xml:"table"`
	Effects []struct {
		weaknessFields
		Type           string `xml:"type"`
		Heal           string `xml:"heal"`
		Full           string `xml:"fullLethal"`
		Half           string `xml:"halfLethal"`
		FieldNPC       string `xml:"npcId"`
		FieldCount     string `xml:"npcCount"`
		Element        string `xml:"element"`
		ResistBow      string `xml:"BOW"`
		ResistShock    string `xml:"SHOCK"`
		ResistParalyze string `xml:"PARALYZE"`
		ResistHold     string `xml:"HOLD"`
		ResistSleep    string `xml:"SLEEP"`
		ResistMental   string `xml:"DERANGEMENT"`
		ResistPoison   string `xml:"POISON"`
		ResistBleed    string `xml:"BLEED"`
		Dispel         string `xml:"dispel"`
		Slot           string `xml:"slot"`
		Rate           string `xml:"rate"`
		Max            string `xml:"max"`
		Name           string `xml:"name,attr"`
		Ticks          int    `xml:"ticks,attr"`
		FearTime       string `xml:"time"`
		Chance         string `xml:"chance"`
		TriggerID      string `xml:"skillId"`
		TriggerLevel   string `xml:"skillLevel"`
		TriggerTarget  string `xml:"targetType"`
		AttackerType   string `xml:"attackerType"`
		MinAttacker    string `xml:"minAttackerLevel"`
		MaxAttacker    string `xml:"maxAttackerLevel"`
		MinDamage      string `xml:"minDamage"`
		Charge         string `xml:"charge"`
		EnergyCrit     string `xml:"criticalChance"`
		Power          string `xml:"power"`
		Add            struct {
			Stat   string `xml:"stat,attr"`
			Nested string `xml:"value"`
			Using  struct {
				Kind string `xml:"kind,attr"`
			} `xml:"using"`
			Value string `xml:",chardata"`
		} `xml:"add"`
		Sub struct {
			Stat  string  `xml:"stat,attr"`
			Raw   string  `xml:",chardata"`
			Value float64 `xml:"value"`
		} `xml:"sub"`
		Set struct {
			Stat string `xml:"stat,attr"`
			Raw  string `xml:",chardata"`
		} `xml:"set"`
		Mul []struct {
			Using struct {
				Kind string `xml:"kind,attr"`
			} `xml:"using"`
			Stat  string `xml:"stat,attr"`
			Raw   string `xml:",chardata"`
			Value string `xml:"value"`
		} `xml:"mul"`
	} `xml:"effects>effect"`

	ID           int32 `xml:"id,attr"`
	DisplayID    int32 `xml:"displayId"`
	DisplayLevel int32 `xml:"displayLevel"`
	Attack       *attackSkill
	Mode         string `xml:"operateType"`
}

func (r roster) loadSkills(root string) error {
	dir := filepath.Join(root, "data", "stats")
	trees := filepath.Join(dir, "players", "skillTrees", "StartingClass")
	entries, err := os.ReadDir(trees)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defs := map[int32]skillDefinition{}
	suffix := definitionSuffix(trees)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".xml"+suffix) {
			continue
		}
		var doc struct {
			Tree struct {
				Class  *int32       `xml:"classId,attr"`
				Type   string       `xml:"type,attr"`
				Skills []skillLearn `xml:"skill"`
			} `xml:"skillTree"`
		}
		if err = readDataXML(filepath.Join(trees, strings.TrimSuffix(entry.Name(), suffix)), &doc); err != nil {
			return err
		}
		if doc.Tree.Class == nil || doc.Tree.Type != "classSkillTree" {
			return fmt.Errorf("invalid starting skill tree %s", entry.Name())
		}
		id := *doc.Tree.Class
		t, ok := r[id]
		if !ok {
			continue
		}
		if t.skills != nil {
			return fmt.Errorf("duplicate skill tree %d", id)
		}
		t.skills = []skillDefinition{}
		seen := map[int32]bool{}
		for _, s := range doc.Tree.Skills {
			future := s.Required > 1 && s.Auto && (s.ID == 1320 || s.ID == 239)
			train := s.NPC && !s.Auto && !s.initial() && s.Cost >= 0 && s.Level > 0
			if !s.initial() && !future && !train {
				continue
			}
			if s.ID <= 0 || s.ID > 99999 || seen[s.ID] && !future && !train {
				return fmt.Errorf("invalid or duplicate initial skill %d for class %d", s.ID, id)
			}
			if !train {
				seen[s.ID] = true
			}
			if _, ok = defs[s.ID]; !ok {
				lo := s.ID / 100 * 100
				file := filepath.Join(dir, "skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
				var batch struct {
					Skills []skillDefinition `xml:"skill"`
				}
				if err = readDataXML(file, &batch); err != nil {
					return err
				}
				for _, d := range batch.Skills {
					if _, exists := defs[d.ID]; exists {
						return fmt.Errorf("duplicate skill definition %d", d.ID)
					}
					defs[d.ID] = d
				}
			}
			d, found := defs[s.ID]
			if !found || d.Mode == "" {
				return fmt.Errorf("missing skill definition %d", s.ID)
			}
			d.Modifier, err = d.attackModifier(s.Level)
			if err != nil {
				return err
			}
			if d.DisplayID == 0 {
				d.DisplayID = s.ID
			}
			if d.DisplayLevel == 0 {
				d.DisplayLevel = s.Level
			}
			if d.Modifier != nil || starterAttack(d.ID) {
				w, err := d.resolveAttack(s.Level)
				if err != nil {
					return err
				}
				d.Attack = w
			}
			if err := d.resolve(); err != nil {
				return err
			}
			if train {
				s.Def = d
				t.training = append(t.training, s)
			} else if future {
				t.unlocks = append(t.unlocks, unlock{s.Required, d})
			} else {
				t.skills = append(t.skills, d)
			}
		}
		r[id] = t
	}
	for id, t := range r {
		if t.skills == nil {
			return fmt.Errorf("missing starting skill tree for class %d", id)
		}
	}
	return nil
}

type unlock struct {
	level int32
	skill skillDefinition
}

func (t template) shownSkills() []skillDefinition {
	if t.level > 1 {
		known := map[int32]int{}
		for i, d := range t.skills {
			known[d.ID] = i
		}
		t.skills = append([]skillDefinition(nil), t.skills...)
		for _, u := range t.unlocks {
			if t.level < u.level {
				continue
			}
			if i, ok := known[u.skill.ID]; ok {
				if t.skills[i].DisplayLevel < u.skill.DisplayLevel {
					t.skills[i] = u.skill
				}
			} else {
				known[u.skill.ID] = len(t.skills)
				t.skills = append(t.skills, u.skill)
			}
		}
	}
	return t.skills
}
func (t template) skillList() packet {
	t.skills = t.shownSkills()
	p := packet{0x58}.ints(int32(len(t.skills)))
	for _, s := range t.skills {
		var passive int32
		if s.Mode == "P" {
			passive = 1
		}
		disabled := byte(0)
		if s.disabled || t.formalWear && passive == 0 {
			disabled = 1
		}
		p = p.ints(passive, s.DisplayLevel, s.DisplayID).bytes(disabled)
	}
	return p
}

type attackSkill struct {
	roarPercent                                                                 int32
	hot                                                                         float64
	wrathPower                                                                  int32
	cpPercent                                                                   int32
	cleansable                                                                  bool
	turnRate, forgetRate                                                        int32
	fullLethal, halfLethal                                                      int32
	cpHeal                                                                      int32
	hate                                                                        int32
	field                                                                       *fieldSpec
	dispelSlots                                                                 []string
	pulse                                                                       int32
	aura                                                                        bool
	hpCost, physicalCrit, cancelRate                                            int32
	minTargets, extraTargets                                                    int
	element                                                                     int32
	reflectable                                                                 bool
	healShotCost                                                                int32
	trait                                                                       string
	energyMin, energySpend, energyMax, focusLimit                               int32
	consumeID, consumeCount                                                     int32
	elementPower                                                                int32
	area                                                                        int32
	cure, bleedLimit                                                            int32
	curse                                                                       *npcCurse
	heal, drain, blow                                                           float64
	modifier                                                                    *attackModifier
	activation, levelBonus                                                      int32
	id, rank, magicLevel, power, initial, cost, reach, hit, cool, reuse, escape int32
	weapons                                                                     []string
	overHit, follow                                                             bool
}

func (d skillDefinition) resolveAttack(rank int32) (*attackSkill, error) {
	w := &attackSkill{id: d.ID, rank: rank, element: -1}
	params := map[*int32]string{&w.magicLevel: d.RawMagic, &w.power: d.RawPower, &w.cost: d.RawCost, &w.reach: d.RawRange, &w.hit: d.RawHit, &w.reuse: d.RawDelay}
	effect := "MagicalDamage"
	if d.ID == 320 {
		if d.Mode != "A1" || d.TargetKind != "FRONT_AREA" || d.AffectLimit != "5-12" || d.AreaRange != "80" || d.MagicKind != "" || d.Conditions.Using.Kind != "POLE" || d.Reagent != "" || len(d.Effects) != 1 || d.Effects[0].Power != "#power" {
			return nil, fmt.Errorf("invalid Wrath")
		}
		effect = "CpDamPercent"
		delete(params, &w.power)
		w.minTargets, w.extraTargets, w.weapons = 5, 12, []string{"POLE"}
		params[&w.area], params[&w.escape], params[&w.hate] = d.AreaRange, d.RawEffectRange, d.EffectPoints
		params[&w.cpPercent], params[&w.cool] = d.Effects[0].Power, d.RawCool
	} else if d.ID == 302 {
		if d.Mode != "A1" || d.TargetKind != "AREA" || d.AffectLimit != "9-10" || d.AreaRange != "200" || d.NextAttack != "true" || d.MagicKind != "" || d.Conditions.Using.Kind != "" || d.Reagent != "" || len(d.Effects) != 1 {
			return nil, fmt.Errorf("invalid Spoil Festival")
		}
		effect = "Spoil"
		delete(params, &w.power)
		w.minTargets, w.extraTargets, w.follow = 9, 10, true
		params[&w.area], params[&w.escape], params[&w.hate] = d.AreaRange, d.RawEffectRange, d.EffectPoints
	} else if threatControl(d.ID) {
		if err := d.bindThreatControl(w, params); err != nil {
			return nil, err
		}
	} else if d.ID == 15 || d.ID == 28 {
		if err := d.bindSingleThreat(w, params); err != nil {
			return nil, err
		}
		effect = "AddHate"
	} else if d.ID == 342 {
		if err := d.bindTouchDeath(w, params); err != nil {
			return nil, err
		}
	} else if controlStrike(d.ID) || d.ID == 368 {
		if err := d.bindControl(w, params); err != nil {
			return nil, err
		}
	} else if fighterSelf(d.ID) {
		effect = "Buff"
		if d.ID == 121 {
			effect = "MaxHp"
		}
		if d.ID == 445 {
			effect = "TriggerSkillByDamageReceived"
		}
		if d.ID == 440 {
			effect = "CpHeal"
		}
		if d.ID == 287 || d.ID == 112 {
			effect = "DefenceTrait"
		}
		if detectWeakness(d.ID) {
			effect = "AttackTrait"
		}
		if d.ID == 34 || d.ID == 461 {
			effect = "DispelBySlot"
		}
		if err := d.bindFighterSelf(w, params); err != nil {
			return nil, err
		}
	} else if fighterStrike(d.ID) {
		effect = "PhysicalDamage"
		if d.ID == 95 {
			effect = "Debuff"
		}
		if err := d.bindStrike(w, params); err != nil {
			return nil, err
		}
	} else if energySkill(d.ID) {
		if err := d.bindEnergy(w, params); err != nil {
			return nil, err
		}
	} else if hateAura(d.ID) {
		if err := d.bindHate(w, params); err != nil {
			return nil, err
		}
	} else if fieldMagic(d.ID) {
		effect = "SummonNpc"
		if err := d.bindField(w, params); err != nil {
			return nil, err
		}
	} else if channelMagic(d.ID) {
		if err := d.bindChannel(w, params); err != nil {
			return nil, err
		}
	} else if servitorRecovery(d.ID) {
		effect = "Heal"
		if d.ID == 1126 {
			effect = "ManaHealByLevel"
		}
		if err := d.bindServitorRecovery(w, params); err != nil {
			return nil, err
		}
	} else if servitorBuff(d.ID) {
		effect = "Buff"
		if d.ID == 1349 {
			effect = "MaxHp"
		}
		if err := d.bindServitor(w, params); err != nil {
			return nil, err
		}
	} else if resurrectionBlessing(d.ID) {
		effect = "ResurrectionSpecial"
		if err := d.bindRevivalBlessing(w, params); err != nil {
			return nil, err
		}
	} else if d.ID == 341 {
		if err := d.bindTouchLife(w, params); err != nil {
			return nil, err
		}
	} else if d.ID == 1409 || d.ID == 1425 {
		effect = "DispelByCategory"
		if err := d.bindCleanse(w, params); err != nil {
			return nil, err
		}
	} else if memberBlessing(d.ID) {
		effect = "Buff"
		if err := d.bindBlessing(w, params); err != nil {
			return nil, err
		}
	} else if careerChant(d.ID) {
		effect = "Buff"
		if err := d.bindChant(w, params); err != nil {
			return nil, err
		}
	} else if protection(d.ID) {
		effect = "Buff"
		if err := d.bindProtection(w, params); err != nil {
			return nil, err
		}
	} else if seedSpell(d.ID) {
		if err := d.bindSeed(w, params); err != nil {
			return nil, err
		}
	} else if spec, ok := professionOffense[d.ID]; ok {
		if err := d.bindOffense(w, spec, params); err != nil {
			return nil, err
		}
		if w.id == 1159 {
			effect = "DeathLink"
		}
		if w.id == 1380 {
			effect = "Betray"
		}
		if w.id == 1395 {
			effect = "Unsummon"
		}
		if w.id == 1399 || w.id == 1398 {
			effect = "MagicalDamageMp"
		}
		if w.drain > 0 {
			effect = "HpDrain"
		}
	} else if elementalSpell(d.ID) {
		if err := d.bindElement(w); err != nil {
			return nil, err
		}
		params[&w.initial] = d.RawInitial
		params[&w.escape] = d.RawEffectRange
		params[&w.elementPower] = d.ElementPower
		if !isVortex(d.ID) {
			params[&w.area] = d.AreaRange
		} else {
			params[&w.activation] = d.Activation
			params[&w.levelBonus] = d.LevelBonus
		}
	} else if d.ID == 42 || d.ID == 254 {
		delete(params, &w.power)
		params[&w.escape] = d.RawEffectRange
		effect = "Spoil"
		if d.ID == 42 {
			effect = "Sweeper"
		}
	} else if hostileMagic(d.ID) {
		if err := d.resolveCurse(w); err != nil {
			return nil, err
		}
		if w.id != 1184 {
			delete(params, &w.power)
		}
		params[&w.initial] = d.RawInitial
		params[&w.escape] = d.RawEffectRange
		params[&w.activation] = d.Activation
		params[&w.levelBonus] = d.LevelBonus
	} else if d.Modifier != nil {
		if d.MagicKind != "1" || d.TargetKind != "ONE" && !w.selfOnly() {
			return nil, fmt.Errorf("unsupported modifier cast %d", d.ID)
		}
		w.modifier = d.Modifier
		// Skill.java defaults an omitted magicLevel to zero for these buffs.
		if (d.ID == 1077 || d.ID == 1085 || d.ID == 1086 || d.ID == 1087 || d.ID == 1182 || d.ID == 1189 || d.ID == 1191) && d.RawMagic == "" {
			delete(params, &w.magicLevel)
		}
		delete(params, &w.power)
		params[&w.initial] = d.RawInitial
		if w.selfOnly() {
			delete(params, &w.reach)
		} else {
			params[&w.escape] = d.RawEffectRange
		}
		effect = "Buff"
		if d.ID == 1164 {
			if d.Property != "MEN" {
				return nil, fmt.Errorf("unsupported curse property %q", d.Property)
			}
			effect = "Debuff"
			params[&w.activation] = d.Activation
			params[&w.levelBonus] = d.LevelBonus
		}
	} else if d.ID == 1012 {
		effect = "DispelBySlot"
		if len(d.Effects) != 1 {
			return nil, fmt.Errorf("invalid cure")
		}
		ref := d.Effects[0].Dispel
		for _, table := range d.Tables {
			if table.Name == ref && rank > 0 && int(rank) <= len(strings.Fields(table.Values)) {
				ref = strings.Fields(table.Values)[rank-1]
				break
			}
		}
		slot, limit, _ := strings.Cut(ref, ",")
		priority, err := strconv.ParseInt(limit, 10, 32)
		if err != nil || slot != "POISON" || priority < 1 {
			return nil, fmt.Errorf("unsupported cure %q", ref)
		}
		w.cure = int32(priority)
		delete(params, &w.power)
		params[&w.initial] = d.RawInitial
		params[&w.escape] = d.RawEffectRange
	} else if recoverySkill(d.ID) {
		if err := d.bindRecovery(w, params); err != nil {
			return nil, err
		}
	} else if greaterHeal(d.ID) {
		if err := d.bindGreater(w, params); err != nil {
			return nil, err
		}
	} else if restorative(d.ID) {
		if d.ID == 45 && (d.Mode != "A1" || d.TargetKind != "SELF" || d.MagicKind != "1" || d.Ranks != "9" || rank < 1 || rank > 9) {
			return nil, fmt.Errorf("invalid Divine Heal rank or target")
		}
		effect = "Heal"
		if len(d.Effects) != 1 {
			return nil, fmt.Errorf("missing heal %d", d.ID)
		}
		var err error
		w.heal, err = d.scalar(d.Effects[0].Power)
		if err != nil {
			return nil, err
		}
		delete(params, &w.power)
		if d.ID != 262 || d.RawInitial != "" {
			params[&w.initial] = d.RawInitial
		}
		if w.selfOnly() {
			delete(params, &w.reach)
		} else {
			params[&w.escape] = d.RawEffectRange
		}
	} else if d.ID == 70 || d.ID == 1090 || d.ID == 1147 {
		effect = "HpDrain"
		if d.ID == 70 {
			if d.Mode != "A1" || d.TargetKind != "ONE" || d.MagicKind != "1" || d.Element != "5" || d.ElementPower != "20" {
				return nil, fmt.Errorf("invalid Drain Health target or element")
			}
			w.element = 5
			params[&w.elementPower] = d.ElementPower
		}
		if len(d.Effects) != 1 {
			return nil, fmt.Errorf("missing drain %d", d.ID)
		}
		var err error
		w.drain, err = d.scalar(d.Effects[0].Power)
		if err != nil || w.drain > 1 || d.ID == 70 && w.drain != .2 {
			return nil, fmt.Errorf("invalid drain %d", d.ID)
		}
		params[&w.initial] = d.RawInitial
		params[&w.escape] = d.RawEffectRange
	} else if d.ID == 1275 {
		params[&w.initial] = d.RawInitial
		params[&w.escape] = d.RawEffectRange
	} else if d.ID == 1177 {
		params[&w.escape] = d.RawEffectRange
		if d.Element == "2" {
			w.element = 2
			params[&w.elementPower] = d.ElementPower
		}
		params[&w.initial] = d.RawInitial
	} else {
		effect = "PhysicalDamage"
		if d.ID == 16 {
			effect = "FatalBlow"
			var err error
			w.blow, err = d.scalar(d.Blow)
			if err != nil {
				return nil, err
			}
		}
		params[&w.cool] = d.RawCool
		params[&w.escape] = d.RawEffectRange
		w.overHit = d.OverHit == "true"
		w.follow = d.NextAttack == "true"
		if d.Conditions.Using.Kind == "" {
			return nil, fmt.Errorf("missing weapon condition for %d", d.ID)
		}
		w.weapons = strings.Split(d.Conditions.Using.Kind, ",")
	}
	if w.id == 42 && (len(d.Effects) != 2 || d.Effects[1].Name != "ConsumeBody") {
		return nil, fmt.Errorf("invalid sweeper")
	}
	if w.id != 1151 && !recoverySkill(w.id) && !greaterHeal(w.id) && !threatControl(w.id) && w.id != 28 && w.id != 342 && w.id != 341 && !chargeDefence(w.id) && !careerChant(w.id) && !lethalSkill(w.id) && !energySkill(w.id) && !hateAura(w.id) && !areaInstant(w.id) && w.id != 1417 && !channelMagic(w.id) && !seedSpell(w.id) && w.curse == nil && (len(d.Effects) == 0 || d.Effects[0].Name != effect || w.id != 42 && w.id != 287 && w.id != 121 && len(d.Effects) != 1) {
		return nil, fmt.Errorf("invalid effect for skill %d", d.ID)
	}
	for dst, key := range params {
		for _, tbl := range d.Tables {
			if tbl.Name != key {
				continue
			}
			values := strings.Fields(tbl.Values)
			if rank < 1 || int(rank) > len(values) {
				return nil, fmt.Errorf("invalid skill %d rank %d", d.ID, rank)
			}
			key = values[rank-1]
			break
		}
		n, err := strconv.ParseInt(key, 10, 32)
		if dst == &w.hate {
			n = -n
		}
		if err != nil || n <= 0 || n > 2147483647 {
			return nil, fmt.Errorf("invalid skill %d parameter %q", d.ID, key)
		}
		*dst = int32(n)
	}
	if w.id == 320 {
		w.wrathPower = w.cpPercent
	}
	if w.cpPercent > 100 {
		return nil, fmt.Errorf("invalid CP percentage %d", w.cpPercent)
	}
	if w.heal > 0 {
		w.healShotCost = w.cost
	}
	w.cleansable = d.Debuff == "true" && d.CanDispel != "false"
	return w, nil
}

// CT0 0.1.27 Battle Roar grants maximum HP without automatic healing.
// The separate HealPercent effect uses the same percentage at every rank.
func (d skillDefinition) bindBattleRoar(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("invalid Battle Roar rank %d", w.rank)
	if d.ID != 121 || d.Ranks != "6" || w.rank < 1 || w.rank > 6 || d.Mode != "A2" || d.TargetKind != "SELF" ||
		d.MagicKind != "" || d.RawInitial != "" || d.Reagent != "" || d.HPConsume != "" || d.Conditions.Using.Kind != "" ||
		d.Group != "MAX_HP_UP" || d.Lifetime != "600" || d.Priority != "#abnormalLevels" || len(d.SelfEffects) != 0 || len(d.Effects) != 2 {
		return bad
	}
	buff, heal := d.Effects[0], d.Effects[1]
	if buff.Name != "MaxHp" || buff.Type != "PER" || buff.Heal != "false" || buff.Power != "#power" ||
		heal.Name != "HealPercent" || heal.Power != "#amount" {
		return bad
	}
	d.DisplayLevel = w.rank
	priority, err := d.scalar(d.Priority)
	if err != nil || priority != float64(w.rank) {
		return bad
	}
	power, err := d.scalar(buff.Power)
	if err != nil || power <= 0 || power > 100 || power != float64(int32(power)) {
		return bad
	}
	amount, err := d.scalar(heal.Power)
	if err != nil || amount != power {
		return bad
	}
	delete(p, &w.power)
	delete(p, &w.reach)
	w.roarPercent = int32(amount)
	w.modifier = &attackModifier{group: d.Group, priority: w.rank, duration: 600 * time.Second, factor: 1 + power/100}
	return nil
}

// Resolve only the CT0 starting levels. Unrelated skills can have nonnumeric
// table references and must not be interpreted as literals.
func (d *skillDefinition) resolve() error {
	switch d.ID {
	case 328, 329:
		if d.Mode != "P" || d.TargetKind != "SELF" || d.DisplayLevel != 1 || d.Ranks != "1" || len(d.Effects) != 1 || d.Effects[0].Name != "DefenceTrait" {
			return errors.New("invalid profession passive")
		}
		e := d.Effects[0]
		values := [5]string{e.ResistHold, e.ResistSleep, e.ResistMental, e.ResistPoison, e.ResistBleed}
		if d.ID == 328 && values != [5]string{"20", "20", "20", "", ""} || d.ID == 329 && values != [5]string{"", "", "", "20", "20"} {
			return errors.New("unexpected profession traits")
		}
		d.Factor = float64(float32(1.2))
		return nil
	}
	if d.ID == 318 || d.ID == 322 || professionToggle(d.ID) {
		return d.resolveStance()
	}
	if err := d.resolveBlock(); err != nil {
		return err
	}
	if d.ID == 1001 || d.ID == 1216 || d.ID == 226 {
		for dst, ref := range map[*int32]string{&d.Hit: d.RawHit, &d.Delay: d.RawDelay, &d.Initial: d.RawInitial, &d.Cost: d.RawCost} {
			if ref == "" {
				continue
			}
			for _, tbl := range d.Tables {
				if tbl.Name == ref && len(strings.Fields(tbl.Values)) > 0 {
					idx := max(1, d.DisplayLevel) - 1
					if int(idx) >= len(strings.Fields(tbl.Values)) {
						return errors.New("invalid skill level")
					}
					ref = strings.Fields(tbl.Values)[idx]
					break
				}
			}
			n, err := strconv.ParseInt(ref, 10, 32)
			if err != nil {
				return err
			}
			*dst = int32(n)
		}
	}
	for _, e := range d.Effects {
		switch d.ID {
		case 141, 142, 244, 249, 250:
			if e.Name != "Buff" {
				continue
			}
			for _, tbl := range d.Tables {
				if tbl.Name != "#pAtk" && tbl.Name != "#pDef" && tbl.Name != "#rEvas" && tbl.Name != "#mAtk" {
					continue
				}
				vals := strings.Fields(tbl.Values)
				if d.DisplayLevel < 1 || int(d.DisplayLevel) > len(vals) {
					return errors.New("invalid mastery rank")
				}
				val, err := strconv.ParseFloat(vals[d.DisplayLevel-1], 64)
				if err != nil {
					return err
				}
				switch tbl.Name {
				case "#mAtk":
					d.MagicBonus = val
				case "#rEvas":
					d.Evasion = val
				default:
					d.Bonus = val
				}
			}
			for _, m := range e.Mul {
				raw := strings.TrimSpace(m.Raw)
				if raw == "" {
					raw = m.Value
				}
				factor, err := strconv.ParseFloat(raw, 64)
				if err != nil || !finitePositive(factor) {
					return errors.New("invalid mastery multiplier")
				}
				switch m.Stat {
				case "pAtk":
					d.Factor = factor
				case "mAtk":
					d.MagicFactor = factor
				case "mAtkSpd":
					d.PoleSpeed = factor
					d.PolePenalty = e.Sub.Value
				}
			}
			if (d.ID == 141 || d.ID == 249 || d.ID == 250) && d.Factor == 0 {
				return errors.New("missing weapon multiplier")
			}
			if (d.ID == 249 || d.ID == 250) && (d.MagicFactor == 0 || d.PoleSpeed == 0) {
				return errors.New("missing magic multiplier")
			}
			if !finitePositive(d.Bonus) {
				return errors.New("invalid mastery bonus")
			}
			return nil
		case 147, 217, 232:
			stat, kind := "mDef", ""
			switch d.ID {
			case 217:
				stat, kind = "pAtk", "SWORD,BLUNT"
			case 232:
				stat, kind = "pDef", "HEAVY"
			}
			if d.Mode != "P" || e.Name != "Buff" || e.Add.Stat != stat || e.Add.Using.Kind != kind {
				return errors.New("unexpected fighter mastery")
			}
			ref := strings.TrimSpace(e.Add.Value)
			if ref == "" {
				ref = e.Add.Nested
			}
			value, err := d.scalar(ref)
			if err != nil || !finitePositive(value) {
				return errors.New("invalid fighter mastery bonus")
			}
			d.Bonus = value
			return nil
		case 146, 150, 251, 252, 253, 294:
			if e.Name != "Buff" {
				continue
			}
			ref := strings.TrimSpace(e.Add.Value)
			if ref == "" {
				ref = e.Add.Nested
			}
			if d.ID == 150 && len(e.Mul) == 1 {
				ref = e.Mul[0].Raw
			}
			val, err := d.scalar(ref)
			if err != nil {
				return err
			}
			d.Bonus = val
			d.ArmorCasting, d.ArmorSpeed, d.ArmorRegen = 1, 1, 1
			if d.ID == 252 || d.ID == 253 {
				for _, m := range e.Mul {
					v, err := d.scalar(m.Value)
					if err != nil {
						return err
					}
					switch m.Stat {
					case "pAtkSpd":
						d.ArmorSpeed = v
					case "mAtkSpd":
						d.ArmorCasting = v
					case "regMp":
						d.ArmorRegen = v
					}
				}
			}
			return nil
		case 226:
			if e.Name != "Relax" || e.Ticks <= 0 || e.Add.Stat != "regHp" || d.Cost <= 0 {
				return errors.New("invalid Relax")
			}
			var err error
			d.Drain, err = d.scalar(e.Power)
			if err != nil {
				return err
			}
			d.Bonus, err = d.scalar(e.Add.Value)
			d.Period = time.Duration(e.Ticks) * 666 * time.Millisecond
			return err
		case 295:
			if e.Sub.Stat != "damageZoneVuln" {
				return errors.New("invalid Iron Body")
			}
			var err error
			d.Bonus, err = d.scalar(e.Sub.Raw)
			return err
		case 1216:
			if e.Name != "Heal" {
				continue
			}
			power, err := strconv.ParseFloat(e.Power, 64)
			if err != nil || !finitePositive(power) || d.Hit <= 0 || d.Delay <= 0 || d.Initial < 0 || d.Cost <= 0 {
				return errors.New("invalid Self Heal")
			}
			d.Bonus = power
			return nil
		case 1001:
			if e.Name != "ManaDamOverTime" {
				continue
			}
			for dst, ref := range map[*float64]string{&d.Drain: e.Power, &d.Bonus: e.Add.Value} {
				for _, tbl := range d.Tables {
					if tbl.Name == ref && len(strings.Fields(tbl.Values)) > 0 {
						idx := max(1, d.DisplayLevel) - 1
						if int(idx) >= len(strings.Fields(tbl.Values)) {
							return errors.New("invalid skill level")
						}
						*dst, _ = strconv.ParseFloat(strings.Fields(tbl.Values)[idx], 64)
					}
				}
				if !finitePositive(*dst) {
					return errors.New("invalid Soul Cry table")
				}
			}
			d.Period = time.Duration(e.Ticks) * 666 * time.Millisecond
			if d.Period <= 0 || d.Initial <= 0 || e.Add.Stat != "pAtk" {
				return errors.New("invalid Soul Cry")
			}
			return nil
		case 214, 118, 163:
			if e.Name != "Buff" {
				continue
			}
			if len(e.Mul) == 0 {
				return errors.New("missing passive multiplier")
			}
			v, err := strconv.ParseFloat(e.Mul[0].Value, 64)
			if err != nil || !finitePositive(v) {
				return errors.New("invalid starting passive")
			}
			d.Bonus = v
			return nil
		}
	}
	switch d.ID {
	case 147, 217, 232, 146, 150, 251, 252, 253, 294, 141, 142, 244, 249, 250, 1216, 1001, 214, 118, 163:
		return fmt.Errorf("missing effect for %d", d.ID)
	}
	return nil
}

func (d skillDefinition) scalar(ref string) (float64, error) {
	for _, tbl := range d.Tables {
		if tbl.Name != ref {
			continue
		}
		values := strings.Fields(tbl.Values)
		if d.DisplayLevel < 1 || int(d.DisplayLevel) > len(values) {
			return 0, fmt.Errorf("skill %d rank %d missing", d.ID, d.DisplayLevel)
		}
		ref = values[d.DisplayLevel-1]
		break
	}
	n, err := strconv.ParseFloat(ref, 64)
	if err != nil || !finitePositive(n) {
		return 0, fmt.Errorf("skill %d invalid value %q", d.ID, ref)
	}
	return n, nil
}
