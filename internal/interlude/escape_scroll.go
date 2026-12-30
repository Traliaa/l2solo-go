// Adapted from CT0 0.1.27 ItemSkills, Escape and skill 2013. See NOTICE.
package interlude

import (
	"math/rand/v2"
	"time"
)

// dummy.xml. Both scrolls exclude 10501–10503 via canUseHomeScroll.
// Only 2013 excludes the five additional no_escape zones.
var townScrollBlocked = [...]territory{
	{Min: -11624, Max: -11224, Nodes: []xy{{-85850, -45960}, {-86761, -45935}, {-87000, -46986}, {-87535, -48793}, {-87049, -49419}, {-85458, -49051}, {-84224, -49803}, {-83446, -49477}, {-83154, -47528}, {-83863, -47202}, {-84291, -47449}, {-84711, -47094}}}, // 10504
	{Min: -11620, Max: -11220, Nodes: []xy{{-84112, -50103}, {-84830, -51342}, {-86142, -51844}, {-86553, -52634}, {-85640, -53190}, {-84380, -54211}, {-83379, -54413}, {-82972, -52054}, {-81938, -51822}, {-82193, -50685}, {-82732, -50575}, {-83454, -49986}}}, // 10505
	{Min: -11716, Max: -11316, Nodes: []xy{{-79843, -49874}, {-81401, -50399}, {-81709, -51148}, {-81639, -51704}, {-80712, -52824}, {-80414, -54463}, {-79510, -54322}, {-78717, -52952}, {-77725, -52968}, {-77416, -51996}, {-78890, -51583}, {-79378, -50568}}}, // 10506
	{Min: -11592, Max: -11192, Nodes: []xy{{-79343, -47478}, {-80117, -47109}, {-80672, -47858}, {-80382, -49156}, {-79813, -49685}, {-79130, -49730}, {-77951, -49052}, {-76485, -49456}, {-76221, -48619}, {-76710, -48032}, {-76946, -46451}, {-77668, -45794}}}, // 10507
	{Min: -11640, Max: -11240, Nodes: []xy{{-82326, -43857}, {-83361, -43681}, {-83614, -44430}, {-82884, -46072}, {-83209, -47165}, {-82621, -47718}, {-81071, -47576}, {-80636, -47169}, {-80853, -46291}, {-79968, -44123}, {-80245, -43614}, {-81544, -43878}}}, // 10508
}

func validTownScroll(item *held) bool {
	return item != nil && item.ItemID == 736 && item.ObjectID > 0 && item.EquippedSlot == -1 && item.Quantity > 0 &&
		item.def.stackable && item.def.handler == "ItemSkills" && item.def.shotSkill == 2013 && item.def.shotLevel == 1
}

// Return only ordinary, mapped town spawns. A missing map or terrain must
// not consume the scroll or send the player to the restart fallback.
func (s *play) townScrollDestinations(now time.Time) []point {
	if s.game == nil || s.game.geo == nil || !s.canUseHomeScroll(now) || s.sitting || s.arrival != nil ||
		s.store != nil || s.stall != nil || s.managing || s.bazaar.visit != nil || s.fishingSession != nil ||
		s.enchantObject != 0 || s.inSiege(s.battlefield) || s.career != nil && s.career.revival.body != nil {
		return nil
	}
	s.game.mu.Lock()
	trading := s.actor.deal != nil
	s.game.mu.Unlock()
	if trading {
		return nil
	}
	at := position(s.selected)
	for _, z := range townScrollBlocked {
		if z.includes(at) {
			return nil
		}
	}
	class := s.selected.ClassID
	if s.activeSlot > 0 {
		class = s.baseClass
	}
	t, ok := s.game.classes[class]
	if !ok || t.race < 0 || t.race > 4 {
		return nil
	}
	m := &s.game.restart
	name := m.townName(at, t.race)
	if name == "" {
		return nil
	}
	var valid []point
	for _, origin := range m.towns[name] {
		if _, ok := s.game.geo.entrySurface(origin); ok {
			valid = append(valid, origin)
		}
	}
	return valid
}

// QA can check the route before shopping. The inventory request validates
// the actual stack and spends one scroll in the normal exchange.
func (s *play) canTownScroll(now time.Time) bool {
	return len(s.pending) == 0 && !now.Before(s.ready) && len(s.townScrollDestinations(now)) > 0
}

func (s *play) useTownScroll(item *held, now time.Time) error {
	if !validTownScroll(item) || !s.canTownScroll(now) {
		return s.send(packet{37})
	}
	return s.startEscapeScroll(item, now, 2013, 1, func(at time.Time) (point, bool) {
		options := s.townScrollDestinations(at)
		if len(options) == 0 {
			return point{}, false
		}
		return options[rand.IntN(len(options))], true
	})
}
