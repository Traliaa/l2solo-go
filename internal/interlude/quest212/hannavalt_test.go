package quest212

import "testing"

func checkHannavalt(t *testing.T, s Opening) {
	t.Helper()
	if s.Stage != 18 || s.Completed {
		t.Fatal("not ready", s)
	}
	done, out := s.Talk(30109, 34)
	want := Outcome{
		Page: "30109-05.htm", DustinLetters: -1, MarkCount: 1,
		BaseXP: 79832, BaseSP: 3750, SocialAction: 3, FinishSound: true,
	}
	if out != want || LetterOfDustin != 2634 || MarkOfDuty != 2633 {
		t.Fatalf("final exchange: %+v", out)
	}
	if done != (Opening{Completed: true, SecondClassChange35: s.SecondClassChange35}) {
		t.Fatalf("completion: %+v", done)
	}
	for i := 0; i < 2; i++ {
		next, o := done.Talk(30109, 40)
		if next != done || o != (Outcome{AlreadyCompleted: true}) {
			t.Fatal("duplicate completion", next, o)
		}
	}
	if done.Offer(4, 40) != "" {
		t.Fatal("quest offered after completion")
	}
	if n, o := done.Accept(30109, 4, 40); n != done || o != (Outcome{}) {
		t.Fatal("restarted after completion", n, o)
	}
}

func TestHannavaltFinalExchange(t *testing.T) {
	for _, flag := range []bool{false, true} {
		s, o := (Opening{Stage: 17, SecondClassChange35: flag}).Talk(30116, 35)
		if o.DustinLetters != 1 || o.WindawoodLetters != -1 {
			t.Fatal(o)
		}
		checkHannavalt(t, s)
	}
}

func TestHannavaltRefusals(t *testing.T) {
	for stage := Created; stage < ReturnToHannavalt; stage++ {
		s := Opening{Stage: stage}
		if n, o := s.Talk(30109, 40); n != s || o != (Outcome{}) {
			t.Fatal("early payout", stage, n, o)
		}
	}
	s := Opening{Stage: 18}
	if n, o := s.Talk(30108, 40); n != s || o != (Outcome{}) {
		t.Fatal("wrong NPC", n, o)
	}
	s.Completed = true
	if n, o := s.Talk(30109, 40); n != s || o != (Outcome{AlreadyCompleted: true}) {
		t.Fatal("stale condition", n, o)
	}
}
