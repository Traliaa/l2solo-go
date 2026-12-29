//go:build localdev

package interlude

import (
	"fmt"
	"math"

	"l2solo/internal/gamedata"
)

func localNPCSource() (npcBatchReader, int, error) {
	index, err := gamedata.LocalNPCs()
	if err != nil || index == nil {
		return nil, 0, err
	}
	return func(path string) ([]*npcData, error) {
		// XML still supplies acquisition and loot. Shadow the legacy integer
		// speed parser so a fractional walk value cannot reject the whole batch.
		var batch struct {
			Rows []struct {
				npcData
				Ignored struct{} `xml:"stats"`
			} `xml:"npc"`
		}
		if err := readDataXML(path, &batch); err != nil {
			return nil, err
		}
		rows := make([]*npcData, len(batch.Rows))
		for j := range batch.Rows {
			d := &batch.Rows[j].npcData
			n, ok := index[d.ID]
			if !ok {
				return nil, fmt.Errorf("NPC %d absent from JSON", d.ID)
			}
			d.Name, d.Title, d.Type, d.Display, d.Level = n.Name, n.Title, n.Type, n.Display, n.Level
			d.Race = n.Race
			d.AI.Aggressive = n.AI.Aggressive
			d.AI.AggroRange = n.AI.AggroRange
			d.Radius.Value, d.Height.Value = n.Radius.Value, n.Height.Value
			a, b := &d.Stats, n.Stats
			a.Int, a.Wit, a.HP.MP, a.HP.MPRegen, a.Attack.Magic = b.Int, b.Wit, b.HP.MP, b.HP.MPRegen, b.Attack.Magic
			a.Str, a.Dex, a.Con, a.Men = b.Str, b.Dex, b.Con, b.Men
			a.HP.Value, a.HP.Regen = b.HP.Value, b.HP.Regen
			a.Attack.Speed, a.Attack.Power, a.Attack.Spread = b.Attack.Speed, b.Attack.Power, b.Attack.Spread
			a.Attack.Critical, a.Attack.Hit, a.Attack.Reach = b.Attack.Critical, b.Attack.Hit, b.Attack.Reach
			a.Defence.Physical, a.Defence.Magic = b.Defence.Physical, b.Defence.Magic
			// The existing game uses Run.Speed for movement. Every run speed
			// in the pinned snapshot is integral. Walk.Speed is packet-only.
			if b.Run.Speed != math.Trunc(b.Run.Speed) {
				return nil, fmt.Errorf("fractional run speed for NPC %d", d.ID)
			}
			a.Run.Speed = int32(b.Run.Speed)
			if b.Walk.Speed != math.Trunc(b.Walk.Speed) {
				d.fractionalWalk = b.Walk.Speed
			} else {
				a.Walk.Speed = int32(b.Walk.Speed)
			}
			rows[j] = d
		}
		return rows, nil
	}, len(index), nil
}
