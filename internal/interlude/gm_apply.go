package interlude

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	"l2solo/internal/storage"
)

// Only the destination's session may mutate its inventory or progression.
type gmRequest struct {
	proposal gmProposal
	result   chan string
}

func (s *play) gmReady() bool {
	if !s.marketReadyPlayer() || s.battlefield != nil {
		return false
	}
	s.game.mu.Lock()
	defer s.game.mu.Unlock()
	return s.actor.deal == nil
}

func (s *play) submitGrant(p gmProposal) error {
	if !s.gmReady() {
		return s.gmNotice("Завершите текущее действие.")
	}
	if p.to == s.actor {
		msg, err := s.applyGrant(p)
		if err != nil {
			return err
		}
		return s.gmNotice(msg)
	}
	r := gmRequest{p, make(chan string, 1)}
	select {
	case p.to.gmRequests <- r:
	case <-s.ctx.Done():
		return s.ctx.Err()
	case <-time.After(1500 * time.Millisecond):
		return s.gmNotice("Игрок недоступен.")
	}
	select {
	case msg := <-r.result:
		return s.gmNotice(p.to.name + ": " + msg)
	case <-s.ctx.Done():
		return s.ctx.Err()
	case <-time.After(6 * time.Second):
		return s.gmNotice("Проверьте результат у игрока перед повтором.")
	}
}

func (s *play) gmTick() error {
	if s.actor == nil {
		return nil
	}
	select {
	case r := <-s.actor.gmRequests:
		msg, err := s.applyGrant(r.proposal)
		r.result <- msg
		return err
	default:
		return nil
	}
}

func (s *play) applyGrant(p gmProposal) (string, error) {
	if s.actor != p.to || !s.gmReady() || !time.Now().Before(p.until) {
		return "Персонаж занят или подтверждение устарело.", nil
	}
	if p.from != p.to {
		v := s.actor.view.Load()
		if v == nil || v.generation != p.generation || !p.from.view.Load().selectable(position(s.selected)) {
			return "Цель недоступна.", nil
		}
	}
	c := s.selected
	before := s.actor.progress.Load()
	var gain storage.GMSetXPRow
	ctx, cancel := context.WithTimeout(s.ctx, 3*time.Second)
	defer cancel()
	err := s.commitExchange(ctx, func(ctx context.Context, q *storage.Queries, _ *sql.Tx) error {
		ok, e := q.CharacterGM(ctx, storage.CharacterGMParams{ObjectID: p.from.id, OwnerName: p.from.owner})
		if e != nil {
			return e
		}
		if !ok {
			return errRefused
		}
		switch p.kind {
		case "item":
			if e = s.lockGoods(ctx, q); e != nil {
				return e
			}
			lines := []goodsLine{{item: p.id, qty: p.amount}}
			if !s.game.defs[p.id].stackable {
				if int(p.amount) > 100-len(s.bag()) {
					return errRefused
				}
				lines = make([]goodsLine, p.amount)
				for i := range lines {
					lines[i] = goodsLine{item: p.id, qty: 1}
				}
			}
			return s.goodsSnapshot().creditGoods(ctx, q, lines, s.base().maxLoad)
		case "level":
			t := s.base()
			if t.curve == nil || int(p.id) >= t.curve.Max || t.level == p.id {
				return errRefused
			}
			xp := t.curve.ToLevel[p.id]
			if t.atXP(xp).level != p.id {
				return errRefused
			}
			gain, e = q.GMSetXP(ctx, storage.GMSetXPParams{OwnerName: s.user, ObjectID: c.ObjectID, ClassID: c.ClassID, ExpectedXp: c.Xp, NewXp: xp})
			return e
		case "skill":
			for _, d := range s.base().shownSkills() {
				if d.ID == p.id && d.DisplayLevel >= p.amount {
					return errRefused
				}
			}
			n, e := q.GMTeach(ctx, storage.GMTeachParams{OwnerName: s.user, ObjectID: c.ObjectID, ClassID: c.ClassID, Skill: p.id, Rank: p.amount})
			if e != nil {
				return e
			}
			if n != 1 {
				return errRefused
			}
			return nil
		}
		return errRefused
	})
	slog.Info("CT0 GM grant", "issuer", p.from.id, "recipient", c.ObjectID, "kind", p.kind, "id", p.id, "amount", p.amount, "committed", err == nil)
	if errors.Is(err, errRefused) {
		switch p.kind {
		case "item":
			return "Проверьте вес, свободные ячейки и количество.", nil
		case "level":
			return "Уровень уже установлен или недоступен.", nil
		default:
			return "Навык уже изучен либо действие недоступно.", nil
		}
	}
	if err != nil {
		slog.Warn("GM transaction failed", "character", c.ObjectID, "error", err)
		return "Ошибка базы данных. Проверьте результат перед повтором.", nil
	}
	if p.kind == "level" {
		s.actor.progress.CompareAndSwap(before, &storage.AwardInterludeRow{Xp: gain.Xp, Sp: gain.Sp})
	}
	return "Изменения сохранены.", s.refreshGrant(p, gain)
}

func (s *play) refreshGrant(p gmProposal, gain storage.GMSetXPRow) error {
	switch p.kind {
	case "item":
		return s.reloadGoods()
	case "level":
		s.selected.Xp, s.selected.Sp = gain.Xp, gain.Sp
		t := s.base()
		s.health = t.hp
		s.setMana(t.mp)
		s.actor.here.Store(&presence{position(s.selected), t.level})
	case "skill":
		if err := s.resumeTraining(s.ctx); err != nil {
			return err
		}
		if err := s.refreshSkillShortcuts(p.id); err != nil {
			return err
		}
	}
	s.publishPeer()
	return s.send(s.info(), s.vitals(), s.base().skillList())
}
