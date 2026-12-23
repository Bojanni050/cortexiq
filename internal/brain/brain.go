// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Bojanni050/cortexiq/internal/embedder"
	"github.com/Bojanni050/cortexiq/internal/queries"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
	"github.com/Bojanni050/cortexiq/internal/reranker"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrNamespaceNotFound = fmt.Errorf("brain: namespace not found — call create_namespace first")
	ErrEpisodeNotFound   = fmt.Errorf("brain: episode not found")
	ErrFactNotFound      = fmt.Errorf("brain: fact not found")
	ErrEmptyContent      = fmt.Errorf("brain: content cannot be empty")
	ErrContentTooLong    = fmt.Errorf("brain: content exceeds maximum length")
	ErrInvalidPath       = fmt.Errorf("brain: namespace path must start with / and contain valid segments (lowercase alphanumeric, hyphens, underscores)")
	// ErrSocialCloser means the write was refused because it says nothing worth
	// remembering (a greeting, thanks, an acknowledgement). Callers report it as
	// skipped, not as a failure: nothing is wrong with the request, the content
	// just is not a memory.
	ErrSocialCloser = fmt.Errorf("brain: content is only a greeting, thanks or acknowledgement — nothing to remember")

	pathSegmentRe         = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)
	ErrNamespacesRequired = fmt.Errorf("brain: at least one namespace is required")
	maxContentLen         = 10000
)

const (
	DefaultLimit = 100
	MaxLimit     = 1000
)

// Pagination controls offset-based pagination for list queries.
type Pagination struct {
	Offset int `json:"offset"`
	Limit  int `json:"limit"`
}

// Sanitize applies defaults and enforces bounds.
func (p Pagination) Sanitize() Pagination {
	if p.Limit <= 0 {
		p.Limit = DefaultLimit
	}
	if p.Limit > MaxLimit {
		p.Limit = MaxLimit
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	return p
}

// countWhere counts the rows a list query would return without paging. table
// and where are built next to the list query they mirror and never contain
// caller input. A Count* function that drifts from its List* sibling makes the
// API report a wrong total, so keep the two clauses together.
func (b *Brain) countWhere(ctx context.Context, table, where string, args ...any) (int, error) {
	query := "SELECT count(*) FROM " + table
	if where != "" {
		query += " WHERE " + where
	}
	var n int
	if err := b.pool.QueryRow(ctx, query, args...).Scan(&n); err != nil {
		return 0, fmt.Errorf("count %s: %w", table, err)
	}
	return n, nil
}

type Config struct {
	BatchSize           int
	SimilarityThreshold float64
	DedupThreshold      float64
	// DedupReviewThreshold: from this similarity up to DedupThreshold a new fact is
	// compared by the LLM with its nearest neighbour. 0 disables the review.
	DedupReviewThreshold float64
	// ContradictionReviewThreshold: when a new fact has the same entity and property
	// as an older one and the two are at least this similar (cosine), the LLM is
	// first asked whether the new one is only a rewording; if so, nothing is
	// superseded. 0 (the default) disables the review.
	ContradictionReviewThreshold float64
	// DedupCandidates is how many nearest facts a new fact is weighed against
	// before it is stored as new. 0 uses the default (5).
	DedupCandidates int
	// CandidateCap is how many episodes the lexical (trigram) arm may add to a
	// cluster on top of everything the cosine threshold already selects. 0 keeps
	// threshold-only clustering. See clusterMembers.
	CandidateCap int
	// LexicalFloor is the lowest trigram score the lexical arm may add; 0 adds
	// anything that shares a trigram.
	LexicalFloor    float64
	Window          time.Duration
	DecayFactor     float64
	ExpiryThreshold float32
	// DecayProtectedTags: facts carrying any of these tags are skipped by the
	// decay sweep (no fading, no expiry from disuse). Empty protects nothing.
	DecayProtectedTags []string
	// RRFK is the reciprocal-rank-fusion constant used to merge the recall arms.
	// 0 keeps the default (60). It is process-wide; see SetRRFK.
	RRFK int
	// TriageLog writes one log line per triage call: the verdict, the reason, how
	// many episodes and how long it took. Never the episode text. Triage fails
	// open and leaves no other trace, so this is how to tell it is working.
	TriageLog bool
	// DecaySplit moves decay off confidence and onto a separate strength. With it
	// on, a fact that nobody observes or recalls loses strength, not confidence,
	// and expires on strength. Off (the default) keeps the old behaviour: one
	// number for both. See docs/design-decay-split.md.
	DecaySplit                     bool
	HypothesisAutoConfirmThreshold float32
	HypothesisAutoRejectThreshold  float32
	// HypothesisAutoPropose lets the consolidator propose testable beliefs from
	// the facts it just extracted, with method "inferred". Off by default: it
	// spends a reasoner call plus a critic call per proposal, and a deployment
	// that wants memory to have opinions should say so.
	HypothesisAutoPropose bool
	// HypothesisLapseDays sets aside open hypotheses that have made no progress
	// for this many days. Zero switches it off.
	HypothesisLapseDays int
	// factMission and patternMission are per namespace only, so they have no
	// process-wide setting; namespaceRunConfig fills them.
	factMission    string
	patternMission string
	// HypothesisMaxProposals caps proposals per namespace per run. Zero means two.
	HypothesisMaxProposals int
	// RelationshipBatchSize is how many facts go into one relationship-extraction call.
	RelationshipBatchSize int
	// MaxLLMCallsPerRun hard-limits reasoner calls during one consolidation run.
	// Zero disables the limit.
	MaxLLMCallsPerRun int
	// HybridRecall adds full-text search to recall and fuses it with the vector ranking.
	HybridRecall bool
	// GraphRecall adds a third arm to fact recall: facts about an entity the query
	// names, and about that entity's direct neighbours in the relationship graph.
	// It needs HybridRecall (it is fused with the other arms) and is off by default
	// until it has been measured.
	GraphRecall bool
	// GraphRoute runs the graph arm on every recall and weighs it by the shape of
	// the question (see graphArmWeight): full weight for a relational question,
	// GraphWeightTopic for a topical one. Needs HybridRecall. Off by default until
	// measured; it replaces the all-or-nothing GraphRecall switch.
	GraphRoute            bool
	GraphWeightTopic      float64
	GraphWeightRelational float64
	// GraphPPR swaps the graph arm's one-hop expansion for a personalized PageRank
	// over the relationship graph (see ppr.go), so facts two or three relationships
	// from a named entity can rank. The arm keeps its name and its weight; it only
	// changes which facts it proposes. Needs the graph arm (GraphRecall or
	// GraphRoute). Off by default until measured with `eval graph`.
	GraphPPR bool
	// GraphPPRUnion keeps the one-hop expansion and adds what the PageRank walk
	// reaches beyond it: the one-hop facts keep their order and the walk's extra
	// facts follow. Only has effect with GraphPPR. Off by default until measured.
	GraphPPRUnion bool
	// RouteRecall widens a recall that names no types with failures and/or goals
	// when the query's wording points to them (see routeTypes). Off by default
	// until it has been measured.
	RouteRecall bool
	// TemporalRecall enables deterministic date-phrase parsing in recall queries.
	TemporalRecall bool
	// TemporalArm adds a time-ordered recall arm when a time window is active.
	TemporalArm bool
	// MinRecallSimilarity is the minimum cosine similarity for a result that was only
	// found by the vector search. 0 disables the cutoff. Model dependent.
	MinRecallSimilarity float32
	// RecencyWeight (0..1) is how much of a result's score recency can take away:
	// a very old result keeps 1-RecencyWeight of its score. 0 disables recency.
	RecencyWeight float64
	// RecencyHalfLife is the age at which half of that recency effect has worn off.
	RecencyHalfLife time.Duration
	// ImportanceWeight (0..1) is how much of a result's score importance can take
	// away: importance 0 keeps 1-ImportanceWeight of it, importance 1 keeps all.
	// 0 disables importance weighting.
	ImportanceWeight float64
	// MMRLambda (0..1) controls Maximal Marginal Relevance diversification of
	// recall results. 0 disables MMR (default): results stay in pure relevance
	// order. 1 maximises diversity. 0.5 balances relevance and diversity. MMR
	// runs after RRF fusion and reranking, before recency/importance boosts.
	MMRLambda float64
	// Reranker re-scores fused candidates against the query with a cross-
	// encoder, after fusion and before recency and importance. nil = off, so a
	// deployment without a reranker keeps the previous ranking exactly.
	Reranker reranker.Reranker
	// RerankCandidates caps how many fused candidates are re-scored; the rest
	// keep their fused order behind them. 0 uses 100.
	RerankCandidates int
	// MinEpisodeLength is the shortest episode worth extracting facts from,
	// measured in runes after trimming spaces. Below it an episode states nothing
	// — one token, a greeting, a clipped acknowledgement — and the extractor
	// reads a claim into it that nobody made. 0 disables the filter.
	MinEpisodeLength int
	// SocialFilter refuses a Remember whose content is nothing but a greeting,
	// thanks or acknowledgement (see socialCloser). Such a write is not a memory:
	// it would cost an embedding, give the extractor a claim nobody made and show
	// up in recall as noise. It returns ErrSocialCloser and stores nothing.
	SocialFilter bool
	// WriteFilter is the pre-write gate in front of every write path (MCP, HTTP,
	// CLI): "off" (default, no filtering), "warn" (store but report reasons) or
	// "strict" (reject secrets and terminal/stack-trace output). See
	// write_filter.go.
	WriteFilter string
	// WriteFilterRedactSecrets, in warn mode, stores the redacted form of a
	// write that contains a secret instead of the original. Off (default)
	// stores the original and only reports the warning.
	WriteFilterRedactSecrets bool
}

const defaultRelationshipBatchSize = 5

// defaultMinEpisodeLength keeps one-word episodes ("2", "gedaan") away from the
// extractor while leaving a short real memory ("CortexIQ draait op poort 9090")
// alone.
const defaultMinEpisodeLength = 24

func DefaultConfig() Config {
	return Config{
		BatchSize:                      100,
		SimilarityThreshold:            0.85,
		DedupThreshold:                 0.85,
		DedupReviewThreshold:           0.80,
		DedupCandidates:                defaultDedupCandidates,
		Window:                         7 * 24 * time.Hour,
		DecayFactor:                    0.95,
		ExpiryThreshold:                0.1,
		HypothesisAutoConfirmThreshold: 0.9,
		HypothesisAutoRejectThreshold:  0.9,
		HypothesisMaxProposals:         2,
		RelationshipBatchSize:          defaultRelationshipBatchSize,
		MinEpisodeLength:               defaultMinEpisodeLength,
		SocialFilter:                   true,
		WriteFilter:                    WriteFilterOff,
		HybridRecall:                   true,
	}
}

type Brain struct {
	pool     *pgxpool.Pool
	embedder embedder.Embedder
	reasoner reasoner.Reasoner
	// critic argues the other side of a hypothesis. It is a separate slot
	// because a model that grades its own homework is not a check: independence
	// is the feature, not the model. Unset means the reasoner is reused, and
	// the log says so.
	critic      reasoner.Reasoner
	criticModel string
	triage      TriageReasoner
	queries     *queries.Queries
	config      Config

	// The consolidator runs in another goroutine in the same process (or in a
	// sibling process for the stdio server). These channels let it react to new
	// episodes and to a schedule changed from the dashboard without polling.
	episodeMu       sync.Mutex
	episodeNS       map[int64]struct{}
	episodeSignal   chan struct{}
	scheduleChanged chan struct{}
	// runNow carries a manual "run a round now" request into the scheduler.
	runNow chan struct{}
	// writeWake wakes the write worker the moment a job is queued in this
	// process. The poll in RunWriteWorker covers jobs another process queued.
	writeWake chan struct{}
	// writeGate, when set, can refuse a new memory; see SetWriteGate.
	writeGate func(context.Context) error

	// mmMu guards mmRefreshing, the set of mental models this process is
	// currently synthesizing. It keeps the consolidation sweep and a manual
	// refresh from paying for the same LLM call twice; across processes the
	// worst case is a duplicate synthesis, not a lost one.
	mmMu         sync.Mutex
	mmRefreshing map[int64]struct{}

	// relFailMu guards relFails: how many runs in a row the relationship stage
	// failed on the same leading batch with an answer it could not read. It is
	// in memory on purpose — a restart is exactly when a fresh attempt is
	// cheap, and a persisted counter would need a migration for something that
	// only exists to stop an unreadable answer from blocking a namespace
	// forever.
	relFailMu sync.Mutex
	relFails  map[relBatchKey]int
}

// relBatchKey identifies the batch a relationship failure is counted against:
// the namespace and the first fact id in it. The checkpoint only moves forward,
// so a key can never come back once the checkpoint has passed it.
type relBatchKey struct {
	nsID   int64
	factID int64
}

// TriageReasoner classifies a cluster of episodes before the extractor reads
// it. It is kept as its own small interface, rather than another method on
// Reasoner, because it is served by a cheaper model and may be absent.
type TriageReasoner interface {
	Triage(ctx context.Context, texts []string) (*reasoner.TriageResult, error)
}

// SetTriage installs the cheap classifier that runs before extraction. It is
// called once at startup, before the server takes work; leaving it unset keeps
// consolidation exactly as it was.
func (b *Brain) SetTriage(t TriageReasoner) { b.triage = t }

// SetReasoner swaps the model behind consolidation without a restart. The
// budget wrapper is applied again, so a runtime swap cannot escape the
// per-run call limit.
func (b *Brain) SetReasoner(r reasoner.Reasoner) { b.reasoner = budgetReasoner{inner: r} }

// SetCritic installs the model that formulates counter-hypotheses. model is
// recorded in the log so an argument can be traced back to the model that made
// it; an empty model means the reasoner is being reused, which is not
// independent and is reported as such.
func (b *Brain) SetCritic(r reasoner.Reasoner, model string) {
	b.critic = budgetReasoner{inner: r}
	b.criticModel = model
}

func New(pool *pgxpool.Pool, e embedder.Embedder, r reasoner.Reasoner, q *queries.Queries, cfg Config) (*Brain, error) {
	if pool == nil {
		return nil, fmt.Errorf("brain: pool is required")
	}
	if cfg.RRFK > 0 {
		SetRRFK(cfg.RRFK)
	}
	if e == nil {
		return nil, fmt.Errorf("brain: embedder is required")
	}
	if r == nil {
		return nil, fmt.Errorf("brain: reasoner is required")
	}
	if q == nil {
		return nil, fmt.Errorf("brain: queries is required")
	}
	return &Brain{
		pool:     pool,
		embedder: e,
		reasoner: budgetReasoner{inner: r},
		queries:  q,
		config:   cfg,

		episodeSignal:   make(chan struct{}, 1),
		writeWake:       make(chan struct{}, 1),
		scheduleChanged: make(chan struct{}, 1),
		runNow:          make(chan struct{}, 1),
		mmRefreshing:    make(map[int64]struct{}),
	}, nil
}

func (b *Brain) Close() {
	b.pool.Close()
}

func validateContent(content string) error {
	if content == "" {
		return ErrEmptyContent
	}
	if len(content) > maxContentLen {
		return ErrContentTooLong
	}
	return nil
}

func validatePath(path string) error {
	if path == "" || path == "/" {
		return nil
	}
	if !strings.HasPrefix(path, "/") {
		return ErrInvalidPath
	}
	segments := splitPath(path)
	for _, seg := range segments {
		if !pathSegmentRe.MatchString(seg) {
			return ErrInvalidPath
		}
	}
	return nil
}

// splitPath splits a path into its segments.
// "/" → [], "/foo/bar" → ["foo", "bar"]
func splitPath(path string) []string {
	path = strings.TrimPrefix(path, "/")
	path = strings.TrimSuffix(path, "/")
	if path == "" {
		return nil
	}
	return strings.Split(path, "/")
}

// escapeLikePattern escapes PostgreSQL LIKE meta-characters so the input
// is matched as a literal. Use with `ESCAPE '\'` in the query.
var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func escapeLikePattern(s string) string {
	return likeEscaper.Replace(s)
}

// likePatternForDescendants builds a LIKE prefix for slug descendant lookup.
func likePatternForDescendants(path string) string {
	return escapeLikePattern(path) + "/%"
}

// nonNilIDs returns ids unchanged, or an empty slice when ids is nil. The array
// columns in the schema are NOT NULL, and pgx sends a nil slice as NULL, so an
// insert with no ids must pass an empty array instead of nil.
func nonNilIDs(ids []int64) []int64 {
	if ids == nil {
		return []int64{}
	}
	return ids
}

// resolveNamespaceID returns the namespace ID for an exact path.
// Returns ErrNamespaceNotFound if no matching namespace exists.
func (b *Brain) resolveNamespaceID(ctx context.Context, path string) (int64, error) {
	var id int64
	err := b.pool.QueryRow(ctx,
		"SELECT id FROM namespaces WHERE slug = $1", path,
	).Scan(&id)
	if err != nil {
		return 0, ErrNamespaceNotFound
	}
	return id, nil
}

// NamespaceIDByPath resolves exactly one path to its own namespace ID, without
// descendants. Use it when a row is filed under a namespace: ResolveNamespaceIDs
// answers "/" with every namespace, and taking its first element would file the
// row under an arbitrary one.
func (b *Brain) NamespaceIDByPath(ctx context.Context, path string) (int64, error) {
	if err := validatePath(path); err != nil {
		return 0, err
	}
	return b.resolveNamespaceID(ctx, path)
}

// ResolveNamespaceIDs resolves a list of paths to namespace IDs.
// Each path matches itself and all descendants. For "/", returns all IDs.
// Returns ErrNamespacesRequired if paths is empty.
func (b *Brain) ResolveNamespaceIDs(ctx context.Context, paths []string) ([]int64, error) {
	return b.resolveNamespaceIDs(ctx, paths)
}

// resolveNamespaceIDs resolves a list of paths to namespace IDs.
// Each path matches itself and all descendants.
func (b *Brain) resolveNamespaceIDs(ctx context.Context, paths []string) ([]int64, error) {
	if len(paths) == 0 {
		return nil, ErrNamespacesRequired
	}

	var allIDs []int64
	seen := make(map[int64]bool)

	for _, p := range paths {
		if err := validatePath(p); err != nil {
			return nil, fmt.Errorf("namespace %q: %w", p, err)
		}
		expanded, err := b.resolveNamespaceIDWithDescendants(ctx, p)
		if err != nil {
			return nil, fmt.Errorf("namespace %q: %w", p, err)
		}
		for _, id := range expanded {
			if !seen[id] {
				seen[id] = true
				allIDs = append(allIDs, id)
			}
		}
	}

	if len(allIDs) == 0 {
		// Return non-nil empty slice so downstream query helpers fail closed.
		return []int64{}, nil
	}
	return allIDs, nil
}

// resolveNamespaceIDWithDescendants returns IDs for the exact path plus all descendants.
// For "/", returns all namespace IDs.
func (b *Brain) resolveNamespaceIDWithDescendants(ctx context.Context, path string) ([]int64, error) {
	if path == "/" {
		rows, err := b.pool.Query(ctx, "SELECT id FROM namespaces")
		if err != nil {
			return nil, fmt.Errorf("resolve all namespaces: %w", err)
		}
		defer rows.Close()

		var ids []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				return nil, fmt.Errorf("scan namespace: %w", err)
			}
			ids = append(ids, id)
		}
		return ids, rows.Err()
	}

	// Slug segments allow `_` (see pathSegmentRe), which is a LIKE wildcard
	// in PostgreSQL. Escape it so `/foo_bar` only matches its own descendants,
	// not `/fooXbar/...` for any X.
	rows, err := b.pool.Query(ctx,
		`SELECT id FROM namespaces WHERE slug = $1 OR slug LIKE $2 ESCAPE '\'`,
		path, likePatternForDescendants(path),
	)
	if err != nil {
		return nil, fmt.Errorf("resolve namespace descendants: %w", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan namespace: %w", err)
		}
		ids = append(ids, id)
	}

	if len(ids) == 0 {
		return nil, ErrNamespaceNotFound
	}

	return ids, rows.Err()
}

func (b *Brain) Health(ctx context.Context) error {
	return b.pool.Ping(ctx)
}

func (b *Brain) Ready(ctx context.Context) error {
	_, err := b.pool.Exec(ctx, "SELECT 1 FROM consolidation_progress LIMIT 0")
	if err != nil {
		return fmt.Errorf("ready: %w", err)
	}
	return b.pool.Ping(ctx)
}

// Reasoner returns the brain's reasoner. It is exposed so callers outside the
// brain package (benchmark judge, reflect helpers) can use the same LLM.
func (b *Brain) Reasoner() reasoner.Reasoner {
	return b.reasoner
}
