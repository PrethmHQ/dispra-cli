package dconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFindPrefersDcloudYAMLAndStillReadsTheOldName(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "app", "src")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(p string) {
		if err := os.WriteFile(p, []byte("services: {}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Find(sub); err == nil || !strings.Contains(err.Error(), "no dcloud.yaml") {
		t.Fatalf("no file: %v", err)
	}
	old := filepath.Join(root, "dispra.yaml")
	write(old)
	if p, err := Find(sub); err != nil || p != old || !IsLegacy(p) {
		t.Fatalf("only the old name: %q %v", p, err)
	}
	if h := RenameHint(old); !strings.Contains(h, "mv "+old+" "+filepath.Join(root, "dcloud.yaml")) {
		t.Errorf("hint: %s", h)
	}
	cur := filepath.Join(root, "dcloud.yaml")
	write(cur)
	if p, err := Find(sub); err != nil || p != cur || IsLegacy(p) {
		t.Fatalf("both: %q %v", p, err)
	}
	// the nearest folder wins, whatever its file is called
	near := filepath.Join(root, "app", "dispra.yaml")
	write(near)
	if p, _ := Find(sub); p != near {
		t.Fatalf("nearest: %q", p)
	}
}
