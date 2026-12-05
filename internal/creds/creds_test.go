package creds

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zalando/go-keyring"

	"github.com/DispraLabs/dispra-cli/internal/api"
)

type stubKR struct {
	mu   sync.Mutex
	m    map[string]string
	fail bool
}

func (k *stubKR) Get(s, u string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fail {
		return "", errors.New("locked")
	}
	v, ok := k.m[u]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}
func (k *stubKR) Set(s, u, p string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fail {
		return errors.New("locked")
	}
	if k.m == nil {
		k.m = map[string]string{}
	}
	k.m[u] = p
	return nil
}
func (k *stubKR) Delete(s, u string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fail {
		return errors.New("locked")
	}
	delete(k.m, u)
	return nil
}

func TestFirstLoginPicksFile(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, &stubKR{fail: true})
	if err := s.Save("http://o", Credential{RefreshToken: "r", OrgID: "org"}); err != nil {
		t.Fatal(err)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, "config.json"))
	if !strings.Contains(string(cfg), `"file"`) {
		t.Fatalf("config: %s", cfg)
	}
	fi, err := os.Stat(filepath.Join(dir, "credentials.json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("file: %v %v", fi, err)
	}
	s2, _ := Open(dir, &stubKR{fail: true})
	c, err := s2.Load("http://o")
	if err != nil || c.RefreshToken != "r" || c.OrgID != "org" {
		t.Fatalf("load: %+v %v", c, err)
	}
	if err := s2.Delete("http://o"); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.Load("http://o"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

func TestFirstLoginPicksKeyring(t *testing.T) {
	dir := t.TempDir()
	kr := &stubKR{}
	s, _ := Open(dir, kr)
	if err := s.Save("http://o", Credential{RefreshToken: "r"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "credentials.json")); err == nil {
		t.Fatal("file written")
	}
	if c, err := s.Load("http://o"); err != nil || c.RefreshToken != "r" {
		t.Fatal(c, err)
	}
}

func TestKeyringLockedNoFallback(t *testing.T) {
	dir := t.TempDir()
	kr := &stubKR{}
	s, _ := Open(dir, kr)
	_ = s.Save("http://o", Credential{RefreshToken: "r"})
	kr.fail = true
	if err := s.Save("http://o", Credential{RefreshToken: "r2"}); !errors.Is(err, ErrKeychainUnavailable) {
		t.Fatalf("save: %v", err)
	}
	if _, err := s.Load("http://o"); !errors.Is(err, ErrKeychainUnavailable) {
		t.Fatalf("load: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "credentials.json")); err == nil {
		t.Fatal("credentials.json written")
	}
}

// refresh server: rotates tokens, 401 for a reused refresh token.
type rotator struct {
	mu      sync.Mutex
	current string
	calls   int
	hold    time.Duration
}

func (r *rotator) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	var b struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = json.NewDecoder(req.Body).Decode(&b)
	r.mu.Lock()
	r.calls++
	ok := b.RefreshToken == r.current
	first := r.calls == 1
	if ok {
		r.current = r.current + "x"
	}
	cur := r.current
	r.mu.Unlock()
	if first {
		time.Sleep(r.hold)
	}
	if !ok {
		w.WriteHeader(401)
		_, _ = w.Write([]byte(`{"error":{"code":"unauthorized"}}`))
		return
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{
		"access_token": "acc-" + cur, "refresh_token": cur,
		"expires_at": time.Now().Add(time.Hour).Format(time.RFC3339),
		"workspace":  map[string]any{"id": "org1"},
	}})
}

// TestHelperBearer is the child process of the parallel tests.
func TestHelperBearer(t *testing.T) {
	if os.Getenv("DISPRA_HELPER") != "bearer" {
		t.Skip("helper")
	}
	c, _ := api.New(os.Getenv("HELPER_URL"))
	s, err := Open(os.Getenv("HELPER_DIR"), nil)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := Bearer(context.Background(), s, c)
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout.WriteString("TOKEN=" + tok + "\n")
}

func runParallel(t *testing.T, hold time.Duration, stagger time.Duration) {
	t.Helper()
	rot := &rotator{current: "r0", hold: hold}
	srv := httptest.NewServer(rot)
	defer srv.Close()
	dir := t.TempDir()
	s, _ := Open(dir, nil) // nil keyring: first save picks the file
	if err := s.Save(api.Origin(srv.URL), Credential{RefreshToken: "r0", AccessExpiresAt: time.Now().Add(-time.Hour)}); err != nil {
		t.Fatal(err)
	}
	outs := make([]string, 2)
	var wg sync.WaitGroup
	for i := range outs {
		time.Sleep(stagger * time.Duration(i))
		cmd := exec.Command(os.Args[0], "-test.run=TestHelperBearer")
		cmd.Env = append(os.Environ(), "DISPRA_HELPER=bearer", "HELPER_URL="+srv.URL, "HELPER_DIR="+dir)
		wg.Add(1)
		go func() {
			defer wg.Done()
			b, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("helper: %v %s", err, b)
			}
			outs[i] = string(b)
		}()
	}
	wg.Wait()
	for _, o := range outs {
		if !strings.Contains(o, "TOKEN=acc-r0x") {
			t.Errorf("output: %s", o)
		}
	}
	if rot.calls != 1 {
		t.Errorf("refresh calls = %d", rot.calls)
	}
	if c, err := s.Load(api.Origin(srv.URL)); err != nil || c.RefreshToken != "r0x" || c.OrgID != "org1" {
		t.Errorf("stored: %+v %v", c, err)
	}
}

func TestBearerParallelProcesses(t *testing.T) { runParallel(t, 300*time.Millisecond, 0) }

func TestBearerSlowRefresh(t *testing.T) {
	if testing.Short() {
		t.Skip("15 s")
	}
	runParallel(t, 15*time.Second, 2*time.Second)
}

func TestRefresh401DeletesCredential(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(401) }))
	defer srv.Close()
	c, _ := api.New(srv.URL)
	s, _ := Open(t.TempDir(), nil)
	_ = s.Save(api.Origin(srv.URL), Credential{RefreshToken: "r"})
	if _, err := Bearer(context.Background(), s, c); !errors.Is(err, ErrLoginRequired) {
		t.Fatal(err)
	}
	if _, err := s.Load(api.Origin(srv.URL)); !errors.Is(err, ErrNotFound) {
		t.Fatal("credential kept")
	}
}
