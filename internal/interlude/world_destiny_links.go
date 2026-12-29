package interlude

import "strings"

// Resolve intermediate HTML pages only within the selected script.
// Every edge is validated again against the actual dialogue.
func destinyLinks(html, cmd string, pages map[string]string) []string {
	end := strings.LastIndexByte(cmd, ' ')
	if end < 0 {
		return nil
	}
	prefix := cmd[:end+1]
	type node struct {
		html string
		path []string
	}
	queue := []node{{html, nil}}
	seen := map[string]bool{}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if hasBypass(cur.html, cmd) {
			return cur.path
		}
		for _, part := range strings.Split(cur.html, prefix)[1:] {
			page, _, ok := strings.Cut(part, "\"")
			if !ok || seen[page] || pages[page] == "" || !strings.HasSuffix(page, ".htm") || !hasBypass(cur.html, prefix+page) {
				continue
			}
			seen[page] = true
			path := append([]string{}, cur.path...)
			queue = append(queue, node{pages[page], append(path, prefix+page)})
		}
	}
	return nil
}
