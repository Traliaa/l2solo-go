package interlude

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Offline only. CT0 SkillTreeData follows parentClassId before applying child
// ranks. Keep the starter roster and the set of executable ranks unchanged.
func (p *gamePack) previewHumanWizard(root string) (*template, error) {
	dir := filepath.Join(root, "data", "stats", "players")
	var doc struct {
		XMLName xml.Name `xml:"list"`
		Trees   []struct {
			Type   string       `xml:"type,attr"`
			Class  int32        `xml:"classId,attr"`
			Parent int32        `xml:"parentClassId,attr"`
			Skills []skillLearn `xml:"skill"`
		} `xml:"skillTree"`
	}
	err := readDataXML(filepath.Join(dir, "skillTrees", "1stClass", "HumanWizard.xml"), &doc)
	// Older imports contain only starting trees.
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if len(doc.Trees) != 1 {
		return nil, errors.New("expected one skill tree")
	}
	tree := doc.Trees[0]
	if tree.Type != "classSkillTree" || tree.Class != 11 || tree.Parent != 10 || len(tree.Skills) == 0 {
		return nil, errors.New("expected class 11 with parent 10")
	}
	parent, ok := p.classes[tree.Parent]
	if !ok || parent.class != 10 || len(parent.skills) == 0 || len(parent.training) == 0 {
		return nil, errors.New("missing Human Mystic skills")
	}
	// A child override requires its own implementation. Never silently substitute
	// a parent definition when the data requests a different one.
	ranks := map[[2]int32]bool{}
	for _, d := range parent.skills {
		ranks[[2]int32{d.ID, d.DisplayLevel}] = true
	}
	for _, u := range parent.unlocks {
		ranks[[2]int32{u.skill.ID, u.skill.DisplayLevel}] = true
	}
	for _, v := range parent.training {
		key := [2]int32{v.ID, v.Level}
		if ranks[key] {
			return nil, fmt.Errorf("duplicate inherited skill %d rank %d", v.ID, v.Level)
		}
		ranks[key] = true
	}
	for _, v := range tree.Skills {
		key := [2]int32{v.ID, v.Level}
		if v.ID <= 0 || v.Level <= 0 || ranks[key] {
			return nil, fmt.Errorf("invalid or conflicting skill %d rank %d", v.ID, v.Level)
		}
		ranks[key] = true
	}
	var data templateXML
	if err := readDataXML(filepath.Join(dir, "templates", "1stClass", "HumanWizard.xml"), &data); err != nil {
		return nil, err
	}
	if data.Class == nil || *data.Class != tree.Class {
		return nil, errors.New("wrong Wizard template class")
	}
	if p.experience == nil || p.experience.Max <= 20 || p.mods == nil {
		return nil, errors.New("missing progression or stat bonuses for Wizard")
	}
	w, err := data.build(template{class: tree.Class, race: parent.race}, p.experience.Max)
	if err != nil {
		return nil, err
	}
	for level := 1; level < p.experience.Max; level++ {
		g, ok := w.gains[level]
		if !ok || g.HP <= 0 || g.MP <= 0 {
			return nil, fmt.Errorf("missing Wizard gains at level %d", level)
		}
	}
	if err := w.applyStatMods(p.mods); err != nil {
		return nil, err
	}
	w.points = nil
	w.curve = p.experience
	// Resolved definitions are immutable. Copy the lists and book requirements.
	w.skills = slices.Clone(parent.skills)
	w.unlocks = slices.Clone(parent.unlocks)
	w.training = slices.Clone(parent.training)
	for i := range w.training {
		w.training[i].Books = slices.Clone(parent.training[i].Books)
	}
	return &w, nil
}

// loadWizardPack is the isolated reader for schema 016. ListenGame continues
// to use loadGamePack. Loading existing Wizards alone does not enable Levian.
func loadWizardPack(root, dir string) (gamePack, error) {
	p, err := loadGamePack(root, dir)
	if err != nil {
		return gamePack{}, err
	}
	w, err := p.previewHumanWizard(root)
	if err != nil {
		return gamePack{}, err
	}
	if w == nil || p.defs == nil || p.kits == nil {
		return gamePack{}, errors.New("missing Wizard template or inventory")
	}
	coupon, err := p.readItem(root, 8869)
	if err != nil {
		return gamePack{}, err
	}
	if coupon.kind != 4 || !coupon.stackable || coupon.slot != -1 {
		return gamePack{}, errors.New("invalid Wizard coupon")
	}
	p.defs[8869] = coupon
	p.classes[11] = *w
	return p, nil
}
