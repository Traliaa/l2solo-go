package interlude

func (a *participant) darkRun(id, stage int32) {
	switch id {
	case 3:
		if stage == 1 {
			a.seal.Store(&sealRun{stage: 1})
		} else {
			a.seal.Store(nil)
		}
	case 103:
		if stage > 0 {
			a.craftsman.Store(&sealRun{stage: stage})
		} else {
			a.craftsman.Store(nil)
		}
	}
}

func (s *play) darkKill(n *npc) error {
	id := n.data.ID
	if item := sealDrops[id]; item != 0 && s.game.darkPages[3] != nil {
		return s.sealKill(item)
	}
	switch id {
	case 27022:
		return s.merkenisKill(n, s.runDwarf)
	case 20456, 20529, 20532, 20536, 20105, 20025:
		q := int32(165)
		if id == 20105 || id == 20025 {
			q = 169
		}
		if s.journal[q] == 1 || q == 169 && s.journal[q] == 2 {
			return s.runDwarf(&dwarfStep{q: q, n: id, action: "kill"})
		}
	case 20015, 20020, 20455, 20517, 20518:
		if s.game.darkPages[103] != nil {
			return s.craftsmanKill(n)
		}
	case 27070:
		if s.game.darkPages[106] != nil && s.journal[106] == 2 && distance3(position(s.selected), n.location()) <= float64(1500+s.actor.questRadius+int(n.data.Radius.Value)) {
			return s.runDwarf(&dwarfStep{q: 106, n: id, action: "kill"})
		}
	}
	return nil
}
func darkSound(middle bool) packet {
	name := "ItemSound.quest_itemget"
	if middle {
		name = "ItemSound.quest_middle"
	}
	return packet{0x98}.ints(0).text(name).zero(24)
}
