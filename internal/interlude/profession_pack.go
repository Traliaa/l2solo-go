package interlude

import (
	"fmt"
	"l2solo/internal/gamedata"
	"l2solo/internal/interlude/profession"
	"os"
	"path/filepath"
	"strings"
)

// loadProfessionTrees reads the optional career pack. Never infer a class
// from a filename. The packaged templates use different capitalization and
// two of them are in extra, not data.
func (p *gamePack) loadProfessionTrees(root string) error {
	base := filepath.Join(root, "data/stats/players")
	extra := filepath.Join(root, "extra/stats/players")
	for _, tier := range []struct {
		name  string
		level int32
	}{{"2ndClass", 40}, {"3rdClass", 76}} {
		files := map[string]string{}
		for _, dir := range []string{base, extra} {
			paths, err := filepath.Glob(filepath.Join(dir, "templates", tier.name, "*.xml.json"))
			if err != nil {
				return err
			}
			for _, path := range paths {
				k := strings.ToLower(filepath.Base(path))
				if files[k] != "" {
					return fmt.Errorf("duplicate class template %s", k)
				}
				files[k] = path
			}
		}
		paths, err := filepath.Glob(filepath.Join(extra, "skillTrees", tier.name, "*.xml.json"))
		if err != nil {
			return err
		}
		seen := map[int32]bool{}
		for _, path := range paths {
			var doc struct {
				Trees []struct {
					Class int32 `xml:"classId,attr"`
				} `xml:"skillTree"`
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			if err = gamedata.DecodeDefinition(raw, &doc); err != nil {
				return err
			}
			if len(doc.Trees) != 1 {
				return fmt.Errorf("invalid tree %s", path)
			}
			id := doc.Trees[0].Class
			if !profession.IsAdvanced(int(id)) {
				continue
			}
			name := filepath.Base(path)
			file := files[strings.ToLower(name)]
			if seen[id] || file == "" || (id >= 88) != (tier.level == 76) {
				return fmt.Errorf("invalid profession %d", id)
			}
			seen[id] = true
			if _, ok := p.classes[id]; ok {
				continue
			}
			step := fighterStep{class: id, parent: int32(profession.Parent(int(id))), level: tier.level, tree: filepath.Join(tier.name, strings.TrimSuffix(name, ".json"))}
			if err = p.loadClassTree(base, step, file); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
		if len(seen) != 29 {
			return fmt.Errorf("incomplete %s pack: %d", tier.name, len(seen))
		}
	}
	return nil
}
