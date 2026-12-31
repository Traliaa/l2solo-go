package bootstrap

import (
	"archive/zip"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"
)

const releaseKey = "b98b595f5a5e7a0bac99ac9a064dcf2524f973f5252dfc36dae257d8e6dbb54e"

type manifest struct {
	Edition        string
	Markers, Files map[string]string
	Archive        string
}
type signature struct{ Body, Signature []byte }
type Plan struct {
	root, url string
	spec      manifest
	changes   []string
	client    *http.Client
}

func (p *Plan) Count() int { return len(p.changes) }

func parse(raw []byte, edition string, key ed25519.PublicKey) (manifest, error) {
	var envelope signature
	var m manifest
	bad := errors.New("неверная подпись или версия обновления")
	if json.Unmarshal(raw, &envelope) != nil || !ed25519.Verify(key, envelope.Body, envelope.Signature) || json.Unmarshal(envelope.Body, &m) != nil || m.Edition != edition || (edition != "Interlude" && edition != "HighFive") || len(m.Markers) < 2 || len(m.Files) == 0 || len(m.Files) > 4096 || !digest(m.Archive) {
		return m, bad
	}
	seen := map[string]bool{}
	for _, group := range []struct {
		entries map[string]string
		patch   bool
	}{{m.Markers, false}, {m.Files, true}} {
		for name, sum := range group.entries {
			dir, file, ok := strings.Cut(name, "/")
			lower := strings.ToLower(name)
			if !ok || file == "" || strings.ContainsAny(file, "/\\:<>\"|?*") || strings.TrimRight(file, ". ") != file || !filepath.IsLocal(file) || !digest(sum) || seen[lower] {
				return m, bad
			}
			seen[lower] = true
			if group.patch {
				if dir != "system" && dir != "systextures" || lower == "system/option.ini" || lower == "system/user.ini" || lower == "system/autologin.ini" {
					return m, bad
				}
			} else if dir != "maps" && dir != "animations" && dir != "textures" {
				return m, bad
			}
		}
	}
	if !seen["system/l2.ini"] || !seen["system/l2.exe"] {
		return m, bad
	}
	return m, nil
}
func digest(s string) bool { _, err := hex.DecodeString(s); return err == nil && len(s) == 64 }
func fileHash(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("ожидался обычный файл %s", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
func regularDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("нужна обычная папка %s", path)
	}
	return nil
}
func (p *Plan) inspect() error {
	p.changes = nil
	if err := regularDir(p.root); err != nil {
		return err
	}
	for name, want := range p.spec.Markers {
		path := filepath.Join(p.root, name)
		if err := regularDir(filepath.Dir(path)); err != nil {
			return err
		}
		if got, err := fileHash(path); err != nil || got != want {
			return fmt.Errorf("клиент не соответствует сборке %s (%s). Файлы не изменены", p.spec.Edition, name)
		}
	}
	for name, want := range p.spec.Files {
		path := filepath.Join(p.root, name)
		if err := regularDir(filepath.Dir(path)); err != nil {
			return err
		}
		got, err := fileHash(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if got != want {
			p.changes = append(p.changes, name)
		}
	}
	sort.Strings(p.changes)
	return nil
}

func Check(root, edition string) (*Plan, error) {
	key, _ := hex.DecodeString(releaseKey)
	client := &http.Client{Timeout: 15 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return check(client, origin+"Patch-"+edition, root, edition, key)
}
func check(client *http.Client, url, root, edition string, key ed25519.PublicKey) (*Plan, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url+".json", nil)
	if err != nil {
		return nil, err
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, transferError(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 && res.StatusCode < 600 {
		return nil, fmt.Errorf("%w: %s", ErrUnavailable, res.Status)
	}
	if res.StatusCode == 404 {
		return nil, fmt.Errorf("патч %s ещё не опубликован. Файлы не изменены", edition)
	}
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("сервер обновлений: %s", res.Status)
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil {
		return nil, transferError(err)
	}
	m, err := parse(raw, edition, key)
	if err != nil {
		return nil, err
	}
	p := &Plan{root: root, spec: m, client: client, url: url + ".zip"}
	if err := p.inspect(); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *Plan) Apply() (string, error) {
	if len(p.changes) == 0 {
		return "", nil
	}
	lock := filepath.Join(p.root, ".l2solo-update")
	if err := os.Mkdir(lock, 0700); err != nil {
		return "", fmt.Errorf("не удалось начать обновление. Проверьте права и другие запущенные лаунчеры: %w", err)
	}
	defer os.RemoveAll(lock)
	path := filepath.Join(lock, "update.zip")
	if err := downloadLimited(p.client, p.url, path, p.spec.Archive, 512<<20); err != nil {
		return "", err
	}
	if err := p.stage(path, lock); err != nil {
		return "", err
	}
	old := append([]string(nil), p.changes...)
	if err := p.inspect(); err != nil {
		return "", err
	}
	if !slices.Equal(old, p.changes) {
		return "", errors.New("состав файлов изменился. Повторите проверку")
	}
	return p.commit(lock, os.Rename)
}

func (p *Plan) stage(path, dir string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	entries := map[string]*zip.File{}
	var total uint64
	for _, f := range z.File {
		if _, ok := p.spec.Files[f.Name]; !ok || entries[f.Name] != nil || !f.Mode().IsRegular() || f.UncompressedSize64 == 0 || f.UncompressedSize64 > (1<<30)-total {
			return errors.New("повреждён состав патча")
		}
		entries[f.Name] = f
		total += f.UncompressedSize64
	}
	if len(entries) != len(p.spec.Files) {
		return errors.New("неполный патч")
	}
	for _, name := range p.changes {
		dest := filepath.Join(dir, name)
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		if err = copyEntry(entries[name], dest); err != nil {
			return err
		}
		if got, e := fileHash(dest); e != nil || got != p.spec.Files[name] {
			return fmt.Errorf("контрольная сумма %s не совпала", name)
		}
	}
	return nil
}

func (p *Plan) commit(dir string, move func(string, string) error) (string, error) {
	backup, err := os.MkdirTemp(p.root, "L2Solo-backup-"+time.Now().Format("20060102-150405")+"-")
	if err != nil {
		return "", err
	}
	var undo []func() error
	rollback := func(cause error) (string, error) {
		var failed error
		for i := len(undo) - 1; i >= 0; i-- {
			failed = errors.Join(failed, undo[i]())
		}
		if failed != nil {
			return backup, fmt.Errorf("неполный откат, резервная копия %s: %w", backup, errors.Join(cause, failed))
		}
		return backup, fmt.Errorf("обновление отменено, исходные файлы восстановлены: %w", cause)
	}
	var added []string
	for _, name := range p.changes {
		dst := filepath.Join(p.root, name)
		saved := filepath.Join(backup, name)
		if err = regularDir(filepath.Dir(dst)); err != nil {
			return rollback(err)
		}
		if info, e := os.Lstat(dst); e == nil {
			if !info.Mode().IsRegular() {
				return rollback(errors.New("обнаружена ссылка"))
			}
			if err = os.MkdirAll(filepath.Dir(saved), 0700); err != nil {
				return rollback(err)
			}
			if err = move(dst, saved); err != nil {
				return rollback(err)
			}
			undo = append(undo, func() error { return os.Rename(saved, dst) })
		} else if os.IsNotExist(e) {
			added = append(added, name)
		} else {
			return rollback(e)
		}
		if err = move(filepath.Join(dir, name), dst); err != nil {
			return rollback(err)
		}
		undo = append(undo, func() error { return os.Remove(dst) })
	}
	if err = os.WriteFile(filepath.Join(backup, "added.txt"), []byte(strings.Join(added, "\r\n")), 0600); err != nil {
		return rollback(err)
	}
	for name, want := range p.spec.Files {
		if got, e := fileHash(filepath.Join(p.root, name)); e != nil || got != want {
			return rollback(fmt.Errorf("проверка после установки не пройдена: %s", name))
		}
	}
	return backup, nil
}
