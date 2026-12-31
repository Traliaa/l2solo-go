package interlude

import (
	"testing"
	"time"
)

const storyShare = "разрешаю анонимные рассказы о моей помощи"
const storyRevoke = "запрещаю рассказы о моей помощи"
const storyListen = "хочу слушать рассказы о помощи"
const storyMute = "не хочу слушать рассказы о помощи"

func storySettings(t *testing.T) {
	t.Helper()
	netSettings(t)
	t.Setenv(storyFlag, "1")
	t.Setenv("L2SOLO_BARTZ_CHAT", "1")
}

func storyPM(t *testing.T, p, b *play, text string) {
	t.Helper()
	if err := p.process(t.Context(), packet{0x38}.text(text).ints(2).text(b.actor.name)); err != nil {
		t.Fatal(err)
	}
	for len(p.inbox) > 0 {
		v := <-p.inbox
		if len(v) > 9 && v[0] == 0x4a && le.Uint32(v[5:]) == 2 && le.Uint32(v[1:]) == uint32(b.actor.id) {
			return
		}
	}
	t.Fatal("no PM receipt", text)
}

func storyLines(t *testing.T, p, b *play) int {
	t.Helper()
	count := 0
	for len(p.inbox) > 0 {
		v := <-p.inbox
		if len(v) < 9 || v[0] != 0x4a {
			continue
		}
		name, rest := readText(v[9:], 32)
		text, tail := readText(rest, 105)
		if le.Uint32(v[1:]) != uint32(b.actor.id) || le.Uint32(v[5:]) != 0 || name != b.actor.name || text != storyLine || tail == nil || len(tail) != 0 {
			t.Fatal("unexpected chat", name, text)
		}
		count++
	}
	return count
}

func storyFixture(t *testing.T) (*worldTrio, *play, *play, *rumorTale) {
	t.Helper()
	storySettings(t)
	w, all := meetupFixture(t)
	w.members = all
	for _, s := range all {
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX, spawnY, spawnZ
		s.publishPeer()
	}
	player := func(name string, id int32) *play {
		s := memoryMember(id, 5, 40)
		s.selected.OwnerName, s.selected.Name = name, name
		s.selected.PosX, s.selected.PosY, s.selected.PosZ = spawnX+20, spawnY, spawnZ
		s.game, s.user, s.inside = w.g, name, true
		s.stream = &stream{Conn: &packetSink{}}
		s.enter()
		s.publishPeer()
		t.Cleanup(s.leave)
		return s
	}
	h, v := player("Helper", 101), player("Listener", 102)
	meetupExperience(t, w, all[:2], nil)
	recordRumorLocked(h.actor, all[0].actor, time.Now(), false)
	return w, h, v, h.actor.standing.tales[0]
}

func TestBartzStoryConsent(t *testing.T) {
	w, h, v, r := storyFixture(t)
	a := w.members[0]
	if err := h.say(packet{}.text(storyShare).ints(0)); err != nil || h.actor.standing.story.share {
		t.Fatal("public consent")
	}
	storyPM(t, h, a, storyShare)
	storyPM(t, v, a, storyListen)
	if !h.actor.standing.story.share || h.actor.standing.story.listen || v.actor.standing.story.share || !v.actor.standing.story.listen {
		t.Fatal("scope")
	}
	at := r.at.Add(time.Minute)
	w.spreadRumors(at)
	if storyLines(t, v, a) != 1 || storyLines(t, h, a) != 0 || len(r.ears) != 2 || r.ears[1].route.via.Value() != a.actor || r.publicAfter != at.Add(10*time.Minute) || !v.actor.standing.story.next.Equal(r.publicAfter) {
		t.Fatal("delivery", r)
	}
	if w.publicStoryLocked(h.actor, r, 0, at.Add(11*time.Minute)) {
		t.Fatal("duplicate audience")
	}
	storyPM(t, v, a, storyMute)
	storyPM(t, h, a, storyRevoke)
	if h.actor.standing.story.share || v.actor.standing.story.listen {
		t.Fatal("revoke")
	}
}

func TestBartzStoryRefusal(t *testing.T) {
	for _, why := range []string{"off", "world", "qa", "subject", "listener", "revoke", "mute", "gone", "relogin", "too early", "expired", "future", "indirect", "broken", "cooldown", "same owner", "dead", "far", "height", "blocked", "busy", "full", "other event", "no target", "clan"} {
		t.Run(why, func(t *testing.T) {
			w, h, v, r := storyFixture(t)
			a, b := w.members[0], w.members[1]
			if why != "subject" {
				storyPM(t, h, a, storyShare)
			}
			if why != "listener" {
				storyPM(t, v, a, storyListen)
			}
			at := r.at.Add(time.Minute)
			switch why {
			case "off":
				t.Setenv(storyFlag, "")
			case "world":
				w.g.server.ID = 2
			case "qa":
				w.qa = true
			case "revoke":
				storyPM(t, h, a, storyRevoke)
			case "mute":
				storyPM(t, v, a, storyMute)
			case "gone":
				delete(w.g.chat, h.actor)
			case "relogin":
				h.leave()
				h.enter()
				h.publishPeer()
			case "too early":
				at = r.at.Add(19 * time.Second)
			case "expired":
				at = r.at.Add(3 * rumorDay)
			case "future":
				at = r.at.Add(-time.Second)
			case "indirect":
				r.ears[0].hops = 1
			case "broken":
				w.meetups = nil
			case "cooldown":
				r.publicAfter = at.Add(time.Second)
			case "same owner":
				v.actor.owner = h.user
			case "dead":
				v.health = 0
				v.publishPeer()
			case "far":
				v.selected.PosX += 1300
				v.publishPeer()
			case "height":
				v.selected.PosZ += 200
				v.publishPeer()
			case "blocked":
				w.memory[bartzPair{b.actor.id, a.actor.id}] = bartzStat{n: 2, avg: -1}
			case "busy":
				b.actor.markOffense(at)
			case "full":
				for len(v.inbox) < cap(v.inbox) {
					v.inbox <- packet{37}
				}
			case "other event":
				h.actor.standing.tales = nil
			case "no target":
				b.actor.here.Store(nil)
			case "clan":
				w.meetups = nil
				a.actor.clan = clanRecord{id: a.actor.id, leader: true, name: "Alpha"}
				b.actor.clan = clanRecord{id: a.actor.id, name: "Alpha"}
			}
			ok := w.publicStoryLocked(h.actor, r, 0, at)
			if why == "clan" {
				if !ok || storyLines(t, v, a) != 1 {
					t.Fatal("clan path")
				}
			} else if ok || storyLines(t, v, a) != 0 || len(r.ears) != 1 || r.ears[0].sent != 0 {
				t.Fatal("unexpected publication", why)
			}
		})
	}
}

func TestBartzStoryRevokeFullPM(t *testing.T) {
	for _, listener := range []bool{false, true} {
		w, h, v, r := storyFixture(t)
		a := w.members[0]
		storyPM(t, h, a, storyShare)
		storyPM(t, v, a, storyListen)
		s, disable, enable := h, storyRevoke, storyShare
		if listener {
			s, disable, enable = v, storyMute, storyListen
		}
		for _, p := range []*play{s, a} {
			for len(p.inbox) < cap(p.inbox) {
				p.inbox <- packet{37}
			}
		}
		if err := s.process(t.Context(), packet{0x38}.text(disable).ints(2).text(a.actor.name)); err != nil {
			t.Fatal(err)
		}
		if h.actor.standing.story.share && v.actor.standing.story.listen {
			t.Fatal("failed to revoke with full inbox")
		}
		for len(s.inbox) > 0 {
			<-s.inbox
		}
		storyPM(t, s, a, enable)
		if w.publicStoryLocked(h.actor, r, 0, r.at.Add(time.Minute)) {
			t.Fatal("reactivated a stale story")
		}
		at := r.at.Add(3 * time.Minute)
		recordRumorLocked(h.actor, a.actor, at, true)
		if !w.publicStoryLocked(h.actor, h.actor.standing.tales[0], 0, at.Add(time.Minute)) {
			t.Fatal("new story blocked")
		}
	}
}

func testBartzStoryStorage(t *testing.T, g *Game) {
	t.Helper()
	storySettings(t)
	runWitnessForStorage(t, g, 1, func(w *worldTrio, h, a *play) {
		ctx := t.Context()
		if h.actor.standing == nil || len(h.actor.standing.tales) != 1 || !w.meetupLinked(a.actor, w.members[3].actor) {
			t.Fatal("missing real aid or friendship")
		}
		r := h.actor.standing.tales[0]
		exec := logisticsSQL(t, w)
		pt := position(a.selected)
		exec("INSERT INTO player_accounts(username,password_hash) VALUES ('listener','ordinary')")
		exec(`WITH p AS (INSERT INTO interlude_characters(owner_name,slot,name,class_id,sex,hair,color,face,pos_x,pos_y,pos_z)
  VALUES ('listener',0,'Listener',0,0,0,0,0,$1,$2,$3) RETURNING object_id)
  INSERT INTO interlude_bags(character_id) SELECT object_id FROM p`, pt.x+20, pt.y, pt.z)
		v := &play{ctx: ctx, game: g, user: "listener", stream: &stream{Conn: &packetSink{}}}
		for _, err := range []error{v.list(ctx), v.process(ctx, packet{13}.ints(0)), v.process(ctx, packet{3})} {
			if err != nil {
				t.Fatal(err)
			}
		}
		defer v.leave()
		v.publishPeer()
		storyPM(t, v, a, storyListen)
		at := r.at.Add(200 * time.Second)
		if w.publicStoryLocked(h.actor, r, 0, at) {
			t.Fatal("missing subject consent")
		}
		storyPM(t, h, a, storyShare)
		w.spreadRumors(at)
		if storyLines(t, v, a) != 1 || len(r.ears) != 2 || r.ears[1].bot.Value() != w.members[3].actor || r.publicAfter != at.Add(10*time.Minute) {
			t.Fatal("story", r)
		}
		storyPM(t, h, a, storyRevoke)
		storyPM(t, v, a, storyMute)
		if h.actor.standing.story.share || v.actor.standing.story.listen || w.publicStoryLocked(h.actor, r, 0, at.Add(11*time.Minute)) || storyLines(t, v, a) != 0 {
			t.Fatal("withdrawal")
		}
		t.Log("CT0 Witness and shared XP, separate PM opt-ins, anonymous local chat delivery, immediate withdrawal")
	})
}
