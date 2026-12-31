package interlude

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"l2solo/internal/storage"
)

const tombGateCommand = "Script FourSepulchers OPEN_GATE"

type tombDoor struct {
	id, hp int32
	shape  territory
}

var tombFirstGate = [4]int32{25150012, 25150002, 25150032, 25150022}

func (d *dwarfPack) loadTombDoors(root string, extra map[int32]bool) error {
	var doc struct {
		Doors []struct {
			ID     int32  `xml:"id,attr"`
			HP     int32  `xml:"baseHpMax,attr"`
			Height int32  `xml:"height,attr"`
			Z      int32  `xml:"nodeZ,attr"`
			A      string `xml:"node1,attr"`
			B      string `xml:"node2,attr"`
			C      string `xml:"node3,attr"`
			D      string `xml:"node4,attr"`
		} `xml:"door"`
	}
	if err := readExtraDefinition(root, "Doors.xml", &doc); err != nil {
		return err
	}
	dir := filepath.Join(root, "data/scripts/ai/areas/ImperialTomb/FourSepulchers")
	d.gatePages = map[int32]string{}
	for hall, first := range tombFirstGate {
		for _, v := range doc.Doors {
			slot := int(v.ID - first + 1)
			if slot < 0 || slot >= len(d.tombDoors[hall]) {
				continue
			}
			shape := territory{Min: v.Z, Max: v.Z + v.Height}
			for _, node := range []string{v.A, v.B, v.C, v.D} {
				var p xy
				if _, err := fmt.Sscanf(node, "%d,%d", &p.X, &p.Y); err != nil {
					return err
				}
				shape.Nodes = append(shape.Nodes, p)
			}
			if v.HP <= 0 || v.Height <= 0 || d.tombDoors[hall][slot].id != 0 {
				return fmt.Errorf("invalid tomb door %d", v.ID)
			}
			d.tombDoors[hall][slot] = tombDoor{id: v.ID, hp: v.HP, shape: shape}
		}
		for _, gate := range d.tombDoors[hall] {
			if gate.id == 0 {
				return fmt.Errorf("missing tomb door in hall %d", hall+1)
			}
		}
		for id := int32(31925 + hall*5); id < int32(31930+hall*5); id++ {
			page, err := pathHTML(filepath.Join(dir, fmt.Sprintf("%d.html", id)))
			if err != nil {
				return err
			}
			if !hasBypass(page, tombGateCommand) {
				return fmt.Errorf("invalid gatekeeper %d", id)
			}
			extra[id] = true
			d.gatePages[id] = page
		}
	}
	page, err := pathHTML(filepath.Join(dir, "Gatekeeper-no.html"))
	if err != nil {
		return err
	}
	if err := d.loadTombEffects(root); err != nil {
		return err
	}
	d.noTombKey = page
	d.ghostPages = map[string]string{}
	for j := 0; j <= 5; j++ {
		key := ""
		file := filepath.Join(dir, "31452.html")
		if j > 0 {
			key = fmt.Sprintf("31452-%02d.htm", j)
			file = filepath.Join(root, "data/scripts/quests/Q00620_FourGoblets", key)
		}
		h, e := pathHTML(file)
		if e != nil {
			return e
		}
		d.ghostPages[key] = h
	}
	return nil
}

func (d tombDoor) object() int32 { return 0x2b000000 + (d.id - 25150000) }
func (d tombDoor) info(open bool) packet {
	closed := int32(1)
	if open {
		closed = 0
	}
	return packet{0x4c}.ints(d.object(), d.id, 0, 1, closed, d.hp, d.hp, 0, 0)
}
func (d tombDoor) status(open bool) packet {
	closed := int32(1)
	if open {
		closed = 0
	}
	return packet{0x4d}.ints(d.object(), closed, 0, 0, d.id, d.hp, d.hp)
}
func (r *tombRoom) gateOpen(slot int, now time.Time) bool {
	return now.Before(r.until) && now.UnixMilli() < r.gateUntil[slot].Load()
}

func (s *play) syncTombDoors(r *tombRoom, now time.Time) error {
	var out []packet
	if s.tombView != r {
		if old := s.tombView; old != nil {
			for _, d := range s.game.dwarves.tombDoors[old.hall] {
				out = append(out, packet{0x12}.ints(d.object(), 0))
			}
		}
		s.tombView = r
		if r != nil {
			for i, d := range s.game.dwarves.tombDoors[r.hall] {
				s.tombDoorOpen[i] = r.gateOpen(i, now)
				out = append(out, d.info(s.tombDoorOpen[i]))
			}
		}
	} else if r != nil {
		for i, d := range s.game.dwarves.tombDoors[r.hall] {
			if open := r.gateOpen(i, now); open != s.tombDoorOpen[i] {
				s.tombDoorOpen[i] = open
				out = append(out, d.status(open))
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return s.send(out...)
}

// Intersect the actual door quadrilateral with a 3D segment, including
// long movements whose endpoints are both outside the door.
func (d tombDoor) blocks(a, b point) bool {
	z := d.shape
	if max(a.z, b.z) < z.Min || min(a.z, b.z) > z.Max || len(z.Nodes) != 4 {
		return false
	}
	if z.includes(b) {
		return true
	}
	if z.includes(a) {
		// If the door closes on the actor, allow retreat to the nearer side.
		var x, y int32
		for _, v := range z.Nodes {
			x += v.X
			y += v.Y
		}
		if absDelta(z.Nodes[0].X, z.Nodes[2].X) < absDelta(z.Nodes[0].Y, z.Nodes[2].Y) {
			return (a.x < x/4) != (b.x < x/4)
		}
		return (a.y < y/4) != (b.y < y/4)
	}
	dx, dy := float64(b.x-a.x), float64(b.y-a.y)
	for i, p := range z.Nodes {
		q := z.Nodes[(i+1)%4]
		ex, ey := float64(q.X-p.X), float64(q.Y-p.Y)
		den := dx*ey - dy*ex
		if den == 0 {
			continue
		}
		x, y := float64(p.X-a.x), float64(p.Y-a.y)
		t, u := (x*ey-y*ex)/den, (x*dy-y*dx)/den
		height := float64(a.z) + t*float64(b.z-a.z)
		if t >= 0 && t <= 1 && u >= 0 && u <= 1 && height >= float64(z.Min) && height <= float64(z.Max) {
			return true
		}
	}
	return false
}
func (d *dwarfPack) blocksTomb(r *tombRoom, a, b point, now time.Time) bool {
	for i, gate := range d.tombDoors[r.hall] {
		if r.gateOpen(i, now) {
			continue
		}
		if gate.blocks(a, b) {
			return true
		}
	}
	return false
}
func (s *play) tombBlocks(a, b point, now time.Time) bool {
	if s.game == nil || s.actor == nil || s.game.sepulcherEntry.stage == nil {
		return false
	}
	r := s.game.sepulcherEntry.roomFor(s.actor, now)
	return r != nil && s.game.dwarves.blocksTomb(r, a, b, now)
}

var errNoTombKey = errors.New("missing chapel key")

func (a *participant) useTombKey(ctx context.Context, q *storage.Queries) error {
	stage, err := lockTombStage(ctx, q, a, 620)
	if err != nil {
		return err
	}
	if !tombQuestOK(stage, true) {
		return errRefused
	}
	stock, err := q.LockMarketBag(ctx, a.id)
	if err != nil {
		return err
	}
	found := false
	for _, v := range stock {
		if v.ItemID != 7260 || v.EquippedSlot != -1 || v.Quantity <= 0 {
			continue
		}
		count, err := q.RemoveStack(ctx, storage.RemoveStackParams{OwnerName: a.owner, ObjectID: a.id, ObjectID_2: v.ObjectID, ItemID: v.ItemID, Quantity: v.Quantity})
		if err != nil {
			return err
		}
		if count != 1 {
			return errRefused
		}
		found = true
	}
	if !found {
		return errNoTombKey
	}
	return nil
}

func (s *play) openTombGate(n *npc, now time.Time) error {
	g := s.game
	r := g.sepulcherEntry.roomFor(s.actor, now)
	if r == nil || n.data.ID < int32(31925+r.hall*5) || n.data.ID >= int32(31930+r.hall*5) || s.page != g.dwarves.gatePages[n.data.ID] || !r.zone.includes(position(s.selected)) || !r.zone.includes(n.location()) || s.tombBlocks(position(s.selected), n.location(), now) {
		return s.send(packet{37})
	}
	s.page = ""
	s.pageSource = nil
	if !tombQuestOK(s.journal[620], true) {
		return s.showPage(n, g.stories["noquest"])
	}
	err := s.unlockTomb(r, int(n.data.ID)-31924-r.hall*5, now)
	if errors.Is(err, errNoTombKey) {
		return s.showPage(n, strings.ReplaceAll(g.dwarves.noTombKey, "%npcname%", n.data.Name))
	}
	if err != nil {
		return s.exchangeResult(err)
	}
	return s.syncTombDoors(r, now)
}
func (s *play) unlockTomb(r *tombRoom, slot int, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !now.Before(r.until) {
		return errRefused
	}
	next, err := r.state.unlock(slot, now)
	if err != nil {
		return err
	}
	return s.persistTomb(r, next, now, s.actor.useTombKey)
}
