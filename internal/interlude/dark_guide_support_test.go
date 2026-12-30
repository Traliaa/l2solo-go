package interlude

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDarkVillageNumberedChat(t *testing.T) {
	for _, tc := range []struct {
		id        int32
		kind, dir string
		page      int
	}{
		{30224, "Guard", "guard", 1}, {30355, "Guard", "guard", 1}, {30600, "Folk", "default", 14},
	} {
		t.Run(fmt.Sprint(tc.id), func(t *testing.T) {
			root := t.TempDir()
			dir := filepath.Join(root, "html", tc.dir)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			write := func(name, page string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, name), []byte(page), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(fmt.Sprintf("%d.htm", tc.id), fmt.Sprintf(`<a action="bypass npc_%%objectId%%_Chat %d">`, tc.page))
			detail := `<html><body>detail</body></html>`
			if tc.id == 30600 {
				detail = `<a action="bypass npc_%objectId%_Link default/SupportMagic.htm">`
			}
			write(fmt.Sprintf("%d-%d.htm", tc.id, tc.page), detail)
			d := &npcData{ID: tc.id, Type: tc.kind}
			if err := d.loadPages(root); err != nil {
				t.Fatal(err)
			}
			g := &Game{}
			g.classes = roster{0: {level: 1, hp: 100, mods: &statMods{}}}
			s := &play{ctx: t.Context(), game: g, stream: &stream{Conn: &packetSink{}}, user: "visitor", inside: true, selected: &character{ObjectID: 1, OwnerName: "visitor"}}
			s.enter()
			t.Cleanup(s.leave)
			n := &npc{id: 810021, data: d, point: position(s.selected)}
			s.visible = map[int32]*npc{n.id: n}
			s.target = n.id
			if err := s.talk(n, 0); err != nil {
				t.Fatal(err)
			}
			send := func(cmd string) {
				t.Helper()
				if err := s.process(s.ctx, packet{0x21}.text(cmd)); err != nil {
					t.Fatal(err)
				}
			}
			cmd := fmt.Sprintf("npc_810021_Chat %d", tc.page)
			rootPage := s.page
			if s.pageSource != n || !hasBypass(rootPage, cmd) {
				t.Fatal("object ID not expanded")
			}
			const link = "npc_810021_Link default/SupportMagic.htm"
			send(link)
			send(fmt.Sprintf("npc_%d_Chat %d", tc.id, tc.page))
			if s.page != rootPage {
				t.Fatal("unadvertised command accepted")
			}
			send(cmd)
			if s.pageSource != n || s.page != strings.ReplaceAll(detail, "%objectId%", "810021") {
				t.Fatal("numbered page", s.page)
			}
			if tc.id != 30600 {
				return
			}
			previous := s.page
			s.pageSource = &npc{id: n.id, data: d}
			send(link)
			s.pageSource = n
			n.point.x += 251
			send(link)
			n.point.x -= 251
			send("npc_810021_Link default/../default/SupportMagic.htm")
			if s.page != previous {
				t.Fatal("invalid source, range or path accepted")
			}
			send(link)
			if s.page != darkGuideSupportList || s.pageSource != n || strings.Contains(s.page, "bypass") || !strings.Contains(s.page, "8–24 Wind Walk") || !strings.Contains(s.page, "16–19 Life Cubic") {
				t.Fatal("support list", s.page)
			}
		})
	}
}
