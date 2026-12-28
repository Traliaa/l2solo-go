//go:build !localdev || !botworldtest

package interlude

import (
	"context"
	"net"
)

func (*Game) localGroups(net.Listener) (func(context.Context) error, error) { return nil, nil }
