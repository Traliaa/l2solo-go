package storage

import "context"

// A reward can be settled by another session. Capture the control object at
// the event, never look up a replacement pet when the transaction runs.
type Penance struct {
	Character, Control int32
	MaxXP              int64
}
type penanceKey struct{}

func WithPenance(ctx context.Context, p *Penance) context.Context {
	if p == nil {
		return ctx
	}
	return context.WithValue(ctx, penanceKey{}, p)
}

// Called inside the same transaction as the kill or quest. Lock the owner
// first, in the same order as redemption. A stale control cannot eat XP.
func (q *Queries) GrantExperience(ctx context.Context, arg AwardInterludeParams) (AwardInterludeRow, error) {
	p, _ := ctx.Value(penanceKey{}).(*Penance)
	if p == nil || p.Character != arg.ObjectID || arg.GainXp < 0 || arg.GainSp < 0 || arg.GainXp == 0 && arg.GainSp == 0 {
		return q.AwardInterlude(ctx, arg)
	}
	base, err := q.AwardInterlude(ctx, AwardInterludeParams{ObjectID: arg.ObjectID, OwnerName: arg.OwnerName})
	if err != nil {
		return base, err
	}
	n, err := q.FeedSinEaterExperience(ctx, FeedSinEaterExperienceParams{CharacterID: p.Character, ControlID: p.Control, GainXp: arg.GainXp, GainSp: arg.GainSp, MaxXp: p.MaxXP})
	if err == nil && n == 0 {
		return q.AwardInterlude(ctx, arg)
	}
	return base, err
}
