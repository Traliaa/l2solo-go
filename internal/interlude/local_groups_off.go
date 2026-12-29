//go:build !localdev || !botworldtest

package interlude

import (
	"context"
	"net"
)

func (*Game) localGroups(net.Addr) (func(context.Context) error, error) { return nil, nil }
