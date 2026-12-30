package interlude

import (
	"strings"
	"testing"
	"time"
)

func orderedAssistTeam(t *testing.T) (*huntingParty, *play, *play, *npc) {
	t.Helper()
	t.Setenv("L2SOLO_BARTZ_ORDERS", "1")
	p, h, leader := aidPair(t)
	h.game.server.ID = 1
	h.joinChat()
	if !h.game.partyRequest(h.actor, packet{0xd0}.short(4).text(leader.actor.name), time.Now()) {
		t.Fatal("leader transfer")
	}
	p.home = position(h.selected)
	n := &npc{id: 932, point: p.home, hp: 100, maxHP: 100, data: &npcData{Type: "Monster", Level: 1}}
	n.x += 70
	leader.visible = map[int32]*npc{n.id: n}
	h.visible = map[int32]*npc{n.id: n}
	leader.target, leader.auto = n.id, n
	leader.publishPeer()
	h.publishPeer()
	return p, h, leader, n
}

func orderReply(t *testing.T, s *play, phrase string) {
	t.Helper()
	select {
	case msg := <-s.inbox:
		_, rest := readText(msg[9:], 32)
		text, _ := readText(rest, 105)
		if le.Uint32(msg[5:]) != 3 || !strings.HasPrefix(text, "[Бот] ") || !strings.Contains(text, phrase) {
			t.Fatal("unexpected reply", text)
		}
	default:
		t.Fatal("missing reply", phrase)
	}
}

func TestBartzOrdersAssist(t *testing.T) {
	p, h, leader, n := orderedAssistTeam(t)
	r := h.actor.roster()
	sayCamp(t, leader, "АССИСТ ПО МНЕ!")
	if o := r.campOrder.Load(); o == nil || !o.pending || o.assist != n {
		t.Fatal("no pending request")
	}
	if p.bartzOrderedAssist(time.Now()) != n || r.campOrder.Load().pending {
		t.Fatal("lost order")
	}
	orderReply(t, leader, "Принято")
	sayCamp(t, leader, "режим пати?")
	if len(leader.inbox) != 0 {
		t.Fatal("duplicate response during cooldown")
	}
	leader.orderReplyAfter = time.Time{}
	sayCamp(t, leader, "кто ма")
	orderReply(t, leader, "Ассист по ПЛ")
	sayCamp(t, leader, "стоп ассист")
	if p.bartzOrderedAssist(time.Now()) != nil || r.campOrder.Load() != nil {
		t.Fatal("cancellation failed during cooldown")
	}
}

func TestBartzOrdersAssistGuards(t *testing.T) {
	for _, tc := range []string{"inspect", "raid", "claim", "distance", "leader far", "dead", "level", "invisible", "outsider", "timeout", "new target", "new leader", "off"} {
		t.Run(tc, func(t *testing.T) {
			p, h, leader, n := orderedAssistTeam(t)
			now := time.Now()
			if tc == "off" {
				t.Setenv("L2SOLO_BARTZ_ORDERS", "0")
			}
			if tc == "inspect" {
				leader.auto = nil
				leader.publishPeer()
			}
			sayCamp(t, leader, "по мне")
			switch tc {
			case "raid":
				n.raid = &raidParty{}
			case "claim":
				p.claims = huntClaims{n: &huntingParty{}}
			case "distance":
				n.x = p.home.x + 901
			case "leader far":
				leader.selected.PosX = p.home.x + 1801
				leader.publishPeer()
			case "dead":
				n.hp = 0
			case "level":
				n.data.Level = 4
			case "invisible":
				delete(h.visible, n.id)
			case "outsider":
				outsider := &participant{id: 712}
				outsider.here.Store(&presence{})
				n.provoke(outsider)
			case "timeout":
				now = h.actor.roster().campOrder.Load().assistUntil
			case "new target":
				if p.bartzOrderedAssist(now) != n {
					t.Fatal("initial confirmation")
				}
				leader.target = 0
				leader.publishPeer()
			case "new leader":
				if !h.game.partyRequest(leader.actor, packet{0xd0}.short(4).text(h.actor.name), now) {
					t.Fatal("transfer back")
				}
			}
			if p.bartzOrderedAssist(now) != nil || h.actor.roster().campOrder.Load() != nil {
				t.Fatal("unexpected assist")
			}
			if tc == "inspect" || tc == "outsider" {
				orderReply(t, leader, "Не могу")
			}
		})
	}
}

func TestBartzOrdersGuestReport(t *testing.T) {
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
	p, h, guest, _ := orderedAssistTeam(t)
	if !h.game.partyRequest(guest.actor, packet{0xd0}.short(4).text(h.actor.name), time.Now()) {
		t.Fatal("transfer back")
	}
	sayCamp(t, guest, "ассист по мне")
	orderReply(t, guest, "задаёт ПЛ")
	if p.bartzOrderedAssist(time.Now()) != nil {
		t.Fatal("guest issued an order")
	}
	guest.orderReplyAfter = time.Time{}
	sayCamp(t, guest, "кто ма?")
	orderReply(t, guest, "Обычная охота")
	h.game.dialogue = make(chan botQuestion, 3)
	if err := h.socialTick(); err != nil || len(h.game.dialogue) != 0 || len(guest.inbox) != 0 {
		t.Fatal("party command sent to model", err)
	}
	if err := h.say(packet{}.text("фармите тут").ints(3)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-guest.inbox:
	default:
		t.Fatal("no group order")
	}
	guest.orderReplyAfter = time.Time{}
	sayCamp(t, guest, "режим")
	orderReply(t, guest, "у лагеря")
}

func TestBartzOrdersAssistKeepsCamp(t *testing.T) {
	for _, action := range []string{"reject", "expire", "cancel", "pending cancel", "retarget"} {
		t.Run(action, func(t *testing.T) {
			p, h, leader, n := orderedAssistTeam(t)
			sayCamp(t, leader, "фармите тут")
			camp := p.bartzStay()
			if camp == nil {
				t.Fatal("no camp")
			}
			if action == "reject" {
				// Within 900 of the bot but outside the fixed camp.
				h.selected.PosX += 200
				n.x = camp.anchor.x + 901
			}
			sayCamp(t, leader, "ассист по пл")
			if o := p.bartzStay(); o == nil || o.anchor != camp.anchor || o.assist != n {
				t.Fatal("lost anchor upon request")
			}
			now := time.Now()
			if action != "pending cancel" {
				got := p.bartzOrderedAssist(now)
				if action == "reject" && got != nil || action != "reject" && got != n {
					t.Fatal("incorrect camp eligibility")
				}
			}
			switch action {
			case "expire":
				now = now.Add(time.Minute)
			case "cancel", "pending cancel":
				sayCamp(t, leader, "стоп ассист")
			case "retarget":
				leader.target = 0
				leader.publishPeer()
			}
			if p.bartzOrderedAssist(now) != nil {
				t.Fatal("stale assist")
			}
			if o := p.bartzStay(); o == nil || o.anchor != camp.anchor || o.assist != nil || o.pending {
				t.Fatal("lost camp after assist")
			}
		})
	}
}
