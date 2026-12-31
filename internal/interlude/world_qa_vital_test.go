package interlude

import (
	"encoding/xml"
	"math"
	"testing"
	"time"
)

// Vital Force 148, 00100-00199.xml. Both bonuses require resting=true.
func qaVitalRank(t *testing.T, rank int32) skillDefinition {
	t.Helper()
	raw := []byte(`<skill id="148" levels="8">
 <table name="#hp">1.9 2.7 2.9 3.6 4.5 4.7 5.6 6.7</table>
 <table name="#mp">0.9 1.1 1.2 1.5 1.7 1.8 2.1 2.5</table>
 <operateType>P</operateType><targetType>SELF</targetType>
 <effects><effect name="Buff">
 <add stat="regHp"><value>#hp</value><player resting="true"/></add>
 <add stat="regMp"><value>#mp</value><player resting="true"/></add>
 </effect></effects></skill>`)
	var d skillDefinition
	var doc struct {
		Effects []passiveNode `xml:"effects>effect"`
	}
	if err := xml.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	if err := xml.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	d.DisplayID, d.DisplayLevel = 148, rank
	if err := d.bindPassive(doc.Effects[0].Children); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestQAVitalTraining(t *testing.T) {
	checkQARecoveryTraining(t, 148, qaVitalRank, [][3]int32{{24, 5300, 7000}, {32, 17000, 25000}, {40, 33000, 43000}, {46, 50000, 67000}})
}

func TestQAVitalRest(t *testing.T) {
	for _, path := range qaPaths[3:] {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			p := &huntingParty{members: []*play{s}}
			s.selected.Xp = 2400
			s.health, s.mp = 30, 10
			now := s.writes.at
			if p.qaCanRest(s, now) {
				t.Fatal("unlearned")
			}
			s.learned = []skillDefinition{qaVitalRank(t, 1)}
			if !p.qaCanRest(s, now) {
				t.Fatal("eligible")
			}
			s.qaPilot = false
			if p.qaCanRest(s, now) {
				t.Fatal("nonpilot")
			}
			s.qaPilot = true
			s.pending = []impact{{at: now.Add(time.Second)}}
			if p.qaCanRest(s, now) {
				t.Fatal("pending cast")
			}
			s.pending = nil
			s.boosts = map[int32]herbEffect{4088: {group: "BLEEDING", period: time.Second, next: now.Add(time.Second), until: now.Add(time.Minute)}}
			if p.qaCanRest(s, now) {
				t.Fatal("periodic damage")
			}
			s.boosts = nil
			p.members = append(p.members, s)
			if p.qaCanRest(s, now) {
				t.Fatal("group")
			}
			p.members = p.members[:1]
			if err := p.qaStartRest(s, now); err != nil || !s.sitting || !s.qaRestSeat || s.health != 30 || s.mp != 10 {
				t.Fatal("sit", err)
			}
			if err := p.qaStartRest(s, now); err != nil || !s.sitting {
				t.Fatal("duplicate sit", err)
			}
			if busy, err := p.qaResumeRest(s, now); err != nil || !busy || !p.resting {
				t.Fatal("interrupted", err)
			}
			enemy := &npc{id: 71, data: &npcData{Type: "Monster", ID: 20214}, hp: 100}
			enemy.hate = map[*participant]int64{s.actor: 1}
			s.visible = map[int32]*npc{71: enemy}
			if busy, err := p.qaResumeRest(s, now); err != nil || busy || s.sitting || s.qaRestSeat {
				t.Fatal("threat", err)
			}
			if p.qaCanRest(s, now) {
				t.Fatal("ignored hate")
			}
			s.visible = nil
			if err := p.qaStartRest(s, now); err != nil || !s.sitting {
				t.Fatal("resume", err)
			}
			s.health = .4 * s.base().hp
			if busy, err := p.qaResumeRest(s, now); err != nil || busy || s.sitting || s.qaRestSeat {
				t.Fatal("threshold", err)
			}
			if err := s.actionButton(packet{0x1d}.ints(0)); err != nil {
				t.Fatal(err)
			}
			if err := p.qaStartRest(s, now); err != nil || !s.sitting || s.qaRestSeat {
				t.Fatal("external seat", err)
			}
			if busy, err := p.qaResumeRest(s, now); err != nil || busy || !s.sitting {
				t.Fatal("took over external seat", err)
			}
		})
	}
}

// With zero template regen both CT0 base rates start at the floor of 1.
// Measure whole and fractional MP through the regular life tick.
func TestQAVitalRegen(t *testing.T) {
	for j, level := range []int64{24, 32, 40, 46} {
		s := qaMidHunter(t, qaPaths[3])
		if level >= 40 {
			s.selected.ClassID = 46
		}
		s.selected.Xp = level * 100
		s.visualLevel = s.base().level // Already at this level when the scenario starts.
		s.learned = []skillDefinition{qaVitalRank(t, int32(j+1))}
		s.health, s.mp, s.mpPart = 20, 5, 0
		now := s.writes.at
		check := func(at time.Time, hp, mp float64) {
			t.Helper()
			if err := s.updateLife(at); err != nil || math.Abs(s.health-hp) > 1e-5 || math.Abs(float64(s.mp)+s.mpPart-mp) > 1e-5 {
				t.Fatal(level, err, s.health, s.mp, s.mpPart, hp, mp)
			}
		}
		s.regen = now.Add(regenPeriod)
		check(now, 20, 5)
		now = now.Add(regenPeriod)
		check(now, 21.1, 6.1)
		if err := s.actionButton(packet{0x1d}.ints(0)); err != nil || !s.sitting {
			t.Fatal(err)
		}
		check(now, 21.1, 6.1)
		now = now.Add(regenPeriod)
		hp := 21.1 + 1.5*(1+[]float64{1.9, 2.7, 2.9, 3.6}[j])
		mp := 6.1 + 1.5*(1+[]float64{.9, 1.1, 1.2, 1.5}[j])
		check(now, hp, mp)
		check(now, hp, mp)
		if err := s.actionButton(packet{0x1d}.ints(1)); err != nil || s.sitting {
			t.Fatal(err)
		}
		check(now.Add(regenPeriod), hp+1.1, mp+1.1)
	}
}

// A hostile hit while seated must not leave the pilot standing idle below
// the normal 40% threshold. Use the same selection and combat pulse as QA.
func TestQAVitalWakeDefence(t *testing.T) {
	for _, path := range qaPaths[3:] {
		t.Run(path.name, func(t *testing.T) {
			s := qaMidHunter(t, path)
			geo, err := parseRegion(flatMap(spawnZ))
			if err != nil {
				t.Fatal(err)
			}
			s.game.geo = geo
			tpl := s.game.classes[path.first]
			tpl.pSpeed, tpl.pAtk, tpl.reach = 300, 50, 100
			s.game.classes[path.first] = tpl
			s.selected.Xp, s.health = 2400, 30
			s.visualLevel = s.base().level // Already at this level when the scenario starts.
			s.learned = []skillDefinition{qaVitalRank(t, 1)}
			from := position(s.selected)
			mob := func(id, x int32) *npc {
				n := &npc{id: id, data: &npcData{Type: "Monster", Level: 24, ID: 20001}, point: point{from.x + x, from.y, from.z}, hp: 100, maxHP: 100}
				n.data.Reward.XP = 10
				n.data.Stats.Defence.Physical = 50
				return n
			}
			neutral, attacker := mob(71, 16), mob(72, 32)
			s.visible = map[int32]*npc{71: neutral, 72: attacker}
			p := huntingParty{members: []*play{s}, home: from}
			now := s.writes.at
			pulse := func() {
				t.Helper()
				s.writes.at = now
				if e := p.pulse(now); e != nil {
					t.Fatal(e)
				}
				now = now.Add(200 * time.Millisecond)
			}
			pulse()
			if !s.sitting || !s.qaRestSeat || p.focus != nil || !p.resting {
				t.Fatal("did not rest")
			}
			attacker.data.Level = 27
			attacker.provoke(s.actor)
			pulse()
			if s.sitting || p.focus != nil || s.auto != nil {
				t.Fatal("unsafe pull")
			}
			attacker.data.Level = 24
			pulse()
			if p.focus != attacker || p.resting || s.sitting || s.target != attacker.id || s.auto != attacker && len(s.pending) == 0 {
				t.Fatal("did not respond to attacker", s.target, p.resting)
			}
		})
	}
}
