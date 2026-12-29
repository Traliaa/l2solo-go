package profession

import (
	"fmt"
	"io/fs"
	"regexp"
	"strconv"
	"strings"
)

var pageName = regexp.MustCompile(`^[0-9]+-[0-9]+[a-z]?\.html?$`)
var actionLink = regexp.MustCompile(`(?i)\baction\s*=\s*"bypass (?:-h )?Script ([A-Za-z0-9_]+) ([^"]+)"`)

// Dialog is scoped to one play session. Object is the server-resolved spawn,
// not the NPC template. Discard the page on movement out of range or logout.
type Dialog struct {
	object, npc, class, stage, player, level int
	script                                   string
	actions                                  []string
}

func (d Dialog) permits(e Request, p Progress, script string) bool {
	if e.Object <= 0 || d.player != e.Player || d.level != e.Level || d.object != e.Object || d.npc != e.NPC || d.class != e.Class || d.stage != p.Stage || d.script != script {
		return false
	}
	for _, action := range d.actions {
		if action == e.Action {
			return true
		}
	}
	return false
}
func links(files fs.FS, page, script string) ([]string, error) {
	if !pageName.MatchString(page) {
		return nil, fmt.Errorf("invalid page %q", page)
	}
	data, err := fs.ReadFile(files, page)
	if err != nil {
		return nil, err
	}
	if len(data) == 0 || len(data) > 16384 {
		return nil, fmt.Errorf("invalid page size %s", page)
	}
	var actions []string
	for _, m := range actionLink.FindAllStringSubmatch(string(data), -1) {
		if m[1] == script {
			actions = append(actions, m[2])
		}
	}
	return actions, nil
}

// Interact resolves a server event, validating the outgoing page before any
// change can be committed. Callers must still check proximity and ownership.
func (q *Rules) Interact(files fs.FS, p Progress, e Request, previous Dialog) (Transition, Dialog, error) {
	if e.Kind == "onEvent" && !previous.permits(e, p, q.Script) || e.Kind != "onEvent" && e.Action != "" || e.Object <= 0 {
		return Transition{}, Dialog{}, fmt.Errorf("unavailable dialog action")
	}
	r, err := q.apply(p, e)
	if err != nil || r.Page == "" {
		return r, Dialog{}, err
	}
	a, err := links(files, r.Page, q.Script)
	if err != nil {
		return Transition{}, Dialog{}, err
	}
	return r, Dialog{e.Object, e.NPC, e.Class, r.Stage, e.Player, e.Level, q.Script, a}, nil
}

var entry = map[int]string{
	1: "30109-02.htm", 4: "30109-09.htm", 7: "30109-16.htm", 19: "30109-23.htm", 22: "30109-30.htm",
	11: "30115-02.htm", 26: "30115-12.htm", 15: "30120-02.htm", 29: "30120-09.htm",
	32: "30474-01.html", 42: "30474-08.html", 35: "30474-12.html", 39: "30474-19.html",
	45: "30513-02.htm", 47: "30513-06.htm", 50: "30513-10.htm",
}

// MasterAction verifies reachability from the correct class-specific page.
func (r Second) MasterAction(files fs.FS) (int, error) {
	seen := map[string]bool{}
	queue := []string{entry[r.Parent]}
	for len(queue) > 0 {
		page := queue[0]
		queue = queue[1:]
		if seen[page] {
			continue
		}
		seen[page] = true
		options, err := links(files, page, r.Script())
		if err != nil {
			return 0, err
		}
		for _, v := range options {
			if pageName.MatchString(v) {
				queue = append(queue, v)
				continue
			}
			n, err := strconv.Atoi(v)
			if err == nil && n >= 0 && strings.TrimSpace(v) == v && actionClass(r.Script(), n) == r.Class {
				return n, nil
			}
		}
	}
	return 0, fmt.Errorf("unreachable class %d", r.Class)
}
