package interlude

import (
	"encoding/xml"
	"math"
	"testing"
	"time"
)

func TestStancePack(t *testing.T) {
	load := packShieldSkill(t)
	for i, cost := range []int32{8, 10, 12, 13} {
		v := load(288, int32(i+1)).stance
		if v.cost != cost || v.armor != []float64{121.8, 161.1, 212.1, 256.5}[i] || v.rate != 1.5 || v.drain != 2 || v.period != 3330*time.Millisecond {
			t.Fatal(v)
		}
	}
	for i, cost := range []int32{12, 13, 13, 13, 14, 14} {
		v := load(322, int32(i+1)).stance
		if v.cost != cost || v.extra != []float64{446, 469, 491, 514, 537, 560}[i] || v.drain != 0.4 || v.period != 3330*time.Millisecond {
			t.Fatal(v)
		}
	}
	v := load(318, 1).stance
	if v.cost != 9 || v.scale != 0.6 || v.angle != 360 || v.period != 0 {
		t.Fatal(v)
	}
	s, _ := peerPair(t)
	now := time.Unix(42, 0)
	s.mp = 120
	before, _, _ := s.attributes()
	for _, id := range []int32{322, 318, 288} {
		d := load(id, 1)
		s.learned = append(s.learned, d)
		if err := s.action(packet{0x2f}.ints(id, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
	}
	after, _, _ := s.attributes()
	rate, def, angle := after.blockStats(&itemDef{stats: map[string]int32{"rShld": 20, "sDef": 47}})
	if rate != 30 || def != 474 || angle < 360 || after.defence != before.defence+121.8 || s.mp != 91 {
		t.Fatal(rate, def, angle, after.defence, s.mp)
	}
	if s.mpTicks(now.Add(3330*time.Millisecond), 61) != 0 || math.Abs(float64(s.mp)+s.mpPart-(91-2.4*float64(float32(3.33))*8)) > 1e-8 {
		t.Fatal(s.mp, s.mpPart)
	}
}

func TestStanceToggle(t *testing.T) {
	var d skillDefinition
	if err := xml.Unmarshal([]byte(`<skill id="322" levels="1"><operateType>T</operateType><targetType>SELF</targetType><mpInitialConsume>12</mpInitialConsume><effects><effect name="MpConsumePerLevel" ticks="5"><power>0.4</power><add stat="sDef">446</add></effect></effects></skill>`), &d); err != nil {
		t.Fatal(err)
	}
	d.DisplayLevel = 1
	if err := d.resolve(); err != nil {
		t.Fatal(err)
	}
	s, _ := peerPair(t)
	now := time.Unix(50, 0)
	cast := func() {
		t.Helper()
		if err := s.action(packet{0x2f}.ints(322, 0).bytes(0), now); err != nil {
			t.Fatal(err)
		}
	}
	cast()
	peerPackets(t, s, 37)
	s.learned = []skillDefinition{d}
	s.mp = 11
	cast()
	peerPackets(t, s, 0x64, 37)
	if len(s.stances) != 0 || s.mp != 11 {
		t.Fatal("failed cast charged")
	}
	s.mp = 12
	cast()
	frames := peerPackets(t, s, 0x64, 0x7f, 4)
	if s.mp != 0 || len(s.stances) != 1 || le.Uint32(frames[0][1:]) != 936 || le.Uint32(frames[1][3:]) != 322 {
		t.Fatal("activation")
	}
	cast()
	peerPackets(t, s, 0x7f, 4, 37)
	if len(s.stances) != 0 || s.mp != 0 {
		t.Fatal("toggle off")
	}
	s.mp = 14
	cast()
	peerPackets(t, s, 0x64, 0x7f, 4)
	due := now.Add(3330 * time.Millisecond)
	if s.mpTicks(due.Add(-time.Nanosecond), 64) != 0 || s.mp != 2 {
		t.Fatal("early tick")
	}
	if s.mpTicks(due, 64) != 1 || s.mp != 2 || len(s.stances) != 0 {
		t.Fatal("insufficient mana")
	}
	s.mp = 12
	cast()
	s.leave()
	s.enter()
	if len(s.stances) != 0 {
		t.Fatal("persisted toggle")
	}
	d.DisplayLevel = 2
	if d.resolve() == nil {
		t.Fatal("bad rank accepted")
	}
}

func TestStanceUpkeepOrder(t *testing.T) {
	now := time.Unix(42, 0)
	due := now.Add(3330 * time.Millisecond)
	s := play{mp: 11}
	for _, v := range []struct {
		id    int32
		power float64
	}{{288, 2}, {318, 0}, {322, 0.4}} {
		a := activeStance{id: v.id, spec: &stanceSpec{drain: v.power}}
		if v.power != 0 {
			a.next = due
			a.spec.period = due.Sub(now)
		}
		s.stances = append(s.stances, a)
	}
	// At level 61 Guard needs over 53 MP. Fortress can still pay just over 10.
	if s.mpTicks(due, 61) != 1 || len(s.stances) != 2 || s.stances[0].id != 318 || s.stances[1].id != 322 || s.mp != 0 || s.mpPart <= 0 {
		t.Fatal(s.stances, s.mp, s.mpPart)
	}
	if s.mpTicks(due, 61) != 0 || s.mpTicks(due.Add(due.Sub(now)), 61) != 1 || len(s.stances) != 1 || s.stances[0].id != 318 {
		t.Fatal("unexpected stance removal")
	}
}

func (s *play) mpTicks(now time.Time, level int32) int { mp, _ := s.tickStances(now, level); return mp }
