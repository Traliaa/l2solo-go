package interlude

import (
	"context"
	"encoding/json"
	"sync"

	pr "l2solo/internal/interlude/profession"
	"l2solo/internal/interlude/profession/professiondb"
	"l2solo/internal/storage"
)

type duelRegistration struct {
	owner *participant
	pet   int
}

// Serialize Q230 registry changes with the associated inventory transaction.
// A session never directly mutates another session's quest state.
type duelRegistry struct {
	mu      sync.Mutex
	slots   [6]duelRegistration
	pending map[*participant]map[string]bool
}

func (d *duelRegistry) forget(a *participant) {
	for i, slot := range d.slots {
		if slot.owner == a {
			d.slots[i] = duelRegistration{}
		}
	}
	delete(d.pending, a)
}
func (d *duelRegistry) syncOwner(s *play) {
	if fields := d.pending[s.actor]; len(fields) > 0 {
		for field := range fields {
			s.career.vars[230][field] = 5
		}
		s.career.worlds[230]["deathListener"] = int(s.actor.id)
		delete(d.pending, s.actor)
	}
}

func (d *duelRegistry) bind(e *pr.Request, p pr.Progress) *duelRegistration {
	if e.NPC < 27102 || e.NPC > 27107 || e.Kind != "onAttack" && e.Kind != "onKill" {
		return nil
	}
	i := e.NPC - 27102
	slot := &d.slots[i]
	owner, pet := 0, 0
	if slot.owner != nil {
		owner, pet = int(slot.owner.id), slot.pet
	} else if e.Kind == "onAttack" && e.Pet && e.Summon > 0 && e.HP == e.MaxHP && e.MaxHP > 0 && p.Stage > 0 {
		// Logout discards the live registration, but not the paid challenge.
		// Rebind on the same opening hit required by Java. Never issue another
		// crystal or infer a victory from a kill without that opening hit.
		fields := [...]string{"Almors", "Camoniell", "Belthus", "Basilla", "Celestiel", "Brynthea"}
		if p.Vars[fields[i]] == 3 && p.Bag[3361+5*i] > 0 {
			owner, pet = e.Player, e.Summon
		}
	}
	e.World = pr.WithDuel(e.World, e.NPC, owner, pet)
	return slot
}

func (d *duelRegistry) publish(s *play, slot *duelRegistration, npc int, r pr.Transition) {
	if slot == nil {
		return
	}
	if f := r.Foul; f != nil {
		if d.pending == nil {
			d.pending = make(map[*participant]map[string]bool)
		}
		if d.pending[slot.owner] == nil {
			d.pending[slot.owner] = map[string]bool{}
		}
		d.pending[slot.owner][f.Field] = true
	}
	owner, pet := pr.DuelFor(r.World, npc)
	if owner == 0 {
		*slot = duelRegistration{}
	} else if owner == int(s.actor.id) {
		*slot = duelRegistration{s.actor, pet}
	}
}

// The owner and attacker's rows are updated in the same transaction. The
// register is locked until commit. Never infer the owner from a client ID.
func (d *duelRegistry) saveFoul(ctx context.Context, q *storage.Queries, vq *professiondb.Queries, f *pr.DuelFoul) error {
	if f.NPC < 27102 || f.NPC > 27107 {
		return errRefused
	}
	actor := d.slots[f.NPC-27102].owner
	if actor == nil || int(actor.id) != f.Owner {
		return errRefused
	}
	if _, err := q.LockQuestActor(ctx, storage.LockQuestActorParams{ObjectID: actor.id, OwnerName: actor.owner}); err != nil {
		return err
	}
	rows, err := vq.ReadVars(ctx, actor.id)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.QuestID != 230 {
			continue
		}
		var values map[string]int
		if err = json.Unmarshal(row.Data, &values); err != nil {
			return err
		}
		if values[f.Field] != 3 {
			return errRefused
		}
		values[f.Field] = 5
		data, err := json.Marshal(values)
		if err != nil {
			return err
		}
		return vq.WriteVars(ctx, professiondb.WriteVarsParams{CharacterID: actor.id, QuestID: 230, Data: data})
	}
	return errRefused
}
