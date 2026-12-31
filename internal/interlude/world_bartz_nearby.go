package interlude

import (
	"fmt"
	"os"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"
)

// NearbyHunt.advice ranks spawn points, not current targets. Only read
// the static spawn index. No respawn, target or hate state is touched.
func nearbyHuntScore(from presence, n *npc) (float64, bool) {
	if n == nil || n.id <= 0 || n.data == nil || !huntSpawn(n) || n.fieldOwner != 0 || n.control != nil || n.mobileHire || n.flagClan != 0 || n.data.farm != nil ||
		!bartzBand(from.level, from.level, n.data.Level) || absDelta(n.z, from.z) > 3800 {
		return 0, false
	}
	d := distance2(from.point, n.point)
	if d > 40000 || strings.TrimSpace(n.data.Name) == "" || strings.IndexFunc(n.data.Name, unicode.IsControl) >= 0 ||
		len(utf16.Encode([]rune(n.data.Name))) > 48 {
		return 0, false
	}
	score := d + 1300*float64(absDelta(n.data.Level, from.level))
	if n.data.AI.Aggressive {
		score += 800
	}
	return score, true
}

func (g *Game) nearbyHunt(from presence) *npc {
	// cellID uses 2048 horizontal units and 2000 vertical. Scan at most
	// 41*41*5 cells. Expand in rings to stop early in populated regions.
	c := cellID(from.point)
	var best *npc
	var score float64
	for radius := int32(0); radius <= 20; radius++ {
		if best != nil && float64((radius-1)*2048) > score {
			break
		}
		for dx := -radius; dx <= radius; dx++ {
			for dy := -radius; dy <= radius; dy++ {
				if max(dx, -dx, dy, -dy) != radius {
					continue
				}
				for z := c.z - 2; z <= c.z+2; z++ {
					for _, n := range g.npcs[point{c.x + dx, c.y + dy, z}] {
						cost, ok := nearbyHuntScore(from, n)
						if ok && (best == nil || cost < score || cost == score && n.id < best.id) {
							best, score = n, cost
						}
					}
				}
			}
		}
	}
	return best
}

func (g *Game) nearbyHuntLine(from presence) string {
	n := g.nearbyHunt(from)
	if n == nil {
		return fmt.Sprintf("Попробуй мобов %d–%d лвл.", max(1, from.level-1), from.level+1)
	}
	region := g.restart.grid[xy{(n.x >> 15) + 20, (n.y >> 15) + 18}]
	line := fmt.Sprintf("Попробуй %s, %d лвл.", strings.TrimSpace(n.data.Name), n.data.Level)
	warning := ""
	if n.data.AI.Aggressive {
		warning = " Осторожно, агры!"
	}
	for _, town := range gmTowns {
		if town.region == region {
			area := " Район «" + town.label + "»."
			if len(utf16.Encode([]rune("[Бот] "+line+area+warning))) <= 105 {
				line += area
			}
			break
		}
	}
	return line + warning
}

// Caller holds Game.mu. Match the same online peer before and after the
// map lookup so a reconnect cannot inherit another session's answer.
func (s *play) mapSenderLocked(q botQuestion, id int32, name string) *participant {
	g, b := s.game, s.actor
	if id <= 0 || id == b.id || !b.worldHunter || b.here.Load() == nil || g.chat[b] == nil || g.chat[b] != s.inbox {
		return nil
	}
	var h *participant
	for peer, inbox := range g.chat {
		if peer.id == id && peer.name == name && !peer.mapBot && !peer.worldHunter && inbox != nil {
			if h != nil {
				return nil
			}
			h = peer
		}
	}
	if q.player != nil && q.player != h {
		return nil
	}
	return h
}

func (s *play) bartzNearbyReply(q botQuestion, id int32, sender string) bool {
	g := s.game
	if q.group != nil || g == nil || !g.bartzChatEnabled() || os.Getenv("L2SOLO_BARTZ_NEARBY") != "1" {
		return false
	}
	switch strings.ToLower(strings.Join(strings.Fields(strings.TrimRight(strings.TrimSpace(q.text), " !?.")), " ")) {
	case "где мне качаться", "кого мне бить рядом":
	default:
		return false
	}
	return s.bartzMapReply(q, id, sender, g.nearbyHuntLine)
}

func (s *play) bartzMapReply(q botQuestion, id int32, sender string, answer func(presence) string) bool {
	g := s.game
	b := s.actor
	if q.bot != b || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() || !b.mapBot || q.at.Before(s.bartzReplyAfter) {
		return true
	}
	g.mu.Lock()
	h := s.mapSenderLocked(q, id, sender)
	g.mu.Unlock()
	if h == nil {
		return true
	}
	from := h.here.Load()
	if from == nil || from.level <= 0 || from.level >= maximumPlayerLevel {
		return true
	}
	line := "[Бот] " + answer(*from)
	if len(utf16.Encode([]rune(line))) > 105 {
		return true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if s.mapSenderLocked(q, id, sender) == h && h.here.Load() == from &&
		g.partySend(h, packet{0x4a}.ints(b.id, 2).text(b.name).text(line)) {
		s.bartzReplyAfter = q.at.Add(1500 * time.Millisecond)
	}
	return true
}
