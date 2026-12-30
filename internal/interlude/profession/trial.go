package profession

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

type node struct {
	Op   string
	Args []node
}
type Rules struct {
	Script                                                             string
	Rewards                                                            map[string]map[int]int
	Chances                                                            map[int]int
	Tables                                                             map[string][][]int
	Events                                                             map[string]node
	Summons                                                            []int
	AddStartNpc, AddTalkId, AddKillId, AddAttackId, RegisterQuestItems []int
}

func ReadRules(b []byte) (Rules, error) {
	var q Rules
	if err := json.Unmarshal(b, &q); err != nil {
		return Rules{}, err
	}
	if len(q.AddStartNpc) != 1 || q.Events["onTalk"].Op != "block" || q.Events["onEvent"].Op != "block" || q.Events["onKill"].Op != "block" {
		return Rules{}, fmt.Errorf("missing trial entry points")
	}
	return q, nil
}

type Progress struct {
	Stage    int
	Bag      map[int]int
	Vars     map[string]int
	Diamonds map[string]bool
}
type Request struct {
	Kind, Action                                                   string
	NPC, Class, Level, Weapon, Object, Player, ScriptValue, Summon int
	HP, MaxHP                                                      float64
	Pet                                                            bool
	Roll                                                           func(int) int
	// State of temporary NPCs/timers from the isolated world.
	World map[string]any
}
type Effect struct {
	Name string
	Args []any
}
type Transition struct {
	Foul *DuelFoul
	Progress
	World   map[string]any
	Page    string
	XP, SP  int
	Effects []Effect
}
type machine struct {
	q         *Rules
	e         Request
	out       Transition
	locals    map[string]any
	err       error
	stop, brk bool
	budget    int
}

func clone[K comparable, V any](m map[K]V) map[K]V {
	if m == nil {
		return make(map[K]V)
	}
	return maps.Clone(m)
}

// apply evaluates a trusted local rule set, without dispatching effects.
// Session adapters must verify object identity and the exact dialog link first.
func (q *Rules) apply(p Progress, e Request) (Transition, error) {
	race, first := firstClass(e.Class)
	allowed := false
	switch e.Kind {
	case "onTalk":
		allowed = slices.Contains(q.AddTalkId, e.NPC) && (p.Stage > 0 || slices.Contains(q.AddStartNpc, e.NPC))
	case "onEvent":
		allowed = e.Action != "" && slices.Contains(q.AddTalkId, e.NPC) && (p.Stage > 0 || slices.Contains(q.AddStartNpc, e.NPC))
	case "onAttack":
		allowed = p.Stage > 0 && slices.Contains(q.AddAttackId, e.NPC) && e.MaxHP > 0
	case "onDeath":
		allowed = q.Script == "Q00230_TestOfTheSummoner" && p.Stage > 0 && e.World["deathListener"] == e.Player && slices.Contains(q.AddAttackId, e.NPC)
	case "onKill":
		allowed = p.Stage > 0 && slices.Contains(q.AddKillId, e.NPC)
	}
	if !first || !allowed || p.Stage < 0 || e.Level < 1 || e.Player <= 0 || (e.Pet && e.Summon <= 0) {
		return Transition{}, fmt.Errorf("ineligible trial event")
	}
	m := machine{q: q, e: e, budget: 10000, locals: map[string]any{"player": "player", "attacker": "player", "event": e.Action, "npc": e.NPC, "isPet": e.Pet, "race": race}}
	m.out = Transition{Progress: Progress{p.Stage, clone(p.Bag), clone(p.Vars), clone(p.Diamonds)}, World: clone(e.World)}
	if q.Script == "Q00229_TestOfWitchcraft" {
		// Taking the sword before visiting Iker leaves the trial at stage 6.
		// Vasper must not restart the letter exchange on a second visit.
		if e.Kind == "onTalk" && e.NPC == 30417 && p.Stage == 6 && p.Bag[3029] > 0 {
			m.out.Page = "30417-06.htm"
			return m.out, nil
		}
		if e.Kind == "onKill" && e.NPC == 27101 && p.Stage == 9 && (e.Weapon != 3029 || p.Bag[3029] == 0 || p.Bag[3332] == 0 || p.Bag[3335] == 0) {
			// A stale attack flag alone cannot bind Zeruel. Still run the
			// cleanup branch so Evert can summon a replacement.
			m.out.World["_swordOfBinding"] = false
		}
	}
	// Gupu's exchange and the following dialog link are separate commits.
	// Reopen that link on reconnect without minting another statue. The
	// persisted refusal flag must never rewind a later visit to stage 9.
	if q.Script == "Q00226_TestOfTheHealer" && e.Kind == "onTalk" && e.NPC == 30658 {
		switch {
		case p.Stage > 9:
			m.out.Page = "30658-07.htm"
			return m.out, nil
		case p.Stage == 8 && p.Bag[2813] > 0:
			m.out.Page = "30658-06.htm"
			return m.out, nil
		case p.Stage == 8 && p.Bag[2814] == 0:
			return m.out, nil
		}
	}
	if q.Script == "Q00220_TestimonyOfGlory" && p.Stage == 4 {
		if page := m.gloryReminder(); page != "" {
			m.out.Page = page
			return m.out, nil
		}
	}
	if e.Kind == "onDeath" {
		m.locals["st"] = "quest"
		m.locals["killer"] = e.NPC
	}
	m.eval(q.Events[e.Kind])
	if m.err != nil {
		return Transition{}, fmt.Errorf("%s %s: %w", q.Script, e.Kind, m.err)
	}
	return m.out, nil
}
func firstClass(id int) (int, bool) {
	switch id {
	case 1, 4, 7, 11, 15:
		return 0, true
	case 19, 22, 26, 29:
		return 1, true
	case 32, 35, 39, 42:
		return 2, true
	case 45, 47, 50:
		return 3, true
	}
	return 0, false
}
func (m *machine) fail(s string) any {
	if m.err == nil {
		m.err = fmt.Errorf("invalid or unsupported operation %q", s)
	}
	return nil
}
func (m *machine) num(v any) int {
	if i, ok := v.(int); ok {
		return i
	}
	m.fail(fmt.Sprintf("expected integer, got %v", v))
	return 0
}
func (m *machine) decimal(v any) float64 {
	if f, ok := v.(float64); ok {
		return f
	}
	return float64(m.num(v))
}
func (m *machine) eval(n node) any {
	if m.stop || m.brk || m.err != nil {
		return nil
	}
	m.budget--
	if m.budget < 0 {
		return m.fail("budget")
	}
	op, key, _ := strings.Cut(n.Op, ":")
	a := n.Args
	arg := func(i int) any {
		if i >= len(a) {
			return m.fail(n.Op)
		}
		return m.eval(a[i])
	}
	switch op {
	case "block":
		for i := range a {
			arg(i)
			if m.stop || m.brk || m.err != nil {
				break
			}
		}
		return nil
	case "null":
		return nil
	case "true", "false":
		return op == "true"
	case "n":
		v64, err := strconv.ParseInt(key, 0, 32)
		v := int(v64)
		if err == nil {
			return v
		}
		f, err := strconv.ParseFloat(key, 64)
		if err != nil {
			return m.fail(key)
		}
		return f
	case "s":
		return key
	case "var":
		if strings.HasPrefix(key, "_") {
			if v, ok := m.out.World[key]; ok {
				return v
			}
			switch key {
			case "_timer":
				return 0
			case "_swordOfBinding", "_drevanulPrinceZeruel", "_sonsOfVoltar", "_enkuOrcOverlords", "_makumBugbearThugs", "_crimsonWerewolf", "_krudelLizardman":
				return false
			}
			return nil
		}
		if table, ok := m.q.Tables[key]; ok {
			if len(table) == 1 {
				return table[0]
			}
			return table
		}
		if v, ok := m.locals[key]; ok {
			return v
		}
		if strings.Contains(key, ".") {
			return key
		}
		return m.fail(key)
	case "let":
		v := arg(0)
		if strings.HasPrefix(key, "_") {
			m.out.World[key] = v
		} else {
			m.locals[key] = v
		}
		return v
	case "return":
		m.out.Page, _ = arg(0).(string)
		m.stop = true
		return nil
	case "break":
		m.brk = true
		return nil
	case "if":
		if arg(0) == true {
			return arg(1)
		}
		return arg(2)
	case "switch":
		v := arg(0)
		match := false
		for i := 1; i < len(a); i++ {
			c := a[i].Args
			if len(c) == 0 {
				return m.fail("case")
			}
			for _, label := range c[1:] {
				if reflect.DeepEqual(v, m.eval(label)) {
					match = true
				}
			}
			if match || len(c) == 1 {
				m.eval(c[0])
				if m.brk || m.stop {
					break
				}
			}
		}
		m.brk = false
		return nil
	case "loop":
		for arg(0); arg(1) == true && !m.stop && !m.brk && m.err == nil; arg(3) {
			arg(2)
		}
		m.brk = false
		return nil
	case "each":
		vs, ok := arg(0).([]int)
		if !ok {
			return m.fail("each")
		}
		for _, v := range vs {
			m.locals[key] = v
			arg(1)
			if m.brk || m.stop {
				break
			}
		}
		m.brk = false
		return nil
	case "index":
		v := arg(0)
		i := m.num(arg(1))
		switch x := v.(type) {
		case []int:
			if i >= 0 && i < len(x) {
				return x[i]
			}
		case [][]int:
			if i >= 0 && i < len(x) {
				return x[i]
			}
		}
		return m.fail("index")
	case "unary":
		if key == "!" {
			return arg(0) == false
		}
		if key == "-" {
			return -m.num(arg(0))
		}
	case "instanceof":
		if m.e.Kind == "onDeath" && len(a) == 2 && a[1].Op == "type:Attackable" {
			return arg(0) == m.e.NPC
		}
		return m.fail(n.Op)
	case "==":
		return reflect.DeepEqual(arg(0), arg(1))
	case "!=":
		return !reflect.DeepEqual(arg(0), arg(1))
	case "&&":
		return arg(0) == true && arg(1) == true
	case "||":
		return arg(0) == true || arg(1) == true
	case "<":
		return m.decimal(arg(0)) < m.decimal(arg(1))
	case ">":
		return m.decimal(arg(0)) > m.decimal(arg(1))
	case ">=":
		return m.decimal(arg(0)) >= m.decimal(arg(1))
	case "+":
		x, y := arg(0), arg(1)
		if _, ok := x.(string); ok {
			return fmt.Sprint(x, y)
		}
		return m.num(x) + m.num(y)
	case "-":
		return m.num(arg(0)) - m.num(arg(1))
	case "*":
		return m.num(arg(0)) * m.num(arg(1))
	case "/":
		x, y := m.decimal(arg(0)), m.decimal(arg(1))
		if y == 0 {
			return m.fail("division")
		}
		return x / y
	case "call", "chain", "new":
		args := make([]any, len(a))
		for i := range a {
			args[i] = arg(i)
		}
		if m.err != nil {
			return nil
		}
		if m.stop {
			return nil
		}
		return m.call(key, args)
	}
	return m.fail(n.Op)
}

// Timer is deliberately separate from client actions. The name comes only
// from a timer previously registered by a private quest rule.
func (q *Rules) Timer(p Progress, e Request) (Transition, error) {
	switch e.Action {
	case "betrayer_despawn", "chest_despawn", "enku_orcs_cleanup", "f_orc_despawn", "leto_leader_despawn", "lizardman_cleanup", "makum_bugbears_cleanup", "ol_mahums_despawn", "tatoma_despawn", "voltar_sons_cleanup", "werewolf_cleanup", "zeruel_cleanup", "zeruel_despawn":
	default:
		return Transition{}, fmt.Errorf("unknown quest timer")
	}
	if p.Stage <= 0 {
		return Transition{}, fmt.Errorf("inactive timer")
	}
	e.NPC = q.AddStartNpc[0]
	e.Kind = "onEvent"
	return q.apply(p, e)
}
