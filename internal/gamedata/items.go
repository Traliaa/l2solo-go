// Package gamedata defines the shared Interlude item snapshot.
package gamedata

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

const Count = 9208
const Version = "ct0-0.1.27/items-v1"

type Set struct {
	Key   string `xml:"name,attr" json:"key"`
	Value string `xml:"val,attr" json:"value"`
}
type Stat struct {
	Key   string `xml:"type,attr" json:"key"`
	Value string `xml:",chardata" json:"value"`
}
type Skill struct {
	ID     int32  `xml:"id,attr" json:"id"`
	Level  int32  `xml:"level,attr" json:"level"`
	Type   string `xml:"type,attr" json:"type,omitempty"`
	Chance string `xml:"type_chance,attr" json:"chance,omitempty"`
}
type Condition struct {
	XMLName  xml.Name    `json:"tag"`
	Attrs    []xml.Attr  `xml:",any,attr" json:"attrs,omitempty"`
	Children []Condition `xml:",any" json:"children,omitempty"`
}
type Item struct {
	ID         int32       `xml:"id,attr" json:"id"`
	Name       string      `xml:"name,attr" json:"name"`
	Type       string      `xml:"type,attr" json:"type"`
	Sets       []Set       `xml:"set" json:"sets,omitempty"`
	Stats      []Stat      `xml:"stats>stat" json:"stats,omitempty"`
	Skills     []Skill     `xml:"skills>skill" json:"skills,omitempty"`
	Conditions []Condition `xml:"conditions" json:"conditions,omitempty"`
}
type Batch struct {
	Items []Item `xml:"item" json:"items"`
}
type snapshot struct {
	Version string `json:"version"`
	Items   []Item `json:"items"`
}

// Catalog is read-only after construction. Callers must not mutate returned slices.
type Catalog struct{ items []Item }

func (c *Catalog) Lookup(id int32) (Item, bool) {
	if c == nil || id < 1 || int(id) > len(c.items) {
		return Item{}, false
	}
	return c.items[id-1], true
}
func (c *Catalog) Batch(id int32) Batch {
	if _, ok := c.Lookup(id); !ok {
		return Batch{}
	}
	lo := int(id/100) * 100
	return Batch{Items: c.items[max(0, lo-1):min(lo+99, len(c.items))]}
}
func (i Item) Props() map[string]any {
	m := map[string]any{"id": strconv.Itoa(int(i.ID)), "name": i.Name, "type": i.Type}
	for _, a := range i.Sets {
		m[a.Key] = a.Value
	}
	if len(i.Conditions) > 0 {
		var rows []map[string]string
		for _, cond := range i.Conditions {
			row := map[string]string{}
			for _, a := range cond.Attrs {
				row[a.Name.Local] = a.Value
			}
			rows = append(rows, row)
		}
		m["conditions"] = rows
	}
	return m
}
func (i Item) StatsMap() map[string]string {
	m := map[string]string{}
	for _, a := range i.Stats {
		m[a.Key] = a.Value
	}
	return m
}

// Convert reads only the standard numbered batches. Custom overrides are a
// separate layer and may reuse an ID from the standard catalog.
func Convert(root string) ([]byte, error) {
	doc := snapshot{Version: Version, Items: make([]Item, Count)}
	for lo := 0; lo <= Count; lo += 100 {
		path := filepath.Join(root, "data", "stats", "items", fmt.Sprintf("%05d-%05d.xml", lo, lo+99))
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var batch Batch
		if err = xml.Unmarshal(b, &batch); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		for _, i := range batch.Items {
			if i.ID <= 0 || i.ID > Count || int(i.ID)/100 != lo/100 || doc.Items[i.ID-1].ID != 0 {
				return nil, fmt.Errorf("misplaced or duplicate item %d", i.ID)
			}
			doc.Items[i.ID-1] = i
		}
	}
	for k, i := range doc.Items {
		if int(i.ID) != k+1 || i.Name == "" || (i.Type != "Weapon" && i.Type != "Armor" && i.Type != "EtcItem") {
			return nil, fmt.Errorf("missing or invalid item %d", k+1)
		}
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != Digest {
		return nil, errors.New("source differs from the verified Interlude item release")
	}
	return raw, nil
}

// Both services require the same verified release, including all item fields.
const Digest = "3bcb013f43e787bc3da437a037031e5493f5adea111e116f00c1e5550280a2b2"

func Load(path string) (*Catalog, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(raw)) != Digest {
		return nil, errors.New("invalid Interlude item snapshot checksum")
	}
	var doc snapshot
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	if doc.Version != Version || len(doc.Items) != Count {
		return nil, errors.New("unsupported item snapshot")
	}
	return &Catalog{items: doc.Items}, nil
}

func Optional(defaultPath string) (*Catalog, error) {
	path := os.Getenv("CT0_ITEMS_JSON")
	if path != "" {
		return Load(path)
	}
	// A strict shared pack must not pick up a host-specific item snapshot.
	if os.Getenv("CT0_REQUIRE_JSON") != "" {
		return nil, nil
	}
	c, err := Load(defaultPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return c, err
}
