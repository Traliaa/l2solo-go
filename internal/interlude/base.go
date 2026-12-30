package interlude

// CT0 BaseStat, FuncMax{Hp,Mp,Cp}Mul, Creature.getMaxLoad and
// GameTimeTaskManager from the supplied Living Worlds source. See NOTICE.
import (
	"encoding/xml"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"
)

type bonusRow struct {
	Index *int32  `xml:"value,attr"`
	Bonus float64 `xml:"bonus,attr"`
}

func bonuses(rows []bonusRow) ([100]float64, error) {
	var table [100]float64
	for _, row := range rows {
		if row.Index == nil || *row.Index < 0 || *row.Index >= 100 || !finitePositive(row.Bonus) || table[*row.Index] != 0 {
			return table, errors.New("invalid or duplicate stat bonus")
		}
		table[*row.Index] = row.Bonus
	}
	return table, nil
}

// Level-one characters, before equipment or passive skill modifiers.
func (p *gamePack) applyBonuses(root string) error {
	r := p.classes
	path := filepath.Join(root, "data", "stats", "statBonus.xml")
	var list struct {
		STR     []bonusRow `xml:"STR>stat"`
		DEX     []bonusRow `xml:"DEX>stat"`
		INT     []bonusRow `xml:"INT>stat"`
		WIT     []bonusRow `xml:"WIT>stat"`
		XMLName xml.Name   `xml:"list"`
		CON     []bonusRow `xml:"CON>stat"`
		MEN     []bonusRow `xml:"MEN>stat"`
	}
	err := readDataXML(path, &list)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	con, err := bonuses(list.CON)
	if err != nil {
		return fmt.Errorf("%s CON: %w", path, err)
	}
	men, err := bonuses(list.MEN)
	if err != nil {
		return fmt.Errorf("%s MEN: %w", path, err)
	}
	m := &statMods{con: con, men: men}
	for dst, rows := range map[*[100]float64][]bonusRow{&m.str: list.STR, &m.dex: list.DEX, &m.intel: list.INT, &m.wit: list.WIT} {
		*dst, err = bonuses(rows)
		if err != nil {
			return err
		}
	}
	p.mods = m
	for _, base := range starters {
		t := r[base.class]
		if err := t.applyStatMods(m); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		r[t.class] = t
	}
	return nil
}

func (t *template) applyStatMods(m *statMods) error {
	con, men := &m.con, &m.men
	t.mods = m
	if t.con < 0 || t.con >= 100 || t.men < 0 || t.men >= 100 || con[t.con] == 0 || men[t.men] == 0 {
		return fmt.Errorf("missing CON or MEN bonus for class %d", t.class)
	}
	t.hp = math.Trunc(t.hp * con[t.con])
	t.mp = math.Trunc(t.mp * men[t.men])
	t.cp = math.Trunc(t.cp * con[t.con])
	load := math.Floor(69000 * con[t.con])
	if !finitePositive(t.hp) || !finitePositive(t.mp) || t.cp > math.MaxInt32 || !finitePositive(load) {
		return fmt.Errorf("invalid attributes for class %d", t.class)
	}
	t.maxLoad = int32(load)
	return nil
}

func midnight(now time.Time) time.Time {
	y, m, d := now.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, now.Location())
}
func gameMinutes(reference, now time.Time) int32 {
	const msPerTick = 100
	const ticksPerDay = 24 * 60 * 60 * 10 / 6
	ticks := (now.UnixMilli() - reference.UnixMilli()) / msPerTick
	return int32(ticks % ticksPerDay / msPerTick)
}

type statMods struct{ con, men, str, dex, intel, wit [100]float64 }

func factor(tbl *[100]float64, i int32) float64 {
	if i < 0 || i >= 100 || tbl[i] == 0 {
		return 1
	}
	return tbl[i]
}
func (m *statMods) conAt(i int32) float64 {
	if m == nil {
		return 1
	}
	return factor(&m.con, i)
}
func (m *statMods) dexAt(i int32) float64 {
	if m == nil {
		return 1
	}
	return factor(&m.dex, i)
}
func accuracy(dex, level int32, hit float64) int32 {
	return int32(math.Round(math.Sqrt(float64(dex))*6 + float64(level) + hit))
}

// BaseStat and the default Func*Mod functions at the current character level.
func (t *template) calculate(hit float64, baseSpeed int32) {
	t.atkSpeedRatio = 1
	m := t.mods
	if m == nil {
		return
	}
	level := max(t.level, 1)
	levelMod := float64(89+level) / 100
	dex := m.dexAt(t.dex)
	t.mpFactor = 1
	casting := 1.0
	physical := 1.0
	if t.enchantSpeed > 0 {
		physical *= t.enchantSpeed
	}
	weaponFactor, magicFactor := 1.0, 1.0
	var magicBonus, magicDefBonus float64
	var wards elements
	magicMastery := 1.0
	var attackBonus, armorBonus, evasionBonus float64
	critical := 1.0
	var runBonus int32
	t.pass.blow, t.pass.magicCost, t.pass.reuse = 1, 1, 1
	t.pass.poleBonus, t.pass.manaCharge = 0, 0
	t.pass.masterySelector, t.pass.masteryMultiplier = 0, 1
	for _, s := range t.skills {
		for _, op := range s.passive {
			if !op.enabled(t) {
				continue
			}
			v := op.value
			switch op.stat {
			case "skillCritical":
				t.pass.masterySelector += int32(v)
			case "mAtk":
				magicMastery *= v
			case "fireRes":
				wards[0] += int32(v)
			case "waterRes":
				wards[1] += int32(v)
			case "windRes":
				wards[2] += int32(v)
			case "earthRes":
				wards[3] += int32(v)
			case "darkRes":
				wards[5] += int32(v)
			case "pAtk":
				attackBonus += v
			case "pDef":
				armorBonus += v
			case "atkCountMax":
				t.pass.poleBonus += int32(v)
			case "mReuse":
				t.pass.reuse *= v
			case "pAtkRange":
				t.reach += int32(v)
			case "rEvas":
				evasionBonus += v
			case "accCombat":
				hit += v
			case "critDmgAdd":
				t.critAdd += v
			case "runSpd":
				runBonus += int32(v)
			case "mAtkSpd":
				casting *= v
			case "pAtkSpd":
				physical *= v
			case "critRate":
				critical *= v
			case "blowRate":
				t.pass.blow *= v
			case "danceMpConsumeRate":
				t.pass.rhythm = v
			case "magicalMpConsumeRate":
				t.pass.magicCost *= v
			case "regHp":
				t.pass.hpRegen += v
			case "manaCharge":
				t.pass.manaCharge += v
			case "regMp":
				if op.multiply {
					t.mpFactor *= v
				} else {
					t.pass.mpRegen += v
				}
			}
		}
		switch s.ID {
		case 146, 147:
			magicDefBonus += s.Bonus
		case 232:
			if t.heavyArmor {
				armorBonus += s.Bonus
			}
		case 217:
			if t.swordOrBlunt {
				attackBonus += s.Bonus
			}
		case 294:
			if t.night {
				hit += s.Bonus
			}
		case 251, 252, 253:
			if s.ID == 251 && t.magicArmor || s.ID == 252 && t.lightArmor || s.ID == 253 && t.heavyArmor {
				armorBonus += s.Bonus
				casting *= s.ArmorCasting
				physical *= s.ArmorSpeed
				t.mpFactor *= s.ArmorRegen
			}
		case 249, 250:
			magicFactor, magicBonus = s.MagicFactor, s.MagicBonus
			if t.pole {
				casting *= s.PoleSpeed
				hit -= s.PolePenalty
			}
			fallthrough
		case 141:
			weaponFactor = s.Factor
			attackBonus += s.Bonus
		case 142, 244:
			armorBonus += s.Bonus
			if t.lightArmor {
				evasionBonus += s.Evasion
			}
		case 214:
			if t.magicArmor {
				t.mpFactor *= s.Bonus
			}
		case 118:
			if !t.magicArmor {
				physical *= s.Bonus
			}
		case 163:
			if !t.magicArmor {
				casting *= s.Bonus
			}
		}
	}
	t.attack = float64(t.pAtk) * factor(&m.str, t.str) * levelMod
	t.magic = float64(t.mAtk) * math.Pow(factor(&m.intel, t.intel), 2) * (levelMod * levelMod)
	// CT0 FuncPDefMod (1), StatFunction.MUL (20), then ADD (30).
	t.defence = float64(t.pDef) * levelMod
	magicDef := float64(t.mDef) * factor(&m.men, t.men) * levelMod
	t.run = scaledRun(t.run, t.boosts)
	for _, a := range t.stances {
		v := a.spec
		t.traits.applyStance(v)
		if v.mastery > 0 {
			t.pass.masteryMultiplier *= v.mastery
		}
		if v.reflect > 0 {
			t.traits.reflect = v.reflect
		}
		t.critAdd += v.critical
		if v.speed > 0 {
			physical *= v.speed
		}
		if t.pole {
			hit += v.pole
		}
		if v.run > 0 {
			t.run = int32(float64(t.run) * v.run)
			t.defence *= v.pDef
			magicDef *= v.mDef
			hit -= v.accuracy
		}
		if v.magic > 0 {
			t.magic *= v.magic
		}
		if v.cast > 0 {
			casting *= v.cast
		}
		if v.mp > 0 {
			t.pass.magicCost *= v.mp
		}
		if v.reuse > 0 {
			t.pass.reuse *= v.reuse
		}
	}
	spirit := t.spiritStats()
	t.traits.reactions = spirit.reactions
	t.focus = spirit.focus
	critical *= spirit.criticalRate
	t.pass.blow *= spirit.blowRate
	t.traits.lion = spirit.lion
	t.traits.mirrorPhys, t.traits.mirrorMagic = spirit.mirrorPhys, spirit.mirrorMagic
	t.traits.cancel = spirit.cancel

	t.traits.fire = spirit.fire
	for i, id := range [...]int32{306, 307, 308, 309} {
		wards[i] += int32(t.boosts[id].amount)
	}
	wards[5] += int32(t.boosts[270].amount)
	t.applyProtections(spirit.fireRes, wards)
	t.traits.criticalDamage = spirit.criticalDamage
	if t.boosts[363].id == 363 {
		t.mpFactor *= 1.2
	}
	if t.boosts[366].id == 366 {
		t.run /= 2
	}
	if t.boosts[1364].id == 1364 {
		t.traits.criticalDamage *= 1.35
	}
	if t.boosts[1365].id == 1365 {
		t.magic *= 1.75
	}
	switch {
	case t.boosts[1355].id == 1355:
		t.magic *= 1.2
		magicDef *= 1.2
		casting *= 1.2
		t.mpFactor *= 1.2
		t.run = int32(float64(t.run) * .8)
		t.traits.prophecy = true
	case t.boosts[1356].id == 1356:
		t.attack *= 1.1
		t.defence *= 1.2
		hit += 4
		physical *= 1.2
		t.run = int32(float64(t.run) * .9)
		t.traits.prophecy = true
	case t.boosts[1357].id == 1357:
		hit += 4
		evasionBonus += 4
		physical *= 1.2
		t.traits.prophecy = true
		t.focus.rate[2] = positionFactor(t.focus.rate, 1.2) * 1.2
		t.focus.damage[2] = positionFactor(t.focus.damage, 1.2) * 1.2
	case victoryChant(t.boosts):
		t.attack *= 1.1
		t.defence *= 1.2
		critical *= 1.2
		hit += 4
		physical *= 1.2
		casting *= 1.2
		t.traits.criticalDamage *= 1.2
		t.magic *= 1.2
		magicDef *= 1.2
		t.run = int32(float64(t.run) * .8)
		t.traits.victory = true
	}
	if t.boosts[1413].id == 1413 {
		t.pass.mpRegen += 20
		casting *= 1.2
		magicDef *= 1.3
		t.magic *= 1.3
		t.pass.magicCost *= .8
	}
	t.run = int32(float64(t.run) * spirit.run)
	t.run += runBonus + spirit.runAdd
	physical *= spirit.speed
	for _, h := range t.boosts {
		switch h.stat {
		case "mDef":
			magicDef *= h.amount
		case "accCombat":
			hit += h.amount
		case "critDmg":
			t.traits.criticalDamage *= h.amount
		case "pDef":
			t.defence *= h.amount
		case "pAtk":
			t.attack *= h.amount
		case "mAtk":
			t.magic *= h.amount
		case "pAtkSpd":
			if h.id != 297 || t.pass.weapon == "DUAL" {
				physical *= h.amount
			}
		case "mAtkSpd":
			casting *= h.amount
		case "critRate":
			critical *= h.amount
		case "vengeance":
			armorBonus += 5400
			magicDefBonus += 4050
		case "armorCrush":
			t.defence *= h.amount
			magicDef *= h.amount
		case "rEvas":
			evasionBonus += h.amount
		case "runSpd":
			t.run += int32(h.amount)
		}
	}
	t.magic = t.magic*magicFactor*magicMastery + magicBonus
	t.traits.magic = t.magic
	t.attack = t.attack*spirit.attack*weaponFactor + attackBonus + t.soul + spirit.attackAdd
	if spirit.rangeAdd != 0 {
		t.reach = max(0, t.reach+spirit.rangeAdd)
	}
	t.pAtk, t.mAtk = int32(t.attack), int32(t.magic)
	t.pSpeed = int32(math.Round(float64(t.pSpeed) * dex * physical))
	if spirit.speed > 1 {
		t.pSpeed = min(t.pSpeed, 1500)
	}
	if baseSpeed > 0 {
		t.atkSpeedRatio = float64(float32(1.1 * float64(t.pSpeed) / float64(baseSpeed)))
	}
	t.mSpeed = int32(math.Round(float64(t.mSpeed) * casting * factor(&m.wit, t.wit)))
	t.crit = int32(math.Round(float64(t.crit)*dex*10*critical+t.enchantFocus)) + spirit.crit
	t.accuracy, t.evasion = accuracy(t.dex, level, hit), accuracy(t.dex, level, 0)
	t.accuracy += spirit.accuracy
	t.evasion += int32(evasionBonus) + spirit.evasion
	t.defence *= spirit.defence
	t.defence += armorBonus
	for _, a := range t.stances {
		t.defence += a.spec.armor
	}
	if spirit.crit > 0 {
		t.crit = min(t.crit, 500)
	}
	if spirit.run > 1 || spirit.runAdd > 0 {
		t.run = min(t.run, 250)
	}
	if spirit.evasion > 0 {
		t.evasion = min(t.evasion, 250)
	}
	t.pDef = int32(t.defence)
	t.mDef = int32(magicDef*spirit.magicDef + magicDefBonus)
}
