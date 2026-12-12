package capture

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// slowPoster is a fakePoster whose writes take a while and which, like the
// server, refuses a key it already holds with different content unless it is
// the same content (so a double send of one key shows up as a count > 1).
type slowPoster struct {
	mu    sync.Mutex
	sends map[string]int
	delay time.Duration
}

func (p *slowPoster) Post(_ context.Context, route string, body any) (Result, error) {
	if route != "/api/v1/remember" {
		return Result{OK: true, Status: 201}, nil
	}
	e := body.(Episode)
	time.Sleep(p.delay)
	p.mu.Lock()
	p.sends[e.ExternalKey]++
	p.mu.Unlock()
	return Result{OK: true, Status: 201}, nil
}

func TestConcurrentSweepsOfOneSessionSendEachEpisodeOnce(t *testing.T) {
	dir, tr := setup(t, append(turn("u1", "een", "a"), append(turn("u2", "twee", "b"), turn("u3", "drie", "c")...)...)...)
	p := &slowPoster{sends: map[string]int{}, delay: 30 * time.Millisecond}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := Sweep(context.Background(), opts(dir, tr, p)); err != nil {
				t.Errorf("sweep: %v", err)
			}
		}()
	}
	wg.Wait()
	if len(p.sends) != 3 {
		t.Fatalf("got %d distinct keys, want 3: %v", len(p.sends), p.sends)
	}
	for k, n := range p.sends {
		if n != 1 {
			t.Errorf("%s was sent %d times, want 1", k, n)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "state", "S1.lock")); !os.IsNotExist(err) {
		t.Errorf("the lock must be gone after the sweeps: %v", err)
	}
}

func TestLockSessionWaitsThenTakesOverStaleAndTimesOutOnLive(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "S.lock")
	ctx := context.Background()

	unlock, err := lockSession(ctx, path, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// A live lock: the second caller times out.
	if _, err := lockSession(ctx, path, 150*time.Millisecond); err != errLockBusy {
		t.Fatalf("want errLockBusy, got %v", err)
	}
	// ...and gets in once it is released.
	got := make(chan error, 1)
	go func() {
		u, err := lockSession(ctx, path, 2*time.Second)
		if err == nil {
			u()
		}
		got <- err
	}()
	time.Sleep(100 * time.Millisecond)
	unlock()
	if err := <-got; err != nil {
		t.Fatalf("waiter after release: %v", err)
	}

	// A lock older than lockStale belongs to a dead sweep and is taken over.
	if err := os.WriteFile(path, []byte("999 old\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-lockStale - time.Minute)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	u, err := lockSession(ctx, path, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("stale lock not taken over: %v", err)
	}
	u()
}

func TestSweepGivesUpAndLogsWhenTheLockStaysBusy(t *testing.T) {
	dir, tr := setup(t, turn("u1", "vraag", "antwoord")...)
	lock := filepath.Join(dir, "state", "S1.lock")
	if err := os.MkdirAll(filepath.Dir(lock), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(lock, []byte("1 now\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p := &fakePoster{}
	o := opts(dir, tr, p)
	o.LockWait = 120 * time.Millisecond
	res, err := Sweep(context.Background(), o)
	if err != nil || res.Stored != 0 || len(p.posts) != 0 || res.Failed == "" {
		t.Fatalf("res=%+v err=%v posts=%d", res, err, len(p.posts))
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "log.txt")); !strings.Contains(string(b), "fout=lock:") {
		t.Errorf("no log line for the busy lock: %q", b)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Error("a sweep that did not get the lock must not remove somebody else's lock")
	}
}
