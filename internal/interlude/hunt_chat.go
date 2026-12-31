package interlude

import (
	"context"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"l2solo/internal/botconfig"
)

type botQuestion struct {
	bot, player *participant
	group       *partyRoster
	text        string
	at          time.Time
}

// Only the named hunter answers general chat. In party chat the leader
// also accepts questions without an address. Never enqueue bot replies.
func (s *play) hearQuestion(msg packet) {
	if v := s.bazaar.street; v != nil && v.hear(msg) {
		return
	}
	g := s.game
	if !s.worldBot || s.health <= 0 || len(msg) < 9 || msg[0] != 0x4a {
		return
	}
	channel := le.Uint32(msg[5:])
	local := !s.qaPilot && g.bartzChatEnabled()
	if g.dialogue == nil && !local || channel != 0 && channel != 3 && (!local || channel != 2) {
		return
	}
	sender, rest := readText(msg[9:], 32)
	text, tail := readText(rest, 105)
	if tail == nil || len(tail) != 0 || strings.HasPrefix(text, "[Бот] ") {
		return
	}
	q := botQuestion{bot: s.actor, at: time.Now()}
	if channel == 3 {
		q.group = s.actor.roster()
		if q.group == nil || len(q.group.members) == 0 {
			return
		}
	}
	name, body, directed := strings.Cut(text, ",")
	if directed {
		if !strings.EqualFold(strings.TrimSpace(name), s.actor.name) {
			return
		}
		text = body
	} else if channel != 2 && (q.group == nil || q.group.members[0] != s.actor || !strings.HasSuffix(strings.TrimSpace(text), "?")) {
		return
	}
	q.text = strings.TrimSpace(text)
	if q.text == "" || strings.EqualFold(q.text, "пати") || strings.EqualFold(q.text, "статус") || strings.HasPrefix(q.text, "/") {
		return
	}
	id := int32(le.Uint32(msg[1:]))
	if local && s.bartzReply(q, id, sender, channel == 2) {
		return
	}
	if channel == 2 || g.dialogue == nil {
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	for actor := range g.chat {
		if actor.id != id {
			continue
		}
		q.player = actor
		if q.valid(g) {
			select {
			case g.dialogue <- q:
			default:
			}
		}
		return
	}
}

// Caller holds Game.mu. Match session identities, not reusable character IDs.
func (q botQuestion) valid(g *Game) bool {
	if q.player == q.bot || g.chat[q.player] == nil || g.chat[q.bot] == nil {
		return false
	}
	if q.group != nil {
		return q.player.roster() == q.group && q.bot.roster() == q.group
	}
	a, b := q.bot.here.Load(), q.player.here.Load()
	return a != nil && b != nil && distance3(a.point, b.point) <= 1250
}

func (q botQuestion) deliver(g *Game, text string) bool {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" || len(utf16.Encode([]rune(text))) > 98 || strings.ContainsAny(text, "<>") || strings.Contains(text, "://") || strings.HasPrefix(text, "/") || strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return false
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if !q.valid(g) {
		return false
	}
	kind := int32(0)
	if q.group != nil {
		kind = 3
	}
	msg := packet{0x4a}.ints(q.bot.id, kind).text(q.bot.name).text("[Бот] " + text)
	origin := q.bot.here.Load()
	if origin == nil {
		return false
	}
	sent := false
	for a := range g.chat {
		if a == q.bot {
			continue
		}
		if q.group != nil {
			if a.roster() != q.group {
				continue
			}
		} else {
			p := a.here.Load()
			if p == nil || distance3(p.point, origin.point) > 1250 {
				continue
			}
		}
		if g.partySend(a, msg) && a == q.player {
			sent = true
		}
	}
	return sent
}

func dialogueRequest(v botconfig.Values, q botQuestion) (botconfig.Request, bool) {
	if !v.On("AI.enabled") || !v.On("BotPopulation.enabled") || v["AI.apiUrl"] != botconfig.Local {
		return botconfig.Request{}, false
	}
	role, model := "dialogue", v["AI.model"]
	if q.group != nil {
		role = "party"
		if v["AI.partyRouterModel"] != "" {
			model = v["AI.partyRouterModel"]
		}
	}
	if model != "lineage2-user:latest" && model != "lineage2-user:fast" {
		return botconfig.Request{}, false
	}
	prompt := "Ты игровой бот " + q.bot.name + " в Lineage II Interlude. Охотишься в группе. Ответь по-русски одной короткой репликой до 80 символов. Не пиши команды, ссылки или личные данные. Не обещай совершить игровые действия. Приглашение проси у лидера фразой Имя, пати."
	return botconfig.Request{Model: role, Tokens: 96, Messages: []botconfig.Message{{Role: "system", Content: prompt}, {Role: "user", Content: q.text}}}, true
}

func (g *Game) serveDialogue(ctx context.Context) {
	var gateway botconfig.Gateway
	var last *participant
	var next time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case q := <-g.dialogue:
			if time.Since(q.at) > 12*time.Second || (q.player == last && q.at.Before(next)) {
				continue
			}
			g.mu.Lock()
			valid := q.valid(g)
			g.mu.Unlock()
			if !valid {
				continue
			}
			last, next = q.player, q.at.Add(3*time.Second)
			g.answerQuestion(ctx, &gateway, q)
		}
	}
}

type dialogueGateway interface {
	Chat(context.Context, botconfig.Values, string, botconfig.Request) (botconfig.Response, error)
}

func (g *Game) answerQuestion(parent context.Context, gateway dialogueGateway, q botQuestion) {
	ctx, cancel := context.WithTimeout(parent, 35*time.Second)
	defer cancel()
	var rev int64
	var raw []byte
	if err := g.db.QueryRowContext(ctx, "SELECT revision,settings FROM public.bot_profile WHERE server_id=$1", g.server.ID).Scan(&rev, &raw); err != nil {
		if ctx.Err() == nil {
			slog.Warn("bot dialogue profile unavailable")
		}
		return
	}
	v, err := botconfig.Decode(raw)
	if err != nil {
		return
	}
	req, ok := dialogueRequest(v, q)
	if !ok {
		return
	}
	res, err := gateway.Chat(ctx, v, "", req)
	if err != nil {
		if ctx.Err() == nil {
			slog.Warn("bot dialogue unavailable", "world", g.server.ID, "role", req.Model, "error", err)
		}
		return
	}
	if len(res.Choices) != 1 {
		return
	}
	var current int64
	if g.db.QueryRowContext(ctx, "SELECT revision FROM public.bot_profile WHERE server_id=$1", g.server.ID).Scan(&current) != nil || current != rev || ctx.Err() != nil {
		return
	}
	if q.deliver(g, res.Choices[0].Message.Content) {
		slog.Info("bot dialogue delivered", "world", g.server.ID, "role", req.Model, "revision", rev, "ms", time.Since(q.at).Milliseconds())
	}
}
