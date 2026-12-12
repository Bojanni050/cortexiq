package capture

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

const (
	// lockStale is how old a lock file may be before it is taken to belong to a
	// sweep that died. It must stay above the longest a sweep may run (the hook
	// gives one five minutes).
	lockStale = 6 * time.Minute
	// defaultLockWait is how long a sweep waits for another sweep of the same
	// session. Waiting, not skipping: the one that holds the lock may have read
	// the transcript before the newest turn was written, and the last turn of a
	// session has no later hook to catch up.
	defaultLockWait = 2 * time.Minute
	lockPoll        = 50 * time.Millisecond
)

// errLockBusy means another live sweep of this session held the lock for the
// whole wait.
var errLockBusy = errors.New("another sweep of this session is still running")

// lockSession serialises the sweeps of one session. Two hooks that fire close
// together (a Stop right after another, a PreCompact next to a SessionStart)
// each start a sweep; without this they race on the same external_key and the
// server answers 409 to the loser. The lock is a file created exclusively, so it
// needs no more than the standard library and works the same on Windows.
//
// The returned func releases it. A lock older than lockStale is taken over.
func lockSession(ctx context.Context, path string, wait time.Duration) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			fmt.Fprintf(f, "%d %s\n", os.Getpid(), time.Now().UTC().Format(time.RFC3339))
			_ = f.Close()
			return func() { _ = os.Remove(path) }, nil
		}
		if !errors.Is(err, os.ErrExist) {
			return nil, err
		}
		if st, serr := os.Stat(path); serr == nil && time.Since(st.ModTime()) > lockStale {
			// Left behind by a sweep that died. Removing and retrying lets only
			// one of several waiting sweeps win the exclusive create.
			_ = os.Remove(path)
			continue
		}
		if time.Now().After(deadline) {
			return nil, errLockBusy
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(lockPoll):
		}
	}
}
