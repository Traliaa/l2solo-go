package interlude

import (
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
)

func TestQuest404Items(t *testing.T) {
	const row = `<item id="%d" type="EtcItem"><set name="is_stackable" val="true"/><set name="is_questitem" val="true"/><set name="is_sellable" val="false"/></item>`
	var rows string
	for id := 1280; id <= 1292; id++ {
		rows += fmt.Sprintf(row, id)
	}
	for name, body := range map[string]string{
		"valid":         rows + fmt.Sprintf(row, 1293),
		"missing proof": strings.TrimSuffix(rows, fmt.Sprintf(row, 1292)),
		"duplicate":     rows + fmt.Sprintf(row, 1287),
		"ordinary":      strings.Replace(rows, "is_questitem", "other", 1),
		"sellable":      strings.Replace(rows, "false", "true", 1),
		"unstackable":   strings.Replace(rows, "true", "false", 1),
		"weapon":        strings.Replace(rows, "EtcItem", "Weapon", 1),
	} {
		t.Run(name, func(t *testing.T) {
			var batch itemBatch
			if err := xml.Unmarshal([]byte("<list>"+body+"</list>"), &batch); err != nil {
				t.Fatal(err)
			}
			defs := itemDefs{57: {price: 1}}
			err := defs.addQuest404Items("", batch)
			if defs[57].price != 1 {
				t.Fatal("existing definition changed")
			}
			if name != "valid" {
				if err == nil || len(defs) != 1 {
					t.Fatal("invalid batch or partial import", err)
				}
				return
			}
			if err != nil || len(defs) != 14 || defs[1292].category != 3 {
				t.Fatal("quest items", err)
			}
			if _, ok := defs[1293]; ok {
				t.Fatal("unrelated item imported")
			}
		})
	}
}
