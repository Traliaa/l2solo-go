// Package quest212 models the opening of CT0 0.1.27 Q00212_TrialOfDuty.
// Adapted from L2J Mobius, see ../NOTICE. No live event handlers are registered.
package quest212

import "time"

const (
	Hannavalt = 30109
	Aron      = 30653
	Herod     = 27119
	OldSword  = 3027
	Tear      = 2635
	Diamond   = 7562
)

type Stage uint8

const (
	Created Stage = iota
	MeetAron
	HuntHerod
	ReturnToAron
	MeetKiel
	CollectReport
	ShowReport
	SeekTalianus
	SpeakToTalianus
	ReturnToKiel
	MeetSilvershadow
	CollectArticles
	ReturnToSilvershadow
	MeetDustin
	CollectRemains
	BringRemains
	DeliverUrn
	ReturnToDustin
	ReturnToHannavalt
)

// Opening snapshots quest progress and the character-wide secondClassChange35
// flag. The latter must survive abandoning this or any other level 35 trial.
type Opening struct {
	Stage               Stage
	Fragments           int
	Articles            int
	Remains             Remains
	Completed           bool
	SecondClassChange35 bool
}

// Outcome describes changes to apply together with the returned snapshot.
// A negative count consumes items. Spawn is a request at the killed NPC.
type Outcome struct {
	Page                                     string
	Diamonds, Swords, Tears                  int
	Fragments, Reports, Mirrors, Confessions int
	Articles, LoyaltyTears                   int
	Skulls, Ribs, Shins                      int
	Urns, WindawoodLetters, DustinLetters    int
	DespawnSpeaker                           bool
	Spawn                                    int32
	Lifetime                                 time.Duration
}

func diamonds(class int32) int {
	switch class {
	case 4:
		return 45
	case 19, 32:
		return 61
	}
	return 0
}

// Offer checks the class before the level, as in Hannavalt's initial dialog.
// An empty page leaves the response to the common quest handler.
func (s Opening) Offer(class, level int32) string {
	switch {
	case s.Completed:
		return ""
	case s.Stage >= MeetAron && s.Stage < ReturnToHannavalt:
		return "30109-04a.htm"
	case s.Stage != Created:
		return ""
	case diamonds(class) == 0:
		return "30109-02.htm"
	case level < 35:
		return "30109-01.htm"
	default:
		return "30109-03.htm"
	}
}

// Accept handles the choice from the initial offer. A future adapter must bind
// the choice to the current dialog and use server-owned player attributes.
func (s Opening) Accept(npc, class, level int32) (Opening, Outcome) {
	if npc != Hannavalt || s.Offer(class, level) != "30109-03.htm" {
		return s, Outcome{}
	}
	s.Stage = MeetAron
	if s.SecondClassChange35 {
		return s, Outcome{Page: "30109-04.htm"}
	}
	s.SecondClassChange35 = true
	return s, Outcome{Page: "30109-04a.htm", Diamonds: diamonds(class)}
}

func (s Opening) Talk(npc, level int32) (Opening, Outcome) {
	if s.Completed {
		return s, Outcome{}
	}
	if npc == Dustin || npc == Collin {
		return s.dustinTalk(npc)
	}
	if npc == Silvershadow {
		return s.silvershadowTalk(level)
	}
	if npc == Kiel || npc == Talianus {
		return s.kielTalk(npc)
	}
	if npc != Aron {
		return s, Outcome{}
	}
	switch s.Stage {
	case MeetAron:
		s.Stage = HuntHerod
		return s, Outcome{Page: "30653-01.htm", Swords: 1}
	case HuntHerod:
		return s, Outcome{Page: "30653-02.htm"}
	case ReturnToAron:
		s.Stage = MeetKiel
		return s, Outcome{Page: "30653-03.htm", Swords: -1, Tears: -1}
	default:
		if s.Stage < MeetKiel || s.Stage > ReturnToHannavalt {
			return s, Outcome{}
		}
		return s, Outcome{Page: "30653-04.htm"}
	}
}

// Kill takes a server roll in [0,10) for skeletons and [0,100) for
// Hangman Tree. For Breka Orc Overlord, encode the server boolean
// as 1 for true and 0 for false. Other kills ignore the roll.
func (s Opening) Kill(npc, rightHand, roll int32) (Opening, Outcome) {
	if s.Completed {
		return s, Outcome{}
	}
	if s.Stage == CollectRemains {
		return s.remainsKill(npc, roll == 1)
	}
	if s.Stage == CollectArticles {
		return s.articleKill(npc)
	}
	if s.Stage != HuntHerod {
		return s.kielKill(npc, roll)
	}
	switch npc {
	case 20190, 20191:
		if roll == 0 {
			return s, Outcome{Spawn: Herod, Lifetime: 120 * time.Second}
		}
	case Herod:
		if rightHand == OldSword {
			s.Stage = ReturnToAron
			return s, Outcome{Tears: 1}
		}
	}
	return s, Outcome{}
}
