//go:build localdev

package gamedata

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// LocalNPCs loads only the reviewed, deterministic 0.1.27 core snapshot.
// An explicit but missing or modified file must not silently select XML.
func LocalNPCs() (map[int32]NPC, error) {
	path := os.Getenv("CT0_LOCAL_NPC_JSON")
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != "05f7982ac0a10bc80dbba48751922ee3bc0e7e33b242494a3ecb480ad28199e4" {
		return nil, errors.New("invalid NPC core snapshot checksum")
	}
	var doc struct {
		NPCs []NPC `json:"npcs"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	index := make(map[int32]NPC, len(doc.NPCs))
	for _, n := range doc.NPCs {
		index[n.ID] = n
	}
	if len(index) != NPCCount {
		return nil, errors.New("incomplete NPC core snapshot")
	}
	return index, nil
}
