package interlude

import "time"

// SoloBots.sector uses signed 1024-unit tiles. Keep the penalty local
// to this hunting party so one slow group cannot evict other hunters.
type bartzFieldSector struct{ x, y int32 }

func bartzSector(at point) bartzFieldSector {
	return bartzFieldSector{at.x >> 10, at.y >> 10}
}

// FieldGrowth.watch records the hunters' actual position, which may be
// far from the intended destination. Only the next field search changes.
func (t *huntingParty) bartzStalledField(now time.Time) {
	if t.failedFields == nil {
		t.failedFields = make(map[bartzFieldSector]time.Time)
	}
	for area, until := range t.failedFields {
		if !now.Before(until) {
			delete(t.failedFields, area)
		}
	}
	t.failedFields[bartzSector(position(t.members[0].selected))] = now.Add(180 * time.Second)
	t.nextField = time.Time{}
}

func (t *huntingParty) bartzFailedField(at point, now time.Time) bool {
	return now.Before(t.failedFields[bartzSector(at)])
}
