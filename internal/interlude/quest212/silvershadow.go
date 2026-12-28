// Adapted from CT0 0.1.27 Q00212_TrialOfDuty. See ../NOTICE.
package quest212

const (
	Silvershadow   = 30655
	TearOfLoyalty  = 2640
	MilitasArticle = 2641
	articleQuota   = 20
)

func (s Opening) silvershadowTalk(level int32) (Opening, Outcome) {
	switch s.Stage {
	case MeetSilvershadow:
		if level < 35 {
			return s, Outcome{Page: "30655-01.htm"}
		}
		s.Stage = CollectArticles
		return s, Outcome{Page: "30655-02.htm"}
	case CollectArticles:
		return s, Outcome{Page: "30655-03.htm"}
	case ReturnToSilvershadow:
		if s.Articles < articleQuota {
			return s, Outcome{}
		}
		// CT0 removes the entire stack and does not check level again.
		count := s.Articles
		s.Stage, s.Articles = MeetDustin, 0
		return s, Outcome{Page: "30655-04.htm", Articles: -count, LoyaltyTears: 1}
	case MeetDustin:
		return s, Outcome{Page: "30655-05.htm"}
	}
	return s, Outcome{}
}

func (s Opening) articleKill(npc int32) (Opening, Outcome) {
	if npc < 20577 || npc > 20582 || s.Articles < 0 || s.Articles >= articleQuota {
		return s, Outcome{}
	}
	s.Articles++
	if s.Articles == articleQuota {
		s.Stage = ReturnToSilvershadow
	}
	return s, Outcome{Articles: 1}
}
