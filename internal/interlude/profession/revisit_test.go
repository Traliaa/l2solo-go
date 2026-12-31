package profession

import "testing"

func TestSecondMasterRevisit(t *testing.T) {
	for _, tc := range []struct {
		master, class int
		script, page  string
	}{
		{30109, 5, "ElfHumanFighterChange2", "30109-09.htm"},
		{30187, 20, "ElfHumanFighterChange2", "30109-23.htm"},
		{30195, 33, "DarkElfChange2", "30474-54.html"},
		{30513, 46, "OrcChange2", "30513-02.htm"},
	} {
		if got := RevisitPage(tc.master, tc.class, tc.script, ""); got != tc.page {
			t.Errorf("class %d: got %q, want %q", tc.class, got, tc.page)
		}
		for _, action := range []string{"0", "5", "20", "46"} {
			if RevisitPage(tc.master, tc.class, tc.script, action) != "" {
				t.Errorf("class %d accepted repeat transfer %s", tc.class, action)
			}
		}
	}
	if RevisitPage(30109, 20, "ElfHumanFighterChange2", "30109-24.htm") != "30109-24.htm" ||
		RevisitPage(30109, 19, "ElfHumanFighterChange2", "") != "" ||
		RevisitPage(30109, 33, "DarkElfChange2", "") != "" ||
		RevisitPage(30195, 33, "OrcChange2", "") != "" {
		t.Fatal("invalid revisit navigation, parent class, master or script")
	}
}
