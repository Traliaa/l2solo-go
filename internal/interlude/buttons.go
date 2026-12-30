package interlude

import (
	"fmt"
	"html"
	"strings"
	"time"
)

// CT0 RequestSocialAction, ChangeWaitType2, StartRotating and FinishRotating.
func (s *play) actionButton(b packet) error {
	fail := func() error { return s.send(packet{37}) }
	now := s.commandTime()
	if s.controlled(now, false) {
		return fail()
	}
	c := s.selected
	var msg packet
	switch b[0] {
	case 0x1d:
		if len(b) != 5 || le.Uint32(b[1:]) > 1 || s.mount != 0 || s.sitting == (le.Uint32(b[1:]) == 0) {
			return fail()
		}
		return s.rest(now, nil)
	case 0x1b:
		if len(b) != 5 || now.Before(s.nextGesture) || s.sitting || s.mount != 0 || s.auto != nil || len(s.pending) > 0 || now.Before(s.ready) || len(s.move.path) > 0 || len(s.move.remaining) > 0 {
			return fail()
		}
		id := int32(le.Uint32(b[1:]))
		if id < 2 || id > 13 {
			return fail()
		}
		s.nextGesture = now.Add(time.Second)
		msg = packet{0x2d}.ints(c.ObjectID, id)
	case 0x4a:
		if len(b) != 9 || s.rotating || !s.canRotate(now) {
			return fail()
		}
		side := int32(le.Uint32(b[5:]))
		if side < -1 || side > 1 {
			return fail()
		}
		s.rotating = true
		msg = packet{0x62}.ints(c.ObjectID, int32(le.Uint16(b[1:])), side, 0)
	default:
		return fail()
	}
	s.game.broadcast(s.actor, position(c), msg)
	return s.send(msg)
}

func (s *play) canRotate(now time.Time) bool {
	return s.health > 0 && !s.sitting && s.stall == nil && s.fishingSession == nil && !s.controlled(now, false) && !now.Before(s.ready) && s.auto == nil && len(s.pending) == 0 && len(s.move.path) == 0 && len(s.move.remaining) == 0
}

func (s *play) finishRotation(b packet) error {
	if !s.rotating || len(b) != 9 {
		return s.send(packet{37})
	}
	s.rotating = false
	c := s.selected
	if s.canRotate(s.commandTime()) {
		c.Heading = int32(le.Uint16(b[1:]))
		s.move.dirty = true
	}
	msg := packet{0x63}.ints(c.ObjectID, c.Heading, 0).bytes(0)
	s.game.broadcast(s.actor, position(c), msg)
	return s.send(msg)
}

// Never fall back to general chat if the recipient is unavailable.
func (s *play) whisper(text string, target packet) error {
	g := s.game
	g.mu.Lock()
	to := g.named(target)
	online := to != nil && to != s.actor && (!to.mapBot || to.worldHunter && !s.actor.mapBot && (g.bartzChatEnabled() || g.bartzTalkEnabled()))
	ok := online && g.partySend(to, packet{0x4a}.ints(s.actor.id, 2).text(s.actor.name).text(text))
	g.mu.Unlock()
	if !online {
		return s.send(packet{0x64}.ints(145, 0))
	}
	if !ok {
		return s.send(packet{37})
	}
	return s.send(packet{0x4a}.ints(s.actor.id, 2).text("->" + to.name).text(text))
}

// ShowBoard always sends all three fragments to clear any previous page.
func (s *play) community(cmd string) error {
	c := s.selected
	var body string
	if strings.HasPrefix(cmd, "_bbsmarket") && s.game.server.ID == 1 {
		var err error
		body, err = s.marketBoard(cmd)
		if err != nil {
			return err
		}
	} else {
		switch cmd {
		case "_bbshome":
			body = fmt.Sprintf("Мир %d &nbsp; | &nbsp; %s<br>Уровень %d &nbsp; | &nbsp; SP %d", s.game.server.ID, html.EscapeString(c.Name), s.base().level, c.Sp)
			if s.boardChecks != nil && s.boardChecks.Allow() && s.gmAllowed() {
				body += `<br><a action="bypass admin_admin">Панель GM</a>`
			}
			if p := s.actor.roster(); p != nil {
				body += "<br><br>Группа"
				for _, m := range p.members {
					body += "<br1>" + html.EscapeString(m.name)
				}
			}
		case "_bbsloc":
			minutes := gameMinutes(s.game.reference, s.commandTime())
			body = fmt.Sprintf("Игровое время %02d:%02d<br><br>X %d &nbsp; Y %d &nbsp; Z %d", minutes/60, minutes%60, c.PosX, c.PosY, c.PosZ)
		case "_bbsclan":
			clan := s.actor.clan
			body = "Вы не состоите в клане."
			if clan.id != 0 {
				body = fmt.Sprintf("Клан %s<br>Уровень %d", html.EscapeString(clan.name), clan.rank)
			}
		case "_bbsgetfav", "_bbsmemo", "_bbsmail", "_bbsfriends", "bbs_add_fav":
			body = "Этот раздел пока недоступен."
		default:
			return s.send(packet{37})
		}
		if s.game.server.ID == 1 {
			body += `<br><a action="bypass _bbsmarket">Лавки рядом</a>`
		}
	}
	page := `<html><body><center><font color="LEVEL">L2Solo</font><br><a action="bypass _bbshome">Персонаж</a> &nbsp; <a action="bypass _bbsloc">Местоположение</a> &nbsp; <a action="bypass _bbsclan">Клан</a><br><br>` + body + `</center></body></html>`
	fragment := func(id, content string) packet {
		p := packet{0x6e, 1}
		for _, link := range []string{"_bbshome", "_bbsgetfav", "_bbsloc", "_bbsclan", "_bbsmemo", "_bbsmail", "_bbsfriends", "bbs_add_fav"} {
			p = p.text("bypass " + link)
		}
		return p.text(id + "\b" + content)
	}
	return s.send(fragment("101", page), fragment("102", ""), fragment("103", ""))
}
