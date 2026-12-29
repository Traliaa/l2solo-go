// Package profession models class trials independently of session and storage.
package profession

import (
	"fmt"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Saga struct {
	ID, From, To int
	NPC, Item    [12]int
	Mob, X, Y, Z [3]int
}

var classes = [...][2]int{{5, 90}, {20, 99}, {21, 100}, {2, 88}, {3, 89}, {46, 113}, {48, 114}, {51, 115}, {52, 116}, {8, 93}, {23, 101}, {36, 108}, {9, 92}, {24, 102}, {37, 109}, {16, 97}, {17, 98}, {30, 105}, {12, 94}, {27, 103}, {40, 110}, {14, 96}, {28, 104}, {41, 111}, {13, 95}, {6, 91}, {34, 107}, {33, 106}, {43, 112}}
var arrays = regexp.MustCompile(`(?s)_(npc|items|mob|classId|prevClass|x|y|z)\s*=\s*new int\[\]\s*\{([^}]*)\}`)

// ParseSaga reads numeric declarations only. Never load or execute script code.
func ParseSaga(id int, src []byte) (Saga, error) {
	q := Saga{ID: id}
	var from, to [1]int
	fields := map[string][]int{"npc": q.NPC[:], "items": q.Item[:], "mob": q.Mob[:], "x": q.X[:], "y": q.Y[:], "z": q.Z[:], "classId": to[:], "prevClass": from[:]}
	for _, match := range arrays.FindAllStringSubmatch(string(src), -1) {
		k := match[1]
		dst := fields[k]
		parts := strings.Split(match[2], ",")
		if len(dst) != len(parts) {
			return Saga{}, fmt.Errorf("saga %d: unexpected %s array", id, k)
		}
		for i, s := range parts {
			v, err := strconv.ParseInt(strings.TrimSpace(s), 0, 32)
			if err != nil || ((k == "npc" || k == "mob" || k == "items") && v <= 0 && (k != "items" || i != 11 || v != 0)) {
				return Saga{}, fmt.Errorf("saga %d: invalid %s[%d]", id, k, i)
			}
			dst[i] = int(v)
		}
		delete(fields, k)
	}
	q.From, q.To = from[0], to[0]
	if len(fields) != 0 || id < 70 || id >= 70+len(classes) || classes[id-70] != [2]int{q.From, q.To} {
		return Saga{}, fmt.Errorf("saga %d: invalid definition", id)
	}
	return q, nil
}

type Trial struct {
	Stage, Kills, Hits int
	Class, Base, Level int
	Subclass           bool
	Bag                map[int]int
	Page               string
	// Ephemeral encounter state. Clear on despawn.
	Enemy, Ally time.Time
}
type Result struct {
	Trial
	XP, Visual int
}
type Event struct {
	Now          time.Time
	NPC          int
	Action       string
	Kill, Hit    int
	Owned, Group bool
	// Server roll for a solo minion kill.
	Marks int
}

type link struct {
	npc                   int
	before, action, after string
	stage                 int
	take, give            int // one-based indices, zero means none
}

var steps = map[int]link{
	0:  {0, "0-01", "0-1", "0-05", 0, 0, 0},
	1:  {2, "2-01", "2-1", "2-05", 2, 0, 0},
	2:  {1, "1-01", "1-3", "1-05", 3, 0, 0},
	3:  {1, "1-03", "1-4", "1-06", 4, 1, 2},
	4:  {2, "2-03", "2-2", "2-06", 5, 2, 5},
	5:  {5, "5-01", "5-1", "5-02", 6, 5, 0},
	7:  {6, "6-02", "6-1", "6-03", 8, 6, 0},
	8:  {7, "7-01", "7-1", "7-02", 8, 0, 0},
	9:  {7, "7-05", "7-2", "7-06", 10, 7, 0},
	10: {3, "3-01", "3-5", "3-07", 10, 0, 0},
	11: {3, "3-05", "3-8", "3-08", 13, 3, 8},
	12: {3, "3-05", "3-8", "3-08", 13, 3, 8},
	13: {8, "8-01", "8-1", "8-02", 14, 8, 0},
	14: {11, "11-01", "11-9", "11-03", 15, 0, 0},
	16: {9, "9-02", "9-1", "9-03", 17, 9, 0},
	17: {10, "10-01", "10-1", "10-02", 17, 0, 0},
	18: {10, "10-05", "10-2", "10-06", 19, 10, 0},
	19: {0, "0-06", "0-2", "0-07", -1, 0, 0},
}

// Next is side-effect free. The caller must bind events to the actual object,
// verify dialog provenance and commit the entire result atomically.
func (q Saga) Next(t Trial, e Event) (Result, bool) {
	if q.ID < 70 || q.ID > 98 || classes[q.ID-70] != [2]int{q.From, q.To} || q.From != t.Class || t.Stage < 0 || t.Bag == nil || e.Now.IsZero() {
		return Result{}, false
	}
	t.Bag = maps.Clone(t.Bag)
	r := Result{Trial: t}
	if e.NPC == 0 {
		r.Page = ""
		if e.Action != "" || (e.Kill > 0) == (e.Hit > 0) || !q.combat(&r, e) {
			return Result{}, false
		}
		return r, true
	}
	if e.Kill != 0 || e.Hit != 0 {
		return Result{}, false
	}
	if t.Stage == 20 && e.NPC == q.NPC[0] && e.Action == "" {
		r.Page = "0-010"
		if t.Level >= 76 {
			r.Page = "0-09"
			q.finish(&r)
		}
		return r, true
	}
	l, ok := steps[t.Stage]
	if !ok {
		return Result{}, false
	}
	switch {
	case t.Stage == 0 && e.Action == "accept" && t.Level >= 76:
		l = link{0, "0-05", "accept", "0-03", 1, 0, 11}
	case t.Stage == 0 && t.Level < 76:
		l.after = "0-02"
	case t.Stage == 10 && e.Action == "3-6":
		l = link{3, "3-07", "3-6", "3-02", 11, 0, 0}
	case t.Stage == 10 && e.Action == "3-7":
		l = link{3, "3-07", "3-7", "3-03", 12, 0, 0}
	case t.Stage == 17 && e.NPC == q.NPC[4] && e.Owned && t.Hits == 15 && e.Now.Before(t.Ally):
		l = link{4, "4-06", "4-1", "4-010", 17, 0, 0}
		if e.Action == "4-3" {
			l = link{4, "4-010", "4-3", "", 18, 0, 10}
		}
	}
	if e.NPC != q.NPC[l.npc] {
		return Result{}, false
	}
	if e.Action == "" {
		r.Page = l.before
		if t.Stage == 3 {
			if t.Bag[q.Item[0]] < 1 {
				return Result{}, false
			}
			if q.Item[11] != 0 && t.Bag[q.Item[11]] < 1 {
				r.Page = "1-02"
			}
		}
		if (t.Stage == 11 || t.Stage == 12) && t.Bag[q.Item[2]] < 1 {
			r.Page = "3-04"
		}
		return r, true
	}
	if e.Action != l.action || t.Page != l.before {
		return Result{}, false
	}
	if l.take > 0 && !take(t.Bag, q.Item[l.take-1], 1) {
		return Result{}, false
	}
	if t.Stage == 3 && q.Item[11] != 0 && !take(t.Bag, q.Item[11], 1) {
		return Result{}, false
	}
	if l.give > 0 {
		t.Bag[q.Item[l.give-1]]++
	}
	r.Stage, r.Page = l.stage, l.after
	switch e.Action {
	case "7-1":
		if e.Now.Before(t.Enemy) {
			r.Page = "7-03"
		} else {
			r.Enemy = e.Now.Add(300 * time.Second)
		}
	case "10-1":
		if e.Now.Before(t.Ally) {
			return Result{}, false
		}
		r.Hits = 0
		r.Enemy = e.Now.Add(59 * time.Second)
		r.Ally = e.Now.Add(time.Minute)
	case "4-3":
		r.Ally = time.Time{}
	case "5-1", "6-1", "7-2", "8-1", "9-1", "10-2":
		r.Visual = 4546
	case "0-2":
		delete(t.Bag, q.Item[10])
		if t.Level < 76 {
			r.Stage = 20
			r.Page = "0-08"
		} else {
			q.finish(&r)
		}
	}
	return r, true
}
func take(b map[int]int, id, n int) bool {
	if b[id] < n {
		return false
	}
	b[id] -= n
	if b[id] == 0 {
		delete(b, id)
	}
	return true
}
func (q Saga) finish(r *Result) {
	r.XP = 2299404
	r.Bag[57] += 5000000
	r.Bag[6622]++
	r.Class = q.To
	if !r.Subclass && r.Base == q.From {
		r.Base = q.To
	}
	r.Stage = -1
	r.Visual = 4339
}
func (q Saga) combat(r *Result, e Event) bool {
	live := e.Owned && e.Now.Before(r.Enemy)
	switch {
	case r.Stage == 6 && e.Kill >= 27214 && e.Kill <= 27216:
		r.Kills++
		if r.Kills == 10 {
			r.Bag[q.Item[5]]++
			r.Stage = 7
		}
	case r.Stage == 8 && live && !e.Group && e.Kill == q.Mob[0]:
		r.Bag[q.Item[6]]++
		r.Stage = 9
		r.Enemy = time.Time{}
	case r.Stage == 15:
		switch e.Kill {
		case 18212, 18214, 18215, 18216, 18218:
		default:
			if e.Group {
				return false
			}
			if e.Kill >= 21646 && e.Kill <= 21651 {
				if e.Now.Before(r.Enemy) {
					return false
				}
				if r.Bag[q.Item[3]] >= 700 {
					take(r.Bag, q.Item[3], 20)
					r.Enemy = e.Now.Add(600 * time.Second)
				} else if e.Marks >= 1 && e.Marks <= 4 {
					r.Bag[q.Item[3]] += e.Marks
				} else {
					return false
				}
				return true
			}
			if !live || e.Kill != q.Mob[1] {
				return false
			}
		}
		delete(r.Bag, q.Item[3])
		r.Bag[q.Item[8]]++
		r.Stage = 16
		r.Enemy = time.Time{}
	case r.Stage == 17 && live && e.Hit == q.Mob[2]:
		r.Hits++
		if r.Hits == 15 {
			r.Enemy = time.Time{}
		}
	default:
		return false
	}
	return true
}
