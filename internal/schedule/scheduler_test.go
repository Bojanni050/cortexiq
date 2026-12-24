package schedule

import (
	"context"
	"sync"
	"testing"
	"time"
)

// harness is a scheduler with every hook faked: it records what ran, keeps the
// pending set a test writes, and can hold a run open to test coalescing.
type harness struct {
	mu         sync.Mutex
	calls      []int64
	namespaces []int64
	pending    []int64
	cfg        Config

	eps     chan struct{}
	changes chan struct{}
	ran     chan int64
	block   chan struct{}

	// work is what Pending reports: the namespaces a failed run left behind.
	work      []int64
	tickEvery time.Duration

	// status is the last state the loop published.
	status Status
}

func newHarness(cfg Config, namespaces ...int64) *harness {
	return &harness{
		cfg:        cfg,
		namespaces: namespaces,
		eps:        make(chan struct{}, 1),
		changes:    make(chan struct{}, 1),
		ran:        make(chan int64, 100),
	}
}

func (h *harness) consolidate(ctx context.Context, id int64) error {
	h.mu.Lock()
	block := h.block
	h.mu.Unlock()
	if block != nil {
		<-block
	}
	h.mu.Lock()
	h.calls = append(h.calls, id)
	h.mu.Unlock()
	select {
	case h.ran <- id:
	default:
	}
	return nil
}

func (h *harness) drain() []int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.pending
	h.pending = nil
	return out
}

func (h *harness) addPending(ids ...int64) {
	h.mu.Lock()
	h.pending = append(h.pending, ids...)
	h.mu.Unlock()
	select {
	case h.eps <- struct{}{}:
	default:
	}
}

func (h *harness) setConfig(cfg Config) {
	h.mu.Lock()
	h.cfg = cfg
	h.mu.Unlock()
	select {
	case h.changes <- struct{}{}:
	default:
	}
}

func (h *harness) setWork(ids ...int64) {
	h.mu.Lock()
	h.work = ids
	h.mu.Unlock()
}

func (h *harness) setTickEvery(d time.Duration) {
	h.mu.Lock()
	h.tickEvery = d
	h.mu.Unlock()
}

func (h *harness) setBlock(ch chan struct{}) {
	h.mu.Lock()
	h.block = ch
	h.mu.Unlock()
}

func (h *harness) recordStatus(st Status) {
	h.mu.Lock()
	h.status = st
	h.mu.Unlock()
}

func (h *harness) statusNow() Status {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.status
}

func (h *harness) scheduler() *Scheduler {
	return &Scheduler{
		Initial:     h.cfg,
		Consolidate: h.consolidate,
		Namespaces: func(ctx context.Context) ([]int64, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			return append([]int64(nil), h.namespaces...), nil
		},
		Config: func(ctx context.Context) (Config, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			return h.cfg, nil
		},
		Episodes: func() <-chan struct{} { return h.eps },
		Drain:    h.drain,
		Changes:  func() <-chan struct{} { return h.changes },
		Pending: func(context.Context) ([]int64, error) {
			h.mu.Lock()
			defer h.mu.Unlock()
			return append([]int64(nil), h.work...), nil
		},
		NewTicker: func(time.Duration) *time.Ticker {
			h.mu.Lock()
			d := h.tickEvery
			h.mu.Unlock()
			if d == 0 {
				d = 10 * time.Millisecond
			}
			return time.NewTicker(d)
		},
		Status: h.recordStatus,
	}
}

func (h *harness) snapshot() []int64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]int64(nil), h.calls...)
}

// run starts the scheduler and stops it when the test ends.
func run(t *testing.T, s *Scheduler) context.CancelFunc {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Error("scheduler did not stop after cancel")
		}
	})
	return cancel
}

func waitCall(t *testing.T, h *harness) int64 {
	t.Helper()
	select {
	case id := <-h.ran:
		return id
	case <-time.After(2 * time.Second):
		t.Fatal("scheduler did not run within 2s")
		return 0
	}
}

// waitStatus blocks until the loop publishes a state the caller is waiting for.
func waitStatus(t *testing.T, h *harness, want func(Status) bool) Status {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if st := h.statusNow(); want(st) {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("scheduler never published the expected state; last was %+v", h.statusNow())
	return Status{}
}

func expectCalls(t *testing.T, h *harness, want ...int64) {
	t.Helper()
	got := h.snapshot()
	if len(got) != len(want) {
		t.Fatalf("runs = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("runs = %v, want %v", got, want)
		}
	}
}

func TestSchedulerEventsTriggerOneRunForTheNamespace(t *testing.T) {
	h := newHarness(Config{Mode: ModeEvents, IntervalSeconds: 300}, 1, 2)
	run(t, h.scheduler())

	// One catch-up run over the configured set, so nothing that was written
	// while nothing was listening stays behind.
	waitCall(t, h)
	waitCall(t, h)
	expectCalls(t, h, 1, 2)

	h.addPending(2)
	if id := waitCall(t, h); id != 2 {
		t.Fatalf("event run = %d, want 2", id)
	}
	expectCalls(t, h, 1, 2, 2)

	// An events-only schedule has no timer, so nothing else may run.
	select {
	case id := <-h.ran:
		t.Fatalf("unexpected run for namespace %d in events-only mode", id)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestSchedulerCoalescesABurstDuringARun(t *testing.T) {
	h := newHarness(Config{Mode: ModeEvents, IntervalSeconds: 300}, 1)
	gate := make(chan struct{})
	h.setBlock(gate)
	run(t, h.scheduler())

	// The catch-up run is now held open; remembers keep arriving meanwhile.
	time.Sleep(20 * time.Millisecond)
	h.addPending(1)
	h.addPending(1)
	h.addPending(1)
	close(gate)

	// The catch-up finishes, then exactly one follow-up run drains the burst.
	waitCall(t, h)
	if id := waitCall(t, h); id != 1 {
		t.Fatalf("burst run = %d, want 1", id)
	}
	expectCalls(t, h, 1, 1)

	select {
	case id := <-h.ran:
		t.Fatalf("burst produced an extra run for namespace %d", id)
	case <-time.After(150 * time.Millisecond):
	}
}

func TestSchedulerSkipsEventsOutsideTheConfiguredSet(t *testing.T) {
	h := newHarness(Config{Mode: ModeEvents, IntervalSeconds: 300}, 1)
	run(t, h.scheduler())
	waitCall(t, h)

	h.addPending(9)
	select {
	case id := <-h.ran:
		t.Fatalf("namespace %d is outside the configured set but ran", id)
	case <-time.After(150 * time.Millisecond):
	}
	expectCalls(t, h, 1)
}

func TestSchedulerSwitchesModeWhenTheSettingChanges(t *testing.T) {
	h := newHarness(Config{Mode: ModeEvents, IntervalSeconds: 300}, 1)
	run(t, h.scheduler())
	waitCall(t, h)

	// Switching to a timer must start runs without a restart.
	h.setConfig(Config{Mode: ModeInterval, IntervalSeconds: 60})
	waitCall(t, h)
	waitCall(t, h)
	if calls := h.snapshot(); len(calls) < 3 {
		t.Fatalf("runs after switching to interval = %v, want repeated runs", calls)
	}

	// And a switch back to events stops the timer.
	h.setConfig(Config{Mode: ModeEvents, IntervalSeconds: 300})
	time.Sleep(30 * time.Millisecond)
	before := len(h.snapshot())
	time.Sleep(100 * time.Millisecond)
	if after := len(h.snapshot()); after != before {
		t.Fatalf("events-only mode still ran %d times", after-before)
	}
}

// The dashboard's Run now button must start a full round even in events-only
// mode, where nothing else would run: a manual round is not an event.
func TestSchedulerRunsEveryNamespaceOnManualRequest(t *testing.T) {
	h := newHarness(Config{Mode: ModeEvents, IntervalSeconds: 300}, 1, 2)
	now := make(chan struct{}, 1)
	s := h.scheduler()
	s.Now = func() <-chan struct{} { return now }
	run(t, s)
	waitCall(t, h) // start-up catch-up: namespaces 1 and 2
	waitCall(t, h)

	now <- struct{}{}
	waitCall(t, h)
	waitCall(t, h)
	if calls := h.snapshot(); len(calls) != 4 {
		t.Fatalf("calls after a manual round = %v, want 4 (catch-up plus both namespaces)", calls)
	}
}

// A run that fails on one batch leaves the work behind it untouched. Waiting for
// the next tick means waiting the whole interval — a day on a slow schedule — so
// the scheduler tries once more, shortly, and then stops.
func TestSchedulerRetriesPendingWorkOnce(t *testing.T) {
	h := newHarness(ConfigFromInterval(time.Hour), 1, 2)
	h.setTickEvery(time.Hour) // only the retry can produce the third run
	h.setWork(2)              // namespace 2 still has work after the run

	s := h.scheduler()
	s.RetryDelay = 20 * time.Millisecond
	run(t, s)

	if id := waitCall(t, h); id != 1 {
		t.Fatalf("first run = %d, want 1", id)
	}
	if id := waitCall(t, h); id != 2 {
		t.Fatalf("second run = %d, want 2", id)
	}
	if id := waitCall(t, h); id != 2 {
		t.Fatalf("retry ran namespace %d, want 2", id)
	}

	// No third attempt: the retry happens once, so a batch that keeps failing
	// cannot turn into a model call every few minutes.
	select {
	case id := <-h.ran:
		t.Fatalf("a third run (%d) happened; the retry must not loop", id)
	case <-time.After(80 * time.Millisecond):
	}
}

// Without work waiting there is nothing to retry, and arming a timer anyway would
// make every quiet tick look busy.
func TestSchedulerDoesNotRetryWhenNothingIsWaiting(t *testing.T) {
	h := newHarness(ConfigFromInterval(time.Hour), 1)
	h.setTickEvery(time.Hour)

	s := h.scheduler()
	s.RetryDelay = 20 * time.Millisecond
	run(t, s)

	if id := waitCall(t, h); id != 1 {
		t.Fatalf("first run = %d, want 1", id)
	}
	select {
	case id := <-h.ran:
		t.Fatalf("namespace %d ran although nothing was pending", id)
	case <-time.After(80 * time.Millisecond):
	}
}

// A run row is written when a run ends, so the dashboard cannot see a round in
// flight in the database. The loop publishes that state instead, together with
// the next tick, which only this process knows.
func TestSchedulerReportsRunningRoundAndNextTick(t *testing.T) {
	h := newHarness(Config{Mode: ModeInterval, IntervalSeconds: 300}, 7)
	h.setTickEvery(time.Hour) // the catch-up round is the only one
	gate := make(chan struct{})
	h.setBlock(gate)
	run(t, h.scheduler())

	running := waitStatus(t, h, func(st Status) bool { return st.Running })
	if running.Namespace != 7 {
		t.Errorf("namespace = %d, want 7", running.Namespace)
	}
	if running.RunningSince.IsZero() {
		t.Error("running_since is zero during a round")
	}
	if running.Mode != ModeInterval || running.Interval != 5*time.Minute {
		t.Errorf("mode = %s interval = %s, want interval every 5m", running.Mode, running.Interval)
	}
	if !running.NextRun.After(time.Now()) {
		t.Errorf("next run = %s, want a moment in the future", running.NextRun)
	}

	close(gate)
	idle := waitStatus(t, h, func(st Status) bool { return !st.Running })
	if idle.Namespace != 0 || !idle.RunningSince.IsZero() {
		t.Errorf("idle status = %+v, want no namespace and no start time", idle)
	}
}

// An events-only schedule has no next tick, and saying "now" would make the page
// count down to nothing.
func TestSchedulerReportsNoNextTickWithoutATimer(t *testing.T) {
	h := newHarness(Config{Mode: ModeEvents, IntervalSeconds: 300}, 1)
	run(t, h.scheduler())
	waitCall(t, h)

	if st := h.statusNow(); !st.NextRun.IsZero() {
		t.Fatalf("next run = %s, want none in events-only mode", st.NextRun)
	}
}

// A retry armed because work is waiting behind a failed batch is a run the reader
// is waiting for too, so it is published as well.
func TestSchedulerReportsArmedRetry(t *testing.T) {
	h := newHarness(ConfigFromInterval(time.Hour), 1)
	h.setTickEvery(time.Hour)
	h.setWork(1)

	s := h.scheduler()
	s.RetryDelay = time.Hour
	run(t, s)

	if id := waitCall(t, h); id != 1 {
		t.Fatalf("first run = %d, want 1", id)
	}
	st := waitStatus(t, h, func(st Status) bool { return !st.RetryAt.IsZero() })
	if !st.RetryAt.After(time.Now()) {
		t.Fatalf("retry at %s, want a moment in the future", st.RetryAt)
	}
}

func TestRunNamespacesEmptySetRunsNothing(t *testing.T) {
	called := false
	s := &Scheduler{
		Namespaces: func(context.Context) ([]int64, error) { return []int64{}, nil },
		Consolidate: func(context.Context, int64) error {
			called = true
			return nil
		},
	}
	s.runNamespaces(context.Background(), []int64{1, 2})
	if called {
		t.Fatal("empty configured namespace set must not run any namespace")
	}
}

func TestSchedulerRecoversFromConsolidatePanic(t *testing.T) {
	var logs int
	s := &Scheduler{
		Consolidate: func(context.Context, int64) error { panic("boom") },
		Logf:        func(string, ...any) { logs++ },
	}
	s.run(context.Background(), []int64{1})
	if logs == 0 {
		t.Fatal("expected panic to be logged")
	}
}

// A backlog larger than one batch is retried for as long as the checkpoints
// move, and a namespace that stays where it is drops out.
func TestSchedulerKeepsRetryingWhileProgressing(t *testing.T) {
	h := newHarness(ConfigFromInterval(time.Hour), 1, 2)
	h.setTickEvery(time.Hour)
	h.setWork(1, 2)

	var pos int64
	s := h.scheduler()
	s.RetryDelay = 20 * time.Millisecond
	s.Consolidate = func(ctx context.Context, id int64) error {
		h.mu.Lock()
		if id == 2 {
			pos++
			if pos == 4 {
				h.work = []int64{1}
			}
		}
		h.mu.Unlock()
		return h.consolidate(ctx, id)
	}
	s.Position = func(_ context.Context, id int64) (int64, error) {
		h.mu.Lock()
		defer h.mu.Unlock()
		if id == 2 {
			return pos, nil
		}
		return 0, nil // namespace 1 is stuck
	}
	run(t, s)

	// catch-up (1, 2), first retry (1, 2), then only 2 until its work is gone.
	for i, want := range []int64{1, 2, 1, 2, 2, 2} {
		if id := waitCall(t, h); id != want {
			t.Fatalf("run %d = namespace %d, want %d", i+1, id, want)
		}
	}
	select {
	case id := <-h.ran:
		t.Fatalf("namespace %d ran after the backlog was gone", id)
	case <-time.After(80 * time.Millisecond):
	}
}
