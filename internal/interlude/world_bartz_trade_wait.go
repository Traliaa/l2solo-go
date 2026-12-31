package interlude

import (
	"fmt"
	"os"
	"time"
)

// TradeWait.problem and idle, restricted to published CT0 state.
// Neither the customer's live session nor an inventory is inspected.
func (s *play) tradeWaitHintLocked(player *participant, v *peerView, at point, key string, visible bool) string {
	switch {
	case player.match.Load() != nil || v.seat != nil:
		return "Дождись окончания матча и попробуй снова."
	case v.store != nil || v.shop != nil:
		return "Закрой свою лавку или мастерскую и попробуй снова."
	case player.deal != nil:
		return "Сначала заверши текущий обмен."
	case v.mount != 0:
		return "Сначала спешься, затем выбери меня."
	case distance3(at, v.point) > 150:
		return fmt.Sprintf("Подойди ближе. Моя лавка в Гиране, X %d Y %d Z %d.", at.x, at.y, at.z)
	case !v.selectable(at) || s.game.geo == nil:
		return "Не могу проверить видимость лавки. Попробуй позже."
	case !visible:
		return "Встань так, чтобы между нами не было препятствий, и попробуй снова."
	case s.store.mode == 3 && key == "почему не могу купить":
		return "Я скупаю товары. Здесь можно только продать мне вещи из списка."
	case s.store.mode == 1 && key == "почему не могу продать":
		return "Я продаю товары. Здесь можно только купить вещи из списка."
	}
	return "Выбери меня и щёлкни ещё раз, чтобы открыть лавку. Проверь список товаров."
}

// Called with Game.mu held by bartzTradeReply. As with nearby sale
// announcements, trace sight outside the lock and recheck both sessions.
func (s *play) tradeWaitReplyLocked(player *participant, look *peerView, key string, now time.Time) bool {
	switch key {
	case "почему не могу купить", "почему не могу продать", "как открыть лавку", "почему не открывается лавка":
	default:
		return false
	}
	g := s.game
	if g.server.ID != 1 || os.Getenv("L2SOLO_BARTZ_TRADE_WAIT") != "1" {
		return false
	}
	if player.worldHunter || now.Before(s.bartzReplyAfter) {
		return true
	}
	v := player.view.Load()
	if v == nil || v.dead {
		return true
	}
	visible := true
	if g.geo != nil && distance3(look.point, v.point) <= 150 {
		g.mu.Unlock()
		visible = g.geo.canSeeTarget(look.point, v.point) && g.geo.canSeeTarget(v.point, look.point)
		g.mu.Lock()
	}
	if g.chat[s.actor] == nil || g.chat[player] == nil || s.actor.here.Load() == nil || player.here.Load() == nil ||
		player.view.Load() != v || s.actor.view.Load() != look || player.worldHunter || player.mapBot || s.actor.match.Load() != nil {
		return true
	}
	line := s.tradeWaitHintLocked(player, v, look.point, key, visible)
	if g.partySend(player, packet{0x4a}.ints(s.actor.id, 2).text(s.actor.name).text("[Бот] "+line)) {
		s.bartzReplyAfter = now.Add(1500 * time.Millisecond)
	}
	return true
}
