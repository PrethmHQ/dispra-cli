package creds

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"github.com/gofrs/flock"
)

// LockDir takes the OS file lock dir/refresh.lock (blocks until ctx ends). The
// OS drops it if the holder dies, so there is no staleness timeout. Not
// reentrant: do not nest.
func LockDir(ctx context.Context, dir string) (unlock func(), err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	fl := flock.New(filepath.Join(dir, "refresh.lock"))
	if _, err := fl.TryLockContext(ctx, 25*time.Millisecond); err != nil {
		return nil, err
	}
	return func() { _ = fl.Unlock() }, nil
}
