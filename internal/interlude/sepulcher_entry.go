// Adapted from CT0 0.1.27 FourSepulchers.tryEnter, ed70be1.
package interlude

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"l2solo/internal/storage"
)

const tombEnter = "Script FourSepulchers ENTER"

// Old imports have only the 29 Nameless Spirit pages. Never publish a
// partially imported manager set or route its pages through the Spirit.
func (p *gamePack) loadSepulcherManagers(root string, d *dwarfPack, files []string, extra map[int32]bool) ([]string, error) {
	var spirit []string
	d.managers = make(map[int32]map[string]string)
	for _, file := range files {
		name := filepath.Base(file)
		if !strings.HasPrefix(name, "3192") {
			spirit = append(spirit, file)
			continue
		}
		var id int32
		if _, err := fmt.Sscanf(name, "%d-01.htm", &id); err != nil || id < 31921 || id > 31924 || name != wolfFile(id, 1) {
			return nil, fmt.Errorf("invalid sepulcher page %s", name)
		}
		quest, err := pathHTML(file)
		if err != nil {
			return nil, err
		}
		pages := map[string]string{"quest": quest}
		for _, suffix := range []string{"", "-FULL", "-NE", "-NL", "-NS", "-OK", "-SE", "-SP"} {
			h, err := pathHTML(filepath.Join(root, "data/scripts/ai/areas/ImperialTomb/FourSepulchers", fmt.Sprintf("%d%s.html", id, suffix)))
			if err != nil {
				return nil, err
			}
			pages[suffix] = h
		}
		if !hasBypass(quest, tombEnter) || !hasBypass(pages[""], "Script") {
			return nil, fmt.Errorf("invalid manager links %d", id)
		}
		d.managers[id] = pages
		extra[id] = true
	}
	if len(d.managers) == 0 {
		return spirit, nil
	}
	if len(d.managers) != 4 {
		return nil, errors.New("incomplete sepulcher managers")
	}
	return spirit, p.northernItems(root, 7075, 7260, 7261)
}

type tombVisit struct {
	tx      *sql.Tx
	room    *tombRoom
	manager int32
	expires time.Time
	actors  []*participant
}

// The encounter must reserve its hall and persist the group transfer in
// this same transaction. No encounter installed means no paid admission.
type tombEntry struct {
	stage  func(context.Context, *storage.Queries, tombVisit) error
	mu     sync.Mutex
	rooms  [4]*tombRoom
	claims [4]*tombClaim
}

type tombClaim struct {
	until time.Time
	ids   []int32
}

// Reserve by character ID, not session pointer. Independent parties can
// enter different halls without keeping any mutex across database calls.
func (e *tombEntry) claim(now time.Time, v tombVisit) *tombClaim {
	e.mu.Lock()
	defer e.mu.Unlock()
	hall := int(v.manager - 31921)
	if hall < 0 || hall >= len(e.claims) || len(v.actors) == 0 || !now.Before(v.expires) {
		return nil
	}
	c := &tombClaim{until: v.expires}
	for _, a := range v.actors {
		for i, old := range e.claims {
			if old != nil && now.Before(old.until) && (i == hall || slices.Contains(old.ids, a.id)) {
				return nil
			}
		}
		c.ids = append(c.ids, a.id)
	}
	e.claims[hall] = c
	return c
}

func (e *tombEntry) release(id int32, c *tombClaim) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.claims[id-31921] == c {
		e.claims[id-31921] = nil
	}
}

func tombQuestOK(stage int32, leader bool) bool {
	return stage == 1 || stage == 2 || !leader && stage == -1
}

func tombCheck(now time.Time, leader *participant, r *partyRoster, occupied bool) string {
	switch {
	case r == nil || len(r.members) == 0:
		return "-SP"
	case r.members[0] != leader:
		return "-NL"
	case occupied:
		return "-FULL"
	case len(r.members) < 4:
		return "-SP"
	case now.UTC().Minute() < 55:
		return "-NE"
	}
	return ""
}

func tombNear(leader, a *participant, from point) bool {
	h := a.here.Load()
	return h != nil && (a == leader || distance3(from, h.point) <= float64(700+leader.questRadius+a.questRadius))
}

type tombCost struct {
	actor      *participant
	pass, used storage.InterludeItem
	keys       []storage.InterludeItem
	brooch     bool
}

func tombPrice(a *participant, stock []storage.InterludeItem) (tombCost, int) {
	c := tombCost{actor: a}
	for _, v := range stock {
		if v.EquippedSlot != -1 || v.Quantity <= 0 {
			continue
		}
		switch v.ItemID {
		case 7075:
			if c.pass.ObjectID == 0 {
				c.pass = v
			}
		case 7260:
			c.keys = append(c.keys, v)
		case 7261:
			c.used = v
		case 7262:
			c.brooch = true
		}
	}
	slots := len(stock) - len(c.keys)
	if c.pass.Quantity == 1 {
		slots--
	}
	if !c.brooch && c.used.ObjectID == 0 {
		slots++
	}
	return c, slots
}

func (c tombCost) pay(ctx context.Context, q *storage.Queries) error {
	a, v := c.actor, c.pass
	if v.ObjectID == 0 || v.Quantity <= 0 {
		return errRefused
	}
	var count int64
	var err error
	if v.Quantity > 1 {
		count, err = q.SpendStack(ctx, storage.SpendStackParams{OwnerName: a.owner, ObjectID: a.id, ObjectID_2: v.ObjectID, ItemID: 7075, Quantity: v.Quantity, Amount: 1})
	} else {
		count, err = q.RemoveStack(ctx, storage.RemoveStackParams{OwnerName: a.owner, ObjectID: a.id, ObjectID_2: v.ObjectID, ItemID: 7075, Quantity: 1})
	}
	if err != nil {
		return err
	}
	if count != 1 {
		return errRefused
	}
	for _, key := range c.keys {
		n, err := q.RemoveStack(ctx, storage.RemoveStackParams{OwnerName: a.owner, ObjectID: a.id, ObjectID_2: key.ObjectID, ItemID: 7260, Quantity: key.Quantity})
		if err != nil {
			return err
		}
		if n != 1 {
			return errRefused
		}
	}
	if c.brooch {
		return nil
	}
	if c.used.ObjectID == 0 {
		_, err = q.StoreInterludeLoot(ctx, storage.StoreInterludeLootParams{OwnerName: a.owner, ObjectID: a.id, TemplateID: 7261, Amount: 1})
	} else {
		if c.used.Quantity == math.MaxInt32 {
			return errRefused
		}
		_, err = q.AddInterludeStack(ctx, storage.AddInterludeStackParams{OwnerName: a.owner, CharacterID: a.id, ObjectID: c.used.ObjectID, ItemID: 7261, Amount: 1})
	}
	return err
}

var errTombTaken = errors.New("sepulcher already reserved")

// Run only inside the admission transaction. Return the reservation even
// on failure so the caller releases it after rollback, never before.
func (e *tombEntry) prepare(ctx context.Context, q *storage.Queries, now time.Time, v tombVisit, costs []tombCost) (*tombClaim, error) {
	if e.stage == nil || len(costs) != len(v.actors) {
		return nil, errRefused
	}
	for i, c := range costs {
		if c.actor != v.actors[i] || c.pass.ObjectID == 0 {
			return nil, errRefused
		}
	}
	claim := e.claim(now, v)
	if claim == nil {
		return nil, errTombTaken
	}
	if err := e.stage(ctx, q, v); err != nil {
		return claim, err
	}
	for _, cost := range costs {
		if err := cost.pay(ctx, q); err != nil {
			return claim, err
		}
	}
	return claim, nil
}

func (g *Game) tombOccupied(zone territory) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for a := range g.chat {
		if h := a.here.Load(); h != nil && zone.includes(h.point) {
			return true
		}
	}
	return false
}

func (s *play) enterTomb(n *npc, pages map[string]string) error {
	id := n.data.ID
	if id < 31921 || id > 31924 || s.page != pages["quest"] {
		return s.send(packet{37})
	}
	// Consume this exact dialog even when the request fails.
	s.page = ""
	s.pageSource = nil
	if !tombQuestOK(s.journal[620], true) {
		return s.showPage(n, s.game.stories["noquest"])
	}
	entry := &s.game.sepulcherEntry
	now := s.commandTime()
	hall := id - 31921
	group := s.actor.roster()
	zone := s.game.dwarves.sepulchers[hall]
	if reason := tombCheck(now, s.actor, group, s.game.tombOccupied(zone)); reason != "" {
		return s.showPage(n, pages[reason])
	}
	// Do not lock inventories or start a transaction without an encounter.
	if entry.stage == nil {
		return s.showPage(n, pages["-NE"])
	}
	visit := newTombVisit(id, now)
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	var failure string
	var member string
	var claim *tombClaim
	var staged bool
	ordered := slices.Clone(group.members)
	slices.SortFunc(ordered, func(a, b *participant) int { return cmp.Compare(a.id, b.id) })
	for i, a := range ordered {
		if i > 0 && ordered[i-1].id == a.id {
			return s.send(packet{37})
		}
	}
	// Serialize stale position flushes with commit and publication, not
	// with network writes. Independent parties lock disjoint actor sets.
	if entry.stage != nil {
		for _, a := range ordered {
			a.tombMove.Lock()
		}
	}
	rolledBack, err := s.tryExchange(ctx, func(ctx context.Context, q *storage.Queries, tx *sql.Tx) error {
		visit.tx = tx
		var costs []tombCost
		from := position(s.selected)
		for _, a := range ordered {
			if a.roster() != group || a.here.Load() == nil {
				return errRefused
			}
			stage, err := lockTombStage(ctx, q, a, 620)
			if err != nil {
				return err
			}
			if !tombQuestOK(stage, a == s.actor) {
				failure, member = "-NS", a.name
				return errRefused
			}
			stock, err := q.LockMarketBag(ctx, a.id)
			if err != nil {
				return err
			}
			cost, slots := tombPrice(a, stock)
			if cost.pass.ObjectID == 0 {
				failure, member = "-SE", a.name
				return errRefused
			}
			if a == s.actor {
				t, _, _ := s.attributes()
				if tombOverloaded(stock, s.game.defs, t.maxLoad) {
					failure = "weight"
					return errRefused
				}
			}
			if !tombNear(s.actor, a, from) {
				continue
			}
			if slots > len(stock) {
				if err := a.checkQuestSlots(ctx, q, slots); err != nil {
					return err
				}
			}
			costs = append(costs, cost)
			visit.actors = append(visit.actors, a)
		}
		var err error
		claim, err = entry.prepare(ctx, q, now, visit, costs)
		if errors.Is(err, errTombTaken) {
			failure = "-FULL"
			return errRefused
		}
		if err != nil {
			return err
		}
		if end := s.commandTime(); end.Before(now) || !end.Before(now.Truncate(time.Hour).Add(time.Hour)) {
			failure = "-NE"
			return errRefused
		}
		for _, a := range ordered {
			if a.roster() != group || a.here.Load() == nil || tombNear(s.actor, a, from) != slices.Contains(visit.actors, a) {
				return errRefused
			}
		}
		staged = true
		return nil
	})
	if staged && !rolledBack && err != nil && entry.stage != nil {
		// Resolve a lost Commit response against the same primary after the
		// admission lock has drained. Never retry payment on a read error.
		if committed, checkErr := s.game.tombCommitted(ctx, visit); checkErr == nil {
			if committed {
				err = nil
			} else {
				rolledBack = true
			}
		}
	}
	if entry.stage != nil {
		if staged && !rolledBack {
			for _, a := range visit.actors {
				a.tombMoving = true
			}
			if err == nil {
				entry.publish(visit.room)
			}
		}
		for _, a := range ordered {
			a.tombMove.Unlock()
		}
	}
	// A lost Commit reply cannot authorize a second payment.
	if claim != nil && (!staged || rolledBack) {
		entry.release(id, claim)
	}
	if err != nil {
		if !errors.Is(err, errRefused) {
			return err
		}
		if failure == "weight" {
			return s.send(packet{0x64}.ints(1118, 0))
		}
		if failure != "" {
			return s.showPage(n, strings.ReplaceAll(pages[failure], "%member%", member))
		}
		return s.send(packet{37})
	}
	for _, a := range visit.actors {
		a.lootDirty.Store(true)
	}
	return s.showPage(n, pages["-OK"])
}

func tombOverloaded(stock []storage.InterludeItem, defs itemDefs, maxLoad int32) bool {
	left := (int64(maxLoad)*4 + 4) / 5
	for _, v := range stock {
		d, ok := defs[v.ItemID]
		if !ok || d.weight < 0 || v.Quantity <= 0 {
			return true
		}
		left -= int64(v.Quantity) * int64(d.weight)
		if left <= 0 {
			return true
		}
	}
	return left <= 0
}
