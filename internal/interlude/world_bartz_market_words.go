package interlude

import (
	"strconv"
	"strings"
)

// MarketWords.item aliases are exact, normalized item phrases. They never
// expand the CT0 store's inventory or infer stock from the owner's bags.
func marketResource(key string) int32 {
	switch key {
	case "stem", "стемы", "стем", "стемов", "стебель", "стебли":
		return 1864
	case "varnish", "варниш", "варниша", "лак", "лака":
		return 1865
	case "suede", "замша", "замшу", "замши":
		return 1866
	case "animal skin", "animal skins", "шкуры", "шкура", "шкур", "шкурки", "скины", "шкуру", "шкурку", "шкурок", "шкурами", "шкурками", "шкурка", "шкуры животных":
		return 1867
	case "thread", "нитки", "нитка", "нитей", "ниток", "нить", "нити":
		return 1868
	case "iron ore", "железная руда", "железку", "железо", "железа", "ирон ор", "железную руду":
		return 1869
	case "coal", "уголь", "угля":
		return 1870
	case "charcoal", "древесный уголь", "древесного угля", "чаркоал":
		return 1871
	case "animal bone", "animal bones", "кости животных", "кость животного", "кость", "кости", "костей", "косточки", "бон", "боны":
		return 1872
	case "silver nugget", "серебро", "серебра":
		return 1873
	case "oriharukon ore", "орихарукон":
		return 1874
	case "сое", "soe", "свиток телепорта", "свиток возврата", "свитки возврата", "scroll of escape":
		return 736
	case "сор", "sor", "свиток воскрешения", "свитки воскрешения", "scroll of resurrection":
		return 737
	case "wooden arrow", "wooden arrows", "деревянная стрела", "деревянные стрелы", "стрелы нг":
		return 17
	}
	return 0
}

var marketShotNames = map[string]string{
	"ss": "SoulShots", "сс": "SoulShots", "soulshot": "SoulShots", "soulshots": "SoulShots", "соски": "SoulShots", "сосок": "SoulShots", "души": "SoulShots",
	"sps": "SpiritShot", "спс": "SpiritShot", "spiritshot": "SpiritShot", "спиритшот": "SpiritShot", "спиритшоты": "SpiritShot",
	"bsps": "BlessedSpiritShot", "bss": "BlessedSpiritShot", "бспс": "BlessedSpiritShot", "бсс": "BlessedSpiritShot", "blessed spiritshot": "BlessedSpiritShot", "благословенные спиритшоты": "BlessedSpiritShot",
}

var marketGrades = map[string]string{
	"ng": "NONE", "нг": "NONE", "no grade": "NONE", "без грейда": "NONE",
	"d": "D", "д": "D", "c": "C", "ц": "C", "b": "B", "б": "B", "a": "A", "а": "A", "s": "S",
	"с": "CS", // Cyrillic с can mean either C or S. Resolve against every row.
}

// A recognized query is authoritative even on a miss. In particular,
// "spiritshot" must never fall through to a substring of "blessed spiritshot".
func marketWordMatch(key string, id int32, d itemDef) (bool, bool) {
	if n, err := strconv.ParseUint(key, 10, 31); err == nil {
		return int32(n) == id, true
	}
	if resource := marketResource(key); resource != 0 {
		return resource == id, true
	}
	if !strings.HasSuffix(key, " no grade") && strings.HasSuffix(key, " grade") {
		key = strings.TrimSuffix(key, " grade")
	}
	name, grade := key, ""
	if marketShotNames[name] == "" {
		for suffix, g := range marketGrades {
			base, ok := strings.CutSuffix(key, suffix)
			if ok && marketShotNames[strings.TrimSuffix(base, " ")] != "" {
				name, grade = strings.TrimSuffix(base, " "), g
				break
			}
		}
	}
	handler := marketShotNames[name]
	if handler == "" {
		// Reject unsupported suffixes, even if a custom label includes one.
		for prefix := range marketShotNames {
			if strings.HasPrefix(key, prefix+" ") {
				return false, true
			}
		}
		return false, false
	}
	actual := d.grade
	if actual == "" {
		actual = "NONE"
	}
	if actual != "NONE" && shotGrade[actual] == 0 {
		return false, true
	}
	return d.handler == handler && (grade == "" || actual == grade || grade == "CS" && (actual == "C" || actual == "S")), true
}
