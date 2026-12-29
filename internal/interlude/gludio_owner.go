package interlude

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"l2solo/internal/storage"
	"slices"
	"strings"
	"time"
)

type castleContract struct {
	Item, NPC, Price, Group int32
	Mobile                  bool
}
type hiredGuard struct{ Item, X, Y, Z, Heading int32 }
type improvements map[string]int32
type castleDefences struct {
	powerIndex map[[2]int32]*companionPower
	Powers     map[int32]map[uint32]*companionPower
	Artillery  map[int32]*siegeShot
	NoCannon   []territory
	Summons    []summonSpec
	Lessons    map[int32][]skillLearn
	bySkill    map[[2]int32]*summonSpec
	Contracts  []castleContract
	Officials  [][5]int32
	Towers     [][6]int32
	Traps      map[int32]territory
	Hall       []territory
	Prices     map[string]int32
	Spells     map[int32][10]int32
	tickets    map[int32]castleContract
}

var gludioPairs = map[string][2]int32{
	"OuterDoor": {19210001, 19210002}, "InnerDoor": {19210005, 19210006}, "Wall": {19210003, 19210004},
}

func (p *gamePack) loadDefences(root string, m *castleMap, d map[int32]*npcData) error {
	if len(m.Towers) != 5 || len(m.Contracts) != 52 || len(m.Traps) != 4 || len(m.Hall) == 0 || len(m.Officials) != 2 {
		return fmt.Errorf("incomplete Gludio defences")
	}
	for i, r := range m.Towers {
		if i < 3 && r[3] != 13002 || i >= 3 && (r[3] != 13004 || len(m.Traps[r[4]].Nodes) < 3 || len(m.Traps[r[5]].Nodes) < 3) {
			return fmt.Errorf("bad tower %d", i)
		}
		m.defs[r[3]] = d[r[3]]
	}
	for _, r := range m.Officials {
		if r[0] != 35100 && r[0] != 35102 {
			return fmt.Errorf("bad official")
		}
		n := &npc{id: 0x20000000 + int32(p.report.NPCs), data: d[r[0]], point: point{r[1], r[2], r[3]}, heading: r[4], hp: 1, maxHP: 1}
		k := cellID(n.point)
		p.npcs[k] = append(p.npcs[k], n)
		p.report.NPCs++
	}
	m.tickets = map[int32]castleContract{}
	for _, v := range m.Contracts {
		if m.defs[v.NPC] == nil || v.Price <= 0 || m.tickets[v.Item].Item != 0 {
			return fmt.Errorf("invalid mercenary %d", v.Item)
		}
		item, e := p.readItem(root, v.Item)
		if e != nil {
			return e
		}
		p.defs[v.Item] = item
		m.tickets[v.Item] = v
	}
	for _, id := range []int32{4026, 4027} {
		a := m.Spells[id]
		if a[0] <= 0 || a[1] <= 0 || a[2] <= 0 || a[3] <= 0 || a[9] < a[0] {
			return fmt.Errorf("bad guard skill %d", id)
		}
	}
	return nil
}

func (v castleContract) allowed(c storage.InterludeCastle, buy bool) bool {
	if !c.SealValidation {
		return false
	}
	if c.Dusk {
		return v.Group == 6
	}
	if !buy {
		return c.Dawn || v.Group != 4
	}
	return v.Group == 1 || v.Group == 2 || c.Dawn && (v.Group == 4 || v.Group == 5)
}

type defenceOffer struct {
	key                string
	level, price, item int32
}

func (m *castleMap) offers(id int32, c storage.InterludeCastle) []defenceOffer {
	var out []defenceOffer
	switch id {
	case 35102:
		for _, v := range m.Contracts {
			if v.allowed(c, true) {
				out = append(out, defenceOffer{fmt.Sprintf("Ticket%d", v.Item), 1, v.Price, v.Item})
			}
		}
	case 35100:
		for _, key := range []string{"OuterDoor", "InnerDoor", "Wall"} {
			for _, level := range []int32{2, 3, 5} {
				out = append(out, defenceOffer{key, level, m.Prices[fmt.Sprint(key, level)], 0})
			}
		}
		// Each Gludio tower has one pair of zones. Higher levels would index past the pair.
		for _, key := range []string{"Trap0", "Trap1"} {
			out = append(out, defenceOffer{key, 1, m.Prices["Trap1"], 0})
		}
	}
	return out
}
func (o defenceOffer) command() string { return fmt.Sprintf("Gludio %s %d", o.key, o.level) }
func (s *play) defencePage(n *npc) error {
	if !s.actor.clan.leader {
		return s.send(packet{37})
	}
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Second)
	defer cancel()
	c, e := s.game.q.CastleStatus(ctx, 1)
	if e == sql.ErrNoRows {
		return s.send(packet{37})
	}
	if e != nil {
		return e
	}
	if c.Lord.Int32 != s.actor.id || !s.commandTime().Before(c.StartAt) {
		return s.send(packet{37})
	}
	var page strings.Builder
	page.WriteString("<html><body>Gludio Castle<br>")
	for _, o := range s.game.gludio.offers(n.data.ID, c) {
		label := fmt.Sprintf("%s x%d", o.key, o.level)
		if o.item != 0 {
			v := s.game.gludio.tickets[o.item]
			mode := "fixed"
			if v.Mobile {
				mode = "mobile"
			}
			label = fmt.Sprintf("%d %s (%s)", o.item, s.game.gludio.defs[v.NPC].Name, mode)
		}
		fmt.Fprintf(&page, `<a action="bypass -h %s">%s - %d adena</a><br>`, o.command(), label, o.price)
	}
	page.WriteString("</body></html>")
	return s.showPage(n, page.String())
}
func (s *play) manageGludio(cmd string, ticket *held) error {
	m, n := s.game.gludio, s.pageSource
	if m == nil || s.health <= 0 || !s.canRide() || !s.actor.clan.leader || s.mount != 0 {
		return s.send(packet{37})
	}
	p := position(s.selected)
	if ticket == nil && (n == nil || s.visible[s.target] != n || distance3(n.location(), p) > 250 || !hasBypass(s.page, cmd)) {
		return s.send(packet{37})
	}
	s.page = ""
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		row, e := q.LockGludio(ctx, sql.NullInt32{Int32: s.actor.id, Valid: true})
		if e != nil {
			return e
		}
		if ticket != nil {
			v, ok := m.tickets[ticket.ItemID]
			if !ok || !v.allowed(row, false) || !insideAreas(m.Hall)(p.x, p.y, p.z) {
				return errRefused
			}
			var hired []hiredGuard
			if e = json.Unmarshal(row.Mercenaries, &hired); e != nil {
				return e
			}
			if len(hired) >= 100 {
				return errRefused
			}
			count := 0
			for _, h := range hired {
				if distance3(p, point{h.X, h.Y, h.Z}) < 25 {
					return errRefused
				}
				if h.Item == v.Item {
					count++
				}
			}
			if count >= 10 {
				return errRefused
			}
			hired = append(hired, hiredGuard{v.Item, p.x, p.y, p.z, s.selected.Heading})
			row.Mercenaries, e = json.Marshal(hired)
			if e != nil {
				return e
			}
			if e = s.spend(ctx, q, ticket, 1); e != nil {
				return e
			}
		} else {
			var offer defenceOffer
			for _, o := range m.offers(n.data.ID, row) {
				if o.command() == cmd {
					offer = o
					break
				}
			}
			if offer.price <= 0 {
				return errRefused
			}
			if e = s.spend(ctx, q, s.findItem(57), offer.price); e != nil {
				return e
			}
			if offer.item != 0 {
				return s.give(ctx, q, offer.item, 1)
			}
			var levels improvements
			if e = json.Unmarshal(row.Fortifications, &levels); e != nil {
				return e
			}
			if levels == nil || levels[offer.key] >= offer.level {
				return errRefused
			}
			levels[offer.key] = offer.level
			row.Fortifications, e = json.Marshal(levels)
			if e != nil {
				return e
			}
		}
		_, e = q.SetGludioDefences(ctx, storage.SetGludioDefencesParams{Lord: row.Lord, Fortifications: row.Fortifications, Mercenaries: row.Mercenaries})
		return e
	})
	if err == nil && ticket != nil {
		s.invalidatePostings()
	}
	return s.exchangeResult(err)
}

// Posted tickets are backed by the castle row, not the ephemeral loot store.
// The connection only accepts the exact placement previously shown to it.
func (s *play) showPostings(posts []hiredGuard) error {
	if len(posts) == 0 && len(s.postings) == 0 {
		return nil
	}
	cell := cellID(position(s.selected))
	next := map[int32]hiredGuard{}
	previous := make(map[hiredGuard]int32, len(s.postings))
	for id, h := range s.postings {
		previous[h] = id
	}
	for _, h := range posts {
		if nearCell(cell, cellID(point{h.X, h.Y, h.Z})) {
			id := previous[h]
			if id == 0 {
				if s.nextPosting >= 1<<24 {
					return fmt.Errorf("castle marker space exhausted")
				}
				id = 0x34000000 + s.nextPosting
				s.nextPosting++
			}
			next[id] = h
		}
	}
	var out []packet
	for id, h := range s.postings {
		if next[id] != h {
			out = append(out, packet{0x12}.ints(id, 0))
		}
	}
	for id, h := range next {
		if s.postings[id] != h {
			out = append(out, packet{11}.ints(id, h.Item, h.X, h.Y, h.Z, 0, 1, 0))
		}
	}
	s.postings = next
	if len(out) == 0 {
		return nil
	}
	return s.send(out...)
}
func (s *play) reclaimPosting(id int32, h hiredGuard) error {
	if s.game.gludio == nil || !s.canRide() || !s.actor.clan.leader || !s.withinPickupRange(point{h.X, h.Y, h.Z}) {
		return s.send(packet{37})
	}
	var updated []hiredGuard
	err := s.exchange(func(ctx context.Context, q *storage.Queries) error {
		row, e := q.LockGludio(ctx, sql.NullInt32{Int32: s.actor.id, Valid: true})
		if e != nil {
			return e
		}
		_, posts, e := decodeDefences(row, s.game.gludio)
		if e != nil {
			return e
		}
		index := slices.Index(posts, h)
		if index < 0 || s.postings[id] != h {
			return errRefused
		}
		updated = append(posts[:index], posts[index+1:]...)
		raw, e := json.Marshal(updated)
		if e != nil {
			return e
		}
		if _, e = q.SetGludioDefences(ctx, storage.SetGludioDefencesParams{Lord: row.Lord, Fortifications: row.Fortifications, Mercenaries: raw}); e != nil {
			return e
		}
		return s.give(ctx, q, h.Item, 1)
	})
	if err == nil {
		s.invalidatePostings()
		if e := s.showPostings(updated); e != nil {
			return e
		}
	}
	return s.exchangeResult(err)
}
func (s *play) invalidatePostings() {
	c := &s.game.siege
	c.mu.Lock()
	c.next = time.Time{}
	c.mu.Unlock()
}
