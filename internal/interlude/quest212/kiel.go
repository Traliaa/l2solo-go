// Adapted from CT0 0.1.27 Q00212_TrialOfDuty. See ../NOTICE.
package quest212

import "time"

const (
	Kiel             = 30654
	Talianus         = 30656
	MirrorOfOrpic    = 2636
	TearOfConfession = 2637
	ReportPiece      = 2638
	FullReport       = 2639
)

func (s Opening) kielTalk(npc int32) (Opening, Outcome) {
	if npc == Talianus {
		if s.Stage != SpeakToTalianus {
			return s, Outcome{}
		}
		s.Stage = ReturnToKiel
		return s, Outcome{Page: "30656-01.htm", Mirrors: -1, Reports: -1, Confessions: 1, DespawnSpeaker: true}
	}
	switch s.Stage {
	case MeetKiel:
		s.Stage = CollectReport
		return s, Outcome{Page: "30654-01.htm"}
	case CollectReport:
		return s, Outcome{Page: "30654-02.htm"}
	case ShowReport:
		s.Stage = SeekTalianus
		return s, Outcome{Page: "30654-03.htm", Mirrors: 1}
	case SeekTalianus:
		return s, Outcome{Page: "30654-04.htm"}
	case ReturnToKiel:
		s.Stage = MeetSilvershadow
		return s, Outcome{Page: "30654-05.htm", Confessions: -1}
	case MeetSilvershadow, CollectArticles, ReturnToSilvershadow, MeetDustin:
		return s, Outcome{Page: "30654-06.htm"}
	}
	// The script has no Kiel dialog at condition 8.
	return s, Outcome{}
}

func (s Opening) kielKill(npc, roll int32) (Opening, Outcome) {
	switch npc {
	case 20200, 20201:
		if s.Stage != CollectReport || s.Fragments < 0 || s.Fragments >= 10 {
			return s, Outcome{}
		}
		if s.Fragments == 9 {
			// Net inventory delta: the tenth fragment is granted and
			// immediately consumed along with the nine already held.
			s.Stage, s.Fragments = ShowReport, 0
			return s, Outcome{Fragments: -9, Reports: 1}
		}
		s.Fragments++
		return s, Outcome{Fragments: 1}
	case 20144:
		if (s.Stage == SeekTalianus || s.Stage == SpeakToTalianus) && roll >= 0 && roll < 33 {
			s.Stage = SpeakToTalianus
			return s, Outcome{Spawn: Talianus, Lifetime: 300 * time.Second}
		}
	}
	return s, Outcome{}
}
