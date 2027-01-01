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
	publicPartyBusy bool
	rotating        bool
	nextGesture     time.Time
	trioReplyAfter  time.Time
	bartzReplyAfter time.Time
	referrals       []bartzReferral
	bartzRecent     [4]bartzRecentTopic
	banter          bartzBanter
	witness         witnessBook
	clanQuestions   bartzClanQuestions
	clanGrowth      bartzClanGrowth
	orderReplyAfter time.Time
	partyWindow
	inbox                   chan packet
	flood                   *rate.Limiter
	crestReads, crestWrites *rate.Limiter
	boardChecks             *rate.Limiter
	approaching             int32
	pageSource              *npc
	pathDraw                func(int) int
	wizardRoll              func() int
	page                    string
}

func (s *play) joinChat() {
	s.loadAidBeforeChat()
	s.social = social{inbox: make(chan packet, 64), flood: rate.NewLimiter(2, 4), boardChecks: rate.NewLimiter(2, 4)}
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.chat == nil {
		g.chat = make(map[*participant]chan packet)
	}
	s.actor.worldHunter = s.worldBot && !s.qaPilot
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
	if len(tail) < 4 || strings.TrimSpace(text) == "" || s.actor == nil || !s.flood.Allow() {
		return s.send(packet{37})
	}
	if le.Uint32(tail) == 2 {
		return s.whisper(text, tail[4:])
	}
	if len(tail) != 4 {
		return s.send(packet{37})
	}
	// Keep the menu command private even when a different chat tab is active.
	switch le.Uint32(tail) {
	case 0, 1, 3, 4, 8, 9:
		cmd := strings.TrimSpace(text)
		if strings.EqualFold(cmd, "//admin") || strings.EqualFold(cmd, ".admin") {
			return s.gmCommand("//admin")
		}
	}
	if le.Uint32(tail) == 9 {
		return s.allianceView(text)
	}
	if le.Uint32(tail) == 4 {
		return s.clanMessage(text)
	}
	if le.Uint32(tail) == 0 && strings.HasPrefix(text, "//") {
		return s.gmCommand(text)
	}
	c := s.selected
	if kind := int32(le.Uint32(tail)); kind == 1 || kind == 8 {
		msg := packet{0x4a}.ints(c.ObjectID, kind).text(c.Name).text(text)
		s.game.broadcastWithin(s.actor, position(c), msg, 10000)
		return s.send(msg)
	}
	if kind := int32(le.Uint32(tail)); kind != 3 && kind != 0 {
		msg := packet{0x4a}.ints(c.ObjectID, kind).text(c.Name).text(text)
		if s.game.groupChat(s.actor, kind, msg) {
			return s.send(msg)
		}
		return s.send(packet{37})
	}
	if le.Uint32(tail) == 3 {
		g := s.game
		g.mu.Lock()
		r := s.actor.party.Load()
		msg := packet{0x4a}.ints(c.ObjectID, 3).text(c.Name).text(text)
		if r != nil {
			s.noteAidReturnLocked(r, text, s.commandTime())
			if g.bartzOrdersEnabled() {
				s.bartzPartyCommandLocked(r, text, s.commandTime())
			}
			for _, m := range r.members {
				if m != s.actor {
					g.partySend(m, msg)
				}
			}
		}
		g.mu.Unlock()
		if r == nil {
			return s.send(packet{37})
		}
		return s.send(msg)
	}
	msg := packet{0x4a}.ints(c.ObjectID, 0).text(c.Name).text(text)
	s.game.broadcast(s.actor, position(c), msg)
	return s.send(msg)
}

// Only the recipient's session writes to its encrypted stream.
func (g *Game) broadcast(sender *participant, from point, msg packet) {
	g.broadcastWithin(sender, from, msg, 1250)
}

func (g *Game) broadcastWithin(sender *participant, from point, msg packet, radius float64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for actor, in := range g.chat {
		if actor == sender {
			continue
		}
		if p := actor.here.Load(); p != nil && distance3(from, p.point) <= radius {
			select {
			case in <- msg:
			default:
			}
		}
	}
}

func (s *play) socialTick() error {
	if s.actor != nil && s.actor.clanUpdate.Load() != nil {
		if err := s.syncBartzClanRank(); err != nil {
			return err
		}
	}
	if s.actor != nil && s.actor.allyRefresh.Swap(false) && s.actor.clan.id != 0 {
		s.publishPeer()
		if err := s.send(s.info()); err != nil {
			return err
		}
		if err := s.sendRoster(); err != nil {
			return err
		}
	}
	for range 16 {
		select {
		case msg := <-s.inbox:
			// The owning session alone may inspect its visible NPC map.
			if len(msg) >= 15 && msg[0] == 0x02 && le.Uint32(msg[9:]) == 1000000+27022 && !s.knowsSpeaker(msg) {
				continue
			}
			if s.qaPilot {
				continue
			}
			if s.worldBot {
				if s.hearPublicParty(msg) {
					continue
				}
				s.trioChat(msg)
				if len(msg) >= 9 && msg[0] == 0x4a && le.Uint32(msg[5:]) == 3 && s.game.bartzOrdersEnabled() {
					_, rest := readText(msg[9:], 32)
					line, _ := readText(rest, 105)
					if bartzAssistCommand(line) != "" {
						continue // Already handled by the sender. Never prompt a model.
					}
				}
				if s.game.bartzTalkEnabled() && s.hearBartzTalk(msg, time.Now()) {
					continue
				}
				s.hearQuestion(msg)
				continue
			}
			if s.writes != nil && s.writes.solo != nil {
				if err := s.writes.solo.chat(s, msg); err != nil {
					return err
				}
				continue
			}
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
	if err := d.loadPagesFrom(root, dir); err != nil {
		return err
	}
	return d.loadCruma(root)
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
	s.shadowVendor, s.shadowList = 0, 0
	s.fishVendor = 0
	s.petVendor = 0
	s.shotVendor = 0
	s.smith = 0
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
	if n.tomb != nil {
		return s.tombChest(n, s.commandTime())
	}
	if (n.data.ID == 35100 || n.data.ID == 35102) && s.game.gludio != nil {
		return s.defencePage(n)
	}
	if n.data.ID == 35101 && s.game.gludio != nil {
		return s.showPage(n, `<html><body><a action="bypass -h RideWyvern">Ride Wyvern (25 B crystals)</a></body></html>`)
	}
	if n.dwarfOwner != 0 && n.dwarfOwner == s.actor.id && (n.data.ID == 31596 || n.data.ID == 31601) {
		for _, q := range dwarfQuests {
			if dwarfClass(q.id, s.selected.ClassID) && q.id < 200 && s.journal[q.id] == 17 {
				return s.dwarfTalk(n, q, "talk")
			}
		}
	}
	html := n.data.pages[page]
	if page == 0 && s.game.dwarves != nil {
		if n.data.ID == abercrombie && s.game.dwarves.pages[18] != nil {
			pages := s.game.dwarves.abercrombie
			switch {
			case s.count(7247) > 0:
				html = pages[2]
			case s.count(7246) > 0:
				html = pages[1]
			}
		}
		if pages, ok := s.game.dwarves.alliance[n.data.ID]; ok {
			mark := int32(7211)
			if n.data.ID >= 31378 {
				mark = 7221
			}
			html = pages[0]
			for i := range int32(5) {
				if s.count(mark+i) > 0 {
					html = pages[1]
					if i >= 2 {
						html = pages[2]
					}
					break
				}
			}
		}
	}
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
	if page == 0 && (isLevian(n) || s.selected != nil && s.selected.ClassID == 10) {
		if pages := s.game.humanMenu(n); pages != nil {
			html = pages[0]
		}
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
	if page == 0 && s.game.dwarves != nil && s.game.dwarves.destiny {
		if n.data.ID == 31862 {
			html = vortexPage
		}
		if destinyNPC(n.data.ID) && !hasBypass(html, "Script") {
			html = destinyMenu(html)
		}
		if subclassTeacher(n) != 0 {
			html = s.clanMenu(s.classMenu(html, n))
		}
	}
	if s.career != nil && page == 0 {
		if n.data.ID == 31537 && s.game.careers.pages["farm"] != nil {
			html = s.game.careers.pages["farm"]["31537.html"]
		}
		html = s.careerMenu(n, html)
	}
	if page == 0 && n.data.ID == 30358 {
		html = s.thifiellMenu(n, html)
	}
	return s.showPage(n, s.enchantLink(n, html))
}
func (s *play) showPage(n *npc, html string) error {
	html = strings.ReplaceAll(html, "%objectId%", strconv.Itoa(int(n.id)))
	msg := packet{15}.ints(n.id).text(html).ints(0)
	if html == "" || len(msg) > 16384 {
		return s.send(packet{37})
	}
	s.petVendor = 0
	s.shotVendor = 0
	s.smith = 0
	s.shadowVendor, s.shadowList = 0, 0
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

// ScriptLink selects onTalk only for a name without an event. Callers
// still validate the unmodified command against the displayed page.
func scriptSelection(cmd string, target int32) string {
	if strings.HasPrefix(cmd, "npc_") {
		cmd = strings.TrimPrefix(cmd, fmt.Sprintf("npc_%d_", target))
	}
	name, ok := strings.CutPrefix(cmd, "Script ")
	if !ok || !strings.HasPrefix(name, "Q") || strings.ContainsAny(name, " \t\r\n") {
		return ""
	}
	return name
}

func (s *play) bypass(b []byte) error {
	cmd, rest := readText(b, 128)
	if len(rest) == 0 && cmd == "Script ShadowWeapons" {
		return s.shadowTalk(s.visible[s.target])
	}
	if len(rest) == 0 && cmd == crumaEnter {
		return s.crumaTravel(cmd)
	}
	if len(rest) == 0 && (strings.HasPrefix(cmd, "_bbs") || cmd == "bbs_add_fav") {
		return s.community(cmd)
	}
	if len(rest) == 0 && (cmd == "Script" || strings.HasPrefix(cmd, "Script Q000")) {
		if handled, err := s.travelDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && len(s.game.hunts) > 0 && (cmd == "Script" || strings.HasPrefix(cmd, "Script Q00")) {
		if handled, err := s.huntDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.game.report.QuestForFishingShot && (cmd == "Script" || strings.HasPrefix(cmd, shotScript)) {
		if n := s.visible[s.target]; n != nil && n.data != nil && n.data.Type == "Fisherman" {
			if cmd == "Script" && s.game.dwarves != nil && baitFisherman(n.data.ID) {
				if handled, err := s.dwarfDialog(cmd); handled {
					return err
				}
			}
			return s.shotTalk(n, cmd)
		}
	}
	if len(rest) == 0 && s.game.repent != nil {
		if handled, err := s.repentDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && strings.HasPrefix(cmd, "Gludio ") {
		return s.manageGludio(cmd, nil)
	}
	if len(rest) == 0 && (strings.HasPrefix(cmd, "Script AllianceMaster") || strings.Contains(cmd, "_create_ally ") || strings.HasSuffix(cmd, "_dissolve_ally")) {
		return s.allyDialog(cmd)
	}
	if len(rest) == 0 && cmd == "RideWyvern" {
		return s.wyvern()
	}
	if len(rest) == 0 && (cmd == academyOpen || cmd == academyCancel || strings.HasPrefix(cmd, "npc_") && strings.Contains(cmd, "_create_academy ")) {
		return s.academyMaster(cmd)
	}
	if len(rest) == 0 && (strings.HasPrefix(cmd, "ClanCreate ") || strings.HasPrefix(cmd, "ClanRaise ")) {
		return s.clanMaster(cmd)
	}
	if len(rest) == 0 && cmd == "BaiumEnter" {
		return s.enterVortex()
	}
	if len(rest) == 0 && strings.HasPrefix(cmd, "ClassSlot ") {
		return s.chooseClass(cmd)
	}
	if strings.HasPrefix(cmd, "admin_") {
		if len(rest) != 0 || s.flood == nil || !s.flood.Allow() {
			return s.send(packet{37})
		}
		return s.gmCommand(cmd)
	}
	if len(rest) == 0 && (s.game.darkPages != nil || len(s.game.darkRepeat) > 0) && (cmd == "Script" || strings.HasPrefix(cmd, "Script Q00") || scriptSelection(cmd, s.target) != "") {
		if handled, err := s.darkDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && (s.journal[4] > 0 || s.journal[5] > 0) && (cmd == "Script" || scriptSelection(cmd, s.target) != "") {
		if handled, err := s.collectionChoice(cmd); handled {
			return err
		}
	}
	// Some village NPCs also offer profession quests. Resolve the current
	// collection before dispatching their shared Script action.
	if len(rest) == 0 && cmd == "Script" && s.activeCollection() {
		return s.storyAction(cmd)
	}
	if len(rest) == 0 && s.game.dwarves != nil && strings.HasPrefix(cmd, "Script") {
		if handled, err := s.dwarfDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.career != nil {
		if handled, err := s.careerDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.game.advanced != nil && s.career == nil {
		if s.game.advanced.wizardPages != nil && (cmd == "Script "+necromancer.script || strings.HasPrefix(cmd, "Script "+necromancer.script+" ")) {
			return s.necromancerDialog(cmd)
		}
		if handled, err := s.advancedDialog(cmd); handled {
			return err
		}
	}
	if len(rest) == 0 && s.game.wing != nil {
		if s.game.report.BigAdventure {
			if handled, err := s.adventureDialog(cmd); handled {
				return err
			}
		}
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
	if len(rest) == 0 && s.game.report.Warsmith && strings.HasPrefix(cmd, warsmithScript) {
		return s.dwarfSecond(cmd, warsmithPath, warsmithScript, s.game.warsmith)
	}
	if len(rest) == 0 && s.game.report.BountyHunter && strings.HasPrefix(cmd, bountyScript) {
		return s.dwarfSecond(cmd, bountyPath, bountyScript, s.game.bounty)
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
	if len(rest) == 0 && s.game.clericPages != nil && (cmd == "Script" || cmd == clericAccept || scriptSelection(cmd, s.target) == clericQuest) {
		if n := s.visible[s.target]; n != nil && n.data != nil && clericNPC(n.data.ID) {
			if n.id != s.target || s.pageSource != n || !s.ownsCharacter() || s.serviceNPC() != n || !hasBypass(s.page, cmd) {
				return s.send(packet{37})
			}
			if scriptSelection(cmd, s.target) == clericQuest {
				if n.data.ID != 30022 && s.journal[405] <= 0 {
					return s.send(packet{37})
				}
				cmd = "Script"
			}
			return s.clericEvent(n.data.ID, cmd, n)
		}
	}
	if len(rest) == 0 && s.game.wizardPages != nil && (cmd == "Script" || strings.HasPrefix(cmd, wizardScript) || scriptSelection(cmd, s.target) == wizardQuest) {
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
	if len(rest) == 0 && (cmd == "Script" || cmd == sealAccept || cmd == sealDetails || strings.HasPrefix(cmd, "Script "+minersFavor+" ") || strings.HasPrefix(cmd, "Script "+letters+" ") || strings.HasPrefix(cmd, "Script "+women+" ") || strings.HasPrefix(cmd, "Script "+paagrio+" ")) {
		return s.storyAction(cmd)
	}
	if len(rest) == 0 && strings.HasPrefix(cmd, "npc_") && strings.HasSuffix(cmd, "_TerritoryStatus") {
		return s.territoryStatus(cmd, s.game.territoryLord)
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
