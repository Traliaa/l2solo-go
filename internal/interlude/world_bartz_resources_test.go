package interlude

import (
	"testing"
	"time"
)

func TestBartzResourceAnswers(t *testing.T) {
	s, _ := shotHunter(t, 0, "D")
	defer s.leave()
	c := s.game.classes[0]
	c.mp = 200
	s.game.classes[0] = c
	s.mp = 51
	now := s.commandTime()
	s.boosts = map[int32]herbEffect{
		1040: {group: "PD_UP", until: now.Add(time.Minute)},
		1010: {group: "PD_UP", until: now.Add(time.Minute)},
		1068: {group: "PA_UP", until: now},
		1059: {group: "MA_UP", until: now.Add(time.Minute)},
	}
	addHuntShot(s, 1463, 3001, "D", "SoulShots")
	addHuntShot(s, 100, 3, "D", "SoulShots")
	addHuntShot(s, 6535, 100, "D", "SoulShots")
	addHuntShot(s, 1464, 100, "C", "SoulShots")
	s.shots.loaded[1] = 1463
	for query, want := range map[string]string{
		"сколько маны":            "МП 25%.",
		"какие бафы":              "На мне 1 из 5 основных бафов.",
		"на сколько хватит сосок": "Зарядов в запасе 1501, по 2 шт. Оружие заряжено.",
		"продам соски":            "",
	} {
		if got := s.bartzResourceLine(bartzResourceTopic(query)); got != want {
			t.Errorf("%s: got %q, want %q", query, got, want)
		}
	}
	if s.count(1463) != 3001 || s.mp != 51 {
		t.Fatal("resource query changed the character")
	}
}
