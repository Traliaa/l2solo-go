package interlude

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"encoding/xml"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"l2solo/internal/gamedata"
)

// Preview only. CT0 NpcData.java keeps positive speeds as doubles and
// substitutes 0.1 for nonpositive ground attributes. AbstractNpcInfo.java
// rounds the effective speed divided by the movement multiplier on the wire.
// See NOTICE. Do not feed this integer back into movement calculations.
func previewGroundSpeed(raw, multiplier float64) (float64, int32, bool) {
	if math.IsNaN(raw) || math.IsInf(raw, 0) || !(multiplier > 0) || math.IsInf(multiplier, 0) {
		return 0, 0, false
	}
	base := raw
	if base <= 0 {
		base = 0.1
	}
	// Only the unmodified ground case, with a common multiplier.
	effective := base * multiplier
	wire := math.Round(effective / multiplier)
	if wire > math.MaxInt32 || math.IsNaN(wire) {
		return 0, 0, false
	}
	return base, int32(wire), true
}

func TestNPCGroundSpeedProjection(t *testing.T) {
	for _, tc := range []struct {
		raw, base float64
		wire      int32
	}{
		{36.48, 36.48, 36}, {36.5, 36.5, 37}, {36.99, 36.99, 37}, {195, 195, 195}, {0, 0.1, 0}, {-1, 0.1, 0},
	} {
		for _, mult := range []float64{1, 1.25} {
			base, wire, ok := previewGroundSpeed(tc.raw, mult)
			if !ok || base != tc.base || wire != tc.wire {
				t.Fatal(tc, mult, base, wire)
			}
		}
	}
	for _, pair := range [][2]float64{{1, 0}, {1, -1}, {1, math.NaN()}, {math.Inf(1), 1}, {math.NaN(), 1}, {math.MaxInt32 + 1, 1}} {
		if _, _, ok := previewGroundSpeed(pair[0], pair[1]); ok {
			t.Fatal(pair)
		}
	}
}

// Use the wire projection solely in a disposable copy for the integer-only
// legacy packet builder. The old loader's rejection remains tested separately.
func TestNPCGroundPacketParity(t *testing.T) {
	root := os.Getenv("TEST_CT0_0127")
	if root == "" {
		t.Skip("requires private CT0 pack")
	}
	raw, err := gamedata.ConvertNPCs(root)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		NPCs []gamedata.NPC `json:"npcs"`
	}
	if err = json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	index := map[int32]gamedata.NPC{}
	for _, v := range doc.NPCs {
		index[v.ID] = v
	}
	files, err := filepath.Glob(filepath.Join(root, "data", "stats", "npcs", "*.xml"))
	if err != nil {
		t.Fatal(err)
	}
	checked, zero, fraction := 0, 0, 0
	for _, path := range files {
		var refs struct {
			Rows []struct {
				ID int32 `xml:"id,attr"`
			} `xml:"npc"`
		}
		if err = readDataXML(path, &refs); err != nil {
			t.Fatal(err)
		}
		projected := make([]gamedata.NPC, len(refs.Rows))
		for j, r := range refs.Rows {
			v, ok := index[r.ID]
			if !ok {
				t.Fatal(r.ID)
			}
			walk, w, ok := previewGroundSpeed(v.Stats.Walk.Speed, 1)
			run, s, valid := previewGroundSpeed(v.Stats.Run.Speed, 1)
			if !ok || !valid {
				t.Fatal(v.ID)
			}
			if v.Stats.Walk.Speed == 0 {
				if walk != 0.1 || run != 0.1 || w != 0 || s != 0 {
					t.Fatal(v.ID)
				}
				zero++
			}
			if v.ID == 35060 {
				if walk != 36.48 || run != 195 || w != 36 || s != 195 {
					t.Fatal(v.ID)
				}
				fraction++
			}
			v.Stats.Walk.Speed, v.Stats.Run.Speed = float64(w), float64(s)
			projected[j] = v
		}
		got, err := decodeCoreBatch(t, projected)
		if err != nil || len(got) != len(projected) {
			t.Fatal(path, err)
		}
		old := legacyNPCPackets(t, path)
		for j := range got {
			d := &got[j]
			packet := (&npc{data: d}).info(nil)
			if len(packet) < 49 || packet[0] != 0x16 || d.ID != projected[j].ID {
				t.Fatal(path, j)
			}
			// Opcode followed by ten int32 fields through attack speed.
			run := binary.LittleEndian.Uint32(packet[41:45])
			walk := binary.LittleEndian.Uint32(packet[45:49])
			if float64(run) != projected[j].Stats.Run.Speed || float64(walk) != projected[j].Stats.Walk.Speed {
				t.Fatal(d.ID, run, walk)
			}
			if d.ID != 35060 {
				if !bytes.Equal(packet, old[d.ID]) {
					t.Fatalf("packet changed for %d", d.ID)
				}
				checked++
			}
			delete(index, d.ID)
		}
	}
	if len(files) != 82 || len(index) != 0 || fraction != 1 || zero != 4 || checked != gamedata.NPCCount-1 {
		t.Fatal(len(files), len(index), fraction, zero, checked)
	}
	t.Logf("%d packets across %d batches, %d byte-identical to individually decoded legacy records", len(doc.NPCs), len(files), checked)
}

// Decode one template at a time so that ID 35060 cannot mask regressions
// in the rest of the batch. The original batch failure has its own test.
func legacyNPCPackets(t *testing.T, path string) map[int32]packet {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[int32]packet{}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		start, ok := tok.(xml.StartElement)
		if !ok || start.Name.Local != "npc" {
			continue
		}
		skip := false
		for _, attr := range start.Attr {
			if attr.Name.Local == "id" && attr.Value == "35060" {
				skip = true
				break
			}
		}
		if skip {
			if err = dec.Skip(); err != nil {
				t.Fatal(err)
			}
			continue
		}
		var d npcData
		if err = dec.DecodeElement(&d, &start); err != nil {
			t.Fatal(err)
		}
		out[d.ID] = (&npc{data: &d}).info(nil)
	}
}
