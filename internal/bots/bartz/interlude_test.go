package bartz

import (
	"testing"
	"time"

	"l2solo/internal/interlude/profession"
)

func TestInterludeProfessions(t *testing.T) {
	// Match the server's first -> second transfer table. Dwarves are handled
	// separately by the CT0 dwarf scripts.
	want := map[int]bool{55: true, 57: true}
	for first := range 53 {
		for _, route := range profession.Routes(first) {
			want[route.Class] = true
		}
	}
	for job, base := range baseClasses {
		id, ok := (Profile{Job: job, Base: base}).InterludeClassID()
		if base == 123 || base == 124 {
			if ok || id != 0 {
				t.Fatalf("unexpected Kamael job %s", job)
			}
			continue
		}
		if !ok || !want[id] {
			t.Fatalf("unmapped or duplicate CT0 job %s, id %d", job, id)
		}
		delete(want, id)
	}
	if len(want) != 0 {
		t.Fatal("missing professions", want)
	}
	for _, invalid := range []Profile{{Job: "unknown"}, {Job: "bishop", Base: 124}} {
		if _, ok := invalid.InterludeClassID(); ok {
			t.Fatalf("accepted invalid profile %+v", invalid)
		}
	}
}

func TestInterludeRoster(t *testing.T) {
	mode := Mode{Limit: 1000}
	source, err := NewScheduler(mode, -333, 42)
	if err != nil {
		t.Fatal(err)
	}
	ct0, err := NewInterludeScheduler(mode, -333, 42)
	if err != nil {
		t.Fatal(err)
	}
	if source.Slots() != 1000 || ct0.Slots() != 893 || !ct0.mode.Full() {
		t.Fatal(source.Slots(), ct0.Slots(), ct0.mode)
	}
	seen := map[int]bool{}
	merchants, last := 0, -1
	for i := range ct0.Slots() {
		p := ct0.Profile(i)
		id, ok := p.InterludeClassID()
		if !ok || p.Index <= last || source.Profile(p.Index) != p || ct0.plans[i].seed != source.plans[p.Index].seed {
			t.Fatalf("changed profile or schedule %d: %+v", i, p)
		}
		if p.Kind == 4 {
			merchants++
		}
		seen[id] = true
		last = p.Index
	}
	if len(seen) != 31 || merchants != 50 {
		t.Fatalf("classes %d, merchants %d", len(seen), merchants)
	}
	world := make([]Snapshot, ct0.Slots())
	now := time.Unix(0, 0)
	for pass := range 76 {
		c, err := ct0.Step(now, 0, world)
		if err != nil || c.Expected != len(world) || len(c.Login) != min(12, max(0, len(world)-12*pass)) {
			t.Fatalf("pass %d: %+v, %v", pass, c, err)
		}
		for _, i := range c.Login {
			if world[i].Online {
				t.Fatalf("duplicate login %d", i)
			}
			world[i].Online = true
		}
		now = now.Add(3 * time.Second)
	}
}

func TestInterludePrefix(t *testing.T) {
	// Slots 8 and 9 are Kamael. Arvelia remains at original slot 10.
	for _, mode := range []Mode{{Limit: 11, Fixed: true}, {Limit: 11, Scheduled: true}, {Limit: 11}} {
		s, err := NewInterludeScheduler(mode, 3, 5)
		if err != nil {
			t.Fatal(err)
		}
		if s.Slots() != 9 || s.mode.Full() {
			t.Fatal(s.Slots(), s.mode)
		}
		p := s.Profile(8)
		if id, ok := p.InterludeClassID(); !ok || id != 57 || p.Index != 10 || p.Name != "Arvelia" {
			t.Fatalf("unexpected profile %+v", p)
		}
	}
}
