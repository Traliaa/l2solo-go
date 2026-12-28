package interlude

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"l2solo/internal/storage"
)

func TestLevian(t *testing.T) {
	root := t.TempDir()
	write := func(path, html string) {
		t.Helper()
		f := filepath.Join(root, "data", path)
		if err := os.MkdirAll(filepath.Dir(f), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(f, []byte(html), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("html/villagemaster/30037.htm", `<a action="bypass Script ElfHumanWizardChange1">start</a>`)
	dir := "scripts/village_master/ElfHumanWizardChange1/"
	for _, i := range []int{1, 2, 3, 4, 15, 18, 19, 20, 21} {
		body := fmt.Sprintf("page %d", i)
		if i == 1 {
			body += `<a action="bypass Script ElfHumanWizardChange1 30037-02.htm">next</a>`
		}
		if i == 2 {
			body += `<a action="bypass -h Script ElfHumanWizardChange1 11">choose</a>`
		}
		write(fmt.Sprintf("%s30037-%02d.htm", dir, i), body)
	}
	n := &npc{id: 71, data: &npcData{ID: 30037, Type: "VillageMasterPriest"}}
	sink := &packetSink{}
	g := &Game{}
	s := &play{game: g, stream: &stream{Conn: sink}, inside: true, visible: map[int32]*npc{71: n}, selected: &storage.InterludeCharacter{ClassID: 10}, target: 71}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	s.actor = &participant{}
	s.health = 100
	click := func(suffix string) { t.Helper(); must(s.process(t.Context(), packet{0x21}.text(levianScript+suffix))) }
	reject := func(suffix string) {
		t.Helper()
		old := s.page
		sink.buf.Reset()
		click(suffix)
		if !bytes.Equal(sink.buf.Bytes(), []byte{3, 0, 37}) || s.page != old {
			t.Fatal("unexpected action", suffix)
		}
	}
	must(s.talk(n, 0))
	if s.page != "" {
		t.Fatal("preview exposed by default")
	}
	reject("")
	must(g.loadLevian(root))
	must(s.talk(n, 0))
	reject(" 11")
	s.selected.PosX = 251
	reject("")
	s.selected.PosX = 250
	s.selected.ClassID = 0
	click("")
	if s.page != "page 15" || s.selected.ClassID != 0 {
		t.Fatal("wrong class")
	}
	reject(" 30037-02.htm")
	s.selected.ClassID = 10
	must(s.talk(n, 0))
	click("")
	click(" 30037-02.htm")
	s.selected.PosX = 251
	reject(" 11")
	s.selected.PosX = 0
	click(" 11")
	if s.page != "page 19" || s.selected.ClassID != 10 {
		t.Fatal("low level without proof")
	}
	s.bags = map[int32]bag{0: {{InterludeItem: storage.InterludeItem{ItemID: 1292, Quantity: 1, EquippedSlot: -1}}}}
	must(s.talk(n, 0))
	click("")
	click(" 30037-02.htm")
	click(" 11")
	if s.page != "page 18" || s.selected.ClassID != 10 || s.count(1292) != 1 {
		t.Fatal("low level with proof")
	}
	write(dir+"30037-21.htm", "")
	var incomplete gamePack
	if incomplete.loadLevian(root) == nil || incomplete.levian != nil {
		t.Fatal("partial menu")
	}
}
