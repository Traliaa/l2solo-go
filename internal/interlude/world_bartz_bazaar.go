package interlude

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"time"
)

// Bazaar.request schedules a meeting at a published stall. No escrow or
// private sale: a different customer may still fill the public quote.
// Only the world loop owns the desk. A single worker reads committed stock.
type bazaarDesk struct {
	next     time.Time
	active   map[*play]*bazaarMeet
	checking *bazaarMeet
	reply    chan bool
}

type bazaarMeet struct {
	host   *play
	player *participant
	store  *privateStore
	offer  bartzLastOffer
	until  time.Time
}

func bazaarRequest(text string) (mode byte, qty int32) {
	words := strings.Fields(strings.ToLower(text))
	if len(words) != 3 || words[0] != "встреча" {
		return
	}
	switch words[1] {
	case "куплю":
		mode = 1
	case "продам":
		mode = 3
	default:
		return 0, 0
	}
	n, err := strconv.ParseUint(words[2], 10, 31)
	if err != nil || n < 1 {
		return 0, 0
	}
	return mode, int32(n)
}

func (s *play) bazaarQuote(o bartzLastOffer, mode byte, n int32, now time.Time) (bartzLastOffer, bool) {
	r := o.row
	d, ok := s.game.defs[r.item]
	if !ok || r.item <= 0 || r.item == 57 || d.category == 3 || d.noTrade || d.temporary || len(d.herb) != 0 ||
		n <= 0 || n > r.qty || r.price <= 0 || int64(n)*int64(r.price) > math.MaxInt32 || mode != o.mode ||
		mode != 1 && mode != 3 || !d.stackable && n != 1 {
		return bartzLastOffer{}, false
	}
	o.row.qty = n
	_, ok = s.confirmOffer(o, now)
	return o, ok
}

func (m *bazaarMeet) validLocked() bool {
	s, p := m.host, m.player
	g := s.game
	v := p.view.Load()
	a := s.actor
	return a != nil && p != a && p.id > 0 && !p.mapBot && !p.worldHunter && p.owner != "" && p.owner != s.user &&
		g.chat[p] != nil && g.chat[a] != nil && p.here.Load() != nil && a.here.Load() != nil && p.deal == nil && a.deal == nil &&
		p.match.Load() == nil && v != nil && !v.dead && v.seat == nil && v.store == nil && v.shop == nil && v.mount == 0 &&
		s.store == m.store && s.worldBot && !s.qaPilot && !s.localMapBot && a.worldHunter && s.ownsCharacter() &&
		s.sitting && a.match.Load() == nil && m.offer.owner == a && m.offer.inbox == s.store.requests && s.store.mode == m.offer.mode
}

func (m *bazaarMeet) route() bool {
	s := m.host
	view := m.player.view.Load()
	if view == nil || s.selected == nil || s.game.geo == nil {
		return false
	}
	at := position(s.selected)
	return distance3(view.point, at) <= 3600 && s.game.geo.canMoveToTarget(view.point, at, geoPolicy{}) &&
		s.game.geo.canSeeTarget(view.point, at) && s.game.geo.canSeeTarget(at, view.point)
}

func (s *play) bazaarTellLocked(p *participant, now time.Time, text string) bool {
	if now.Before(s.bartzReplyAfter) || !s.game.partySend(p, packet{0x4a}.ints(s.actor.id, 2).text(s.actor.name).text("[Бот] "+text)) {
		return false
	}
	s.bartzReplyAfter = now.Add(1500 * time.Millisecond)
	return true
}

func (d *bazaarDesk) busy(s *play, p *participant) bool {
	for h, m := range d.active {
		if h == s || m.player == p || m.player.id == p.id || m.player.owner == p.owner {
			return true
		}
	}
	return false
}

func (d *bazaarDesk) replyLocked(s *play, p *participant, old *bartzTradeQuestion, q botQuestion) bool {
	key := strings.ToLower(strings.TrimSpace(q.text))
	m := d.active[s]
	if m == nil && d.checking != nil && d.checking.host == s {
		m = d.checking
	}
	if m != nil && m.player == p && (key == "отбой" || key == "отмена") {
		delete(d.active, s)
		if m == d.checking {
			d.checking = nil
		}
		if old != nil {
			*old = bartzTradeQuestion{}
		}
		s.bazaarTellLocked(p, q.at, "Ок, встречу отменил.")
		return true
	}
	if key != "встреча" && !strings.HasPrefix(key, "встреча ") {
		return false
	}
	if q.at.Before(s.bartzReplyAfter) {
		return true
	}
	tell := func(text string) bool { s.bazaarTellLocked(p, q.at, text); return true }
	if d.busy(s, p) || d.reply != nil || q.at.Before(d.next) {
		return tell("Встреча уже назначена или проверяется. Попробуй позже.")
	}
	mode, n := bazaarRequest(key)
	if old == nil || old.player != p || mode == 0 {
		return tell("Спроси цену, затем напиши «встреча куплю 3» или «встреча продам 3».")
	}
	offer, ok := s.bazaarQuote(old.offer, mode, n, q.at)
	if !ok {
		return tell("Проверь цену, количество и направление сделки.")
	}
	m = &bazaarMeet{host: s, player: p, store: s.store, offer: offer}
	if !m.validLocked() || s.game.db == nil || s.ctx == nil {
		return tell("Сейчас встреча недоступна.")
	}
	g := s.game
	g.mu.Unlock()
	reachable := m.route()
	g.mu.Lock()
	if !m.validLocked() {
		return true
	}
	if !reachable {
		return tell("Нет прямого пути до лавки. Подойди ближе.")
	}
	d.checking = m
	d.next = q.at.Add(500 * time.Millisecond)
	ch := make(chan bool, 1)
	d.reply = ch
	ctx, cancel := context.WithTimeout(s.ctx, 500*time.Millisecond)
	id, user, db := p.id, p.owner, g.db
	go func() {
		defer cancel()
		ch <- bazaarFunds(ctx, db, id, user, offer.mode, offer.row)
	}()
	old.offer = bartzLastOffer{}
	return true
}

// One read-only predicate, never a copy of the player's bag or wallet.
func bazaarFunds(ctx context.Context, db *sql.DB, id int32, user string, mode byte, r goodsLine) bool {
	var ok bool
	err := db.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT 1 FROM interlude_characters c JOIN interlude_items i ON i.character_id=c.object_id
 WHERE c.object_id=$1 AND c.owner_name=$2 AND i.equipped_slot=-1 AND
 (($3::integer=1 AND i.item_id=57 AND i.quantity >= $4)
 OR ($3=3 AND i.item_id=$5 AND i.quantity >= $6 AND i.enchant_level=$7 AND
 NOT EXISTS (SELECT 1 FROM interlude_items a WHERE a.character_id=c.object_id AND a.item_id=57 AND a.quantity>$8))))`,
		id, user, mode, r.qty*r.price, r.item, r.qty, r.enchant, math.MaxInt32-r.qty*r.price).Scan(&ok)
	return err == nil && ok
}

func (d *bazaarDesk) pulse(w *worldTrio, now time.Time) {
	if d.reply == nil && len(d.active) == 0 {
		return
	}
	enabled := !w.qa && w.g.server.ID == 1 && os.Getenv("L2SOLO_BARTZ_BAZAAR") == "1"
	g := w.g
	g.mu.Lock()
	defer g.mu.Unlock()
	for s, m := range d.active {
		if !enabled || !now.Before(m.until) || !m.validLocked() || !s.bartzTradeTalkEnabled() {
			delete(d.active, s)
		}
	}
	select {
	case funded := <-d.reply:
		m := d.checking
		d.reply, d.checking = nil, nil
		if m == nil || !enabled || !m.validLocked() {
			return
		}
		s, r := m.host, m.offer.row
		if !s.bartzTradeTalkEnabled() {
			return
		}
		_, ok := s.bazaarQuote(m.offer, m.offer.mode, r.qty, now)
		g.mu.Unlock()
		reachable := m.route()
		g.mu.Lock()
		if !m.validLocked() {
			return
		}
		job := w.peerTrade.pending
		if !funded || !ok || !reachable || job != nil && job.seller == s || d.busy(s, m.player) || !now.Before(w.giranStalls.active[s]) {
			s.bazaarTellLocked(m.player, now, "Встреча недоступна. Проверь лот и условия обмена.")
			return
		}
		at := position(s.selected)
		text := fmt.Sprintf("%d шт. по %d, всего %d. Жду 3 мин. X %d Y %d. Отбой.", r.qty, r.price, r.price*r.qty, at.x, at.y)
		if s.bazaarTellLocked(m.player, now, text) {
			m.until = now.Add(3 * time.Minute)
			if d.active == nil {
				d.active = make(map[*play]*bazaarMeet)
			}
			d.active[s] = m
			if m.until.After(w.giranStalls.active[s]) {
				w.giranStalls.active[s] = m.until
			}
		}
	default:
	}
}

// Never exclude another customer. A successful public fill replaces the
// store, invalidating the appointment. Only the guest's agreed order is bound.
func (d *bazaarDesk) accepts(s *play, r goodsRequest, own, theirs []goodsLine) bool {
	m := d.active[s]
	if m == nil || m.player != r.from || m.store != s.store {
		return true
	}
	goods := own
	if m.offer.mode == 3 {
		goods = theirs
	}
	if len(goods) != 1 {
		return false
	}
	got, want := goods[0], m.offer.row
	if m.offer.mode == 3 {
		want.object = got.object
	}
	s.game.mu.Lock()
	valid := m.validLocked()
	s.game.mu.Unlock()
	return valid && got == want && m.route()
}
