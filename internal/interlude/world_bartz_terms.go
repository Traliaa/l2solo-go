package interlude

import (
	"os"
	"regexp"
	"strings"
	"time"
)

// HuntTerms.parse / HuntMeet.gate. The entire question must be a meeting
// proposal. A standalone gate phrase is the short form of that proposal.
var termsGate = regexp.MustCompile(`^(?:(?:встретимся|встретиться|встречаемся|встреча|сбор|жду(?: тебя)?|подходи|подлетай|буду|го|гоу|пойдем|погнали|давай)(?: на кач| на фарм| кач| фарм| встретимся)? )?(?:у гк|на гк|к гк|у тп|у гейткипера|у телепортера|у gatekeeper)(?: (?:в )?(.+))?$`)

func parseBartzTerms(text string) (string, bool) {
	key := strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(text), " !?.")), " "))
	m := termsGate.FindStringSubmatch(strings.ReplaceAll(key, "ё", "е"))
	if m == nil {
		return "", false
	}
	switch m[1] {
	case "", "тут", "рядом", "у нас", "плз", "плиз":
		return "", true
	case "гиран", "гирана", "гиране", "гирану", "giran":
		return "giran", true
	case "глудио", "gludio":
		return "gludio", true
	case "глудин", "глудина", "глудине", "gludin":
		return "gludin", true
	case "аден", "адена", "адене", "aden":
		return "aden", true
	case "орен", "орена", "орене", "oren":
		return "oren", true
	case "хейн", "хейна", "хейне", "heine":
		return "heine", true
	case "годдард", "годдарда", "годдарде", "goddard":
		return "goddard", true
	}
	// Never choose one city from multiple or silently substitute a local gate.
	for _, word := range strings.Fields(m[1]) {
		switch word {
		case "где", "найти", "находится", "стоит", "подскажи", "куплю", "продам", "обмен", "трейд", "wtb", "wts", "не", "отбой", "отмена":
			return "", false
		}
	}
	return "?", true
}

// Resolve explicit towns against CT0 restart points. The local form uses
// the sender's position as HuntMeet does, not the bot's distant region.
func (g *Game) bartzTermsLine(city string, here point) string {
	const ask = "Уточни город для встречи у ГК."
	for _, town := range gmTowns {
		anchors := g.restart.towns[town.region]
		if city == "" {
			if g.restart.grid[xy{(here.x >> 15) + 20, (here.y >> 15) + 18}] != town.region {
				continue
			}
			anchors = []point{here}
		} else if city != town.key {
			continue
		}
		var best *npc
		var nearest float64
		for _, center := range anchors {
			g.npcs.near(cellID(center), func(n *npc) {
				if n == nil || n.id <= 0 || n.data == nil || n.data.Type != "Teleporter" || strings.TrimSpace(n.data.Name) == "" || len(g.gates[n.data.ID]) == 0 {
					return
				}
				if !hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports") && !hasBypass(n.data.pages[0], "npc_%objectId%_showTeleports NORMAL") {
					return
				}
				at := n.location()
				d := distance3(center, at)
				if d > 1600 || g.restart.grid[xy{(at.x >> 15) + 20, (at.y >> 15) + 18}] != town.region {
					return
				}
				if best == nil || d < nearest || d == nearest && n.id < best.id {
					best, nearest = n, d
				}
			})
		}
		if best != nil {
			return "Место для встречи — " + town.label + ", ГК " + best.data.Name + "."
		}
		return ask
	}
	return ask
}

func (s *play) bartzTermsReply(q botQuestion, id int32, sender string) bool {
	g := s.game
	if q.group != nil || g == nil || !g.bartzChatEnabled() || os.Getenv("L2SOLO_BARTZ_TERMS") != "1" {
		return false
	}
	city, ok := parseBartzTerms(q.text)
	if !ok {
		return false
	}
	b := s.actor
	if q.bot != b || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() || !b.mapBot || q.at.Before(s.bartzReplyAfter) {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !b.worldHunter || g.chat[b] == nil || g.chat[b] != s.inbox || b.here.Load() == nil || id <= 0 || id == b.id {
		return true
	}
	var h *participant
	for a := range g.chat {
		if a.id == id && a.name == sender && !a.mapBot && !a.worldHunter {
			if h != nil {
				return true
			}
			h = a
		}
	}
	if h == nil || q.player != nil && q.player != h {
		return true
	}
	at := h.here.Load()
	if at == nil {
		return true
	}
	line := g.bartzTermsLine(city, at.point)
	if g.partySend(h, packet{0x4a}.ints(b.id, 2).text(b.name).text("[Бот] "+line)) {
		s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
	}
	return true
}
