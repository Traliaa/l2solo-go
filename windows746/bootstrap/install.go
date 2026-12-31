// Package bootstrap downloads a prepared client into a fresh sibling directory.
package bootstrap

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const limit = 20 << 30
const origin = "https://l2.etk3.xyz/download/"

func Install(archive, dest string) error {
	if archive != "Interlude-C6.zip" && archive != "HighFive-5.zip" {
		return errors.New("неизвестная версия")
	}
	client := &http.Client{Timeout: 2 * time.Hour, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return install(client, origin+archive, dest)
}

func install(client *http.Client, link, dest string) error {
	if _, err := os.Lstat(dest); !os.IsNotExist(err) {
		return errors.New("папка установки уже существует")
	}
	res, err := client.Get(link + ".sha256")
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return errors.New("клиент ещё не опубликован на l2.etk3.xyz")
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, 128))
	if err != nil {
		return err
	}
	sum := strings.TrimSpace(string(raw))
	if _, err := hex.DecodeString(sum); err != nil || len(sum) != 64 {
		return errors.New("ошибка контрольной суммы")
	}
	dir, err := os.MkdirTemp(filepath.Dir(dest), ".solo-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "client.zip")
	if err = downloadLimited(client, link, path, sum, limit); err != nil {
		return err
	}
	unpacked := filepath.Join(dir, "client")
	if err = os.Mkdir(unpacked, 0700); err != nil {
		return err
	}
	fmt.Println("Распаковка клиента…")
	if err = extract(path, unpacked); err != nil {
		return err
	}
	return os.Rename(unpacked, dest)
}

func downloadLimited(client *http.Client, link, path, sum string, maxSize int64) error {
	res, err := client.Get(link)
	if err != nil {
		return transferError(err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 500 && res.StatusCode < 600 {
		return fmt.Errorf("%w: %s", ErrUnavailable, res.Status)
	}
	if res.StatusCode != 200 || res.ContentLength < 1 || res.ContentLength > maxSize {
		return errors.New("неверный ответ сервера загрузки")
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	var total int64
	for total < res.ContentLength {
		n, e := io.CopyN(io.MultiWriter(hash, f), res.Body, min(32<<20, res.ContentLength-total))
		if e != nil {
			_ = f.Close()
			return transferError(e)
		}
		total += n
		fmt.Printf("\rЗагрузка %d / %d МБ", total>>20, res.ContentLength>>20)
	}
	fmt.Println()
	if err = f.Close(); err != nil {
		return err
	}
	if fmt.Sprintf("%x", hash.Sum(nil)) != sum {
		return errors.New("SHA-256 не совпадает. Установка отменена")
	}
	return nil
}

func extract(path, dir string) error {
	z, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	defer z.Close()
	var total uint64
	for _, entry := range z.File {
		name := strings.TrimSuffix(entry.Name, "/")
		if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, "\\:") || !filepath.IsLocal(name) || (!entry.Mode().IsRegular() && !entry.FileInfo().IsDir()) {
			return errors.New("недопустимый путь в архиве")
		}
		for _, part := range strings.Split(name, "/") {
			if strings.TrimRight(part, ". ") != part {
				return errors.New("недопустимое имя файла")
			}
		}
		if entry.FileInfo().IsDir() {
			continue
		}
		if entry.UncompressedSize64 > 2*limit-total {
			return errors.New("слишком большой архив")
		}
		total += entry.UncompressedSize64
		target := filepath.Join(dir, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			return err
		}
		if err = copyEntry(entry, target); err != nil {
			return err
		}
	}
	for _, file := range []string{"L2.exe", "l2.ini"} {
		st, e := os.Stat(filepath.Join(dir, "system", file))
		if e != nil || !st.Mode().IsRegular() || st.Size() == 0 {
			return errors.New("неполная сборка клиента")
		}
	}
	return nil
}

func copyEntry(entry *zip.File, target string) error {
	src, err := entry.Open()
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(target, os.O_EXCL|os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, src)
	return errors.Join(err, dst.Close())
}
