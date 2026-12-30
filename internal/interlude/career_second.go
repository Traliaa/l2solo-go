package interlude

// The first rank of these spell lines may be inherited. Use the same
// abnormal group and rank tables for the starter and advanced trees.
func advancedModifier(id int32) bool {
	switch id {
	case 1040, 1068, 1164, 1304:
		return true
	}
	return false
}

func singleUndead(id int32) bool { return id == 49 || id == 1028 || id == 1042 }
