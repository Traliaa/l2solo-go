//go:build !localdev

package interlude

func localNPCSource() (npcBatchReader, int, error) { return nil, 0, nil }

func (*gamePack) loadLocalRaid(string, npcBatchReader) error { return nil }
