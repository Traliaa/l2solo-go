package interlude

import (
	"testing"
	"time"

	"l2solo/internal/storage"
)

func bartzTalkFixture(t *testing.T) (*play, *play, *play) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_CHAT", "")
	t.Setenv("L2SOLO_BARTZ_TALK", "1")
	b, p, x := bartzChatFixture()
	for _, s := range []*play{b, p, x} {
		s.actor.view.Store(&peerView{peerLook: peerLook{class: 5}})
	}
	r := &partyRoster{members: []*participant{b.actor, p.actor}, mode: 3}
	b.actor.party.Store(r)
	p.actor.party.Store(r)
	return b, p, x
}

func talkPacket(p *play, channel int32, text string) packet {
	return packet{0x4a}.ints(p.actor.id, channel).text(p.actor.name).text(text)
}

func TestBartzTalkChannels(t *testing.T) {
	b, p, x := bartzTalkFixture(t)
	say := func(channel int32, text string) {
		t.Helper()
		msg := packet{}.text(text).ints(channel)
		if channel == 2 {
			msg = msg.text("Alden")
		}
		if err := p.say(msg); err != nil {
			t.Fatal(err)
		}
		if err := b.socialTick(); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("L2SOLO_BARTZ_TALK", "")
	say(0, "Alden, кто пл?")
	if len(p.inbox) != 0 {
		t.Fatal("disabled")
	}
	t.Setenv("L2SOLO_BARTZ_TALK", "1")
	say(0, "Alden, кто пл?")
	expectBartzChat(t, p, 0, "Я веду группу.")
	if len(x.inbox) != 2 {
		t.Fatal("a response leaked to another player")
	}
	b.bartzReplyAfter = time.Time{}
	say(2, "bb")
	expectBartzChat(t, p, 2, "Пока")
	b.bartzReplyAfter = time.Time{}
	say(3, "какой состав?")
	expectBartzChat(t, p, 3, "нас 2")
}

func TestBartzTalkHunt(t *testing.T) {
	b, p, x := bartzTalkFixture(t)
	b.game.restart.grid = map[xy]string{{20, 18}: gmTowns[0].region}
	now := time.Now()
	ask := func(q, want string) {
		t.Helper()
		now = now.Add(7 * time.Second)
		if !b.hearBartzTalk(talkPacket(p, 3, q), now) {
			t.Fatal(q)
		}
		expectBartzChat(t, p, 3, want)
	}
	ask("где качаетесь?", gmTowns[0].label)
	ask("кого бьёте?", "нет живой цели")
	b.visible = map[int32]*npc{}
	for i := int32(1); i <= 5; i++ {
		b.visible[i] = &npc{id: i, hp: 1, data: &npcData{Name: "Orc", Level: 10 + i, Type: "Monster"}}
	}
	b.visible[3].hp = 0
	b.visible[4].x = 901
	b.visible[5].raid = &raidParty{}
	b.auto = b.visible[1]
	ask("цель", "Orc")
	ask("уровень мобов", "11–12")
	b.auto = b.visible[5]
	ask("кто цель", "нет живой цели")
	b.auto = b.visible[2]
	b.auto.data.Name = "<b>spoof</b>"
	ask("кто цель", "Сейчас бью моба")
	x.actor.here.Store(&presence{point: point{x: 1300}})
	now = now.Add(8 * time.Second)
	b.hearBartzTalk(talkPacket(x, 2, "где кач?"), now)
	expectBartzChat(t, x, 2, "на месте")
	b.errand = &storage.BotErrand{}
	ask("когда назад", "продажи")
	b.errand.Shop = 1
	ask("когда назад", "Закуплюсь")
	b.errand.HeadingBack = true
	ask("когда назад", "Возвращаюсь")
}

func TestBartzTalkParty(t *testing.T) {
	b, p, x := bartzTalkFixture(t)
	r := b.actor.roster()
	now := time.Now()
	ask := func(a *play, q, want string) {
		t.Helper()
		now = now.Add(7 * time.Second)
		if !b.hearBartzTalk(talkPacket(a, 2, q), now) {
			t.Fatal(q)
		}
		expectBartzChat(t, a, 2, want)
	}
	ask(x, "можно к вам", "Alden, пати")
	if b.actor.invite != nil || x.actor.invite != nil {
		t.Fatal("question sent an invitation")
	}
	ask(p, "можно в пати", "уже с нами")
	x.actor.view.Store(&peerView{point: point{x: 1251}})
	ask(x, "почему не берёте", "поближе")
	x.actor.view.Store(&peerView{})
	b.actor.invite = &invitation{leader: b.actor, guest: x.actor, until: now.Add(8 * time.Second)}
	x.actor.invite = b.actor.invite
	ask(x, "инвайт", "уже отправлено")
	ask(x, "инвайт", "Alden, пати")
	ask(x, "кто нужен", "поддержки")
	for mode, phrase := range []string{"поднявший", "случайно, спойл", "спойл случайно", "очереди, спойл", "спойл по очереди"} {
		r.mode = int32(mode)
		ask(p, "как делим дроп", phrase)
	}
	ask(p, "как пати", "Все живы")
	p.actor.view.Store(&peerView{hp: 5, maxHP: 100})
	ask(p, "как пати", "лечение")
	ask(x, "как пати", "обсуждаем в пати")
	p.actor.view.Store(&peerView{dead: true})
	ask(p, "как пати", "Не все живы")
	r.members = []*participant{p.actor, b.actor}
	ask(x, "кто лидер", "ведёт игрок")
	ask(x, "можно к вам", "у лидера")
}

func TestBartzTalkAddressAndCooldown(t *testing.T) {
	b, p, x := bartzTalkFixture(t)
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	b.game.dialogue = make(chan botQuestion, 4)
	now := time.Now()
	for _, msg := range []packet{
		talkPacket(p, 0, "привет"), talkPacket(p, 0, "Alden2, ку"), talkPacket(p, 4, "Alden, ку"),
		talkPacket(x, 3, "кто пл"), talkPacket(x, 2, "сколько маны"), talkPacket(p, 3, "[Бот] ку"),
		packet{0x4a}.ints(p.actor.id, 2).text("Other").text("ку"), append(talkPacket(p, 2, "ку"), 1),
	} {
		b.hearBartzTalk(msg, now)
	}
	if len(p.inbox)+len(x.inbox) != 0 {
		t.Fatal("unauthorized answer")
	}
	r := b.actor.roster()
	x.actor.mapBot = true
	x.actor.worldHunter = true
	x.actor.party.Store(r)
	r.members = []*participant{p.actor, x.actor, b.actor}
	b.hearBartzTalk(talkPacket(p, 3, "qq"), now)
	if len(p.inbox) != 0 {
		t.Fatal("second speaker")
	}
	b.hearBartzTalk(talkPacket(p, 3, "Alden, qq"), now)
	expectBartzChat(t, p, 3, "Ку")
	x.actor.view.Store(&peerView{dead: true})
	b.hearBartzTalk(talkPacket(p, 3, "пока"), now.Add(time.Second))
	b.hearBartzTalk(talkPacket(p, 3, "привет"), now.Add(2*time.Second))
	if len(p.inbox) != 0 {
		t.Fatal("cooldown bypass")
	}
	b.hearBartzTalk(talkPacket(p, 3, "пока"), now.Add(3*time.Second))
	expectBartzChat(t, p, 3, "Пока")
	b.hearBartzTalk(talkPacket(p, 3, "ку"), now.Add(5*time.Second))
	if len(p.inbox) != 0 {
		t.Fatal("interleaved duplicate")
	}
	b.hearBartzTalk(talkPacket(p, 3, "ку"), now.Add(6*time.Second))
	expectBartzChat(t, p, 3, "Ку")
	b.inbox <- talkPacket(p, 3, "Alden, привет?")
	if err := b.socialTick(); err != nil {
		t.Fatal(err)
	}
	if len(p.inbox)+len(b.game.dialogue) != 0 {
		t.Fatal("fallback after suppression")
	}
}
