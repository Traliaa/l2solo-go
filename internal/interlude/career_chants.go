package interlude

import (
	"fmt"
	"strings"
	"time"
)

func careerChant(id int32) bool {
	return id == 1251 || id == 1229 || id == 1429 || id == 1335 || id == 1425 || id == 1427 || restorationForce(id) > 0 || song(id) || id >= 1362 && id <= 1365 || id >= 1413 && id <= 1416
}
func clanChant(id int32) bool {
	return id == 1427 || id == 1364 || id == 1365 || id >= 1414 && id <= 1416
}
func (d skillDefinition) bindChant(w *attackSkill, p map[*int32]string) error {
	if d.ID == 1229 || d.ID == 1251 {
		return d.bindShamanChant(w, p)
	}
	if d.ID == 1429 {
		return d.bindGate(w, p)
	}
	if d.ID == 1335 {
		return d.bindBalance(w, p)
	}
	if d.ID == 1427 {
		return d.bindFlames(w, p)
	}
	if restorationForce(d.ID) > 0 {
		return d.bindRestoration(w, p)
	}
	if song(d.ID) {
		return d.bindSong(w, p)
	}
	bad := fmt.Errorf("unexpected CT0 chant %d", d.ID)
	if d.spirit == nil || w.rank != 1 || d.Ranks != "1" || d.Mode != "A2" || d.MagicKind != "1" || len(d.Effects) == 0 || d.Effects[0].Name != "Buff" || d.Debuff == "true" {
		return bad
	}
	if clanChant(d.ID) {
		if d.TargetKind != "PARTY_CLAN" || d.AreaRange != "900" {
			return bad
		}
	} else if d.TargetKind != "PARTY" || d.AreaRange != "1000" {
		return bad
	}
	group, priority, life, count, want := "MULTI_BUFF", "2", "300", "40", "+accCombat=4 *pAtk=1.1 *pDef=1.2 *critRate=1.2 *pAtkSpd=1.2 *mAtkSpd=1.2 *critDmg=1.2 *mAtk=1.2 *mDef=1.2 *runSpd=0.8 *maxHp=1.2 *debuffVuln=0.8"
	switch d.ID {
	case 1362, 1415:
		group, count, want = "RESIST_DEBUFF_DISPEL", "", "-cancelVuln=30 -debuffVuln=20"
		priority = "1"
		if d.ID == 1362 {
			priority, life = "3", "1200"
		}
	case 1364:
		group, priority, life, count, want = "CRITICAL_DMG_UP", "3", "1200", "", "*critDmg=1.35"
	case 1365:
		group, priority, life, count, want = "MA_UP", "3", "1200", "", "*mAtk=1.75"
	case 1413:
		priority, want = "1", "+regMp=20 *mAtkSpd=1.2 *mDef=1.3 *mAtk=1.3 *maxMp=1.15 *magicalMpConsumeRate=0.8"
	case 1416:
		group, priority, count, want = "CP_UP", "1", "20", "+maxCp=800"
		if len(d.Effects) != 2 || d.Effects[1].Name != "CpHeal" || d.Effects[1].Power != "800" {
			return bad
		}
	}
	var ops []string
	for i, list := range [][]spiritOp{d.spirit.Add, d.spirit.Sub, d.spirit.Mul} {
		for _, x := range list {
			ops = append(ops, "+-*"[i:i+1]+x.Stat+"="+x.Raw)
		}
	}
	if strings.Join(ops, " ") != want || d.Group != group || d.Priority != priority || d.Lifetime != life || d.ReagentCount != count || d.ID != 1416 && len(d.Effects) != 1 {
		return bad
	}
	if count != "" {
		if d.Reagent != "3031" {
			return bad
		}
		p[&w.consumeID], p[&w.consumeCount] = d.Reagent, count
	} else if d.Reagent != "" {
		return bad
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	w.aura = true
	duration, err := time.ParseDuration(life + "s")
	if err != nil {
		return err
	}
	w.modifier = &attackModifier{duration: duration, group: group, factor: 1}
	p[&w.modifier.priority], p[&w.area], p[&w.initial] = priority, d.AreaRange, d.RawInitial
	return nil
}

// Capture eligible sessions on launch. Revalidate before delivery so a leave,
// death or reconnect cannot transfer the effect to another character.
func (s *play) chantPeer(p knownPeer, w *attackSkill) *peerView {
	if s.actor == nil || p.actor == nil || p.view == nil || s.actor == p.actor || s.actor.match.Load() != nil || p.actor.match.Load() != nil {
		return nil
	}
	v := p.actor.view.Load()
	from := position(s.selected)
	if !v.selectable(from) || p.view.generation != v.generation || s.peers[p.actor.id].actor != p.actor {
		return nil
	}
	party := s.actor.roster()
	same := party != nil && p.actor.roster() == party
	clan := v.clanID != 0 && v.clanID == s.actor.clan.id
	if w.id == 1426 || w.id == 1425 {
		same = clan
	}
	if !same && (!clanChant(w.id) || !clan) {
		return nil
	}
	reach := float64(w.area)
	if !clanChant(w.id) {
		reach += float64(int(s.base().radius[s.selected.Sex]) + int(v.radius))
	}
	if distance3(from, v.point) > reach {
		return nil
	}
	return v
}
func (s *play) chantImpact(h impact, now time.Time) error {
	w := h.spell
	if h.launch && w.id == 1229 {
		return s.launchPartyHeal(h)
	}
	if h.launch {
		launch := packet{0x76}.ints(s.actor.id, w.id, w.rank, 1, s.actor.id)
		if w.id != 1429 {
			for _, p := range s.peers {
				if s.chantPeer(p, w) != nil {
					h.allies = append(h.allies, p)
					launch = launch.ints(p.actor.id)
				}
			}
		}
		le.PutUint32(launch[13:], uint32(1+len(h.allies)))
		h.launch = false
		h.at = h.at.Add(400 * time.Millisecond)
		s.pending = append(s.pending, h)
		return s.send(launch)
	}
	s.mp -= w.cost
	if h.charged {
		if err := s.reload(2); err != nil {
			return err
		}
	}
	if w.id == 1429 {
		s.callParty()
		return s.send(s.mana())
	}
	if w.id == 1335 {
		return s.balanceLife(h, now)
	}
	if w.id == 1425 || restorationForce(w.id) > 0 {
		for _, p := range h.allies {
			q := &p.actor.shields
			q.mu.Lock()
			if s.chantPeer(p, w) != nil {
				q.pending = append(q.pending, shieldDelivery{restore: w.id, from: s.actor.id})
			}
			q.mu.Unlock()
		}
		s.restoreChant(w.id, now)
		s.publishPeer()
		return s.send(s.vitals(), s.effects(now), s.info())
	}
	if w.id == 1229 {
		if _, err := s.deliverPartyPets(h, 0); err != nil {
			return err
		}
	}
	b := w.buff(now)
	for _, p := range h.allies {
		q := &p.actor.shields
		q.mu.Lock()
		if s.chantPeer(p, w) != nil {
			q.enqueue(now, shieldDelivery{herbEffect: b, from: s.actor.id})
		}
		q.mu.Unlock()
	}
	if s.applyModifier(now, b) {
		s.chantVitals(b.id)
	}
	s.publishPeer()
	return s.send(s.effects(now), s.info(), s.vitals())
}
func (s *play) chantVitals(id int32) {
	if id == 1416 && s.seat != nil {
		t, _, _ := s.attributes()
		s.matchCP = min(int32(t.cp), s.matchCP+800)
	}
}
func wardChant(b map[int32]herbEffect) bool {
	return b[1354].id == 1354 || b[1362].id == 1362 || b[1415].id == 1415
}
func victoryChant(b map[int32]herbEffect) bool { return b[1363].id == 1363 || b[1414].id == 1414 }
func (t *template) chantCaps(b map[int32]herbEffect) {
	if h, ok := b[121]; ok {
		t.hp *= h.amount
	}
	if h, ok := b[1045]; ok {
		t.hp *= h.amount
	}
	if h, ok := b[5189]; ok {
		t.hp *= h.amount
	}
	if h, ok := b[5190]; ok {
		t.mp *= h.amount
	}
	if victoryChant(b) || b[1356].id == 1356 {
		t.hp *= 1.2
	}
	if b[1413].id == 1413 {
		t.mp *= 1.15
	}
	if b[1416].id == 1416 {
		t.cp += 800
	}
}

func (s *play) limitAfterChant(id int32) {
	if s.selected == nil || s.game == nil {
		return
	}
	switch id {
	case 121, 1045, 1363, 1414, 1356, 5189:
		s.health = min(s.health, s.base().hp)
	case 1413, 5190:
		if capMP := s.base().mp; float64(s.mp)+s.mpPart > capMP {
			s.setMana(capMP)
		}
	case 1416:
		if s.seat != nil {
			t, _, _ := s.attributes()
			s.matchCP = min(s.matchCP, int32(t.cp))
		}
	}
}

func (d skillDefinition) bindShamanChant(w *attackSkill, p map[*int32]string) error {
	bad := fmt.Errorf("invalid shaman chant %d/%d", d.ID, w.rank)
	if d.Mode != "A2" || d.MagicKind != "1" || d.TargetKind != "PARTY" || d.AreaRange != "1000" || d.Reagent != "" || d.Debuff == "true" || len(d.Effects) != 1 || w.rank < 1 {
		return bad
	}
	d.DisplayLevel = w.rank
	priority, err := d.scalar(d.Priority)
	if err != nil || priority != float64(w.rank) {
		return bad
	}
	e := d.Effects[0]
	var ref string
	var life time.Duration
	switch d.ID {
	case 1229:
		if d.Ranks != "18" || w.rank > 18 || d.Group != "LIFE_FORCE_ORC" || d.Lifetime != "15" || e.Name != "HealOverTime" || e.Ticks != 1 || e.Power != "#hot" {
			return bad
		}
		ref, life = e.Power, 15*time.Second
	case 1251:
		if d.Ranks != "2" || w.rank > 2 || d.Group != "ATTACK_TIME_DOWN" || d.Lifetime != "1200" || e.Name != "Buff" || len(e.Mul) != 1 || e.Mul[0].Stat != "pAtkSpd" || e.Mul[0].Raw != "#pAtkSpd" {
			return bad
		}
		ref, life = e.Mul[0].Raw, 20*time.Minute
	default:
		return bad
	}
	amount, err := d.scalar(ref)
	if err != nil {
		return err
	}
	delete(p, &w.reach)
	delete(p, &w.power)
	p[&w.area], p[&w.initial] = d.AreaRange, d.RawInitial
	w.aura = true
	w.modifier = &attackModifier{duration: life, group: d.Group, priority: w.rank, factor: amount}
	return nil
}
