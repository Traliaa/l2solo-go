package interlude

import (
	"slices"
	"time"
)

// Optional local preference, never a quest or a reason to leave a safe
// field. Determine demand once for the selection, not once per monster.
func (t *huntingParty) qaSmithMaterial() int32 {
	if len(t.members) != 1 || t.trip != nil || t.campus == nil {
		return 0
	}
	s := t.members[0]
	if !s.qaPilot || !s.qaArtisan() && !s.qaWarsmith() {
		return 0
	}
	if id := s.qaShotScroll(); id != 0 && s.game.defs[id].stackable && s.canReceivePile(&pile{item: id, count: 1}) {
		return id
	}
	if s.qaCrystal.drop == nil && s.qaCrystal.receipt.ObjectID == 0 && !t.campus.ingredients[883] && s.qaWantsCRing() && s.canReceivePile(&pile{item: 883, count: 1}) {
		return 883
	}
	return 0
}

// Called only for ordinary unclaimed targets after priority, recovery and
// range checks. Spoil-only entries and distant floors do not qualify.
func (s *play) qaSmithSource(m *courseMap, n *npc, item int32, now time.Time) bool {
	if item == 0 || m == nil || n == nil || n.data == nil || !huntSpawn(n) || s.visible[n.id] != n || s.game.geo == nil || !slices.Contains(m.drops[item], n.data.ID) {
		return false
	}
	level := s.base().level
	if n.data.Level < level-3 || n.data.Level > level+1 {
		return false
	}
	from, to := position(s.selected), n.location()
	if absDelta(from.z, to.z) > 64 || distance3(from, to) > 900 {
		return false
	}
	if skip, retry := s.qaTravel.fieldFailure(to, now); skip || retry {
		return false
	}
	return s.game.geo.canSeeTarget(from, to) && s.game.geo.canMoveToTarget(from, to, geoPolicy{})
}

// Arm only the chosen local target. A source ID by itself is insufficient:
// qaMarkDrop must see a saved solo drop and qaReceiveDrop its committed row.
func (s *play) qaStartRing(m *courseMap, n *npc, now time.Time) {
	if !s.qaSmithSource(m, n, 883, now) || m.ingredients[883] || !s.qaCSpare() || s.qaCrystal.drop != nil || s.qaCrystal.receipt.ObjectID != 0 {
		return
	}
	s.qaCrystal = qaCrystalRun{source: n.id, item: 883, batch: 41, deficit: 1, cGrade: true}
}
