package interlude

import (
	"encoding/json"
	"strconv"
	"time"
)

// Scripted lines stay local and never become prompts for the dialogue model.
var fieldLines = map[string][][3]string{
	"ru": {
		{"Куда дальше?", "Давай поищем добычу поблизости.", "Хорошо, держимся вместе."},
		{"Все на месте?", "Да, я рядом.", "Отлично, не отставайте!"},
		{"Как охота?", "Высматриваю редкую добычу. А ты?", "Тоже надеюсь на удачу!"},
		{"Кто смотрит за спиной?", "Я прикрою.", "Спасибо!"},
	},
	"en": {{"Where next?", "Let's hunt nearby.", "Stay together."}, {"Everyone here?", "Right behind you.", "Good, keep up!"}},
	"pt": {{"Para onde vamos?", "Vamos caçar por aqui.", "Vamos ficar juntos."}, {"Todos aqui?", "Estou logo atrás.", "Ótimo, vamos!"}},
	"fr": {{"On va où ?", "Chassons par ici.", "Restons ensemble."}, {"Tout le monde est là ?", "Je te suis.", "Parfait, on y va !"}},
	"es": {{"¿Adónde vamos?", "Cacemos por aquí.", "Sigamos juntos."}, {"¿Estamos todos?", "Estoy detrás de ti.", "¡Bien, vamos!"}},
}

type scenePolicy struct {
	language      string
	interval, ttl time.Duration
}

func readScenePolicy(raw []byte) scenePolicy {
	var v map[string]string
	if json.Unmarshal(raw, &v) != nil || v["ambientScenesEnabled"] != "true" {
		return scenePolicy{}
	}
	lang := v["speechLanguage"]
	if lang == "" {
		lang = "ru"
	}
	if len(fieldLines[lang]) == 0 {
		return scenePolicy{}
	}
	ms := func(key string, fallback, floor int64) time.Duration {
		n, e := strconv.ParseInt(v[key], 10, 32)
		if e != nil || n < 0 {
			n = fallback
		}
		return time.Duration(max(n, floor)) * time.Millisecond
	}
	return scenePolicy{lang, max(ms("ambientSceneCooldownMs", 180000, 90000), ms("ambientPairCooldownMs", 90000, 30000)), ms("ambientSceneTtlMs", 8000, 2500)}
}

// Owned by the world loop. A player near several groups hears one scene.
type fieldScene struct {
	pair          [2]*participant
	audience      []*participant
	next, started time.Time
	line, turn    int
	lang          string
}

func (p *huntingParty) converse(now time.Time, policy scenePolicy, quietUntil map[int32]time.Time) {
	c := &p.scene
	if len(p.members) < 2 || policy.language == "" || c.line > 0 && (c.lang != policy.language || now.Sub(c.started) >= policy.ttl) {
		c.stop()
		return
	}
	if now.Before(c.next) {
		return
	}
	a, b := p.members[0], p.members[1]
	pair := [2]*participant{a.actor, b.actor}
	ready := func(s *play) bool {
		return s.worldBot && s.actor != nil && s.health > 0 && s.auto == nil && s.closingOn == nil && len(s.pending) == 0 && s.actor.match.Load() == nil
	}
	if !ready(a) || !ready(b) || a.actor.roster() == nil || a.actor.roster() != b.actor.roster() || distance3(position(a.selected), position(b.selected)) > 800 || c.line > 0 && pair != c.pair {
		c.stop()
		c.next = now.Add(time.Second)
		return
	}
	g := a.game
	if c.line == 0 {
		c.next = now.Add(time.Second)
		if !c.started.IsZero() && now.Sub(c.started) < policy.interval {
			return
		}
		for id, peer := range a.peers {
			if peer.actor != nil && !peer.actor.mapBot && b.peers[id].actor == peer.actor && !now.Before(quietUntil[id]) {
				c.audience = append(c.audience, peer.actor)
			}
		}
		if len(c.audience) == 0 {
			return
		}
		c.lang, c.pair = policy.language, pair
	}
	speaker := pair[c.line%2]
	lines := fieldLines[c.lang]
	if c.line == 0 {
		c.turn++
	}
	text := lines[(c.turn-1+int(uint32(a.actor.id)))%len(lines)][c.line]
	msg := packet{0x4a}.ints(speaker.id, 0).text(speaker.name).text("[Бот] " + text)
	listeners := c.audience[:0]
	g.mu.Lock()
	for _, player := range c.audience {
		at := player.here.Load()
		if at == nil || player.match.Load() != nil || distance3(at.point, position(a.selected)) > 1250 || distance3(at.point, position(b.selected)) > 1250 || !g.partySend(player, msg) {
			continue
		}
		if c.line == 0 {
			quietUntil[player.id] = now.Add(policy.interval)
		}
		listeners = append(listeners, player)
	}
	g.mu.Unlock()
	clear(c.audience[len(listeners):])
	c.audience = listeners
	if len(listeners) == 0 {
		c.stop()
		return
	}
	if c.line == 0 {
		c.started = now
	}
	c.line++
	if c.line == 3 {
		c.stop()
		return
	}
	c.next = now.Add(1500 * time.Millisecond)
}

func (c *fieldScene) stop() {
	clear(c.audience)
	c.audience = c.audience[:0]
	c.line = 0
	c.pair = [2]*participant{}
}
