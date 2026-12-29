//go:build localdev && botworldtest

package interlude

import (
	"strconv"
	"time"

	"l2solo/internal/botconfig"
	pop "l2solo/internal/bots/population"
)

// One owner, the managed world loop. Reconfigure in place so partners and
// replacement sessions always see the same revision between pulses.
type managedBehavior struct {
	bosses                                                []*npc
	half                                                  [79]float64
	kills                                                 map[int32]int
	reserve                                               managedReserve
	scan                                                  pop.Policy
	seed                                                  pop.SeedPolicy
	batch                                                 int
	delay                                                 time.Duration
	resolver, parties, raids, learn, diagnostics, ambient bool
	aggression                                            float64
	language                                              string
	cooldown, pairCooldown, ttl                           time.Duration
	last                                                  map[int32]time.Time
	pairs                                                 map[[2]int32]time.Time
	scenes                                                map[[2]int32]conversation
}

func (b *managedBehavior) apply(v botconfig.Values) {
	const prefix = "BotPopulation."
	on := func(k string) bool { return v.On(prefix + k) }
	number := func(k string) int { n, _ := strconv.Atoi(v[prefix+k]); return n }
	ms := func(k string, minMS int) time.Duration {
		return time.Duration(max(minMS, number(k))) * time.Millisecond
	}
	b.scan = pop.FromProfile(v)
	b.seed = pop.SeedFromProfile(v)
	b.batch = max(1, number("generatedColdBatchSize"))
	b.delay = ms("generatedColdSeedDelayMs", 1000)
	b.parties = on("backgroundPartyEnabled")
	b.resolver = on("backgroundResolverEnabled")
	b.raids = on("opportunisticRaidsEnabled") && b.parties
	b.learn = on("knowledgeErrorsEnabled")
	b.aggression, _ = strconv.ParseFloat(v[prefix+"pvpAggression"], 64)
	b.language = v[prefix+"speechLanguage"]
	b.diagnostics = on("devLogPlayerChat")
	b.ambient = on("ambientScenesEnabled")
	// BotAmbientDirector and BotConversation both check the participants.
	b.cooldown = ms("ambientSceneCooldownMs", 90000)
	b.pairCooldown = ms("ambientPairCooldownMs", 30000)
	b.ttl = ms("ambientSceneTtlMs", 2500)
	if b.last == nil {
		b.last = map[int32]time.Time{}
		b.pairs = map[[2]int32]time.Time{}
		b.scenes = map[[2]int32]conversation{}
	}
	if !b.ambient {
		clear(b.scenes)
	}
}

type conversation struct {
	start time.Time
	line  int
}

func (b *managedBehavior) ready(pair [2]int32, now time.Time) bool {
	return b.ambient && pair[0] != pair[1] && now.Sub(b.last[pair[0]]) >= b.cooldown && now.Sub(b.last[pair[1]]) >= b.cooldown && now.Sub(b.pairs[pair]) >= b.pairCooldown
}

func (w *localWorld) converse(now time.Time) error {
	b := w.behavior
	if b == nil || !b.ambient {
		return nil
	}
	resting := func(s *play) bool {
		if s == nil || s.actor == nil || s.health <= 0 || s.auto != nil || len(s.pending) > 0 || len(s.move.path) > 0 || s.actor.match.Load() != nil {
			return false
		}
		p := w.squad[s].team
		if p == nil || !p.resting || p.focus != nil {
			return false
		}
		r := s.actor.roster()
		return r != nil && p.members[int64(r.members[0].id)] != nil
	}
	for pair, c := range b.scenes {
		a, d := w.owners[pair[0]], w.owners[pair[1]]
		if now.Sub(c.start) >= b.ttl || !resting(a) || !resting(d) || distance2(position(a.selected), position(d.selected)) > 800 {
			delete(b.scenes, pair)
			continue
		}
		if now.Sub(c.start) < time.Duration(c.line)*1500*time.Millisecond {
			continue
		}
		speaker := a
		if c.line == 1 {
			speaker = d
		}
		if err := speaker.process(speaker.ctx, packet{0x38}.text(b.say(14+c.line)).ints(0)); err != nil {
			return err
		}
		c.line++
		if c.line == 3 {
			delete(b.scenes, pair)
		} else {
			b.scenes[pair] = c
		}
	}
	for i, a := range w.owned {
		if !resting(a) {
			continue
		}
		for _, d := range w.owned[i+1:] {
			if !resting(d) {
				continue
			}
			pair := [2]int32{min(a.actor.id, d.actor.id), max(a.actor.id, d.actor.id)}
			if !b.ready(pair, now) || distance2(position(a.selected), position(d.selected)) > 800 {
				continue
			}
			b.last[pair[0]], b.last[pair[1]], b.pairs[pair] = now, now, now
			b.scenes[pair] = conversation{start: now}
			break
		}
	}
	return nil
}

// Original local wording. Keep Russian for unmanaged fixtures.
var managedSpeech = map[string][17]string{
	"ru": {"Пока держусь в стороне.", "Привет! Помню, мы вместе охотились.", "Привет! Мы уже были в одной группе.", "Привет ещё раз!", "Привет!", "Я уже в группе.", "Приглашение отправлено.", "Сейчас не могу.", "Всегда пожалуйста!", "Собираю добычу.", "Сражаюсь.", "В пути.", "Жду цель лидера.", "Ищу монстра.", "Передохнём?", "Да, мне нужно восстановить ману.", "Давай отдохнём здесь."},
	"en": {"I'll keep my distance.", "Hi! We hunted together.", "Hi! We grouped before.", "Hi again!", "Hi!", "Already in a party.", "Invite sent.", "Can't right now.", "You're welcome!", "Picking up loot.", "Fighting.", "On the way.", "Waiting for a target.", "Looking for monsters.", "Time for a break?", "Yes, I need mana.", "Let's rest here."},
	"es": {"Prefiero mantener distancia.", "¡Hola! Cazamos juntos.", "¡Hola! Ya estuvimos en grupo.", "¡Hola de nuevo!", "¡Hola!", "Ya tengo grupo.", "Invitación enviada.", "Ahora no puedo.", "¡De nada!", "Recogiendo botín.", "Luchando.", "En camino.", "Espero un objetivo.", "Busco monstruos.", "¿Descansamos?", "Sí, necesito maná.", "Quedémonos aquí."},
	"fr": {"Je reste à distance.", "Salut ! On a chassé ensemble.", "Salut ! On était dans le même groupe.", "Rebonjour !", "Salut !", "Déjà en groupe.", "Invitation envoyée.", "Pas maintenant.", "De rien !", "Je ramasse le butin.", "En combat.", "En route.", "J'attends une cible.", "Je cherche des monstres.", "Une pause ?", "Oui, il me faut du mana.", "Restons ici."},
	"pt": {"Vou manter distância.", "Olá! Já caçamos juntos.", "Olá! Já estivemos no mesmo grupo.", "Olá de novo!", "Olá!", "Já estou em grupo.", "Convite enviado.", "Agora não posso.", "De nada!", "Pegando itens.", "Lutando.", "A caminho.", "Aguardando um alvo.", "Procurando monstros.", "Uma pausa?", "Sim, preciso de mana.", "Vamos descansar aqui."},
}

func (b *managedBehavior) say(i int) string {
	if b == nil {
		return managedSpeech["ru"][i]
	}
	return managedSpeech[b.language][i]
}
