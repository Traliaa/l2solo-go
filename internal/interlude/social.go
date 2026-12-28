// CT0 Say2, ChatGeneral, CreatureSay, Npc.onAction and NpcHtmlMessage.
package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/time/rate"
)

type social struct {
	inbox       chan packet
	flood       *rate.Limiter
	approaching int32
	pageSource  *npc
	pathDraw    func(int) int
	wizardRoll  func() int
	page        string
}

func (s *play) joinChat() {
	s.social = social{inbox: make(chan packet, 64), flood: rate.NewLimiter(2, 4)}
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.chat == nil {
		g.chat = make(map[*participant]chan packet)
	}
	g.chat[s.actor] = s.inbox
}

func readText(b []byte, limit int) (string, []byte) {
	var units []uint16
	for len(b) >= 2 && len(units) <= limit {
		v := le.Uint16(b)
		b = b[2:]
		if v == 0 {
			text := string(utf16.Decode(units))
			if strings.IndexFunc(text, func(r rune) bool { return r == utf8.RuneError || unicode.IsControl(r) }) >= 0 {
				return "", nil
			}
			return text, b
		}
		units = append(units, v)
	}
	return "", nil
}

func (s *play) say(b []byte) error {
	text, tail := readText(b, 105)
	if len(tail) != 4 || le.Uint32(tail) != 0 || strings.TrimSpace(text) == "" || s.actor == nil || !s.flood.Allow() {
		return s.send(packet{37})
	}
	c := s.selected
	msg := packet{0x4a}.ints(c.ObjectID, 0).text(c.Name).text(text)
	s.game.broadcast(s.actor, position(c), msg)
	return s.send(msg)
}

// Only the recipient's session writes to its encrypted stream.
func (g *Game) broadcast(sender *participant, from point, msg packet) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for actor, in := range g.chat {
		if actor == sender {
			continue
		}
		if p := actor.here.Load(); p != nil && distance3(from, p.point) <= 1250 {
			select {
			case in <- msg:
			default:
			}
		}
	}
}

func (s *play) socialTick() error {
	for range 16 {
		select {
		case msg := <-s.inbox:
			if err := s.send(msg); err != nil {
				return err
			}
		default:
			return nil
		}
	}
	return nil
}

func (d *npcData) loadPages(root string) error {
	if d.pages != nil || d.Type == "Monster" {
		return nil
	}
	dir := map[string]string{"Merchant": "merchant", "Warehouse": "warehouse", "Trainer": "trainer", "VillageMaster": "villagemaster", "Teleporter": "teleporter", "Guard": "guard"}[d.Type]
	if dir == "" {
		dir = "default"
	}
	return d.loadPagesFrom(root, dir)
}

func (d *npcData) loadPagesFrom(root, dir string) error {
	d.pages = map[int]string{}
	id := strconv.Itoa(int(d.ID))
	files, err := filepath.Glob(filepath.Join(root, "html", dir, id+"*.htm"))
	if err != nil {
		return err
	}
	for _, f := range files {
		name := strings.TrimSuffix(filepath.Base(f), ".htm")
		page := 0
		if name != id {
			suffix, ok := strings.CutPrefix(name, id+"-")
			if !ok {
				continue
			}
			v, e := strconv.Atoi(suffix)
			if e != nil || v <= 0 {
				continue
			}
			page = v
		}
		raw, e := os.ReadFile(f)
		if e != nil {
			return e
		}
		if len(raw) <= 16384 && utf8.Valid(raw) {
			d.pages[page] = string(raw)
		}
	}
	return nil
}

func (s *play) talk(n *npc, page int) error {
	s.fishVendor = 0
	s.page = ""
	if s.duty != nil {
		s.duty.source = nil
		s.duty.page = ""
	}
	if s.knight != nil {
		s.knight.opened(nil, 0)
	}
	if n == nil || n.monster() || n.id != s.target || distance3(position(s.selected), n.location()) > 250 {
		return s.send(packet{37})
	}
	html := n.data.pages[page]
	if s.duty != nil && page == 0 {
		s.duty.source = n
	}
	if s.knight != nil {
		s.knight.opened(n, page)
	}
	s.master = 0
	if m, ok := s.game.fighters[n.data.ID]; ok && page == 0 && n.data.Type == "VillageMasterFighter" {
		html = m.root
		s.master = n.id
	}
	if page == 0 && s.game.levian != nil && isLevian(n) {
		html = s.game.levian[0]
	}
	if page == 0 && s.selected != nil && (s.selected.ClassID != 38 || s.game.report.DarkMystics) && s.game.darkMasters[n.data.ID] != nil {
		html = s.game.darkMasters[n.data.ID][""]
	}
	if page == 0 && s.selected != nil && s.selected.ClassID == 25 {
		if pages := s.game.mageMasters[n.data.ID]; pages != nil {
			html = pages[""]
		}
	}
	if page == 0 && s.game.tutorial != nil {
		name, err := s.firstLesson(n.data.ID)
		if err != nil {
			return err
		}
		if name != "" {
			html = s.game.tutorial[name]
		}
	}
	return s.showPage(n, html)
}
func (s *play) showPage(n *npc, html string) error {
	html = strings.ReplaceAll(html, "%objectId%", strconv.Itoa(int(n.id)))
	msg := packet{15}.ints(n.id).text(html).ints(0)
	if html == "" || len(msg) > 16384 {
		return s.send(packet{37})
	}
	s.pageSource = n
	s.page = html
	return s.send(msg, packet{37})
}

func (s *play) interact(n *npc, now time.Time) error {
	if err := s.stopAttack(); err != nil {
		return err
	}
	from, to := position(s.selected), n.location()
	if distance3(from, to) > 250 && s.game.geo != nil {
		s.move.remaining = s.game.geo.destinations(from, to)
		if next := s.nextSegment(now); next != nil {
			s.approaching = n.id
			return s.send(next)
		}
	}
	return s.talk(n, 0)
}

func hasBypass(html, cmd string) bool {
	return strings.Contains(html, `"bypass `+cmd+`"`) || strings.Contains(html, `"bypass -h `+cmd+`"`)
}

func (s *play) bypass(b []byte) error {
	cmd, rest := readText(b, 128)
	if len(rest) == 0 && s.game.wing != nil {
		if handled, err := s.wingDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.game.wolf != nil {
		if handled, err := s.wolfDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.game.report.ShamanScavenger && strings.HasPrefix(cmd, warehouseScript) {
		return s.dwarfTransfer(cmd, warehouseScript, 417, scavengerPath)
	}
	if len(rest) == 0 && s.game.report.Artisan && strings.HasPrefix(cmd, blacksmithScript) {
		return s.dwarfTransfer(cmd, blacksmithScript, 418, artisanPath)
	}
	if len(rest) == 0 && s.game.report.OrcPaths && strings.HasPrefix(cmd, orcScript) {
		return s.orcTransfer(cmd)
	}
	if len(rest) == 0 && s.game.report.DarkFighters && strings.HasPrefix(cmd, darkScript) {
		return s.darkTransfer(cmd)
	}
	if len(rest) == 0 && s.game.report.ElvenMystics {
		if handled, err := s.mageDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.game.pathPages != nil {
		if handled, err := s.fighterDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.game.clericPages != nil && (cmd == "Script" || cmd == clericAccept) {
		if n := s.visible[s.target]; n != nil && n.data != nil && clericNPC(n.data.ID) {
			if n.id != s.target || s.pageSource != n || !s.ownsCharacter() || s.serviceNPC() != n || !strings.Contains(s.page, `"bypass `+cmd+`"`) {
				return s.send(packet{37})
			}
			return s.clericEvent(n.data.ID, cmd, n)
		}
	}
	if len(rest) == 0 && s.game.wizardPages != nil && (cmd == "Script" || strings.HasPrefix(cmd, wizardScript)) {
		if handled, err := s.wizardDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.duty != nil {
		if s.game.report.PaladinTrials {
			if handled, err := s.trialDialog(cmd); handled {
				return err
			}
		}
		if handled, err := s.dutyDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.knight != nil {
		if handled, err := s.knight.dialog(s, cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && strings.HasPrefix(cmd, "Script ElfHumanFighterChange") {
		return s.fighterAction(cmd)
	}
	if len(rest) == 0 && strings.HasPrefix(cmd, levianScript) && s.game.levian != nil {
		return s.levianMenu(cmd)
	}
	if len(rest) == 0 && (cmd == "Script" || strings.HasPrefix(cmd, "Script "+letters+" ") || strings.HasPrefix(cmd, "Script "+women+" ") || strings.HasPrefix(cmd, "Script "+paagrio+" ")) {
		return s.storyAction(cmd)
	}
	if len(rest) == 0 && strings.HasPrefix(cmd, "npc_") && !strings.Contains(cmd, "_Chat ") {
		return s.service(cmd)
	}
	if len(rest) == 0 && strings.HasPrefix(cmd, "Script Q00999_T0Tutorial ") {
		return s.masterEvent(cmd)
	}
	prefix := fmt.Sprintf("npc_%d_Chat ", s.target)
	suffix, ok := strings.CutPrefix(cmd, prefix)
	page, err := strconv.Atoi(suffix)
	if !ok || len(rest) != 0 || err != nil || page < 0 || (!strings.Contains(s.page, `"bypass `+cmd+`"`) && !strings.Contains(s.page, `"bypass -h `+cmd+`"`)) {
		return s.send(packet{37})
	}
	return s.talk(s.visible[s.target], page)
}
