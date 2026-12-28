//go:build !localdev

package interlude

import "testing"

func TestReleaseNPCSource(t *testing.T) {
	t.Setenv("CT0_LOCAL_NPC_JSON", "must-not-be-opened")
	if read, n, err := localNPCSource(); read != nil || n != 0 || err != nil {
		t.Fatal("release build must keep XML loading")
	}
}
