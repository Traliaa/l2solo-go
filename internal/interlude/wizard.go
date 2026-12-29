package interlude

import (
	"encoding/xml"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"l2solo/internal/gamedata"
)

// CT0 SkillTreeData follows parentClassId before applying child
// ranks. Keep the starter roster and the set of executable ranks unchanged.
func (p *gamePack) previewHumanWizard(root string) (*template, error) {
	return p.mysticTemplate(root, "HumanWizard", 11)
}
func (p *gamePack) mysticTemplate(root, name string, class int32) (*template, error) {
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
	var err error
	parentID := int32(10)
	if class == 26 || class == 29 {
		parentID = 25
	}
	if class == 50 {
		parentID = 49
	}
	if class == 39 || class == 42 {
		parentID = 38
	}
	if class == 15 || parentID != 10 {
		raw, e := os.ReadFile(filepath.Join(root, "extra", "stats", "players", "skillTrees", "1stClass", name+".xml.json"))
		if e != nil {
			return nil, e
		}
		err = gamedata.DecodeDefinition(raw, &doc)
	} else {
		err = readDataXML(filepath.Join(dir, "skillTrees", "1stClass", name+".xml"), &doc)
	}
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
	if tree.Type != "classSkillTree" || tree.Class != class || tree.Parent != parentID || len(tree.Skills) == 0 {
		return nil, fmt.Errorf("expected Mystic child with parent %d", parentID)
	}
	parent, ok := p.classes[tree.Parent]
	if !ok || parent.class != parentID || len(parent.skills) == 0 || len(parent.training) == 0 {
		return nil, errors.New("missing Mystic skills")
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
	if err := readDataXML(filepath.Join(dir, "templates", "1stClass", name+".xml"), &data); err != nil {
		return nil, err
	}
	if data.Class == nil || *data.Class != tree.Class {
		return nil, errors.New("wrong Mystic child template class")
	}
	if p.experience == nil || p.experience.Max <= 20 || p.mods == nil {
		return nil, errors.New("missing progression or stat bonuses for Mystic child")
	}
	w, err := data.build(template{class: tree.Class, race: parent.race}, p.experience.Max)
	if err != nil {
		return nil, err
	}
	for level := 1; level < p.experience.Max; level++ {
		g, ok := w.gains[level]
		if !ok || g.HP <= 0 || g.MP <= 0 {
			return nil, fmt.Errorf("missing Mystic child gains at level %d", level)
		}
	}
	if err := w.applyStatMods(p.mods); err != nil {
		return nil, err
	}
	w.points = nil
	w.curve = p.experience
	// Resolved definitions are immutable. Copy the lists and book requirements.
	if class == 15 {
		p.bindPartyRevival(root, tree.Skills)
	}
	w.skills = slices.Clone(parent.skills)
	w.unlocks = slices.Clone(parent.unlocks)
	w.training = slices.Clone(parent.training)
	for i := range w.training {
		w.training[i].Books = slices.Clone(parent.training[i].Books)
	}
	return &w, nil
}

func (p *gamePack) enableWizard(root string) error {
	w, err := p.previewHumanWizard(root)
	if err != nil {
		return err
	}
	if w == nil || p.defs == nil || p.kits == nil {
		return errors.New("missing Wizard template or inventory")
	}
	coupon, err := p.readItem(root, 8869)
	if err != nil {
		return err
	}
	if coupon.kind != 4 || !coupon.stackable || coupon.slot != -1 {
		return errors.New("invalid Wizard coupon")
	}
	p.defs[8869] = coupon
	p.classes[11] = *w
	return nil
}
