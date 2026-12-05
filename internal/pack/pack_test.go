package pack

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"io"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func write(t *testing.T, root string, files map[string]string) {
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func names(t *testing.T, arc []byte) []string {
	gz, err := gzip.NewReader(bytes.NewReader(arc))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	var out []string
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, h.Name)
	}
	sort.Strings(out)
	return out
}

func TestPackHonoursIgnoreFiles(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{
		"Dockerfile": "FROM nginx", "default.conf.template": "server {}", ".gitignore": "node_modules/\n*.log\n/build\n!keep.log\n",
		"node_modules/x/index.js": "x", "app.log": "l", "keep.log": "k", "build/out": "o", "src/build/ok": "ok", ".git/HEAD": "ref",
		".dcloud/config.json": "{}", ".dcloudignore": "secrets.env\n", "secrets.env": "S=1", "sub/.gitignore": "tmp\n", "sub/tmp": "t", "sub/a": "a",
	})
	var b bytes.Buffer
	res, err := Pack(root, &b)
	if err != nil {
		t.Fatal(err)
	}
	got := names(t, b.Bytes())
	want := []string{".dcloudignore", ".gitignore", "Dockerfile", "default.conf.template", "keep.log", "src/build/ok", "sub/.gitignore", "sub/a"}
	if len(got) != len(want) || res.Files != len(want) {
		t.Fatalf("packed %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("packed %v, want %v", got, want)
		}
	}
}

func TestPackIsReproducible(t *testing.T) {
	root := t.TempDir()
	write(t, root, map[string]string{"a": "1", "b/c": "2"})
	sum := func() [32]byte {
		var b bytes.Buffer
		if _, err := Pack(root, &b); err != nil {
			t.Fatal(err)
		}
		return sha256.Sum256(b.Bytes())
	}
	first := sum()
	_ = os.Chtimes(filepath.Join(root, "a"), first0(), first0())
	if sum() != first {
		t.Fatal("the same files must give the same archive")
	}
}

func first0() time.Time { return time.Now().Add(-48 * time.Hour) }
