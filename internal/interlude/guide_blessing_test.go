package interlude

import (
	"bytes"
	"fmt"
	"testing"
	"time"
)

func TestGuideBlessingClasses(t *testing.T) {
	for _, id := range []int32{0, 1, 4, 7, 10, 11, 15, 18, 19, 22, 25, 26, 29, 31, 32, 35, 38, 39, 42, 44, 45, 47, 49, 50, 53, 54, 56} {
		if !guideBlessingEligible(id, 39) || guideBlessingEligible(id, 40) {
			t.Fatal(id)
		}
	}
	for _, id := range []int32{-1, 2, 5, 12, 20, 33, 46, 55, 57, 88, 118, 999} {
		if guideBlessingEligible(id, 39) {
			t.Fatal("second profession or invalid", id)
		}
	}
}

func TestGuideBlessingDialogs(t *testing.T) {
	for id := int32(30598); id <= 30602; id++ {
		t.Run(fmt.Sprint(id), func(t *testing.T) {
			s, n, sink := warehouseProtocolSession(t)
			n.data.ID, n.data.Type = id, "Folk"
			n.data.pages[0] = `<a action="bypass npc_%objectId%_Link default/BlessingOfProtection.htm"><a action="bypass npc_%objectId%_Link default/SupportMagic.htm">`
			now := time.Now()
			s.writes = &pulseWrites{at: now}
			open := func(link string) {
				t.Helper()
				if err := s.talk(n, 0); err != nil {
					t.Fatal(err)
				}
				if err := s.process(s.ctx, packet{0x21}.text("npc_810021_Link default/"+link+".htm")); err != nil {
					t.Fatal(err)
				}
			}
			give := func() {
				t.Helper()
				if err := s.process(s.ctx, packet{0x21}.text("npc_810021_GiveBlessing")); err != nil {
					t.Fatal(err)
				}
			}
			open("SupportMagic")
			if s.page != darkGuideSupportList {
				t.Fatal("support menu")
			}
			give()
			open("BlessingOfProtection")
			if s.page != guideBlessingPage(n.id) {
				t.Fatal("blessing menu")
			}
			s.pageSource = &npc{id: n.id, data: n.data}
			give()
			s.pageSource = n
			n.point.x = 251
			give()
			n.point.x = 0
			s.sitting = true
			give()
			s.sitting = false
			if len(s.boosts) != 0 {
				t.Fatal("invalid source, range or state")
			}
			open("BlessingOfProtection")
			sink.buf.Reset()
			give()
			h := s.boosts[5182]
			if h.group != "PK_PROTECT" || h.priority != 1 || h.level != 1 || h.stealable || h.until != now.Add(2*time.Hour) || s.pageSource != nil {
				t.Fatal(h)
			}
			if !bytes.Contains(sink.buf.Bytes(), packet{0x7f}.short(1).ints(5182).short(1).ints(7200)) {
				t.Fatal("abnormal packet")
			}
			s.writes.at = now.Add(time.Minute)
			give()
			if s.boosts[5182].until != h.until {
				t.Fatal("replayed bypass")
			}
			open("BlessingOfProtection")
			give()
			if len(s.boosts) != 1 || s.boosts[5182].until != s.writes.at.Add(2*time.Hour) {
				t.Fatal("refresh")
			}
			rows, _ := s.snapshotSkills(s.writes.at.Add(time.Second))
			if len(rows) != 1 || rows[0].Seconds != 7199 {
				t.Fatal(rows)
			}
			restored := &play{game: s.game}
			if err := restored.resumeSkills(rows, now); err != nil || restored.boosts[5182].group != "PK_PROTECT" {
				t.Fatal("restore", err)
			}
			if restored.expireBoosts(now.Add(7198*time.Second)) || !restored.expireBoosts(now.Add(7199*time.Second)) {
				t.Fatal("expiry")
			}
		})
	}
}

func TestGuideBlessingBothDirections(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		for _, tc := range []struct {
			gap, karma          int32
			zone, blessed, want bool
		}{
			{9, 1, false, true, false}, {10, 1, false, true, true}, {11, 1, false, true, true}, {10, 0, false, true, false}, {10, 1, true, true, false}, {10, 1, false, false, false},
		} {
			c := pkContext{targetPvPZone: tc.zone}
			elder := int32(20) + tc.gap
			var blocked bool
			if reverse {
				c.victimKarma = tc.karma
				blocked = c.guideBlocks(20, elder, tc.blessed, false)
			} else {
				c.attackerKarma = tc.karma
				blocked = c.guideBlocks(elder, 20, false, tc.blessed)
			}
			if blocked != tc.want {
				t.Fatal(reverse, tc)
			}
		}
	}
}

func TestGuideBlessingHitGuard(t *testing.T) {
	s, _, _ := warehouseProtocolSession(t)
	now := time.Now()
	s.writes = &pulseWrites{at: now}
	attacker := &participant{id: 19}
	s.game.chat[attacker] = make(chan packet, 1)
	before := s.health
	for _, reverse := range []bool{false, true} {
		facts := pkContext{}
		source, target := &peerView{level: 30}, &peerView{level: 20}
		if reverse {
			source.level, target.level = 20, 30
			source.guideProtectionEnd = now.Add(time.Hour).UnixNano()
			facts.victimKarma = 1
			s.boosts = nil
		} else {
			facts.attackerKarma = 1
			h := guideBlessingEffect()
			h.until = now.Add(h.duration)
			s.applyModifier(now, h)
		}
		attacker.view.Store(source)
		s.actor.view.Store(target)
		if err := s.settlePlayerHit(attacker, s.actor, target.generation, 1, facts); err != nil || s.health != before {
			t.Fatal(reverse, err, s.health)
		}
	}
}
