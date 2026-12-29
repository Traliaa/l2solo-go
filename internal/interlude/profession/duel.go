package profession

import "strconv"

// The Java registry is keyed by opponent template, not by player.
// Only the game session adapter supplies a registration.
func WithDuel(world map[string]any, npc, owner, pet int) map[string]any {
	result := clone(world)
	key := "duel:" + strconv.Itoa(npc)
	if owner == 0 {
		delete(result, key)
	} else {
		result[key] = duel{owner, pet}
	}
	return result
}

func DuelFor(world map[string]any, npc int) (int, int) {
	d, _ := world["duel:"+strconv.Itoa(npc)].(duel)
	return d.owner, d.pet
}

// The attacker supplies the inventory but st is rebound to the duel owner.
type DuelFoul struct {
	NPC, Owner int
	Field      string
}
