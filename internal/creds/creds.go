// Package creds stores one credential per API origin, in the OS keychain or a
// 0600 file, and hands out access tokens (refreshing them under a file lock).
package creds

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/zalando/go-keyring"
)

const service = "dispra-cli"

var (
	ErrNotFound            = errors.New("no credential for this API origin")
	ErrKeychainUnavailable = errors.New("keychain unavailable")
	ErrLoginRequired       = errors.New("login required")
)

type Credential struct {
	RefreshToken    string    `json:"refresh_token"`
	AccessToken     string    `json:"access_token"`
	AccessExpiresAt time.Time `json:"access_expires_at"`
	OrgID           string    `json:"org_id"`
}

// Store keeps credentials keyed by origin (api.Origin). Callers that
// read-modify-write hold LockDir.
type Store interface {
	Save(origin string, c Credential) error
	Load(origin string) (Credential, error)
	Delete(origin string) error
}

// Keyring is the slice of go-keyring the store needs; Get returns
// keyring.ErrNotFound for a missing item.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, password string) error
	Delete(service, user string) error
}

type systemKeyring struct{}

func (systemKeyring) Get(s, u string) (string, error) { return keyring.Get(s, u) }
func (systemKeyring) Set(s, u, p string) error        { return keyring.Set(s, u, p) }
func (systemKeyring) Delete(s, u string) error        { return keyring.Delete(s, u) }

// System is the real OS keychain.
var System Keyring = systemKeyring{}

type fileStore struct {
	dir string
	kr  Keyring
}

// Open returns the store for dir (the dispra config directory, created 0700).
// The backend is recorded in dir/config.json at the first Save and never
// changes on its own after that.
func Open(dir string, kr Keyring) (Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &fileStore{dir: dir, kr: kr}
	if _, err := s.backend(); err != nil {
		return nil, err
	}
	return s, nil
}

// Lock takes the refresh lock for this store's directory.
func (s *fileStore) Lock(ctx context.Context) (func(), error) { return LockDir(ctx, s.dir) }

func (s *fileStore) backend() (string, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, "config.json"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var cfg struct{ Backend string }
	if err := json.Unmarshal(b, &cfg); err != nil || (cfg.Backend != "keyring" && cfg.Backend != "file") {
		return "", fmt.Errorf("bad %s/config.json", s.dir)
	}
	return cfg.Backend, nil
}

func (s *fileStore) Save(origin string, c Credential) error {
	b, err := s.backend()
	if err != nil {
		return err
	}
	if b == "" { // first login: try the keychain, else the file
		b = "file"
		if s.kr != nil {
			raw, _ := json.Marshal(c)
			if s.kr.Set(service, origin, string(raw)) == nil {
				return WriteFileAtomic(filepath.Join(s.dir, "config.json"), []byte(`{"backend":"keyring"}`))
			}
		}
		if err := s.saveFile(origin, c); err != nil {
			return err
		}
		return WriteFileAtomic(filepath.Join(s.dir, "config.json"), []byte(`{"backend":"file"}`))
	}
	if b == "file" {
		return s.saveFile(origin, c)
	}
	raw, _ := json.Marshal(c)
	if err := s.kr.Set(service, origin, string(raw)); err != nil {
		return fmt.Errorf("%w: %v", ErrKeychainUnavailable, err)
	}
	return nil
}

func (s *fileStore) Load(origin string) (Credential, error) {
	b, err := s.backend()
	if err != nil {
		return Credential{}, err
	}
	switch b {
	case "":
		return Credential{}, ErrNotFound
	case "file":
		m, err := s.readFile()
		if err != nil {
			return Credential{}, err
		}
		c, ok := m[origin]
		if !ok {
			return Credential{}, ErrNotFound
		}
		return c, nil
	}
	raw, err := s.kr.Get(service, origin)
	if errors.Is(err, keyring.ErrNotFound) {
		return Credential{}, ErrNotFound
	}
	if err != nil {
		return Credential{}, fmt.Errorf("%w: %v", ErrKeychainUnavailable, err)
	}
	var c Credential
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return Credential{}, err
	}
	return c, nil
}

// Delete removes the entry from both backends. A keychain error only matters
// when the keychain is the recorded backend.
func (s *fileStore) Delete(origin string) error {
	b, err := s.backend()
	if err != nil {
		return err
	}
	m, err := s.readFile()
	if err != nil {
		return err
	}
	if _, ok := m[origin]; ok {
		delete(m, origin)
		if err := s.writeFile(m); err != nil {
			return err
		}
	}
	if s.kr != nil {
		err := s.kr.Delete(service, origin)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) && b == "keyring" {
			return fmt.Errorf("%w: %v", ErrKeychainUnavailable, err)
		}
	}
	return nil
}

func (s *fileStore) readFile() (map[string]Credential, error) {
	m := map[string]Credential{}
	b, err := os.ReadFile(filepath.Join(s.dir, "credentials.json"))
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return nil, err
	}
	return m, json.Unmarshal(b, &m)
}

func (s *fileStore) writeFile(m map[string]Credential) error {
	b, _ := json.Marshal(m)
	return WriteFileAtomic(filepath.Join(s.dir, "credentials.json"), b)
}

func (s *fileStore) saveFile(origin string, c Credential) error {
	m, err := s.readFile()
	if err != nil {
		return err
	}
	m[origin] = c
	return s.writeFile(m)
}

// WriteFileAtomic writes path with mode 0600 via a temp file and rename.
func WriteFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(f.Name(), 0o600)
	}
	if err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		os.Remove(f.Name())
	}
	return err
}

// Claims reads sub and rcap from a JWT payload WITHOUT verifying the
// signature: only for display, on a token the server just accepted.
func Claims(jwt string) (sub, rcap string) {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return "", ""
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return "", ""
	}
	var c struct{ Sub, Rcap string }
	_ = json.Unmarshal(b, &c)
	return c.Sub, c.Rcap
}
