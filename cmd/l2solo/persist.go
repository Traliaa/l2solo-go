package main

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// Single writer deployment. The browser holds a random opaque secret.
// A volume snapshot alone contains neither the cookie nor the key.
type sessionFiles struct {
	dir, scope, process string
	locks               [128]sync.Mutex
	admission           sync.Mutex
}
type savedLogin struct {
	Subject, Refresh, Process string
	Deadline, Idle, Check     time.Time
}

func newFiles(root, scope string) *sessionFiles {
	if root == "" {
		return nil
	}
	return &sessionFiles{dir: filepath.Join(root, ".oidc-sessions"), scope: scope, process: rand.Text()}
}
func (f *sessionFiles) name(id string) string {
	sum := sha256.Sum256([]byte("login-index-v1\x00" + id))
	return filepath.Join(f.dir, hex.EncodeToString(sum[:])+".session")
}
func (f *sessionFiles) lock(id string) func() {
	sum := sha256.Sum256([]byte(id))
	m := &f.locks[sum[0]%128]
	m.Lock()
	return m.Unlock
}
func box(id string) (cipher.AEAD, error) {
	key := sha256.Sum256([]byte("login-key-v1\x00" + id))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func (f *sessionFiles) write(id string, s *rollingSession) error {
	a, err := box(id)
	if err != nil {
		return err
	}
	b, err := json.Marshal(savedLogin{s.subject, s.refresh, f.process, s.deadline, s.idle, s.check})
	if err != nil {
		return err
	}
	data := a.Seal(nil, nil, b, []byte(f.scope))
	tmp, err := os.CreateTemp(f.dir, ".pending-")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), f.name(id))
}
func (f *sessionFiles) create(id string, s *rollingSession) error {
	f.admission.Lock()
	defer f.admission.Unlock()
	if err := os.MkdirAll(f.dir, 0700); err != nil {
		return err
	}
	st, err := os.Lstat(f.dir)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return errors.New("unsafe session directory")
	}
	// Remove abandoned records on subsequent sign-ins. Neither timestamps
	// nor filenames are trusted to authorize a request.
	entries, err := os.ReadDir(f.dir)
	if err != nil {
		return err
	}
	count := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".session") && !strings.HasPrefix(e.Name(), ".pending-") {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
			if os.Remove(filepath.Join(f.dir, e.Name())) == nil {
				continue
			}
		}
		if strings.HasSuffix(e.Name(), ".session") {
			count++
		}
	}
	if count >= 512 {
		return errors.New("session limit reached")
	}
	return f.write(id, s)
}
func (f *sessionFiles) revoke(id string) error {
	defer f.lock(id)()
	err := os.Remove(f.name(id))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

type loginProvider func(context.Context) (*oauth2.Config, *oidc.IDTokenVerifier, error)

func (f *sessionFiles) resume(ctx context.Context, id string, provider loginProvider, allowed func(string) bool) (string, bool) {
	defer f.lock(id)()
	path := f.name(id)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	a, err := box(id)
	if err != nil {
		return "", false
	}
	b, err := a.Open(nil, nil, data, []byte(f.scope))
	var rec savedLogin
	if err != nil || json.Unmarshal(b, &rec) != nil || rec.Subject == "" || rec.Refresh == "" {
		return "", false
	}
	now := time.Now()
	if !now.Before(rec.Idle) || !now.Before(rec.Deadline) || !allowed(rec.Subject) {
		_ = os.Remove(path)
		return "", false
	}
	restored := rec.Process != f.process
	s := &rollingSession{subject: rec.Subject, refresh: rec.Refresh, deadline: rec.Deadline, idle: rec.Idle, check: rec.Check}
	if restored {
		s.check = time.Time{}
	}
	if !now.Add(time.Second).Before(s.check) {
		c, cancel := context.WithTimeout(oidc.ClientContext(ctx, refreshHTTP), 6*time.Second)
		defer cancel()
		s.config, s.verifier, err = provider(c)
		if err != nil {
			return "", false
		}
	} else if now.Before(s.idle.Add(-24*time.Hour + 30*time.Second)) {
		return s.subject, ctx.Err() == nil
	}
	if s.config == nil {
		// No token exchange needed. Coalesce disk writes during background polling.
		s.idle = now.Add(24 * time.Hour)
	} else if !s.valid(ctx) {
		if s.refresh == "" {
			_ = os.Remove(path)
		}
		return "", false
	}
	if err := f.write(id, s); err != nil {
		slog.Error("oidc_session_persist_failed")
		return "", false
	}
	if restored {
		slog.Info("oidc_session_restored")
	}
	return s.subject, ctx.Err() == nil
}
