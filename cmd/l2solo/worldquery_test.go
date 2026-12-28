package main

import (
	"encoding/json"
	"net/http/httptest"
	"strconv"
	"testing"
)

func TestWorldJSONProjection(t *testing.T) {
	c := worldCatalog{rows: map[string][]catalogRow{}}
	err := c.addFile("stats/hennaList.xml", []byte(`{"tag":"list","children":[{"comment":true},{"tag":"symbol","children":[{"tag":"classId","text":"11"},{"tag":"classId","text":"50"}]},{"tag":"class","attrs":{"classId":"3"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	rows := c.rows["other"]
	if len(rows) != 2 || rows[0].Seq != 1 || rows[0].Code != "11" || rows[1].Code != "" {
		t.Fatal(rows)
	}
	var props map[string]string
	if json.Unmarshal(rows[0].Props, &props) != nil || props["classId"] != "50" {
		t.Fatal(props)
	}
}

func TestWorldOffline(t *testing.T) {
	c := worldCatalog{rows: map[string][]catalogRow{}, meta: map[string]int{"skills": 3}}
	err := c.addFile("stats/skills/00000-00099.xml", []byte(`{"tag":"list","children":[{"tag":"skill","attrs":{"id":"392"}},{"tag":"skill","attrs":{"id":"165"}},{"tag":"skill","attrs":{"id":"4217"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	h := siteData(nil, nil, &c)
	for path, status := range map[string]int{"heroes": 503, "meta": 200, "catalog?kind=skills&page=1": 200} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/world/api/"+path, nil))
		if w.Code != status {
			t.Fatal(path, w.Code)
		}
		if path == "heroes" || path == "meta" {
			continue
		}
		var page catalogPage
		if json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Total != 1 || len(page.Items) != 1 || page.Items[0].Role != "npc" || page.Items[0].Name != "Zaken’s Mass Teleport" {
			t.Fatal(w.Body.String())
		}
	}
	if c.page("skills", "", "all", "", 0, nil).Total != 3 {
		t.Fatal("hidden skills lost")
	}
}

func TestWorldPages(t *testing.T) {
	c := worldCatalog{rows: map[string][]catalogRow{}}
	for i := 1; i <= 32; i++ {
		c.rows["items"] = append(c.rows["items"], catalogRow{Code: strconv.Itoa(i), search: "blade 32", category: "weapons", grade: "S"})
	}
	first := c.page("items", "32", "", "", 0, nil)
	last := c.page("items", "32", "", "", 30, nil)
	if first.Total != 32 || len(first.Items) != 30 || first.Items[0].Code != "32" || len(last.Items) != 2 || last.Items[1].Code != "31" {
		t.Fatal("exact ID priority or pagination")
	}
	if c.page("items", "BLADE", "groups", "", 0, map[string]bool{"1": true}).Groups["weapons"]["S"] != 31 {
		t.Fatal("filtered totals")
	}
	if len(c.page("items", "", "", "", 65534*30, nil).Items) != 0 {
		t.Fatal("page overflow")
	}
}
