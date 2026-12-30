package interlude

// Keep the shop's existing budget and priority: potions first, then
// complete charges. Run only for an oversized QA quote. fitsStock also
// checks occupied slots, equipped stacks and integer overflow.
func (s *play) qaFitCart(cart [2]offer, k int) [2]offer {
	var result [2]offer
	for i, v := range cart {
		if v.count <= 0 || v.price <= 0 {
			continue
		}
		unit := int32(1)
		if i == 1 {
			unit = s.usableCharge(v.id, k)
			if unit <= 0 {
				continue
			}
		}
		lo, hi := int32(0), v.count/unit
		for lo < hi {
			mid := lo + (hi-lo+1)/2
			v.count = mid * unit
			result[i] = v
			if s.fitsStock(result) {
				lo = mid
			} else {
				hi = mid - 1
			}
		}
		result[i] = offer{}
		v.count = lo * unit
		if v.count == 0 {
			continue
		}
		if i == 0 && s.bartzStock() && s.count(1060)+v.count < 5 {
			continue
		}
		// The reduced quote must still clear the enabled ShotPouch threshold.
		if i == 1 && s.bartzShotsEnabled() && s.pouchOrder(v, k, v.count*v.price) != v.count {
			continue
		}
		result[i] = v
	}
	return result
}
