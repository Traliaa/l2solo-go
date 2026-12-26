package livingpop

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestClock(t *testing.T) {
	wall := int64(100)
	c := NewClock()
	c.wall = func() int64 { return wall }
	c.Restore(23)
	if c.Now() != 123 || c.SetSpeed(111) != 100 {
		t.Fatal("normal clock")
	}
	wall += 100
	c.Step(-100)
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() { c.Step(1) })
	}
	wg.Wait()
	if c.Now() != 223 || c.Offset() != 23 {
		t.Fatal("accelerated")
	}
	c.Restore(-200)
	if c.SetSpeed(0) != 1 || c.Now() != 223 {
		t.Fatal("rewound")
	}
	c.Step(1000)
	wall++
	if c.Now() != 224 {
		t.Fatal("normal step")
	}
}
func TestTraits(t *testing.T) {
	v, ok := StoredTraits([]byte(`{"ambition":102,"aggression":60,"sociability":-9,"loyalty":32}`), 9)
	if !ok || v.Ambition != 100 || v.Greed != Roll(9).Greed || v.Sociability != 0 || !v.AcceptsDuel(true, 20, 25) || v.AcceptsDuel(true, 20, 26) || !v.MayChallenge(true) || v.MayChallenge(false) {
		t.Fatal(v)
	}
	for _, raw := range []string{"null", "{}", `{"sociability":"1"}`} {
		if _, ok := StoredTraits([]byte(raw), 9); ok {
			t.Fatal(raw)
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if x, ok := StoredTraits(b, 90); !ok || x != v {
		t.Fatal("round trip")
	}
}
func TestPlans(t *testing.T) {
	if Resolve(1, 10, 60000, 3, func(int) int64 { return 100 }, func(int) int64 { return 100 }) != (Progress{2, 10}) {
		t.Fatal("carry")
	}
	if ChoosePotions(func(v float64) float64 { return v }, 4, 1, 60) != 0 {
		t.Fatal("tie")
	}
	if PartyRoom(true, 9, true, false, true, false) != Nothing || PartyRoom(true, 1, true, false, true, false) != WaitingList || RoomTitle(" ") != "Hunting party" {
		t.Fatal("room")
	}
}
func TestLivingWorldsPopulation(t *testing.T) {
	dir := os.Getenv("CT0_REFERENCE")
	if dir == "" {
		t.Skip("use scripts/compare-ct0.py")
	}
	f, err := os.Open(filepath.Join(dir, "population"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	scan := bufio.NewScanner(f)
	count := 0
	for scan.Scan() {
		var id int64
		var name, traits string
		var look [4]int
		var want Progress
		var show Show
		var potions float64
		if _, err := fmt.Sscan(scan.Text(), &id, &name, &traits, &look[0], &look[1], &look[2], &look[3], &want.Level, &want.ExpIntoLevel, &show, &potions); err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal(Roll(id))
		if err != nil {
			t.Fatal(err)
		}
		i := count
		exp := Resolve(i%82, int64(i*7), int64(i*931), 80, func(l int) int64 { return int64(l*120 + 200) }, func(l int) int64 { return int64(900 - l) })
		party := PartyRoom(i&1 != 0, i%11, i&2 != 0, i&4 != 0, i&8 != 0, i&16 != 0)
		p := ChoosePotions(func(x float64) float64 { return 12 + x/(1+x) }, float64(i%13), float64(i%9), float64(i%43))
		if string(b) != traits || Look(name) != look || exp != want || party != show || potions != p {
			t.Fatal(i, strings.Fields(scan.Text()), string(b), Look(name), exp, party, p)
		}
		count++
	}
	if scan.Err() != nil || count != 2048 {
		t.Fatal(count, scan.Err())
	}
	t.Logf("%d Living Worlds population cases matched", count)
}
