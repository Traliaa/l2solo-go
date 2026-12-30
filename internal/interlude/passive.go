package interlude

import (
	"encoding/xml"
	"fmt"

	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// CT0 0.1.27. Only complete reviewed Buff layouts are teachable. Every
// value (including the multipliers) is read from the selected skill rank.
var passiveLayouts = map[int32]string{
	285: "+manaCharge", 428: "*danceMpConsumeRate", 164: "*mReuse", 216: "+pAtk/POLE +atkCountMax/POLE",
	113: "+pAtkRange/BOW", 137: "*critRate", 144: "+pAtk/DUAL", 148: "+regHp/resting +regMp/resting",
	168: "*pAtkSpd", 169: "+runSpd", 171: "+regHp/running +regMp/running", 191: "+regMp",
	193: "+critDmgAdd", 198: "+rEvas", 205: "+pAtk/BLUNT", 208: "+pAtk/BOW", 209: "+pAtk/DAGGER",
	210: "+pAtk/FIST,DUALFIST", 211: "+maxHp", 212: "+regHp", 213: "+maxMp", 225: "+rEvas/running",
	227: "+pDef/LIGHT +rEvas/LIGHT", 228: "*mAtkSpd", 229: "+regMp", 231: "+pDef/HEAVY",
	233: "+pDef/LIGHT +rEvas/LIGHT", 234: "+pDef/MAGIC", 235: "+pDef/MAGIC",
	236: "+pDef/LIGHT *mAtkSpd/LIGHT *pAtkSpd/LIGHT *regMp/LIGHT",
	257: "+pAtk/SWORD,BLUNT", 258: "+pDef/LIGHT *mAtkSpd/LIGHT *pAtkSpd/LIGHT *regMp/LIGHT",
	259: "+pDef/HEAVY *mAtkSpd/HEAVY *pAtkSpd/HEAVY",
	290: "+pAtk/hp30", 291: "+pDef/hp30", 293: "+pAtk/lrhand +accCombat/lrhand",
	316: "=shieldDefAngle", 319: "+runSpd/LIGHT +accCombat/LIGHT",
	330: "+skillCritical", 331: "+skillCritical",
	429: "+pDef/HEAVY *sDef", 430: "+pAtk/SWORD,BLUNT,POLE,DUAL,DUALFIST *maxCp",
	431: "+pAtk/BOW +pAtkRange/BOW", 432: "+pAtk/DAGGER *blowRate",
	433: "+fireRes +windRes +waterRes +earthRes *mAtk", 434: "+darkRes *mAtk",
	435: "+pDef/LIGHT *mAtkSpd/LIGHT +pDef/MAGIC *mAtkSpd/MAGIC *magicalMpConsumeRate/MAGIC",
	436: "*magicalMpConsumeRate", 1297: "+regMp/moving +regMp/standing",
}

type passiveOp struct {
	multiply   bool
	stat, when string
	weapons    []string
	value      float64
}

// Keep the order and nesting of stat conditions in both source formats.
type passiveNode struct {
	Tag      xml.Name          `xml:"-"`
	Attrs    map[string]string `xml:"-"`
	Text     string            `xml:",chardata"`
	Children []passiveNode     `xml:",any"`
}

func (n *passiveNode) UnmarshalXML(dec *xml.Decoder, start xml.StartElement) error {
	type raw passiveNode
	n.Tag = start.Name
	n.Attrs = make(map[string]string, len(start.Attr))
	for _, a := range start.Attr {
		n.Attrs[a.Name.Local] = a.Value
	}
	return dec.DecodeElement((*raw)(n), &start)
}
func readPassiveLayouts(root string) (map[int32][]passiveNode, error) {
	out := map[int32][]passiveNode{}
	for _, lo := range []int{100, 200, 300, 400, 1200, 1300} {
		file := filepath.Join(root, "data/stats/skills", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
		var batch struct {
			Skills []struct {
				ID      int32         `xml:"id,attr"`
				Effects []passiveNode `xml:"effects>effect"`
			} `xml:"skill"`
		}
		if err := readDataXML(file, &batch); err != nil {
			return nil, err
		}
		for _, d := range batch.Skills {
			if d.ID == 340 || isVortex(d.ID) {
				if err := checkRepeatedStats(d.ID, d.Effects); err != nil {
					return nil, err
				}
			}
			if passiveLayouts[d.ID] == "" {
				continue
			}
			if len(d.Effects) != 1 || d.Effects[0].Attrs["name"] != "Buff" || out[d.ID] != nil {
				return nil, fmt.Errorf("invalid passive %d", d.ID)
			}
			out[d.ID] = d.Effects[0].Children
		}
	}
	return out, nil
}
func (d *skillDefinition) bindPassive(effects []passiveNode) error {
	want := strings.Fields(passiveLayouts[d.ID])
	ranks, err := strconv.Atoi(d.Ranks)
	if err != nil || d.DisplayLevel < 1 || int(d.DisplayLevel) > ranks || d.Mode != "P" || d.TargetKind != "SELF" || len(want) == 0 || len(effects) != len(want) {
		return fmt.Errorf("invalid passive %d/%d", d.ID, d.DisplayLevel)
	}
	for i, e := range effects {
		op := map[string]string{"add": "+", "mul": "*", "set": "="}[e.Tag.Local]
		stat := e.Attrs["stat"]
		ref := strings.TrimSpace(e.Text)
		when := ""
		for _, c := range e.Children {
			if c.Tag.Local == "value" && ref == "" {
				ref = strings.TrimSpace(c.Text)
				continue
			}
			if when != "" {
				return fmt.Errorf("duplicate passive condition %d", d.ID)
			}
			switch c.Tag.Local {
			case "using":
				if len(c.Attrs) == 1 {
					when = c.Attrs["kind"]
				}
			case "player":
				if len(c.Attrs) == 1 {
					for k, v := range c.Attrs {
						if v == "true" {
							when = k
						} else if k == "hp" && v == "30" {
							when = "hp30"
						}
					}
				}
			case "and":
				if len(c.Children) == 2 && len(c.Children[0].Attrs) == 1 && len(c.Children[1].Attrs) == 1 && c.Children[0].Tag.Local == "using" && c.Children[0].Attrs["kind"] == "SWORD,BLUNT" && c.Children[1].Tag.Local == "using" && c.Children[1].Attrs["slot"] == "lrhand" {
					when = "lrhand"
				}
			}
			if when == "" {
				return fmt.Errorf("unknown passive condition %d %s", d.ID, c.Tag.Local)
			}
		}
		sig := op + stat
		if when != "" {
			sig += "/" + when
		}
		if sig != want[i] {
			return fmt.Errorf("unexpected passive %d operation %s", d.ID, sig)
		}
		value, err := d.scalar(ref)
		if err != nil {
			return err
		}
		if stat == "atkCountMax" && (ranks != 45 || d.DisplayLevel <= 8 && value != 5 || d.DisplayLevel >= 9 && value != 10) {
			return fmt.Errorf("unexpected CT0 polearm target bonus %d/%d", d.ID, d.DisplayLevel)
		}
		if stat == "skillCritical" && (ranks != 1 || value != 2) {
			return fmt.Errorf("unexpected CT0 mastery selector for %d", d.ID)
		}
		v := passiveOp{multiply: op == "*", stat: stat, when: when, value: value}
		if strings.Contains(when, ",") {
			v.weapons = strings.Split(when, ",")
		}
		d.passive = append(d.passive, v)
	}
	return nil
}

type passiveState struct {
	poleBonus                                            int32
	rhythm                                               float64
	masterySelector                                      int32
	masteryMultiplier                                    float64
	shield                                               bool
	currentHP                                            float64
	weapon                                               string
	twoHand, lowHP, moving, running, resting             bool
	manaCharge, reuse, hpRegen, mpRegen, magicCost, blow float64
}

func (v passiveOp) enabled(t *template) bool {
	switch v.when {
	case "":
		return true
	case "MAGIC":
		return t.magicArmor
	case "LIGHT":
		return t.lightArmor
	case "HEAVY":
		return t.heavyArmor
	case "resting":
		return t.pass.resting
	case "moving":
		return t.pass.moving
	case "running":
		return t.pass.running
	case "standing":
		return !t.pass.moving && !t.pass.resting
	case "hp30":
		return t.pass.lowHP
	case "lrhand":
		return t.pass.twoHand && t.swordOrBlunt
	}
	return v.when == t.pass.weapon || slices.Contains(v.weapons, t.pass.weapon)
}

// Skills belong to the shared pack. Adjust only this cast, keeping initial MP intact.
func (t template) castDefinition(d skillDefinition) skillDefinition {
	if song(d.ID) {
		return t.songDefinition(d)
	}
	rate, delay := t.songRates(d)
	if d.MagicKind == "1" {
		if t.pass.magicCost > 0 {
			rate *= t.pass.magicCost
		}
		if d.StaticReuse != "true" && t.pass.reuse > 0 {
			delay *= t.pass.reuse
		}
	}
	magic := rate != 1
	blow := d.Attack != nil && d.Attack.blow > 0 && t.pass.blow > 0 && t.pass.blow != 1
	reuse := delay != 1
	if reuse {
		d.Delay = int32(float64(d.Delay) * delay)
	}
	if magic {
		d.Cost = int32(float64(d.Cost) * rate)
	}
	if d.Attack != nil && (magic || blow || reuse) {
		w := *d.Attack
		if reuse && !groundMagic(w.id) {
			w.reuse = int32(float64(w.reuse) * delay)
		}
		if magic {
			w.cost = int32(float64(w.cost) * rate)
		}
		if blow {
			w.blow *= t.pass.blow
		}
		d.Attack = &w
	}
	return d
}

// CT0 0.1.27 Formulas.calcSkillMastery. Both XML passives add 2,
// which selects neither stat. The patch has no class-specific overrides.
// Used for non-static fighter self skills. Never substitute class archetype
// for the selector or interpret 2 as a flat two percent chance.
func (t *template) masteryChance() float64 {
	if t.mods == nil {
		return 0
	}
	switch t.pass.masterySelector {
	case 1:
		return factor(&t.mods.str, t.str) * t.pass.masteryMultiplier
	case 4:
		return factor(&t.mods.intel, t.intel) * t.pass.masteryMultiplier
	}
	return 0
}
