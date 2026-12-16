// Modifications copyright (c) 2026 Bojan van der Heide
package config

import (
	"os"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

// Config keys are read from CORTEXIQ_* environment variables; CORTEXIQCONFIG
// names the .env file to load.
const (
	EnvPrefix    = "CORTEXIQ_"
	ConfigEnvVar = "CORTEXIQCONFIG"
)

type Config struct {
	// Store (PostgreSQL only)
	StoreDSN      string `env:"CORTEXIQ_POSTGRES_DSN,required"`
	VectorDim     int    `env:"CORTEXIQ_VECTOR_DIM,required"`
	MaxResultSize int    `env:"CORTEXIQ_MAX_RESULT_SIZE,required"`

	// OpenAI (embeddings + reasoning)
	OpenAIAPIKey   string `env:"CORTEXIQ_OPENAI_API_KEY,required"`
	OpenAIBaseURL  string `env:"CORTEXIQ_OPENAI_BASE_URL,required"`
	EmbeddingModel string `env:"CORTEXIQ_EMBEDDING_MODEL,required"`
	ReasonerModel  string `env:"CORTEXIQ_REASONER_MODEL,required"`
	// TriageModel, when set, is a cheaper model that decides whether a cluster of
	// episodes is worth extracting at all. Empty disables triage and every
	// episode goes to the extractor, as before.
	TriageModel string `env:"CORTEXIQ_TRIAGE_MODEL" envDefault:""`

	// CriticModel formulates the counter-hypothesis for a belief. It should be a
	// different model than the reasoner: a model asked to argue against a claim
	// it just produced tends to agree with itself. Empty falls back to the
	// reasoner, and the hypothesis log then records independent=false so the
	// argument is never mistaken for an outside check.
	CriticModel   string `env:"CORTEXIQ_CRITIC_MODEL" envDefault:""`
	CriticBaseURL string `env:"CORTEXIQ_CRITIC_BASE_URL" envDefault:""`
	CriticAPIKey  string `env:"CORTEXIQ_CRITIC_API_KEY" envDefault:""`

	// Reasoner request tuning. MaxTokens caps output tokens per call (0 =
	// unlimited); it guards against verbose/reasoning models running on. It must
	// cover the model's reasoning tokens as well as its answer: a reasoning model
	// that is capped below what it thinks returns an empty message, which reads
	// as a parse error and costs a call. JSONMode requests a native JSON response
	// (response_format=json_object) where the provider/model supports it.
	ReasonerMaxTokens int  `env:"CORTEXIQ_REASONER_MAX_TOKENS" envDefault:"8192"`
	ReasonerJSONMode  bool `env:"CORTEXIQ_REASONER_JSON_MODE" envDefault:"false"`

	// TriageMaxTokens caps the triage verdict, separately from the reasoner: a
	// verdict is one short sentence, so the default stays small. A reasoning model
	// bound to triage (e.g. gpt-5-nano) spends it on thoughts and answers nothing;
	// raise this (try 1024) or bind a non-reasoning model.
	TriageMaxTokens int `env:"CORTEXIQ_TRIAGE_MAX_TOKENS" envDefault:"200"`

	// The cost estimate reads its prices from the provider catalogue, so there
	// is no price table to configure here any more.

	// Optional overrides so embeddings can use a different endpoint (e.g. a local
	// Ollama) than the reasoner. Fall back to the OpenAI settings above when empty.
	// The `envDefault:""` is what keeps them optional: config parsing runs with
	// RequiredIfNoDef, so a field with no default would otherwise be required —
	// which is exactly what made the server refuse to start without them.
	EmbeddingBaseURL string `env:"CORTEXIQ_EMBEDDING_BASE_URL" envDefault:""`
	EmbeddingAPIKey  string `env:"CORTEXIQ_EMBEDDING_API_KEY" envDefault:""`

	// Memory
	ContextTTL time.Duration `env:"CORTEXIQ_CONTEXT_TTL,required"`

	// Server
	// APIToken, when set, is required as a Bearer token on the dashboard API
	// (/api/v1). Empty keeps the API open. `envDefault:""` keeps it optional.
	APIToken string `env:"CORTEXIQ_API_TOKEN" envDefault:""`
	// APITokens is a JSON array of {name, token, scope} that is added to
	// APIToken: "rw" (default) or "ro" per caller.
	APITokens string `env:"CORTEXIQ_API_TOKENS" envDefault:""`
	// EncryptionKey is an optional 32-byte key (64 hex chars or base64) used to
	// encrypt dashboard-configured provider API keys in Postgres. Empty leaves
	// new keys unencrypted and keeps existing plaintext rows readable.
	EncryptionKey string `env:"CORTEXIQ_ENCRYPTION_KEY" envDefault:""`
	// MetricsSource is the /metrics URL of the process that runs consolidation
	// and answers MCP traffic. The split production deployment serves the
	// dashboard from its own process, whose Prometheus registry stays empty of
	// those counters; setting this makes the metrics page read them where they
	// are recorded. Empty keeps the dashboard's local registry.
	MetricsSource string `env:"CORTEXIQ_METRICS_SOURCE" envDefault:""`
	// WriteWorker drains the deferred write queue in this process. Both server
	// processes may run one: the claim statement skips rows another worker holds,
	// so they cannot collide, and whichever is up keeps the queue moving.
	WriteWorker bool `env:"CORTEXIQ_WRITE_WORKER" envDefault:"true"`
	// WriteWorkerRetention is how long a finished write job stays readable before
	// it is pruned. A week is long enough to answer "what happened to my write?".
	WriteWorkerRetention time.Duration `env:"CORTEXIQ_WRITE_JOB_RETENTION" envDefault:"168h"`
	// OAuth 2.1 authorization server for the MCP endpoint. It is disabled unless
	// both the issuer and the admin password are set: a half-configured
	// authorization server is worse than none, so the MCP endpoint then keeps
	// accepting only the static tokens above.
	//
	// Issuer is the public origin (https://cortexiq.example.com, no trailing
	// slash). Resource is the audience tokens are bound to and defaults to
	// Issuer + "/mcp".
	OAuthIssuer        string `env:"CORTEXIQ_OAUTH_ISSUER" envDefault:""`
	OAuthResource      string `env:"CORTEXIQ_OAUTH_RESOURCE" envDefault:""`
	OAuthAdminPassword string `env:"CORTEXIQ_OAUTH_ADMIN_PASSWORD" envDefault:""`
	// OAuthSessionSecret signs the consent-page cookie. Empty derives a key from
	// the admin password, which survives restarts without extra configuration.
	OAuthSessionSecret string `env:"CORTEXIQ_OAUTH_SESSION_SECRET" envDefault:""`

	// Signing in to the dashboard with a link sent by e-mail. It is on when the
	// host, the password, the sender and the public URL are all set.
	PublicURL    string `env:"CORTEXIQ_PUBLIC_URL" envDefault:""`
	SMTPHost     string `env:"CORTEXIQ_SMTP_HOST" envDefault:""`
	SMTPPort     int    `env:"CORTEXIQ_SMTP_PORT" envDefault:"465"`
	SMTPUsername string `env:"CORTEXIQ_SMTP_USERNAME" envDefault:""` // empty uses SMTPFrom
	SMTPPassword string `env:"CORTEXIQ_SMTP_PASSWORD" envDefault:""`
	SMTPFrom     string `env:"CORTEXIQ_SMTP_FROM" envDefault:""`
	// SignupOpen lets anyone with an e-mail address make an account. It needs
	// the sign-in by e-mail above.
	SignupOpen bool   `env:"CORTEXIQ_SIGNUP_OPEN" envDefault:"false"`
	HTTPAddr   string `env:"CORTEXIQ_HTTP_ADDR,required"`
	LogLevel   string `env:"CORTEXIQ_LOG_LEVEL,required"`
	LogFormat  string `env:"CORTEXIQ_LOG_FORMAT,required"`

	// Consolidation
	ConsolidationBatchSize           int     `env:"CORTEXIQ_CONSOLIDATION_BATCH_SIZE" envDefault:"100"`
	ConsolidationSimilarityThreshold float64 `env:"CORTEXIQ_CONSOLIDATION_SIMILARITY_THRESHOLD" envDefault:"0.85"`
	ConsolidationDedupThreshold      float64 `env:"CORTEXIQ_CONSOLIDATION_DEDUP_THRESHOLD" envDefault:"0.85"`
	// From this similarity up to the dedup threshold the LLM decides whether a new
	// fact is a rewording/translation of its nearest neighbour (0 = off).
	ConsolidationDedupReviewThreshold float64 `env:"CORTEXIQ_CONSOLIDATION_DEDUP_REVIEW_THRESHOLD" envDefault:"0.80"`
	// ConsolidationDedupCandidates is how many nearest facts a new fact is weighed
	// against: one neighbour is not enough when it is a generic statement that
	// hides the real duplicate behind it. 0 uses the default (5).
	ConsolidationDedupCandidates int `env:"CORTEXIQ_DEDUP_CANDIDATES" envDefault:"5"`
	// ConsolidationCandidateCap is how many episodes a lexical arm (character
	// trigrams) may add to a cluster on top of everything the similarity
	// threshold selects, so a twin that misses the threshold still reaches the
	// extractor in the same call. 0 keeps threshold-only clustering (the original
	// behaviour). Extras widen the fact-to-episode provenance, so keep it small.
	ConsolidationCandidateCap int `env:"CORTEXIQ_CONSOLIDATION_CANDIDATE_CAP" envDefault:"0"`
	// ConsolidationLexicalFloor is the lowest trigram Jaccard score the lexical
	// arm may add. Without it the arm pads every cluster to the cap. 0.2 sits above
	// 95% of unrelated pairs and below the twins the arm exists to find (0.25 and
	// up on eval/dedup_pairs.jsonl); see docs/QUALITY_EVALUATION.md.
	ConsolidationLexicalFloor float64 `env:"CORTEXIQ_CONSOLIDATION_LEXICAL_FLOOR" envDefault:"0.2"`
	ConsolidationWindow       string  `env:"CORTEXIQ_CONSOLIDATION_WINDOW" envDefault:"168h"`
	// CleanupSweep folds duplicate entity spellings that need no judgement —
	// those that differ only in capitals or by a leading "the" — in the
	// background, so the Clean-up screen only has the questions left that a
	// person has to answer. Off leaves every merge to that screen.
	CleanupSweep bool `env:"CORTEXIQ_CLEANUP_SWEEP" envDefault:"true"`
	// CleanupSweepInterval is how often that pass runs. The first one waits a few
	// minutes after start, so a restart does not front-load merges into a boot.
	CleanupSweepInterval time.Duration `env:"CORTEXIQ_CLEANUP_SWEEP_INTERVAL" envDefault:"6h"`
	// ExtractionMinChars is the shortest episode the extractor may read facts
	// from. Below it an episode states nothing — one token, a greeting, a clipped
	// acknowledgement — and the extractor reads a claim into it that nobody made.
	// 0 disables the filter.
	ExtractionMinChars int `env:"CORTEXIQ_EXTRACTION_MIN_CHARS" envDefault:"24"`
	// SocialFilter refuses writes that say nothing — a greeting, thanks, an
	// acknowledgement — instead of storing them as episodes. Length is not the
	// test (ExtractionMinChars covers that): "prima, dank je wel, tot morgen" is
	// long enough to look like content. Off stores every write again.
	SocialFilter bool `env:"CORTEXIQ_SOCIAL_FILTER" envDefault:"true"`
	// WriteFilter is the pre-write gate in front of every write path: "warn"
	// (default, store but report the reasons), "off" (no filtering) or "strict"
	// (reject secrets and terminal/stack-trace output). It runs before the
	// embedding call, so a rejected write costs nothing.
	WriteFilter string `env:"CORTEXIQ_WRITE_FILTER" envDefault:"warn"`
	// WriteFilterRedactSecrets, in warn mode, stores the redacted form of a
	// write that contains a secret instead of the original, so the secret never
	// reaches the database even when the write is allowed through.
	WriteFilterRedactSecrets bool `env:"CORTEXIQ_WRITE_FILTER_REDACT_SECRETS" envDefault:"true"`
	// WriteIgnorePatterns is a newline- or comma-separated list of regex
	// patterns. A write whose content matches any of them is rejected in strict
	// mode and warned about in warn mode. Matched case-insensitively.
	WriteIgnorePatterns string `env:"CORTEXIQ_WRITE_IGNORE_PATTERNS" envDefault:""`
	// HybridRecall adds full-text search to recall (fused with the vector ranking).
	HybridRecall bool `env:"CORTEXIQ_HYBRID_RECALL" envDefault:"true"`
	// GraphRecall adds a graph arm to fact recall: facts about an entity the query
	// names and about its direct neighbours in the relationship graph, fused with
	// the vector and keyword arms. Requires HybridRecall. Off until measured.
	GraphRecall bool `env:"CORTEXIQ_GRAPH_RECALL" envDefault:"false"`
	// GraphRoute runs the graph arm on every recall and weighs it by the shape of
	// the question instead of switching it on or off: GraphWeightRelational for a
	// question that names two entities or asks how things connect, GraphWeightTopic
	// for the rest. Requires HybridRecall. Off until measured with `eval graph`.
	GraphRoute            bool    `env:"CORTEXIQ_GRAPH_ROUTE" envDefault:"false"`
	GraphWeightTopic      float64 `env:"CORTEXIQ_GRAPH_WEIGHT_TOPIC" envDefault:"0.1"`
	GraphWeightRelational float64 `env:"CORTEXIQ_GRAPH_WEIGHT_RELATIONAL" envDefault:"0.5"`
	// GraphPPR makes the graph arm walk the relationship graph with personalized
	// PageRank instead of expanding one hop. Needs GraphRecall or GraphRoute. Off
	// until measured with `eval graph` on eval/multihop_queries.jsonl.
	GraphPPR bool `env:"CORTEXIQ_GRAPH_PPR" envDefault:"false"`
	// GraphPPRUnion runs the one-hop expansion as well and appends the walk's extra
	// facts, instead of replacing the one-hop result. Only with GraphPPR.
	GraphPPRUnion bool `env:"CORTEXIQ_GRAPH_PPR_UNION" envDefault:"false"`
	// RouteRecall lets recall look at failures and goals too when no types are
	// given and the query's wording points to them ("what did we try that failed",
	// "what is the goal"). It only ever widens a recall. Off until measured.
	RouteRecall bool `env:"CORTEXIQ_ROUTE_RECALL" envDefault:"false"`
	// TemporalRecall parses supported NL/EN calendar phrases in recall queries.
	TemporalRecall bool `env:"CORTEXIQ_TEMPORAL_RECALL" envDefault:"true"`
	// TemporalArm adds a time-ordered arm when recall has an explicit time window.
	TemporalArm bool `env:"CORTEXIQ_TEMPORAL_ARM" envDefault:"true"`
	// RecallMinSimilarity drops vector-only recall results below this cosine
	// similarity (results confirmed by keyword search always stay). 0 = off. The
	// right value depends on the embedding model: measure relevant vs irrelevant
	// queries first (bge-m3 separates around 0.40).
	RecallMinSimilarity float32 `env:"CORTEXIQ_RECALL_MIN_SIMILARITY" envDefault:"0"`
	// RecallRecencyWeight (0..1) lets recall prefer newer results: a very old
	// result keeps 1-weight of its score. 0 = off (default, ranking unchanged).
	RecallRecencyWeight float64 `env:"CORTEXIQ_RECALL_RECENCY_WEIGHT" envDefault:"0"`
	// RecallRecencyHalfLife is the age at which half of the recency effect is gone.
	RecallRecencyHalfLife time.Duration `env:"CORTEXIQ_RECALL_RECENCY_HALFLIFE" envDefault:"168h"`
	// RecallImportanceWeight (0..1) lets recall prefer memories marked important
	// when they were remembered: importance 0 keeps 1-weight of the score,
	// importance 1 keeps all of it. 0 = off (default, ranking unchanged).
	RecallImportanceWeight float64 `env:"CORTEXIQ_RECALL_IMPORTANCE_WEIGHT" envDefault:"0"`
	// RecallMMRLambda (0..1) controls Maximal Marginal Relevance diversification
	// of recall results. 0 disables MMR (default, ranking unchanged): results
	// stay in pure relevance order. 1 maximises diversity: each new result is
	// picked for being different from what is already selected. 0.5 balances
	// relevance and diversity. MMR runs after RRF fusion and reranking, before
	// recency/importance boosts, so those still reorder the diversified list.
	RecallMMRLambda float64 `env:"CORTEXIQ_RECALL_MMR_LAMBDA" envDefault:"0"`
	// RerankerBaseURL is a Cohere-compatible /rerank endpoint (Jina, SiliconFlow,
	// Llama.cpp, Ollama). Used only when RerankerModel is set.
	RerankerBaseURL string `env:"CORTEXIQ_RERANKER_BASE_URL" envDefault:""`
	// RerankerAPIKey authenticates against the reranker endpoint.
	RerankerAPIKey string `env:"CORTEXIQ_RERANKER_API_KEY" envDefault:""`
	// RerankerModel is the cross-encoder that re-scores fused candidates, after
	// reciprocal rank fusion and before recency and importance. Empty = off, so
	// a deployment without a reranker keeps the previous ranking exactly.
	RerankerModel string `env:"CORTEXIQ_RERANKER_MODEL" envDefault:""`
	// RerankCandidates caps how many fused candidates are sent to the cross-
	// encoder; the rest keep their fused order behind them. 0 uses 100.
	RerankCandidates int `env:"CORTEXIQ_RERANK_CANDIDATES" envDefault:"100"`
	// RelationshipBatchSize facts are sent per relationship-extraction LLM call.
	// Keep it modest: the reply must fit in CORTEXIQ_REASONER_MAX_TOKENS.
	RelationshipBatchSize int `env:"CORTEXIQ_RELATIONSHIP_BATCH_SIZE" envDefault:"5"`
	// MaxLLMCallsPerRun hard-limits reasoner API calls in one namespace
	// consolidation. 0 disables the limit.
	MaxLLMCallsPerRun int `env:"CORTEXIQ_MAX_LLM_CALLS_PER_RUN" envDefault:"0"`
	// DecaySplit makes disuse lower a fact's strength instead of its confidence.
	DecaySplit      bool    `env:"CORTEXIQ_DECAY_SPLIT" envDefault:"false"`
	DecayFactor     float64 `env:"CORTEXIQ_DECAY_FACTOR" envDefault:"0.95"`
	ExpiryThreshold float32 `env:"CORTEXIQ_EXPIRY_THRESHOLD" envDefault:"0.1"`
	// DecayProtectedTags lists tags (comma separated) whose facts the decay sweep
	// skips: they neither fade nor expire from disuse. Empty = nothing protected.
	DecayProtectedTags []string `env:"CORTEXIQ_DECAY_PROTECTED_TAGS" envSeparator:"," envDefault:""`
	// ContradictionReviewThreshold: a new fact that is at least this similar to an
	// older fact with the same entity and property is first reviewed as a possible
	// rewording instead of a contradiction. 0 = off. 0.85 matches the dedup review.
	ContradictionReviewThreshold float64 `env:"CORTEXIQ_CONTRADICTION_REVIEW_THRESHOLD" envDefault:"0"`
	// RRFK is the rank-fusion constant for recall. 60 is the paper's default;
	// measure with `cortexiq eval recall --rrf-k 20,60,100` before changing it.
	RRFK int `env:"CORTEXIQ_RRF_K" envDefault:"60"`
	// TriageLog logs every triage verdict (never the episode text). Off by default.
	TriageLog                      bool    `env:"CORTEXIQ_TRIAGE_LOG" envDefault:"false"`
	HypothesisAutoConfirmThreshold float32 `env:"CORTEXIQ_HYPOTHESIS_AUTO_CONFIRM_THRESHOLD" envDefault:"0.9"`
	HypothesisAutoRejectThreshold  float32 `env:"CORTEXIQ_HYPOTHESIS_AUTO_REJECT_THRESHOLD" envDefault:"0.9"`
	// HypothesisAutoPropose lets the consolidator propose its own hypotheses from
	// new facts (method "inferred", never auto-confirmed). Off by default because
	// it costs one reasoner call plus one critic call per proposal.
	HypothesisAutoPropose  bool `env:"CORTEXIQ_HYPOTHESIS_AUTO_PROPOSE" envDefault:"false"`
	HypothesisMaxProposals int  `env:"CORTEXIQ_HYPOTHESIS_MAX_PROPOSALS" envDefault:"2"`
	// HypothesisLapseDays sets aside open hypotheses after this many days
	// without progress (a change of status). 0 = off.
	HypothesisLapseDays int `env:"CORTEXIQ_HYPOTHESIS_LAPSE_DAYS" envDefault:"0"`
}

// NewFromFile loads filename into the process environment (if it exists) and
// parses the configuration from it.
func NewFromFile(filename string) (*Config, error) {
	if _, err := os.Stat(filename); err == nil {
		if err := godotenv.Load(filename); err != nil {
			return nil, err
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}

	cfg := &Config{}
	opts := env.Options{
		RequiredIfNoDef: true,
	}
	if err := env.ParseWithOptions(cfg, opts); err != nil {
		return nil, err
	}
	return cfg, nil
}
