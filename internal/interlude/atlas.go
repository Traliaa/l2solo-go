package interlude

import "time"

// MapActor contains public in-world identity only. Never serialize a participant or its owner.
type MapActor struct {
	ID       int32  `json:"id"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
	Role     string `json:"role,omitempty"`
	Template int32  `json:"template,omitempty"`
	Level    int32  `json:"level"`
	X        int32  `json:"x"`
	Y        int32  `json:"y"`
	Z        int32  `json:"z"`
	HP       int32  `json:"hp,omitempty"`
	MaxHP    int32  `json:"maxHP,omitempty"`
	Revive   int64  `json:"revive,omitempty"`
}
type Atlas struct {
	Server int32      `json:"server"`
	At     time.Time  `json:"at"`
	Actors []MapActor `json:"actors"`
}

func (g *Game) Atlas() Atlas {
	out := Atlas{Server: g.server.ID, At: time.Now().UTC(), Actors: make([]MapActor, 0, g.report.NPCs)}
	g.mu.Lock()
	for a := range g.chat {
		if pos := a.here.Load(); pos != nil {
			kind := "player"
			if a.mapBot {
				kind = "bot"
			}
			out.Actors = append(out.Actors, MapActor{ID: a.id, Kind: kind, Name: a.name, Template: a.profession, Level: pos.level, X: pos.x, Y: pos.y, Z: pos.z})
		}
	}
	g.mu.Unlock()
	for _, group := range g.npcs {
		for _, n := range group {
			d := n.data
			v := MapActor{ID: n.id, Kind: "npc", Name: d.Name, Role: d.Type, Template: d.ID, Level: d.Level}
			n.mu.Lock()
			p := n.location()
			if n.monster() {
				v.Kind = "mob"
				v.HP, v.MaxHP = n.hp, n.maxHP
				if v.HP <= 0 {
					v.Kind = "dead"
					if !n.revive.IsZero() {
						v.Revive = n.revive.UnixMilli()
					}
				}
			}
			n.mu.Unlock()
			v.X, v.Y, v.Z = p.x, p.y, p.z
			out.Actors = append(out.Actors, v)
		}
	}
	return out
}
