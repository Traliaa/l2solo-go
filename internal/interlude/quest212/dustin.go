// Adapted from CT0 0.1.27 Q00212_TrialOfDuty. See ../NOTICE.
package quest212

const (
	Dustin            = 30116
	Collin            = 30311
	LetterOfDustin    = 2634
	SaintsAshesUrn    = 2642
	AthebaldtSkull    = 2643
	AthebaldtRibs     = 2644
	AthebaldtShin     = 2645
	LetterOfWindawood = 2646
)

// Remains mirrors the three separate inventory checks in the script.
type Remains struct{ Skull, Ribs, Shin bool }

// DustinChoice uses the server's currently displayed page. The caller must
// bind it to the speaking NPC and character, never to client-supplied state.
func (s Opening) DustinChoice(npc int32, current, next string) (Opening, Outcome) {
	if s.Completed || s.Stage != MeetDustin || npc != Dustin {
		return s, Outcome{}
	}
	switch current {
	case "30116-01.htm":
		if next == "30116-02.htm" {
			return s, Outcome{Page: next}
		}
	case "30116-02.htm":
		if next == "30116-03.htm" {
			return s, Outcome{Page: next}
		}
	case "30116-03.htm":
		if next == "30116-04.htm" {
			return s, Outcome{Page: next}
		}
	case "30116-04.htm":
		if next == "30116-05.htm" {
			s.Stage = CollectRemains
			return s, Outcome{Page: next, LoyaltyTears: -1}
		}
	}
	return s, Outcome{}
}

func (s Opening) remainsKill(npc int32, success bool) (Opening, Outcome) {
	if npc != 20270 || !success {
		return s, Outcome{}
	}
	switch {
	case !s.Remains.Skull:
		s.Remains.Skull = true
		return s, Outcome{Skulls: 1}
	case !s.Remains.Ribs:
		s.Remains.Ribs = true
		return s, Outcome{Ribs: 1}
	case !s.Remains.Shin:
		s.Remains.Shin = true
		s.Stage = BringRemains
		return s, Outcome{Shins: 1}
	}
	return s, Outcome{}
}

func (s Opening) dustinTalk(npc int32) (Opening, Outcome) {
	if npc == Collin {
		switch s.Stage {
		case DeliverUrn:
			s.Stage = ReturnToDustin
			return s, Outcome{Page: "30311-01.htm", Urns: -1, WindawoodLetters: 1}
		case ReturnToDustin, ReturnToHannavalt:
			return s, Outcome{Page: "30311-02.htm"}
		}
		return s, Outcome{}
	}
	switch s.Stage {
	case MeetDustin:
		return s, Outcome{Page: "30116-01.htm"}
	case CollectRemains:
		return s, Outcome{Page: "30116-06.htm"}
	case BringRemains:
		if !s.Remains.Skull || !s.Remains.Ribs || !s.Remains.Shin {
			return s, Outcome{}
		}
		s.Stage, s.Remains = DeliverUrn, Remains{}
		return s, Outcome{Page: "30116-07.htm", Skulls: -1, Ribs: -1, Shins: -1, Urns: 1}
	case DeliverUrn:
		return s, Outcome{Page: "30116-09.htm"}
	case ReturnToDustin:
		s.Stage = ReturnToHannavalt
		return s, Outcome{Page: "30116-08.htm", WindawoodLetters: -1, DustinLetters: 1}
	case ReturnToHannavalt:
		return s, Outcome{Page: "30116-10.htm"}
	}
	return s, Outcome{}
}
