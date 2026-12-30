package interlude

import (
	"fmt"
	"time"
)

// CT0 0.1.27 SupportBlessing and skill 5182 in 05100-05199.xml.
const guideBlessingID int32 = 5182

func guideBlessingEffect() herbEffect {
	return herbEffect{id: guideBlessingID, level: 1, group: "PK_PROTECT", priority: 1, magicLevel: -1, duration: 7200 * time.Second}
}

// PlayerClass.level() below two, including first professions after delevel.
func guideBlessingEligible(class, level int32) bool {
	if level < 1 || level > 39 {
		return false
	}
	switch class {
	case 0, 1, 4, 7, 10, 11, 15, 18, 19, 22, 25, 26, 29, 31, 32, 35, 38, 39, 42, 44, 45, 47, 49, 50, 53, 54, 56:
		return true
	}
	return false
}

func guideBlessingPage(id int32) string {
	return fmt.Sprintf(`<html><body>Наставник новичков:<br>
<font color="LEVEL">Благословение защиты</font><br>
Благословение доступно до 39-го уровня включительно, пока вы не получили вторую профессию. Оно действует 2 часа.<br>
По правилам Interlude защита действует в обе стороны, если у противника положительная карма и он выше вас на 10 уровней или больше. В PvP-зоне защита не действует.<br>
<a action="bypass -h npc_%d_GiveBlessing">Получить благословение защиты</a>
</body></html>`, id)
}

// service already matched the full bypass against the current page.
func (s *play) newbieGuideAction(n *npc, action string) error {
	if n.id != s.target || n != s.pageSource || n.data.ID < 30598 || n.data.ID > 30602 || n.data.Type != "Folk" || !s.ownsCharacter() {
		return s.send(packet{37})
	}
	switch action {
	case "Link default/SupportMagic.htm":
		return s.showPage(n, darkGuideSupportList)
	case "Link default/BlessingOfProtection.htm":
		return s.showPage(n, guideBlessingPage(n.id))
	case "GiveBlessing":
		if s.page != guideBlessingPage(n.id) || !s.shopIdle() || s.sitting || s.store != nil || s.stall != nil || s.managing || s.seat != nil || s.actor.match.Load() != nil || s.enchantObject != 0 || s.arrival != nil {
			return s.send(packet{37})
		}
	default:
		return s.send(packet{37})
	}
	s.page, s.pageSource = "", nil
	if !guideBlessingEligible(s.selected.ClassID, s.base().level) {
		return s.showPage(n, `<html><body>Наставник новичков:<br>Благословение защиты доступно только персонажам до 39-го уровня включительно, которые ещё не получили вторую профессию.</body></html>`)
	}
	now := s.commandTime()
	h := guideBlessingEffect()
	h.until = now.Add(h.duration)
	if !s.applyModifier(now, h) {
		return s.send(packet{37})
	}
	s.publishPeer()
	from, to := n.location(), position(s.selected)
	use := packet{0x48}.ints(n.id, s.actor.id, h.id, h.level, 0, 0, from.x, from.y, from.z, 0, to.x, to.y, to.z)
	launch := packet{0x76}.ints(n.id, h.id, h.level, 1, s.actor.id)
	return s.send(use, launch, s.effects(now), packet{37})
}

// PlayerAI and PlayableAI use the target's zone in both directions.
// PK kills are cumulative and cannot stand in for the elder's current karma.
func (c pkContext) guideBlocks(attackerLevel, targetLevel int32, attackerBlessed, targetBlessed bool) bool {
	if c.targetPvPZone || attackerLevel < 1 || targetLevel < 1 {
		return false
	}
	return targetBlessed && attackerLevel-targetLevel >= 10 && c.attackerKarma > 0 ||
		attackerBlessed && targetLevel-attackerLevel >= 10 && c.victimKarma > 0
}
