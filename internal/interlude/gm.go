package interlude

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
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
	if name, ok := strings.CutPrefix(cmd, "//"); ok && !strings.HasPrefix(name, "test_") {
		cmd = "admin_" + strings.ToLower(strings.TrimSpace(name))
	}
	var action string
	switch cmd {
	case "admin_admin":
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
		action = gmTool(cmd)
		if strings.HasPrefix(cmd, "admin_grant ") {
			action = "grant"
		}
	}
	allowed := s.gmAllowed() && action != "unknown"
	var id int32
	if s.actor != nil {
		id = s.actor.id
	}
	slog.Info("CT0 GM request", "account", s.user, "character", id, "action", action, "allowed", allowed)
	if !allowed {
		s.gmPending = nil
		if action == "menu" {
			return s.send(packet{0x4a}.ints(0, 0).text("GM").text("Панель недоступна. Проверьте права GM этого персонажа на выбранном сервере."), packet{37})
		}
		return s.send(packet{37})
	}
	if s.game.gmPractice && action == cmd {
		return s.practiceCommand(cmd)
	}
	if action == "grant" {
		return s.gmGrant(strings.Fields(cmd)[1:])
	}
	s.gmPending = nil
	body := "Телепорт, бафы и восстановление действуют на вас."
	switch action {
	case "teleport", "buffs":
		body = gmLinks(action)
	case "heal", "buff", "travel":
		return s.runGMTool(action, cmd)
	}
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
	html := `<html><body><center><font color="LEVEL">GM console</font></center><br>` + body + `<br><br><a action="bypass -h admin_grant item">Выдать предмет</a><br><a action="bypass -h admin_grant level">Изменить уровень</a><br><a action="bypass -h admin_grant skill">Изучить навык</a><br><a action="bypass -h admin_teleport">Телепорт</a><br><a action="bypass -h admin_buffs">Бафы</a><br><a action="bypass -h admin_heal">Восстановить HP и MP</a><br><a action="bypass -h admin_status">Состояние мира</a><br><a action="bypass -h admin_position">Мои координаты</a><br><a action="bypass -h admin_admin">Главная</a></body></html>`
	return s.send(packet{15}.ints(0).text(html).ints(0), packet{37})
}
