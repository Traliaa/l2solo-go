package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

//go:embed l2.ini
var ini []byte

const patchSHA = "8671482e897f74b9e4317cd7d91f0580da9b823806074f08a32210150db8c214"
const patchURL = "https://disk.yandex.ru/d/mYncrpMGfiDw5A"
const maxArchive = 26 << 20
const iniSHA = "47ec2250baf066df88fb441f5d804bf4bfceafd3a8f6600b6212ae0076ce3270"

func hash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func get(client *http.Client, link string, max int64) ([]byte, error) {
	u, err := url.Parse(link)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		return nil, errors.New("некорректная ссылка")
	}
	resp, err := client.Get(link)
	if err != nil {
		return nil, errors.New("не удалось подключиться к Яндекс Диску")
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("ответ Яндекс Диска HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil || int64(len(data)) > max {
		return nil, errors.New("ошибка загрузки или превышен размер архива")
	}
	return data, nil
}
func archive(root string) ([]byte, error) {
	file := filepath.Join(root, "Patch.zip")
	if info, e := os.Stat(file); e == nil {
		if !info.Mode().IsRegular() || info.Size() > maxArchive {
			return nil, errors.New("не подходит Patch.zip")
		}
		return os.ReadFile(file)
	}
	client := &http.Client{Timeout: 2 * time.Minute, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if req.URL.Scheme != "https" || len(via) > 6 {
			return errors.New("ошибка перенаправления")
		}
		return nil
	}}
	meta, err := get(client, "https://cloud-api.yandex.net/v1/disk/public/resources/download?public_key="+url.QueryEscape(patchURL), 65536)
	if err != nil {
		return nil, err
	}
	var obj struct {
		Href string `json:"href"`
	}
	if json.Unmarshal(meta, &obj) != nil {
		return nil, errors.New("не удалось получить ссылку на Patch.zip")
	}
	return get(client, obj.Href, maxArchive)
}
func install(root string, data []byte) error {
	if hash(data) != patchSHA || hash(ini) != iniSHA {
		return errors.New("контрольная сумма Patch.zip или настроек не совпадает. Установка отменена")
	}
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, ".solo-install-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	// A dedicated game tree keeps the original system, passwords and logs untouched.
	for _, name := range []string{"animations", "forcefeedback", "maps", "music", "sounds", "staticmeshes", "systextures", "textures", "voice"} {
		dir := filepath.Join(root, name)
		if _, err := os.Stat(dir); os.IsNotExist(err) && (name == "forcefeedback" || name == "voice") {
			continue
		}
		target := filepath.Join(tmp, name)
		if err := os.Mkdir(target, 0755); err != nil {
			return err
		}
		if err := os.CopyFS(target, os.DirFS(dir)); err != nil {
			return err
		}
	}
	for _, dir := range []string{"system", "Replay", "Download"} {
		if err := os.Mkdir(filepath.Join(tmp, dir), 0755); err != nil {
			return err
		}
	}
	for _, f := range z.File {
		folder, name, ok := strings.Cut(f.Name, "/")
		if !ok || !f.Mode().IsRegular() || !fs.ValidPath(name) || strings.ContainsAny(name, "/\\:") || strings.HasPrefix(name, "Option-") || strings.EqualFold(name, "Running.ini") || strings.EqualFold(name, "l2.ini") {
			continue
		}
		font := folder == "systextures" && (name == "L2Font-e.utx" || name == "L2Font-r.utx")
		if folder != "system" && !font {
			continue
		}
		b, err := fs.ReadFile(z, f.Name)
		if err != nil {
			return err
		}
		if err = os.WriteFile(filepath.Join(tmp, folder, name), b, 0644); err != nil {
			return err
		}
	}
	if err := os.WriteFile(filepath.Join(tmp, "system", "l2.ini"), ini, 0644); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "system", "Option.ini"), []byte("[Video]\r\nGamePlayViewportX=1280\r\nGamePlayViewportY=800\r\nStartupFullScreen=False\r\n"), 0644); err != nil {
		return err
	}
	if err := check(tmp); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(root, "Solo746"))
}
func check(dir string) error {
	system := filepath.Join(dir, "system")
	entries, err := os.ReadDir(system)
	if err != nil {
		return err
	}
	names := make(map[string]string)
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		switch filepath.Ext(name) {
		case ".dll", ".exe", ".sys", ".u", ".asi", ".ocx", ".drv", ".com":
			if _, ok := requiredFiles[name]; !ok {
				return fmt.Errorf("неизвестный модуль %s в Solo746/system. Запуск отменён", entry.Name())
			}
		}
		if _, ok := requiredFiles[name]; ok {
			if names[name] != "" {
				return fmt.Errorf("дубликат %s в Solo746/system", name)
			}
			names[name] = entry.Name()
		}
	}
	for name, want := range requiredFiles {
		path := filepath.Join(system, names[name])
		info, err := os.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Size() > 32<<20 {
			return fmt.Errorf("проверьте %s в Solo746", name)
		}
		b, err := os.ReadFile(path)
		if err != nil || hash(b) != want {
			return fmt.Errorf("изменён %s. Переименуйте папку Solo746 и повторите установку", name)
		}
	}
	return nil
}
func run(root string) error {
	dir := filepath.Join(root, "Solo746")
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		if _, err := os.Stat(filepath.Join(root, "maps", "17_25.unr")); err != nil {
			return errors.New("поместите Solo746.exe в корень распакованного клиента Interlude, рядом с папками maps и system")
		}
		if !ask("Создать копию в Solo746? Потребуется около 7 ГБ. Исходная игра останется без изменений.\n\nЛаунчер загрузит и запустит стороннюю сборку RUSaCis из Patch.zip с Яндекс Диска или возьмёт этот архив рядом с EXE. Контрольная сумма проверяется. Используйте отдельный игровой пароль.\n\nУстановить и запустить игру?") {
			return nil
		}
		b, err := archive(root)
		if err != nil {
			return fmt.Errorf("%w. Можно скачать %s вручную и положить Patch.zip рядом с Solo746.exe", err, patchURL)
		}
		if err = install(root, b); err != nil {
			return err
		}
	}
	if err := check(dir); err != nil {
		return err
	}
	l, err := net.Listen("tcp4", "127.0.0.1:2106")
	if err != nil {
		return errors.New("порт 2106 занят. Закройте другую копию лаунчера")
	}
	defer func() { _ = l.Close() }()
	go serve(l)
	cmd := exec.Command(filepath.Join(dir, "system", "L2.exe"), "-windowed")
	cmd.Dir = filepath.Join(dir, "system")
	err = cmd.Run()
	if !needsElevation(err) {
		return err
	}
	if !ask("Windows требует права администратора для стороннего клиента RUSaCis. Лаунчер останется с обычными правами.\n\n" + cmd.Path + "\n\nПроверены файлы клиента. Продолжайте только если доверяете источнику. Открыть системный запрос Windows?") {
		return nil
	}
	if err = check(dir); err != nil {
		return err
	}
	return shellStart(cmd.Path, cmd.Dir)
}
func main() {
	exe, err := os.Executable()
	if err == nil {
		err = run(filepath.Dir(exe))
	}
	if err != nil {
		msg := []rune(err.Error())
		if len(msg) > 0 {
			msg[0] = unicode.ToUpper(msg[0])
		}
		showError(string(msg))
		os.Exit(1)
	}
}
