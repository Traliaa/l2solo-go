package gamedata

import (
	"crypto/sha256"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// Element preserves repeated children, mixed text, comments and attribute
// strings. Existing typed Go readers consume events without rebuilding XML.
type Element struct {
	Tag      string            `json:"tag"`
	Attrs    map[string]string `json:"attrs"`
	Text     string            `json:"text"`
	Tail     string            `json:"tail"`
	Comment  bool              `json:"comment"`
	Children []Element         `json:"children"`
}

func nameOf(s string) xml.Name {
	if strings.HasPrefix(s, "{") {
		if space, local, ok := strings.Cut(s[1:], "}"); ok {
			return xml.Name{Space: space, Local: local}
		}
	}
	return xml.Name{Local: s}
}

type frame struct {
	node *Element
	step int
}
type events []frame

func (e *events) Token() (xml.Token, error) {
	for len(*e) > 0 {
		f := &(*e)[len(*e)-1]
		n, k := f.node, f.step
		f.step++
		switch {
		case k == 0:
			if n.Comment {
				f.step = len(n.Children) + 3
				return xml.Comment(n.Text), nil
			}
			if n.Tag == "" {
				return nil, errors.New("missing element tag")
			}
			start := xml.StartElement{Name: nameOf(n.Tag)}
			for key, value := range n.Attrs {
				start.Attr = append(start.Attr, xml.Attr{Name: nameOf(key), Value: value})
			}
			return start, nil
		case k == 1:
			if n.Text != "" {
				return xml.CharData(n.Text), nil
			}
		case k-2 < len(n.Children):
			*e = append(*e, frame{node: &n.Children[k-2]})
		case k == len(n.Children)+2:
			return xml.EndElement{Name: nameOf(n.Tag)}, nil
		default:
			*e = (*e)[:len(*e)-1]
			if n.Tail != "" {
				return xml.CharData(n.Tail), nil
			}
		}
	}
	return nil, io.EOF
}

func DecodeDefinition(b []byte, out any) error {
	var root Element
	if err := json.Unmarshal(b, &root); err != nil {
		return err
	}
	if root.Comment || root.Tag == "" || root.Tail != "" {
		return errors.New("invalid definition root")
	}
	stream := events{{node: &root}}
	return xml.NewTokenDecoder(&stream).Decode(out)
}

// The digest pins both the active importer selection and every file hash.
const manifestSHA = "2d0c0383f4ac945c3532a7814186828b140925ca30ce2af7ced9c42628b675bf"

func VerifyDefinitions(root string) (int, error) {
	return WalkDefinitions(root, nil)
}

// WalkDefinitions passes only verified JSON to visit. Publish the result only
// after the entire pinned manifest (including extra definitions) succeeds.
func WalkDefinitions(root string, visit func(string, []byte) error) (int, error) {
	if root == "" && os.Getenv("CT0_REQUIRE_JSON") != "" {
		return 0, errors.New("CT0_DATAPACK required")
	}
	b, err := os.ReadFile(filepath.Join(root, "definitions.json"))
	if errors.Is(err, os.ErrNotExist) && os.Getenv("CT0_REQUIRE_JSON") == "" {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != manifestSHA {
		return 0, errors.New("unknown CT0 JSON manifest")
	}
	var manifest struct {
		Files map[string]struct {
			Active bool
			SHA256 string
		}
	}
	if err = json.Unmarshal(b, &manifest); err != nil {
		return 0, err
	}
	// Reject unexpected files in the active set, including mixed XML trees.
	err = filepath.WalkDir(filepath.Join(root, "data"), func(path string, d os.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("unexpected link in JSON pack: %s", path)
		}
		if strings.HasSuffix(path, ".xml") {
			return fmt.Errorf("mixed XML and JSON definitions: %s", path)
		}
		if strings.HasSuffix(path, ".xml.json") {
			rel, e := filepath.Rel(filepath.Join(root, "data"), path)
			if e != nil {
				return e
			}
			if !manifest.Files[strings.TrimSuffix(filepath.ToSlash(rel), ".json")].Active {
				return fmt.Errorf("unlisted JSON definition: %s", path)
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	for key, entry := range manifest.Files {
		dir := "extra"
		if entry.Active {
			dir = "data"
		}
		path := filepath.Join(root, dir, filepath.FromSlash(key)+".json")
		raw, err := os.ReadFile(path)
		if err != nil {
			return 0, err
		}
		if fmt.Sprintf("%x", sha256.Sum256(raw)) != entry.SHA256 {
			return 0, fmt.Errorf("CT0 checksum mismatch: %s", path)
		}
		if visit != nil {
			if err := visit(key, raw); err != nil {
				return 0, fmt.Errorf("%s: %w", key, err)
			}
		}
	}
	return len(manifest.Files), nil
}
