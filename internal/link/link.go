// Package link keeps which project and environment a folder works with: .dcloud/config.json, written by `dcloud link`, found from the
// working directory or any folder above it (like .git).
package link

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const Dir = ".dcloud"

// Link is what `dcloud link` chose.
type Link struct {
	Org             string `json:"org,omitempty"` // the workspace (a CLI session's)
	Project         string `json:"project"`
	ProjectName     string `json:"project_name,omitempty"`
	Environment     string `json:"environment"` // env_...
	EnvironmentName string `json:"environment_name,omitempty"`
}

var ErrNotLinked = errors.New("not linked")

// Find reads the nearest .dcloud/config.json at or above dir; root is the folder that holds .dcloud.
func Find(dir string) (l Link, root string, err error) {
	for d := dir; ; {
		raw, err := os.ReadFile(filepath.Join(d, Dir, "config.json"))
		if err == nil {
			if err := json.Unmarshal(raw, &l); err != nil {
				return l, d, err
			}
			return l, d, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return l, d, err
		}
		parent := filepath.Dir(d)
		if parent == d {
			return l, "", ErrNotLinked
		}
		d = parent
	}
}

// Save writes dir/.dcloud/config.json, and a .gitignore inside .dcloud so the link is never committed by accident.
func Save(dir string, l Link) error {
	d := filepath.Join(dir, Dir)
	if err := os.MkdirAll(d, 0o755); err != nil {
		return err
	}
	b, _ := json.MarshalIndent(l, "", "  ")
	if err := os.WriteFile(filepath.Join(d, "config.json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(d, ".gitignore"), []byte("*\n"), 0o644)
}

// Remove deletes dir/.dcloud.
func Remove(dir string) error { return os.RemoveAll(filepath.Join(dir, Dir)) }
