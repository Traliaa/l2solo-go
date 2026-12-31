package bootstrap

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// The Windows distribution also ships a different executable. Only the
// language resources are shared with the CrossOver installation.
var textFiles = []string{
	"system/itemname-e.dat", "system/skillname-e.dat", "system/questname-e.dat",
	"system/LargeFont-r.gly", "system/SmallFont-r.gly", "system/largefont-e.gly",
	"system/smallfont-e.gly", "system/TTFontInfo.ini",
	"systextures/L2Font-e.utx", "systextures/L2Font-r.utx",
}

func (p *Plan) ApplyTexts() (string, error) {
	if p.spec.Edition != "Interlude" {
		return "", errors.New("ожидался Interlude")
	}
	local := *p
	local.changes = nil
	local.spec.Files = make(map[string]string)
	for _, name := range textFiles {
		sum, ok := p.spec.Files[name]
		if !ok {
			return "", errors.New("неполный набор текстов и шрифтов: " + name)
		}
		local.spec.Files[name] = sum
	}
	if err := local.inspect(); err != nil || local.Count() == 0 {
		return "", err
	}
	lock := filepath.Join(p.root, ".l2solo-update")
	if err := os.Mkdir(lock, 0700); err != nil {
		return "", err
	}
	defer os.RemoveAll(lock)
	path := filepath.Join(lock, "update.zip")
	if err := downloadLimited(p.client, p.url, path, p.spec.Archive, 512<<20); err != nil {
		return "", err
	}
	// Verify the complete signed archive, extracting only selected changes.
	full := *p
	full.changes = local.changes
	if err := full.stage(path, lock); err != nil {
		return "", err
	}
	old := slices.Clone(local.changes)
	if err := local.inspect(); err != nil {
		return "", err
	}
	if !slices.Equal(old, local.changes) {
		return "", errors.New("состав файлов изменился")
	}
	return local.commit(lock, os.Rename)
}
