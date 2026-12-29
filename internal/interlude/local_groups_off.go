//go:build !localdev || !botworldtest

package interlude

import (
	"context"
	"net"
)

func (*Game) localGroups(net.Addr) (func(context.Context) error, error) { return nil, nil }

type localSocial struct{}

func (*localSocial) rememberParty(*participant, string) {}
func sharedHunt(*npc, []share) func()                   { return nil }

// Recipient snapshots only exist in the isolated bot build.
type pendingPickup struct {
	s    *play
	drop *pile
}

func (*Game) prepareLocalLoot(context.Context) error { return nil }
