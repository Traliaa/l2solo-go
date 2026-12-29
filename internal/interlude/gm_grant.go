package interlude

import (
	"crypto/rand"
	"fmt"
	"html"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Reuse executable player lessons, not raw NPC or effect XML.
func (s *play) gmSkillCatalog() map[[2]int32]skillDefinition {
	ranks := make(map[[2]int32]skillDefinition)
	add := func(d skillDefinition) {
		if d.ID > 0 && d.DisplayID > 0 && d.DisplayLevel > 0 {
			ranks[[2]int32{d.ID, d.DisplayLevel}] = d
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.game.classes)) {
		t := s.game.classes[id]
		for _, d := range t.skills {
			add(d)
		}
		for _, v := range t.unlocks {
			add(v.skill)
		}
		for _, v := range s.lessons(t, nil) {
			if v.Def.ID == v.ID && v.Def.DisplayLevel == v.Level {
				add(v.Def)
			}
		}
	}
	if f := s.anglingData(); f != nil {
		for _, v := range f.skills {
			add(v.Def)
		}
	}
	for key, r := range s.game.fighterRanks {
		if d, ok := ranks[[2]int32{key[0], r.price.Base}]; ok && d.Attack != nil {
			d.DisplayLevel = key[1]
			d.Attack = &r.attack
			add(d)
		}
	}
	if m := s.game.gludio; m != nil {
		for key, w := range m.bySkill {
			if d, ok := ranks[[2]int32{key[0], w.Base}]; ok && key[1] >= 101 {
				d.DisplayLevel = key[1]
				add(d)
			}
		}
	}
	return ranks
}

type gmProposal struct {
	from, to    *participant
	kind, token string
	id, amount  int32
	until       time.Time
	generation  uint64
}

func (s *play) gmPage(body string) error {
	page := `<html><body><center><font color="LEVEL">GM console</font></center><br>` + body + `<br><br><a action="bypass -h admin_admin">Главная</a></body></html>`
	return s.send(packet{15}.ints(0).text(page).ints(0), packet{37})
}

func (s *play) gmForm(kind string) error {
	var label, extra string
	args := " $num"
	switch kind {
	case "level":
		label = fmt.Sprintf("Уровень от 1 до %d", s.game.report.PlayerCap)
	case "item":
		label, extra = "ID предмета", "Количество"
	case "skill":
		label, extra = "ID навыка", "Ранг"
	default:
		return s.send(packet{37})
	}
	body := label + `<br1><edit var="num" width=125 type=number>`
	if extra != "" {
		body += "<br>" + extra + `<br1><edit var="amount" width=125 type=number>`
		args += " $amount"
	}
	for _, dest := range []struct{ key, label string }{{"self", "Себе"}, {"target", "Выбранному игроку"}} {
		body += fmt.Sprintf(`<br><button value="%s" action="bypass -h admin_grant %s %s%s" width=200 height=24 back="L2UI_CH3.bigbutton_down" fore="L2UI_CH3.bigbutton">`, dest.label, kind, dest.key, args)
	}
	return s.gmPage(body)
}

func (s *play) gmRecipient(dest string) (*participant, uint64) {
	if dest == "self" {
		return s.actor, 0
	}
	peer := s.peers[s.target]
	if dest == "target" && peer.actor != nil && peer.actor != s.actor && !peer.actor.mapBot && peer.view != nil {
		if v := peer.actor.view.Load(); v.selectable(position(s.selected)) && v.generation == peer.view.generation {
			return peer.actor, v.generation
		}
	}
	return nil, 0
}

func (s *play) gmGrant(args []string) error {
	old := s.gmPending
	s.gmPending = nil
	if len(args) == 1 {
		return s.gmForm(args[0])
	}
	if len(args) == 2 && args[0] == "confirm" {
		if old == nil || old.token != args[1] || !time.Now().Before(old.until) {
			return s.gmNotice("Подтверждение устарело.")
		}
		if old.to != s.actor {
			if to, generation := s.gmRecipient("target"); to != old.to || generation != old.generation {
				return s.gmNotice("Цель изменилась. Выберите игрока заново.")
			}
		}
		return s.submitGrant(*old)
	}
	if len(args) < 3 || len(args) > 4 {
		return s.gmNotice("Заполните все поля.")
	}
	p := gmProposal{from: s.actor, kind: args[0], until: time.Now().Add(30 * time.Second), token: strings.ToLower(rand.Text())}
	p.to, p.generation = s.gmRecipient(args[1])
	if p.to == nil {
		return s.gmNotice("Выберите игрока рядом с вами.")
	}
	n, err := strconv.ParseUint(args[2], 10, 31)
	if err != nil || n == 0 {
		return s.gmNotice("Введите положительное число.")
	}
	p.id = int32(n)
	if len(args) == 4 {
		a, e := strconv.ParseUint(args[3], 10, 31)
		if e != nil || a == 0 {
			return s.gmNotice("Укажите положительное количество или ранг.")
		}
		p.amount = int32(a)
	}
	var detail string
	switch p.kind {
	case "item":
		d, ok := s.game.defs[p.id]
		if !ok || len(d.herb) > 0 || p.amount == 0 || !d.stackable && p.amount > 100 {
			return s.gmNotice("Проверьте ID предмета и количество.")
		}
		detail = fmt.Sprintf("Предмет %s (ID %d)<br>Количество %d", html.EscapeString(d.marketName), p.id, p.amount)
	case "level":
		if p.amount != 0 || int(p.id) > s.game.report.PlayerCap {
			return s.gmNotice("Уровень вне диапазона.")
		}
		detail = fmt.Sprintf("Новый уровень %d<br>Опыт до начала уровня. Изученные навыки сохранятся.", p.id)
	case "skill":
		if _, ok := s.game.gmSkills[[2]int32{p.id, p.amount}]; !ok {
			return s.gmNotice("Этот навык или ранг не поддерживается.")
		}
		detail = fmt.Sprintf("Навык ID %d<br>Ранг %d", p.id, p.amount)
	default:
		return s.send(packet{37})
	}
	s.gmPending = &p
	return s.gmPage(fmt.Sprintf(`Персонаж <font color="LEVEL">%s</font><br>%s<br><br><a action="bypass -h admin_grant confirm %s">Подтвердить</a><br><a action="bypass -h admin_admin">Отмена</a>`, html.EscapeString(p.to.name), detail, p.token))
}
