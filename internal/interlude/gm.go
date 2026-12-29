package interlude

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"l2solo/internal/storage"
)

// Check the latest console decision for this owner and character on every
// command, including requests from a page opened before revocation.
func (s *play) gmAllowed() bool {
	if !s.ownsCharacter() || s.game.db == nil || s.user == "" || s.actor.id <= 0 {
		return false
	}
	ctx, cancel := context.WithTimeout(s.ctx, time.Second)
	defer cancel()
	allowed, err := storage.New(s.game.db).CharacterGM(ctx, storage.CharacterGMParams{ObjectID: s.actor.id, OwnerName: s.user})
	if err != nil {
		slog.Warn("GM authorization unavailable", "character", s.actor.id)
		return false
	}
	return allowed
}

func (s *play) gmCommand(cmd string) error {
	var action string
	switch cmd {
	case "//admin", "admin_admin":
		action = "menu"
	case "admin_status":
		action = "status"
	case "//test_pvp", "//test_olympiad", "//test_end":
		if s.game.gmPractice {
			action = cmd
		} else {
			action = "unknown"
		}
	case "admin_position":
		action = "position"
	default:
		action = "unknown"
	}
	allowed := s.gmAllowed() && action != "unknown"
	var id int32
	if s.actor != nil {
		id = s.actor.id
	}
	slog.Info("CT0 GM request", "account", s.user, "character", id, "action", action, "allowed", allowed)
	if !allowed {
		if action == "menu" {
			return s.send(packet{0x4a}.ints(0, 0).text("GM").text("Панель недоступна. Проверьте права GM этого персонажа на выбранном сервере."), packet{37})
		}
		return s.send(packet{37})
	}
	if s.game.gmPractice && action == cmd {
		return s.practiceCommand(cmd)
	}
	body := "Choose a read-only view."
	switch action {
	case "status":
		s.game.mu.Lock()
		online := len(s.game.chat)
		s.game.mu.Unlock()
		body = fmt.Sprintf("World sessions: %d<br>NPC spawns: %d<br>JSON definitions: %d", online, s.game.report.NPCs, s.game.report.JSONFiles)
	case "position":
		c := s.selected
		body = fmt.Sprintf("Character ID: %d<br>Class ID: %d<br>X: %d Y: %d Z: %d", id, c.ClassID, c.PosX, c.PosY, c.PosZ)
	}
	html := `<html><body><center><font color="LEVEL">GM console</font></center><br>` + body + `<br><br><a action="bypass -h admin_status">World status</a><br><a action="bypass -h admin_position">My position</a><br><a action="bypass -h admin_admin">Menu</a></body></html>`
	return s.send(packet{15}.ints(0).text(html).ints(0), packet{37})
}
