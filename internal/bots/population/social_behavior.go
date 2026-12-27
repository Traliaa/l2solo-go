package population

import "time"

// Relationship follows BotSocialMemory. Familiarity deliberately precedes
// distrust here. Party eligibility uses different thresholds.
func (s SocialSnapshot) Relationship() string {
	switch {
	case s.Trust >= 8:
		return "trusted"
	case s.Trust >= 3 || s.Familiarity >= 5:
		return "friendly"
	case s.Trust <= -5:
		return "wary"
	case s.Familiarity > 0:
		return "familiar"
	default:
		return "stranger"
	}
}

// Disposition describes the personal relationship, never permission to attack.
func (s SocialSnapshot) Disposition() string {
	switch {
	case !s.Ready:
		return "unloaded"
	case !s.Known:
		return "unknown"
	case s.Hostility >= 10 || s.Trust <= -10:
		return "hostile"
	case s.Trust >= 5 || s.Affinity >= 5:
		return "friendly"
	case s.Trust < -1 || s.Hostility >= 2:
		return "wary"
	default:
		return "familiar"
	}
}

// PartyRefusal checks only the social veto, before other party rules.
func (s SocialSnapshot) PartyRefusal(attacking, diplomaticEnemy bool) string {
	if !s.Ready {
		return "relationship_unloaded"
	}
	if attacking || diplomaticEnemy || s.Hostility >= 10 || s.Trust <= -6 {
		return "relationship_hostile"
	}
	return ""
}

// Friendship uses the stored score, as in BotFriendship.request, without
// applying the read-time decay used by party and merchant decisions.
func (m *SocialMemory) Friendship(owner, player int64, now time.Time, static bool) string {
	if owner <= 0 || player <= 0 || player == owner {
		return "missing_bot"
	}
	if static {
		return "merchant_duty"
	}
	if m == nil {
		return "relationship_unloaded"
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.data.Owner != owner {
		return "relationship_unloaded"
	}
	r := m.data.Players[player]
	switch {
	case r.Trust < 6:
		return "low_trust"
	case r.Counts["insulted"] > 0:
		return "insults"
	case r.AbandonedAt > 0 && now.UnixMilli()-r.AbandonedAt < 300000:
		return "recently_abandoned"
	default:
		return "accepted"
	}
}

// ChatMemory exposes only aggregate facts to a dialogue adapter.
type ChatMemory struct {
	Relationship               string
	Trust, Familiarity         float64
	GroupRuns, TradesCompleted int64
}

func (s SocialSnapshot) ChatMemory() ChatMemory {
	return ChatMemory{s.Relationship(), s.Trust, s.Familiarity, s.Counts["party_formed"], s.Counts["trade_completed"]}
}

// RecordHeal takes actual HP before and after the applied heal.
func (m *SocialMemory) RecordHeal(now time.Time, e Interaction, before, after, maxHP float64) string {
	if !(before > 0 && before < maxHP*.4 && after-before >= maxHP*.05) {
		return "insignificant_heal"
	}
	e.Type = "healed"
	return m.Record(now, e)
}
