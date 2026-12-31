package interlude

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"l2solo/internal/gamedata"
)

// Select one representation per pack. Never fall back to XML for a
// missing JSON definition in a converted pack.
func definitionSuffix(path string) string {
	for dir := filepath.Clean(path); ; dir = filepath.Dir(dir) {
		if filepath.Base(dir) == "data" {
			if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "definitions.json")); err == nil {
				return ".json"
			}
			return ""
		}
		if dir == filepath.Dir(dir) {
			return ""
		}
	}
}
func definitionPath(file string) string { return file + definitionSuffix(file) }
func definitionGlob(pattern string) ([]string, error) {
	suffix := definitionSuffix(pattern)
	files, err := filepath.Glob(pattern + suffix)
	for i, f := range files {
		files[i] = strings.TrimSuffix(f, suffix)
	}
	return files, err
}

func readDataXML(file string, out any) error {
	path := definitionPath(file)
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if path != file {
		err = gamedata.DecodeDefinition(raw, out)
	} else {
		err = xml.Unmarshal(raw, out)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// These definitions predate their use by the game. The verified v1 JSON
// manifest keeps them under extra, while legacy XML packs use data.
func readExtraDefinition(root, name string, out any) error {
	path := filepath.Join(root, "data", name)
	if definitionSuffix(path) == "" {
		return readDataXML(path, out)
	}
	raw, err := os.ReadFile(filepath.Join(root, "extra", name+".json"))
	if err != nil {
		return err
	}
	return gamedata.DecodeDefinition(raw, out)
}
