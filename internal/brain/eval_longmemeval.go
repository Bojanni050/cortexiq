package brain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// This file measures retrieval on LongMemEval: does recall bring back the
// sessions that hold the evidence, and does asking for more results (the
// candidate set of depth=deep) bring back ones the normal limit misses? No
// language model is involved, so a run costs embeddings only. It says nothing
// about answer quality, and nothing about the follow-up instructions that
// depth=deep adds for the calling agent.

// lmeChunkBytes keeps a stored chunk under maxContentLen.
const lmeChunkBytes = 9000

// LongMemEvalTurn is one message of a haystack session.
type LongMemEvalTurn struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// LongMemEvalItem is one instance of the official release. The gold answer is
// deliberately not decoded: retrieval is scored against the evidence sessions.
type LongMemEvalItem struct {
	QuestionID         string              `json:"question_id"`
	QuestionType       string              `json:"question_type"`
	Question           string              `json:"question"`
	AnswerSessionIDs   []string            `json:"answer_session_ids"`
	HaystackSessionIDs []string            `json:"haystack_session_ids"`
	HaystackDates      []string            `json:"haystack_dates"`
	HaystackSessions   [][]LongMemEvalTurn `json:"haystack_sessions"`
}

// scorable reports whether the item has evidence that retrieval can be scored
// against. Abstention questions (suffix _abs) ask about things that never
// happened, so the paper skips them for retrieval too.
func (it LongMemEvalItem) scorable() bool {
	return !strings.HasSuffix(it.QuestionID, "_abs") && len(it.AnswerSessionIDs) > 0
}

// ReadLongMemEval streams the items of a release file (a JSON array) to keep,
// one at a time: the S file is a few hundred megabytes. It stops early once
// max items are selected (0 means all). An empty types list selects every
// question type. Items that cannot be scored are not selected.
func ReadLongMemEval(r io.Reader, types []string, max int) ([]LongMemEvalItem, error) {
	dec := json.NewDecoder(r)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('[') {
		return nil, fmt.Errorf("not a LongMemEval file: expected a JSON array")
	}
	var items []LongMemEvalItem
	for dec.More() {
		var it LongMemEvalItem
		if err := dec.Decode(&it); err != nil {
			return nil, fmt.Errorf("item %d: %w", len(items)+1, err)
		}
		if !it.scorable() || (len(types) > 0 && !slices.Contains(types, it.QuestionType)) {
			continue
		}
		if it.QuestionID == "" || it.Question == "" || len(it.HaystackSessions) != len(it.HaystackSessionIDs) {
			return nil, fmt.Errorf("item %q: question_id, question and one id per haystack session are required", it.QuestionID)
		}
		items = append(items, it)
		if max > 0 && len(items) == max {
			break
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("no scorable items of the requested types")
	}
	return items, nil
}

// lmeChunks renders a session as one or more memories, each headed by its date.
// It splits between turns where it can and inside a turn only when one turn is
// larger than a whole chunk.
func lmeChunks(date string, turns []LongMemEvalTurn, max int) []string {
	header := "[Conversation on " + date + "]\n"
	room := max - len(header)
	var chunks []string
	var sb strings.Builder
	flush := func() {
		if body := strings.TrimSpace(sb.String()); body != "" {
			chunks = append(chunks, header+body)
		}
		sb.Reset()
	}
	for _, t := range turns {
		line := t.Role + ": " + t.Content + "\n"
		if sb.Len()+len(line) > room {
			flush()
		}
		for len(line) > room {
			cut := room
			for cut > 0 && !utf8.RuneStart(line[cut]) {
				cut--
			}
			chunks = append(chunks, header+line[:cut])
			line = line[cut:]
		}
		sb.WriteString(line)
	}
	flush()
	return chunks
}

// LongMemEvalOptions controls EvalLongMemEval.
type LongMemEvalOptions struct {
	// Limits are the result counts to compare, ascending (default 10 and 30:
	// the normal recall limit and what depth=deep makes of it). Each limit is
	// a separate recall, because the top of a ranking can change with it.
	Limits []int
	// Concurrency is the number of items evaluated at once (default 4).
	Concurrency int
	// Keep leaves the temporary namespaces in place.
	Keep bool
	// Progress, when set, is called after every item.
	Progress func(done, total int, outcome LongMemEvalOutcome)
}

// LongMemEvalHit is what one recall of one item found.
type LongMemEvalHit struct {
	Limit int `json:"limit"`
	// Found is how many of the evidence sessions had at least one memory among
	// the results.
	Found int `json:"found"`
}

// LongMemEvalOutcome is how one item did.
type LongMemEvalOutcome struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Evidence int              `json:"evidence_sessions"`
	Sessions int              `json:"sessions"`
	Skipped  int              `json:"skipped_chunks,omitempty"`
	Hits     []LongMemEvalHit `json:"hits,omitempty"`
	Error    string           `json:"error,omitempty"`
}

// LongMemEvalStats are the scores of one group of items at one limit.
type LongMemEvalStats struct {
	Limit int `json:"limit"`
	// Any is the share of items with at least one evidence session found, All
	// the share with every one found. All is what a multi-session or temporal
	// question needs.
	Any float64 `json:"any"`
	All float64 `json:"all"`
}

// LongMemEvalGroup is the scores of one question type.
type LongMemEvalGroup struct {
	Items int                `json:"items"`
	Stats []LongMemEvalStats `json:"stats"`
	// Gained counts items where the largest limit found more evidence sessions
	// than the smallest one, Lost the reverse.
	Gained int `json:"gained"`
	Lost   int `json:"lost"`
}

// LongMemEvalReport is the result of a run.
type LongMemEvalReport struct {
	Model    string                      `json:"model"`
	Limits   []int                       `json:"limits"`
	Failed   int                         `json:"failed"`
	Overall  LongMemEvalGroup            `json:"overall"`
	Types    map[string]LongMemEvalGroup `json:"types"`
	Outcomes []LongMemEvalOutcome        `json:"outcomes"`
}

// ScoreLongMemEval aggregates outcomes. Failed items are counted apart and not
// scored: a network error is not a retrieval miss.
func ScoreLongMemEval(outcomes []LongMemEvalOutcome, limits []int) LongMemEvalReport {
	rep := LongMemEvalReport{Limits: limits, Types: map[string]LongMemEvalGroup{}, Outcomes: outcomes}
	byType := map[string][]LongMemEvalOutcome{}
	var scored []LongMemEvalOutcome
	for _, o := range outcomes {
		if o.Error != "" {
			rep.Failed++
			continue
		}
		scored = append(scored, o)
		byType[o.Type] = append(byType[o.Type], o)
	}
	rep.Overall = lmeGroup(scored, limits)
	for t, outs := range byType {
		rep.Types[t] = lmeGroup(outs, limits)
	}
	return rep
}

func lmeGroup(outs []LongMemEvalOutcome, limits []int) LongMemEvalGroup {
	g := LongMemEvalGroup{Items: len(outs)}
	for i, limit := range limits {
		s := LongMemEvalStats{Limit: limit}
		for _, o := range outs {
			if o.Hits[i].Found > 0 {
				s.Any++
			}
			if o.Hits[i].Found == o.Evidence {
				s.All++
			}
		}
		if len(outs) > 0 {
			s.Any /= float64(len(outs))
			s.All /= float64(len(outs))
		}
		g.Stats = append(g.Stats, s)
	}
	for _, o := range outs {
		switch first, last := o.Hits[0].Found, o.Hits[len(o.Hits)-1].Found; {
		case last > first:
			g.Gained++
		case last < first:
			g.Lost++
		}
	}
	return g
}

// EvalLongMemEval stores each item's haystack in its own temporary namespace
// under /eval/, asks the question at every limit and removes the namespace.
//
// Recall gets an open knowledge-time window. The haystack is years old while
// the memories are stored today, so the time wording of a question ("last
// week") must not be read relative to now, and an as_of at the question date
// would hide everything that was just stored.
func (b *Brain) EvalLongMemEval(ctx context.Context, items []LongMemEvalItem, opts LongMemEvalOptions) (LongMemEvalReport, error) {
	limits := slices.Clone(opts.Limits)
	if len(limits) == 0 {
		limits = []int{10, 30}
	}
	slices.Sort(limits)
	if limits[0] <= 0 || limits[len(limits)-1] > 100 {
		return LongMemEvalReport{}, fmt.Errorf("limits must be between 1 and 100")
	}
	workers := opts.Concurrency
	if workers <= 0 {
		workers = 4
	}

	run := time.Now().UTC().Format("20060102t150405")
	outcomes := make([]LongMemEvalOutcome, len(items))
	next := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	done := 0
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range next {
				slug := fmt.Sprintf("%slme-%s-%d", evalNamespacePrefix, run, i)
				outcomes[i] = b.evalLongMemEvalItem(ctx, slug, items[i], limits, opts.Keep)
				if opts.Progress != nil {
					mu.Lock()
					done++
					opts.Progress(done, len(items), outcomes[i])
					mu.Unlock()
				}
			}
		}()
	}
	for i := range items {
		if ctx.Err() != nil {
			break
		}
		next <- i
	}
	close(next)
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return LongMemEvalReport{}, err
	}

	rep := ScoreLongMemEval(outcomes, limits)
	rep.Model = b.embedder.Model()
	return rep, nil
}

func (b *Brain) evalLongMemEvalItem(ctx context.Context, slug string, it LongMemEvalItem, limits []int, keep bool) LongMemEvalOutcome {
	evidence := map[string]bool{}
	for _, id := range it.AnswerSessionIDs {
		evidence[id] = true
	}
	out := LongMemEvalOutcome{ID: it.QuestionID, Type: it.QuestionType, Evidence: len(evidence), Sessions: len(it.HaystackSessions)}
	fail := func(err error) LongMemEvalOutcome {
		out.Error = err.Error()
		return out
	}

	if _, err := b.CreateNamespace(ctx, slug, "longmemeval "+it.QuestionID, "temporary namespace of 'eval longmemeval'"); err != nil {
		return fail(err)
	}
	if !keep {
		defer func() { _ = b.deleteEvalNamespace(context.WithoutCancel(ctx), slug) }()
	}

	sessionOf := map[int64]string{}
	for i, turns := range it.HaystackSessions {
		date := ""
		if i < len(it.HaystackDates) {
			date = it.HaystackDates[i]
		}
		var occurred *time.Time
		if t, err := time.Parse("2006/01/02 (Mon) 15:04", date); err == nil {
			occurred = &t
		}
		for _, chunk := range lmeChunks(date, turns, lmeChunkBytes) {
			id, err := b.Remember(ctx, slug, chunk, occurred)
			switch {
			// A refusal of one chunk by a write gate is part of what the
			// system would remember, not a reason to drop the item.
			case errors.Is(err, ErrWriteFiltered), errors.Is(err, ErrSocialCloser):
				out.Skipped++
			case err != nil:
				return fail(fmt.Errorf("store session %s: %w", it.HaystackSessionIDs[i], err))
			default:
				sessionOf[id] = it.HaystackSessionIDs[i]
			}
		}
	}

	from, to := time.Unix(0, 0).UTC(), time.Now().AddDate(1, 0, 0).UTC()
	for _, limit := range limits {
		res, err := b.RecallWith(ctx, []string{slug}, it.Question, limit, RecallOptions{
			KnownFrom: &from, KnownTo: &to, Types: []string{RecordEpisode},
		})
		if err != nil {
			return fail(fmt.Errorf("recall at %d: %w", limit, err))
		}
		found := map[string]bool{}
		for _, r := range res {
			if r.EpisodeID == nil {
				continue
			}
			if s := sessionOf[*r.EpisodeID]; evidence[s] {
				found[s] = true
			}
		}
		out.Hits = append(out.Hits, LongMemEvalHit{Limit: limit, Found: len(found)})
	}
	return out
}
