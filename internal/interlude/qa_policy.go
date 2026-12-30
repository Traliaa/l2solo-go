package interlude

import (
	"fmt"
	"hash/fnv"
	"strings"
	"time"
)

type qaPath struct {
	login, name                   string
	starter, first, second, quest int32
}

var qaPaths = [...]qaPath{
	{"qa_human_1", "QAHuman1", 0, 4, 5, 402},
	{"qa_elf_1", "QAElf1", 18, 19, 20, 406},
	{"qa_darkelf_1", "QADarkElf1", 31, 32, 33, 410},
	{"qa_orc_1", "QAOrc1", 44, 45, 46, 414},
	{"qa_dwarf_1", "QADwarf1", 53, 56, 57, 418},
}

func (r qaPath) accepts(class int32) bool {
	return class == r.starter || class == r.first || class == r.second
}

const qaLimit = 3
const qaInterval = 5 * time.Minute

// Compare completed commissions before their consumable inputs. A hand-in
// removes trophies, and the Orc blood stack can reset on a leader spawn.
type qaGoal struct {
	completed, accepted, collected int32
	target                         int32
	proof                          bool
}

func (g qaGoal) advances(old qaGoal) bool {
	// Smith markers 3127, 3129 and 3135 follow the order in smithObjective.
	if g.target != old.target {
		return g.target > old.target
	}
	if g.proof != old.proof {
		return g.proof
	}
	if g.completed != old.completed {
		return g.completed > old.completed
	}
	return g.accepted > old.accepted || g.collected > old.collected
}

// Only the current profession objective counts. No XP, money or unrelated
// loot can extend a transfer window. Counts come from committed quest state.
func qaObjective(quest, stage int32, count func(int32) int32) qaGoal {
	var g qaGoal
	switch quest {
	case 211, 212, 217, 218, 219, 220, 223, 226, 229:
		return qaTrialItems(quest, stage, count)
	case 216:
		if stage == 6 {
			g.completed = min(7, count(3139))
			g.collected = min(80, count(1458))
		}
		if stage == 5 {
			switch {
			case count(3127) > 0:
				g.target, g.collected = 3127, min(30, count(3128))
			case count(3129) > 0:
				g.target = 3129
				for id := int32(3130); id <= 3133; id++ {
					g.collected += min(70, count(id))
				}
			case count(3135) > 0:
				g.target, g.collected = 3135, min(70, count(3136))
			}
		}
	case 221:
		switch {
		case stage == 1 && count(3264) > 0:
			g.target = 3264
			g.collected = min(20, count(3265)) + min(10, count(3266))
		case stage == 8:
			g.completed = min(1, count(3030))
			g.collected = min(10, count(1458))
		case stage == 7:
			g.collected = min(20, count(3273)) + min(10, count(3274)) + min(10, count(3275))
		}
	case 231:
		if stage == 1 && count(2875) > 0 {
			g.target = 2875
			g.collected = min(10, count(2876)) + min(10, count(2877)) + min(10, count(2878))
		}
	case 402:
		if count(1161) > 0 {
			return qaGoal{proof: true}
		}
		if stage != 1 {
			return g
		}
		for i := int32(0); i < 6; i++ {
			if count(1162+i) > 0 {
				g.completed++
				continue
			}
			mark := 1168 + 2*i
			if count(mark) > 0 {
				g.accepted++
				g.collected += count(mark + 1)
			}
		}
	case 406:
		switch stage {
		case 1:
			g.collected = count(1205)
		case 4:
			g.collected = count(1206)
		}
	case 410:
		switch stage {
		case 1:
			g.collected = count(1238)
		case 4:
			g.collected = count(1241) + count(1242)
		}
	case 414:
		switch stage {
		case 1:
			g.completed, g.collected = count(1580), count(1578)
		case 3:
			g.collected = count(1591)
		case 6:
			g.collected = count(8544)
		}
	case 418:
		switch stage {
		case 1:
			g.collected = count(1636) + count(1637)
		case 5:
			g.collected = count(1640)
		}
	}
	return g
}

type qaProgress struct {
	goal                       qaGoal
	level, class, quest, stage int32
	xp                         int64
}

func (p qaProgress) key(actor int32, reason string) string {
	return fmt.Sprintf("w1/%d/%d/%d/%d/%s", actor, p.class, p.quest, p.stage, reason)
}

type qaWatch struct {
	misses   map[qaCommand]int
	last     qaProgress
	deadline time.Time
	attempts int
}

// Movement, changing targets and XP while overdue for transfer cannot
// indefinitely hide a stuck course. Count consecutive windows, not ticks.
func (w *qaWatch) observe(now time.Time, r qaPath, p qaProgress) (string, bool) {
	if !r.accepts(p.class) {
		return "unexpected_class", true
	}
	if p.level >= 50 {
		if p.class != r.second {
			return "missing_transfer", true
		}
		return "complete", true
	}
	overdue := p.class == r.starter && p.level >= 20 || p.class == r.first && p.level >= 40
	changed := w.deadline.IsZero() || p.class != w.last.class || p.quest != w.last.quest || p.stage != w.last.stage
	if changed || p.goal.advances(w.last.goal) || !overdue && p.level > w.last.level {
		*w = qaWatch{last: p, deadline: now.Add(qaInterval)}
		return "progress", false
	}
	if now.Before(w.deadline) {
		return "", false
	}
	w.deadline = now.Add(qaInterval)
	grew := p.xp > w.last.xp
	// Keep the high-water mark across unsuccessful windows, including
	// repeated consumption and re-collection of the same stack.
	w.last.xp = p.xp
	if !overdue && grew {
		w.attempts = 0
		return "progress", false
	}
	w.attempts++
	if overdue {
		return "transfer_stalled", w.attempts >= qaLimit
	}
	return "no_progress", w.attempts >= qaLimit
}

type qaGaps struct{ first, second error }

func (g qaGaps) required(r qaPath, p qaProgress) error {
	if p.level >= 50 {
		return nil
	} // observe enforces the final class even on readmission.
	if p.class == r.starter && p.level >= 19 {
		return g.first
	}
	if p.class == r.first && p.level >= 35 {
		return g.second
	}
	return nil
}

// Store only non-dialogue metadata. Normalize the transient NPC object ID.
type qaCommand struct {
	npc         int32
	ordinal     int
	kind        string
	fingerprint uint64
}

func qaMissing(npc int32, index int, cmd string) qaCommand {
	kind := "other"
	if strings.HasPrefix(cmd, "npc_") {
		_, cmd, _ = strings.Cut(strings.TrimPrefix(cmd, "npc_"), "_")
	}
	switch verb, _, _ := strings.Cut(cmd, " "); verb {
	case "Script", "Buy", "Sell", "SkillList", "showTeleports", "teleport":
		kind = verb
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(cmd))
	return qaCommand{npc, index + 1, kind, h.Sum64()}
}

func (w *qaWatch) miss(c qaCommand) (int, bool) {
	if w.misses == nil {
		w.misses = make(map[qaCommand]int)
	}
	w.misses[c]++
	n := w.misses[c]
	return n, n >= qaLimit
}
