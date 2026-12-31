package interlude

import (
	"os"
	"time"
	"weak"
)

const witnessFlag = "L2SOLO_BARTZ_WITNESS"

// Witness.Aid. Preserve the party at cast start. Only an effect that
// reaches its actual recipient's inbox gets to confirm this observation.
type witnessCast struct {
	from        weak.Pointer[participant]
	roster      weak.Pointer[partyRoster]
	target      weak.Pointer[participant]
	mana, party bool
	at, until   time.Time
}
type witnessBook struct {
	links   map[weak.Pointer[participant]]officerLink
	thanks  time.Time
	credits []witnessCredit
}
type witnessCredit struct {
	cast   *witnessCast
	at     time.Time
	points int
}

func (g *Game) witnessEnabled() bool {
	return g != nil && g.server.ID == 1 && os.Getenv(witnessFlag) == "1"
}
func (s *play) beginWitness(t template, w *attackSkill, to *participant, now time.Time) *witnessCast {
	if !s.game.witnessEnabled() || s.qaPilot || s.localMapBot || !s.ownsCharacter() || s.actor.match.Load() != nil || s.actor.field.Load() != nil || s.stall != nil || s.actor.mapBot != s.worldBot {
		return nil
	}
	party := partyHeal(w.id)
	r := s.actor.roster()
	if r == nil || r.channelPool || !r.contains(s.actor.id) || !party && (to == nil || !to.mapBot || to == s.actor || to.roster() != r || !r.contains(to.id)) {
		return nil
	}
	if !party && !w.peerShield() {
		return nil
	}
	for _, d := range t.skills {
		if !d.disabled && d.ID == w.id && d.DisplayLevel == w.rank && d.Attack == w && w.rank > 0 && finitePositive(w.heal) {
			window := min(30*time.Second, max(8*time.Second, time.Duration(w.hit)*time.Millisecond+6*time.Second))
			return &witnessCast{from: weak.Make(s.actor), roster: weak.Make(r), target: weak.Make(to), mana: w.id == 1013, party: party, at: now, until: now.Add(window)}
		}
	}
	return nil
}

// An aggregate HP bucket cannot attribute a combined heal to one caster.
// Preserve the game's normal sum but discard ambiguous testimony.
func (q *shieldInbox) noteWitness(cast *witnessCast, amount float64) {
	if cast != nil && q.healing == amount && amount > 0 {
		q.witness = cast
		q.witnessAmount = amount
	} else {
		q.witness = nil
	}
}

func witnessPoints(before, after, limit float64, mana, combat bool) int {
	if !finitePositive(limit) || !(before >= 0 && before <= .88*limit && after <= limit && after-before >= .05*limit) {
		return 0
	}
	if mana {
		return 3
	}
	if !combat || before <= 0 {
		return 0
	}
	if before < .35*limit {
		return 5
	}
	return 3
}

func (l *officerLink) aid(now time.Time, points int) bool {
	if points <= 0 || now.Sub(l.help) < 90*time.Second {
		return false
	}
	l.help = now
	l.aids++
	l.add(now, points)
	return true
}

// Called by the recipient, outside the shield lock, immediately around
// the relevant HP/MP mutation. Regeneration and later HoT ticks never enter.
func (s *play) confirmWitness(c *witnessCast, now time.Time, before, after, limit float64) {
	if !s.game.witnessEnabled() || !s.worldBot || s.qaPilot || s.localMapBot || !s.ownsCharacter() || !s.actor.mapBot || now.Before(c.at) || now.After(c.until) || s.stall != nil {
		return
	}
	a, b, r := c.from.Value(), s.actor, c.roster.Value()
	if a == nil || r == nil || a == b || a.id == b.id || !c.party && c.target.Value() != b || a.roster() != r || b.roster() != r || !r.contains(b.id) {
		return
	}
	combat := !c.mana && (s.auto != nil || b.offenseUntil.Load() > now.UnixNano() || s.aidThreat(b))
	points := witnessPoints(before, after, limit, c.mana, combat)
	if points == 0 {
		return
	}
	g := s.game
	g.mu.Lock()
	defer g.mu.Unlock()
	pos := a.here.Load()
	if pos == nil || b.here.Load() == nil || distance3(pos.point, position(s.selected)) > 1500 || g.chat[a] == nil || g.chat[b] != s.inbox || s.inbox == nil ||
		!b.worldHunter || a.mapBot != a.worldHunter || a.roster() != r || b.roster() != r || a.cc != nil || b.cc != nil || a.deal != nil || b.deal != nil ||
		a.match.Load() != nil || b.match.Load() != nil || a.field.Load() != nil || b.field.Load() != nil {
		return
	}
	book := &s.witness
	if book.links == nil {
		book.links = make(map[weak.Pointer[participant]]officerLink)
	}
	for key := range book.links {
		if source := key.Value(); source == nil || g.chat[source] == nil {
			delete(book.links, key)
		}
	}
	l, exists := book.links[c.from]
	if !exists && len(book.links) >= 32 || !l.aid(now, points) {
		return
	}
	if !a.mapBot && g.aidMemoryEnabled() {
		g.mu.Unlock()
		m := s.saveAid(a, b, c.at, points)
		g.mu.Lock()
		if !s.installAidLocked(m, b, r) {
			return
		}
		l = m.links[b.id]
	}
	book.links[c.from] = l
	if a.mapBot {
		if len(book.credits) < 8 && a.bartzClanID() > 0 && a.bartzClanID() == b.bartzClanID() && a.clan.name == b.clan.name && bartzMemoryEnabled() && os.Getenv(officerFlag) == "1" {
			book.credits = append(book.credits, witnessCredit{c, now, points})
		}
		return
	}
	rumors := g.rumorsEnabled()
	if b.standing == nil && (g.standingEnabled() || rumors) {
		b.standing = &bartzStanding{links: book.links}
	}
	if rumors && s.rumorWitnessVisible(a) {
		recordRumorLocked(a, b, now, c.mana)
	}
	if now.Before(book.thanks) || now.Before(s.bartzReplyAfter) || now.Before(s.trioReplyAfter) {
		return
	}
	line := "[Бот] Спасибо за лечение!"
	if c.mana {
		line = "[Бот] Спасибо за ману!"
	}
	if g.partySend(a, packet{0x4a}.ints(b.id, 2).text(b.name).text(line)) {
		book.thanks = now.Add(90 * time.Second)
		s.bartzReplyAfter = now.Add(1500 * time.Millisecond)
	}
}

func (w *worldTrio) witnessOfficer(p *huntingParty, now time.Time) {
	book := &w.clanPlans.officers
	for _, b := range p.members {
		if len(b.witness.credits) == 0 {
			continue
		}
		credits := b.witness.credits
		b.witness.credits = nil
		if !w.g.witnessEnabled() || !w.officerBot(b) {
			continue
		}
		for _, c := range credits {
			r := c.cast.roster.Value()
			if r == nil || b.actor.roster() != r || now.Before(c.at) || now.After(c.cast.until) {
				continue
			}
			for _, a := range p.members {
				if a == b || !w.officerBot(a) || a.actor != c.cast.from.Value() || a.actor.roster() != r || a.actor.clan.id != b.actor.clan.id || a.actor.clan.name != b.actor.clan.name {
					continue
				}
				key := officerPair(a, b)
				link, ok := book.links[key]
				if !ok && len(book.links) >= bartzMemoryLimit || !link.aid(c.at, c.points) {
					continue
				}
				if book.links == nil {
					book.links = make(map[officerKey]officerLink)
				}
				book.links[key] = link
			}
		}
	}
}
