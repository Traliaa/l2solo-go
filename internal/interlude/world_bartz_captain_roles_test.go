package interlude

import (
	"strings"
	"testing"
	"time"
)

func TestBartzCaptainPriority(t *testing.T) {
	n := captainNeeds{true, true, true, 39}
	if n.priority(deskRole{healing: true}) != 246 || n.priority(deskRole{tank: true}) != 136 || n.priority(deskRole{damage: true}) != 6 || n.priority(deskRole{}) != -1 {
		t.Fatal("Captain.priority")
	}
	if n.missing() != "хил, танк, ДД" {
		t.Fatal(n.missing())
	}
	n.low = 40
	n.tank = false
	if n.missing() != "биш, сорк" || n.priority(deskRole{tank: true}) != -1 {
		t.Fatal("unexpected duplicate role", n.missing())
	}
}

func TestBartzCaptainHealing(t *testing.T) {
	_, all, now := deskFixture(t)
	s := all[2]
	s.mp = 50
	for _, id := range []int32{1011, 1015, 1217, 1218, 1219, 1401, 1402, 262, 1013} {
		s.learned = []skillDefinition{aidRank(id)}
		if s.captainRole(now, false).healing != (id != 262 && id != 1013) {
			t.Fatal("healing list", id)
		}
	}
	s.learned = []skillDefinition{aidRank(1219)}
	s.learned[0].Attack.area = 1000
	s.learned[0].Attack.hot = 7
	t.Setenv("L2SOLO_BARTZ_GROUP_HEAL", "")
	if s.captainRole(now, true).healing {
		t.Fatal("unsupported group heal")
	}
	t.Setenv("L2SOLO_BARTZ_GROUP_HEAL", "1")
	if !s.captainRole(now, true).healing {
		t.Fatal("available group heal")
	}
	s.skillReuse = map[int32]time.Time{1219: now.Add(time.Minute)}
	if s.captainRole(now, true).healing || !s.captainRole(now, false).healing {
		t.Fatal("cooldown confused with missing training")
	}
}

func TestBartzCaptainRecruit(t *testing.T) {
	t.Setenv(captainFlag, "1")
	w, all, now := deskFixture(t)
	p := w.parties[0]
	medic := all[2]
	medic.learned = []skillDefinition{aidRank(1011)}
	medic.mp = 50
	w.recruitHunters(now, nil)
	if len(w.parties) != 2 || all[5].actor.invite != nil {
		t.Fatal("filled healer vacancy with duplicate damage")
	}
	w.parties = append(w.parties, &huntingParty{members: []*play{medic}})
	now = now.Add(3 * time.Second)
	w.recruitHunters(now, nil)
	if len(w.parties) != 2 || len(p.members) != 3 || p.members[2] != medic || medic.actor.roster() != all[0].actor.roster() || !p.captainWaiting(now, nil) || p.captainWaiting(now.Add(2*time.Second), nil) {
		t.Fatal("failed recruitment or post-join grace")
	}
	found := false
	for len(all[1].inbox) > 0 {
		msg := <-all[1].inbox
		if msg[0] != 0x4a || le.Uint32(msg[5:]) != 3 {
			continue
		}
		_, tail := readText(msg[9:], 32)
		line, _ := readText(tail, 105)
		found = strings.Contains(line, "биш")
	}
	if !found {
		t.Fatal("missing teammate notice")
	}
}
