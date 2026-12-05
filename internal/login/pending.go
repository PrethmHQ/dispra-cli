package login

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/DispraLabs/dispra-cli/internal/creds"
)

// pending is a started but unfinished device grant, kept in dir/pending.json
// (0600) so a later `dcloud login` polls the same grant. Callers hold the lock.
type pending struct {
	Origin     string    `json:"origin"`
	DeviceCode string    `json:"device_code"`
	UserCode   string    `json:"user_code"`
	Link       string    `json:"link"`
	ExpiresAt  time.Time `json:"expires_at"`
	Interval   int       `json:"interval"`
}

func pendingPath(dir string) string { return filepath.Join(dir, "pending.json") }

// loadPending returns the live grant for origin; an expired, foreign or
// unreadable file counts as none.
func loadPending(dir, origin string) (pending, bool) {
	var p pending
	b, err := os.ReadFile(pendingPath(dir))
	if err != nil || json.Unmarshal(b, &p) != nil {
		return p, false
	}
	return p, p.Origin == origin && p.DeviceCode != "" && time.Now().Before(p.ExpiresAt)
}

func savePending(dir string, p pending) error {
	b, _ := json.Marshal(p)
	return creds.WriteFileAtomic(pendingPath(dir), b)
}

func clearPending(dir string) { _ = os.Remove(pendingPath(dir)) }
