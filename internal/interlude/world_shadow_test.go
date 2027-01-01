package interlude

import (
	"testing"
	"time"
)

func TestOrdinaryShadowPullWindow(t *testing.T) {
	g := &Game{}
	g.server.ID = 1
	s := &play{game: g, worldBot: true, user: "w1_starter_25", selected: &character{ObjectID: 5}, bags: map[int32]bag{5: make(bag, 1)}, shadowDue: map[int32]time.Time{7: time.Now().Add(time.Second)}}
	v := &s.bag()[0]
	v.ObjectID, v.EquippedSlot, v.ShadowMinutes = 7, 7, 1
	if !s.lastShadowMinute() {
		t.Fatal("unprotected last minute")
	}
	v.ShadowMinutes = 2
	if s.lastShadowMinute() {
		t.Fatal("too early")
	}
	v.ShadowMinutes = 1
	v.EquippedSlot = -1
	if s.lastShadowMinute() {
		t.Fatal("unequipped")
	}
	v.EquippedSlot = 7
	s.qaPilot = true
	if s.lastShadowMinute() {
		t.Fatal("QA policy changed")
	}
	s.qaPilot = false
	delete(s.shadowDue, 7)
	if s.lastShadowMinute() {
		t.Fatal("no scheduled expiry")
	}
}

func TestOrdinaryShadowPreference(t *testing.T) {
	for class, want := range map[int32]int32{
		0: 0, 10: 0, 18: 0, 31: 0, 44: 0, 53: 0,
		4: 8821, 19: 8821, 32: 8821, 45: 8821, 11: 8824, 15: 8824, 22: 8825, 35: 8825, 56: 8823,
		5: 0, 57: 0,
	} {
		if got := preferredShadowD(class, false); got != want {
			t.Errorf("class %d got %d want %d", class, got, want)
		}
		if want == 8821 && preferredShadowD(class, true) != 8822 {
			t.Errorf("class %d would remove shield", class)
		}
	}
}
