package profession

import (
	"strconv"
	"strings"
)

type duel struct{ owner, pet int }

func (m *machine) call(key string, a []any) any {
	e := m.e
	o := &m.out
	at := func(i int) any {
		if i >= len(a) {
			return m.fail(key)
		}
		return a[i]
	}
	n := func(i int) int { return m.num(at(i)) }
	str := func(i int) string {
		s, ok := at(i).(string)
		if !ok {
			m.fail(key)
		}
		return s
	}
	switch key {
	case "player.getSummon", "attacker.getSummon":
		if e.Summon <= 0 {
			return m.fail(key)
		}
		return e.Summon
	case "ProgressDuelMob":
		return duel{e.Player, n(1)}
	case "_duelsInProgress.put", "_duelsInProgress.containsKey", "_duelsInProgress.remove", "_duelsInProgress.get":
		k := "duel:" + strconv.Itoa(n(0))
		d, found := o.World[k].(duel)
		if found && d.owner != e.Player && e.Kind == "onKill" {
			return false
		}
		switch key {
		case "_duelsInProgress.put":
			// A new challenge replaces this owner's previous duel after a foul.
			o.World[k] = at(1)
		case "_duelsInProgress.containsKey":
			return found
		case "_duelsInProgress.get":
			return d
		default:
			delete(o.World, k)
		}
	case "duel.getPet", "duel.getAttacker":
		d, ok := m.locals["duel"].(duel)
		if !ok {
			return m.fail(key)
		}
		if key == "duel.getPet" {
			return d.pet
		}
		return d.owner
	case "foulPlayer.getQuestState":
		return "quest"
	case "st.addNotifyOfDeath":
		// QuestState ignores the NPC passed by onAttack. Only a player can subscribe.
		return nil
	case "addNotifyQuestOfDeath":
		if at(0) == "player" && at(1) == "quest" && o.Foul == nil {
			o.World["deathListener"] = e.Player
		}
	case "killer.asNpc":
		return e.NPC
	case "killer.asPlayer":
		// The script sets the defeat state before trying to play a sound on
		// an Attackable's null player. Stop there without granting an item.
		if e.Kind != "onDeath" {
			return m.fail(key)
		}
		m.stop = true
		return nil
	case "player.getPlayerClass":
		return e.Class
	case "player.getRace":
		return m.locals["race"]
	case "getId", "ordinal":
		return at(0)
	case "level":
		return 1
	case "player.getLevel":
		return e.Level
	case "player.getObjectId":
		return e.Player
	case "npc.getId":
		return e.NPC
	case "npc.getCurrentHp":
		return e.HP
	case "npc.getMaxHp":
		return e.MaxHP
	case "npc.isScriptValue":
		return e.ScriptValue == n(0)
	case "attacker.getInventory", "player.getVariables", "player.getInventory", "st.getPlayer":
		return "player"
	case "getPaperdollItemId":
		return e.Weapon
	case "getBoolean":
		return o.Diamonds[str(1)]
	case "set":
		o.Diamonds[str(1)] = at(2) == true
	case "getQuestState", "player.getQuestState", "attacker.getQuestState":
		return "quest"
	case "getName":
		return m.q.Script
	case "Quest.getNoQuestMsg", "getNoQuestMsg", "getAlreadyCompletedMsg":
		return ""
	case "st.isStarted":
		return o.Stage > 0
	case "st.getCond":
		return o.Stage
	case "st.isCond":
		return o.Stage == n(0)
	case "st.getState":
		if o.Stage > 0 {
			return 1
		}
		return 0
	case "st.startQuest":
		if o.Stage != 0 {
			return m.fail(key)
		}
		o.Stage = 1
	case "st.setCond":
		if o.Stage < 1 || n(0) < 1 {
			return m.fail(key)
		}
		o.Stage = n(0)
	case "st.exitQuest":
		if o.Stage < 1 {
			return m.fail(key)
		}
		o.Stage = -1
		for _, id := range m.q.RegisterQuestItems {
			delete(o.Bag, id)
		}
	case "st.set":
		v, err := strconv.Atoi(str(1))
		if err != nil {
			return m.fail(key)
		}
		if owner, ok := m.locals["foulPlayer"].(int); ok && owner != e.Player && e.Kind == "onAttack" && v == 5 {
			o.Foul = &DuelFoul{NPC: e.NPC, Owner: owner, Field: str(0)}
		} else {
			o.Vars[str(0)] = v
		}
	case "String.valueOf":
		return strconv.Itoa(n(0))
	case "st.getInt":
		return o.Vars[str(0)]
	case "st.unset":
		delete(o.Vars, str(0))
	case "hasAtLeastOneQuestItem":
		for i := 1; i < len(a); i++ {
			if o.Bag[n(i)] > 0 {
				return true
			}
		}
		return false
	case "event.equals":
		return e.Action == str(0)
	case "hasQuestItems":
		for i := 1; i < len(a); i++ {
			if ids, ok := a[i].([]int); ok {
				for _, id := range ids {
					if o.Bag[id] < 1 {
						return false
					}
				}
				continue
			}
			if o.Bag[n(i)] < 1 {
				return false
			}
		}
		return true
	case "getQuestItemsCount":
		return o.Bag[n(1)]
	case "giveItems", "rewardItems":
		if n(1) <= 0 || n(2) <= 0 {
			return m.fail(key)
		}
		o.Bag[n(1)] += n(2)
	case "giveAdena":
		o.Bag[57] += n(1)
	case "takeItems":
		if n(2) < 0 || n(2) >= o.Bag[n(1)] {
			delete(o.Bag, n(1))
		} else {
			take(o.Bag, n(1), n(2))
		}
	case "addExpAndSp":
		o.XP += n(1)
		o.SP += n(2)
	case "DF_REWARD_35.get", "DF_REWARD_37.get", "DF_REWARD_39.get":
		v, ok := m.q.Rewards[strings.TrimSuffix(key, ".get")][n(0)]
		if !ok {
			return m.fail(key)
		}
		return v
	case "CHANCES.get":
		v, ok := m.q.Chances[n(0)]
		if !ok {
			return m.fail(key)
		}
		return v
	case "getRandom", "getRandomBoolean":
		lo, size := 0, 2
		if len(a) == 1 {
			size = n(0)
		} else if len(a) == 2 {
			lo = n(0)
			size = n(1) - lo + 1
		}
		if size < 1 || e.Roll == nil {
			return m.fail(key)
		}
		x := e.Roll(size)
		if x < 0 || x >= size {
			return m.fail(key)
		}
		if key == "getRandomBoolean" {
			return x == 0
		}
		return lo + x
	case "SocialAction", "Location", "getSkill":
		return Effect{key, a}
	case "SkillData.getInstance":
		return "skills"
	case "addSpawn":
		o.Effects = append(o.Effects, Effect{key, a})
		return n(0)
	case "asAttackable", "_olMahumInspector.asAttackable", "_olMahumInspector.getAI", "_olMahumBetrayer.getAI", "collector.getAI":
		return key
	case "checkSpawn", "_tatoma.deleteMe", "_letoLeader.deleteMe", "addRadar", "removeRadar", "playSound", "player.broadcastPacket", "npc.broadcastSay", "npc.doCast", "npc.abortAttack", "npc.setTarget", "npc.decayMe", "npc.deleteMe", "npc.doDie", "npc.setScriptValue", "addDamageHate", "setIntention", "collector.addDamageHate", "collector.setRunning", "startQuestTimer", "cancelQuestTimer", "_firstOrc.deleteMe", "_strongWoodenChest.deleteMe", "_olMahumInspector.deleteMe", "_olMahumPilgrim.deleteMe", "_olMahumBetrayer.deleteMe", "_olMahumBetrayer.setRunning":
		o.Effects = append(o.Effects, Effect{key, a})
	default:
		return m.fail(key)
	}
	return nil
}
