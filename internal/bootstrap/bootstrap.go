// Modifications copyright (c) 2026 Bojan van der Heide
package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/config"
	"github.com/Bojanni050/cortexiq/internal/db"
	"github.com/Bojanni050/cortexiq/internal/embedder"
	"github.com/Bojanni050/cortexiq/internal/llmreg"
	"github.com/Bojanni050/cortexiq/internal/modelprice"
	"github.com/Bojanni050/cortexiq/internal/oauth"
	"github.com/Bojanni050/cortexiq/internal/queries"
	"github.com/Bojanni050/cortexiq/internal/reasoner"
	"github.com/Bojanni050/cortexiq/internal/reranker"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Context holds all initialized services.
type Context struct {
	Config *config.Config
	Brain  *brain.Brain
	Pool   *pgxpool.Pool
	Logger *slog.Logger
	Auth   *auth.Set
	// OAuth is the MCP authorization server. It reports Enabled() false when the
	// deployment did not configure it, in which case the MCP listener keeps
	// using the static tokens only.
	OAuth *oauth.Server
	// Prices is the cost table refresher. The dashboard writes the rates it is
	// given and republishes them through this instance.
	Prices *modelprice.Refresher
	// Registry stores dashboard-configured LLM providers and bindings, encrypting
	// provider keys at rest when CORTEXIQ_ENCRYPTION_KEY is configured.
	Registry *llmreg.Store

	// embedder is the raw (uncached) embedder, kept for the start-up warm-up.
	embedder embedder.Embedder
	// reasoner and queries are shared by the brains of every memoryspace.
	reasoner reasoner.Reasoner
	queries  *queries.Queries

	// Memoryspace names the memoryspace this context serves; "" is the default
	// one, which is also the only context that holds the others.
	Memoryspace string
	spacesMu    sync.Mutex
	spaces      map[string]*openSpace

	// warmOnce makes sure the warm-up runs at most once per process, however
	// many servers call it.
	warmOnce sync.Once

	// bindingsMu guards bindingsSig, the fingerprint of the model bindings this
	// process has applied. ReloadModelBindings compares against it so a run that
	// finds nothing changed leaves the running models untouched.
	bindingsMu  sync.Mutex
	bindingsSig string

	// gate holds the models of a memoryspace to its account's limit; nil in the
	// default memoryspace.
	gate llmGate
}

// llmGate is asked before every call to a language model and can refuse it.
type llmGate = func(context.Context) error

// MustNew panics on bootstrap failure.
func MustNew(ctx context.Context) *Context {
	bc, err := New(ctx)
	if err != nil {
		panic(fmt.Sprintf("bootstrap failed: %v", err))
	}
	return bc
}

// New initializes all services: database, embedder, reasoner, queries, brain.
func New(ctx context.Context) (*Context, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}

	logger := buildLogger(cfg)

	tokenSet, err := auth.ParseSet(cfg.APITokens, cfg.APIToken)
	if err != nil {
		return nil, fmt.Errorf("api tokens: %w", err)
	}
	if names := tokenSet.LegacyNamespaces(); len(names) > 0 {
		logger.Warn("CORTEXIQ_API_TOKENS still sets a namespace allowlist, which is no longer enforced; these tokens can reach every namespace - remove the \"namespaces\" field",
			"tokens", names)
	}

	pool, err := db.Open(ctx, cfg.StoreDSN, cfg.EmbeddingModel, cfg.VectorDim)
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}

	emb, err := buildEmbedder(cfg)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("build embedder: %w", err)
	}

	// Tokens made while running live in the main database.
	tokenSet.UseStore(auth.NewStore(pool))

	// Wrap embedder with pgx-backed cache
	cachedEmb := embedder.NewCached(emb, pool)

	reas, err := buildReasoner(cfg)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("build reasoner: %w", err)
	}

	encKey, err := llmreg.ParseKey(cfg.EncryptionKey)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("CORTEXIQ_ENCRYPTION_KEY: %w", err)
	}
	registry, err := llmreg.NewStoreWithKey(pool, encKey)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("init provider registry: %w", err)
	}

	// Prices come from the providers' own catalogues. The old
	// CORTEXIQ_MODEL_PRICES table had drifted away from the models actually in
	// use, so the cost estimate was silently counting nothing.
	priceSources := []modelprice.Source{{
		Name:    "configured provider",
		BaseURL: cfg.OpenAIBaseURL,
		APIKey:  cfg.OpenAIAPIKey,
	}}
	if providers, err := registry.Providers(ctx); err != nil {
		logger.Warn("model prices: cannot list providers", "err", err)
	} else {
		for _, p := range providers {
			priceSources = append(priceSources, modelprice.Source{
				Name:    p.Name,
				BaseURL: p.BaseURL,
				APIKey:  p.APIKey,
			})
		}
	}
	// WithoutCancel: the refresher outlives a start-up context that the caller
	// may cancel once it has what it needs, but still stops with the process.
	prices := modelprice.NewRefresher(logger, priceSources)
	// Rates entered in the dashboard are the fallback for models no catalogue
	// prices. They live in the database because the dashboard process is not
	// necessarily this one, so a save is read back here rather than signalled.
	prices.SetManualPrices(registry)
	prices.Start(context.WithoutCancel(ctx))

	q, err := queries.New()
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("load queries: %w", err)
	}

	// Custom write-ignore patterns are a process-wide setting (not per-namespace
	// yet); they are compiled once here and installed before the brain serves
	// any write.
	if cfg.WriteIgnorePatterns != "" {
		var patterns []string
		for _, p := range strings.FieldsFunc(cfg.WriteIgnorePatterns, func(r rune) bool {
			return r == '\n' || r == ','
		}) {
			if p = strings.TrimSpace(p); p != "" {
				patterns = append(patterns, p)
			}
		}
		if len(patterns) > 0 {
			brain.SetWriteIgnorePatterns(patterns)
		}
	}

	br, err := newBrain(ctx, cfg, logger, pool, cachedEmb, reas, q, nil)
	if err != nil {
		pool.Close()
		return nil, err
	}

	// A model chosen in the dashboard is a row, and a row has to be read again
	// after a restart or it lasts only as long as the process that accepted it.
	// The database therefore wins over the environment at startup, exactly as it
	// does when the change is made live.
	bindingsSig, _, err := applyModelBindings(ctx, registry, br, cfg, "", nil)
	if err != nil {
		pool.Close()
		return nil, err
	}

	return &Context{
		bindingsSig: bindingsSig,
		Config:      cfg,
		Brain:       br,
		Pool:        pool,
		Logger:      logger,
		Auth:        tokenSet,
		Registry:    registry,
		// Prices is the refresher this process already runs, handed to the
		// dashboard so a saved rate is republished here without a restart.
		Prices: prices,
		OAuth: oauth.NewServer(oauth.Config{
			Issuer:        cfg.OAuthIssuer,
			Resource:      cfg.OAuthResource,
			AdminPassword: cfg.OAuthAdminPassword,
			SessionSecret: cfg.OAuthSessionSecret,
			Logger:        logger,
		}, pool),
		embedder: emb,
		reasoner: reas,
		queries:  q,
	}, nil
}

// newBrain builds the brain of one memoryspace on its own database.
func newBrain(ctx context.Context, cfg *config.Config, logger *slog.Logger, pool *pgxpool.Pool, cachedEmb embedder.Embedder, reas reasoner.Reasoner, q *queries.Queries, gate llmGate) (*brain.Brain, error) {
	window, err := time.ParseDuration(cfg.ConsolidationWindow)
	if err != nil {
		return nil, fmt.Errorf("parse consolidation window: %w", err)
	}

	protectedTags, err := brain.NormalizeTags(cfg.DecayProtectedTags)
	if err != nil {
		return nil, fmt.Errorf("CORTEXIQ_DECAY_PROTECTED_TAGS: %w", err)
	}

	rerank := reranker.NewHTTP(cfg.RerankerBaseURL, cfg.RerankerAPIKey, cfg.RerankerModel)

	br, err := brain.New(pool, cachedEmb, reas, q, brain.Config{
		BatchSize:                      cfg.ConsolidationBatchSize,
		SimilarityThreshold:            cfg.ConsolidationSimilarityThreshold,
		DedupThreshold:                 cfg.ConsolidationDedupThreshold,
		DedupReviewThreshold:           cfg.ConsolidationDedupReviewThreshold,
		DedupCandidates:                cfg.ConsolidationDedupCandidates,
		CandidateCap:                   cfg.ConsolidationCandidateCap,
		LexicalFloor:                   cfg.ConsolidationLexicalFloor,
		Window:                         window,
		DecaySplit:                     cfg.DecaySplit,
		RRFK:                           cfg.RRFK,
		TriageLog:                      cfg.TriageLog,
		DecayFactor:                    cfg.DecayFactor,
		ExpiryThreshold:                cfg.ExpiryThreshold,
		DecayProtectedTags:             protectedTags,
		ContradictionReviewThreshold:   cfg.ContradictionReviewThreshold,
		HypothesisAutoConfirmThreshold: cfg.HypothesisAutoConfirmThreshold,
		HypothesisAutoRejectThreshold:  cfg.HypothesisAutoRejectThreshold,
		HypothesisAutoPropose:          cfg.HypothesisAutoPropose,
		HypothesisMaxProposals:         cfg.HypothesisMaxProposals,
		HypothesisLapseDays:            cfg.HypothesisLapseDays,
		RelationshipBatchSize:          cfg.RelationshipBatchSize,
		MaxLLMCallsPerRun:              cfg.MaxLLMCallsPerRun,
		HybridRecall:                   cfg.HybridRecall,
		GraphRecall:                    cfg.GraphRecall,
		GraphRoute:                     cfg.GraphRoute,
		GraphWeightTopic:               cfg.GraphWeightTopic,
		GraphWeightRelational:          cfg.GraphWeightRelational,
		GraphPPR:                       cfg.GraphPPR,
		GraphPPRUnion:                  cfg.GraphPPRUnion,
		RouteRecall:                    cfg.RouteRecall,
		TemporalRecall:                 cfg.TemporalRecall,
		TemporalArm:                    cfg.TemporalArm,
		MinRecallSimilarity:            cfg.RecallMinSimilarity,
		RecencyWeight:                  cfg.RecallRecencyWeight,
		RecencyHalfLife:                cfg.RecallRecencyHalfLife,
		ImportanceWeight:               cfg.RecallImportanceWeight,
		MMRLambda:                      cfg.RecallMMRLambda,
		Reranker:                       rerank,
		RerankCandidates:               cfg.RerankCandidates,
		MinEpisodeLength:               cfg.ExtractionMinChars,
		SocialFilter:                   cfg.SocialFilter,
		WriteFilter:                    cfg.WriteFilter,
		WriteFilterRedactSecrets:       cfg.WriteFilterRedactSecrets,
	})
	if err != nil {
		return nil, fmt.Errorf("build brain: %w", err)
	}

	// Retractions made before migration 00043 have no value key, and a
	// rejection without one blocks nothing. Key them now. Idempotent, so a
	// failure is logged and retried at the next start rather than stopping the
	// server: the rest of the memory works without it, but say so loudly.
	if n, err := br.BackfillValueKeys(ctx); err != nil {
		logger.Error("backfill of retraction value keys failed; old rejections do not block yet", "error", err)
	} else if n > 0 {
		logger.Info("keyed old retractions", "count", n)
	}

	// Triage is optional and served by its own, cheaper model: it decides whether
	// a cluster of episodes is worth extracting at all. Anything wrong with this
	// client must not stop the brain from running, because triage failing open
	// (everything durable) is always a safe degradation — but a bad model name
	// would fail on every run, so a construction error still stops startup.
	if cfg.TriageModel != "" {
		triage, err := reasoner.NewOpenAI(cfg.OpenAIBaseURL, cfg.OpenAIAPIKey, cfg.TriageModel, triageTokens(cfg), true)
		if err != nil {
			return nil, fmt.Errorf("build triage reasoner: %w", err)
		}
		br.SetTriage(triage.WithLimitEnv(triageLimitEnv).WithGate(gate))
	}

	// The critic argues the other side of a hypothesis. It is built from its own
	// model (and optionally its own endpoint) so it can be a genuinely different
	// model; with no CriticModel it stays unset and the brain reuses the
	// reasoner, which the log reports as not independent.
	if cfg.CriticModel != "" {
		baseURL, apiKey := cfg.CriticBaseURL, cfg.CriticAPIKey
		if baseURL == "" {
			baseURL = cfg.OpenAIBaseURL
		}
		if apiKey == "" {
			apiKey = cfg.OpenAIAPIKey
		}
		critic, err := reasoner.NewOpenAI(baseURL, apiKey, cfg.CriticModel, cfg.ReasonerMaxTokens, cfg.ReasonerJSONMode)
		if err != nil {
			return nil, fmt.Errorf("build critic reasoner: %w", err)
		}
		br.SetCritic(critic.WithGate(gate), cfg.CriticModel)
		logger.Info("counter-hypotheses use an independent critic model", "model", cfg.CriticModel)
	} else {
		logger.Warn("no critic model configured: counter-hypotheses are written by the reasoner itself, which is not independent")
	}

	return br, nil
}

// embedWarmupText is embedded once at start-up; only the call matters, not the
// text, so a fixed short string is enough.
const embedWarmupText = "cortexiq embedder warm-up"

// embedWarmupTimeout bounds that call, so an unreachable backend cannot keep a
// goroutine alive forever.
const embedWarmupTimeout = 30 * time.Second

// WarmEmbedder pulls the embedding model into memory at start-up instead of
// during the first recall: loading it costs ~1.8s against ~5ms once warm, and a
// background prefetch (as agent plugins do) otherwise pays that on the user's
// first question after a long idle period.
//
// It runs in the background, at most once per process, and never fails the
// caller: recall reports backend problems itself, with a better context.
func (c *Context) WarmEmbedder(ctx context.Context) {
	if c == nil || c.embedder == nil {
		return
	}
	c.warmOnce.Do(func() {
		go func() {
			warmCtx, cancel := context.WithTimeout(ctx, embedWarmupTimeout)
			defer cancel()
			start := time.Now()
			if _, err := c.embedder.Embed(warmCtx, embedWarmupText); err != nil {
				c.Logger.Warn("embedder warm-up failed; the first recall will pay for it", "err", err)
				return
			}
			c.Logger.Info("embedder warm", "took", time.Since(start).String())
		}()
	})
}

// Close releases all resources.
func (c *Context) Close() error {
	var errs []string
	c.closeMemoryspaces()
	if c.Brain != nil {
		c.Brain.Close()
	}
	if len(errs) > 0 {
		return fmt.Errorf("close errors: %s", strings.Join(errs, "; "))
	}
	return nil
}

func loadConfig() (*config.Config, error) {
	filename := os.Getenv(config.ConfigEnvVar)
	if filename == "" {
		filename = ".env"
	}
	return config.NewFromFile(filename)
}

func buildLogger(cfg *config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{}

	switch cfg.LogLevel {
	case "debug":
		opts.Level = slog.LevelDebug
	case "info":
		opts.Level = slog.LevelInfo
	case "warn":
		opts.Level = slog.LevelWarn
	case "error":
		opts.Level = slog.LevelError
	default:
		opts.Level = slog.LevelInfo
	}

	if cfg.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stdout, opts))
}

func buildEmbedder(cfg *config.Config) (embedder.Embedder, error) {
	baseURL, apiKey := cfg.OpenAIBaseURL, cfg.OpenAIAPIKey
	if cfg.EmbeddingBaseURL != "" {
		baseURL = cfg.EmbeddingBaseURL
	}
	if cfg.EmbeddingAPIKey != "" {
		apiKey = cfg.EmbeddingAPIKey
	}
	return embedder.NewOpenAI(
		baseURL,
		apiKey,
		cfg.EmbeddingModel,
		cfg.VectorDim,
	)
}

// triageMaxTokens bounds the cheap classifier's answer: a verdict and one short
// sentence. Anything longer is a model that ignored the schema.
const triageMaxTokens = 200

const triageLimitEnv = "CORTEXIQ_TRIAGE_MAX_TOKENS"

// triageTokens is the configured triage cap, falling back to the built-in
// default when the setting is absent or not positive.
func triageTokens(cfg *config.Config) int {
	if cfg.TriageMaxTokens > 0 {
		return cfg.TriageMaxTokens
	}
	return triageMaxTokens
}

func buildReasoner(cfg *config.Config) (reasoner.Reasoner, error) {
	return reasoner.NewOpenAI(
		cfg.OpenAIBaseURL,
		cfg.OpenAIAPIKey,
		cfg.ReasonerModel,
		cfg.ReasonerMaxTokens,
		cfg.ReasonerJSONMode,
	)
}

// applyModelBindings points the brain at the models the dashboard stored. Only
// the purposes that can change under a running process are applied; embedding and
// reranker are deliberately left to their startup configuration.
//
// It returns a fingerprint of what it read. When that equals last nothing is
// applied and applied is false, so a caller that polls does not rebuild the
// clients (and race the readers of the old ones) for a binding that has not
// moved. Pass "" to apply unconditionally.
func applyModelBindings(ctx context.Context, reg *llmreg.Store, br *brain.Brain, cfg *config.Config, last string, gate llmGate) (sig string, applied bool, err error) {
	bindings, err := reg.Bindings(ctx)
	if err != nil {
		return "", false, fmt.Errorf("load model bindings: %w", err)
	}
	if len(bindings) == 0 {
		return "", false, nil
	}
	providers, err := reg.Providers(ctx)
	if err != nil {
		return "", false, fmt.Errorf("load providers: %w", err)
	}
	bySlug := make(map[string]llmreg.Provider, len(providers))
	for _, p := range providers {
		bySlug[p.Slug] = p
	}
	sig = bindingsFingerprint(bindings, bySlug)
	if sig == last {
		return sig, false, nil
	}
	for purpose, b := range bindings {
		if purpose != llmreg.PurposeReasoner && purpose != llmreg.PurposeTriage && purpose != llmreg.PurposeCritic {
			continue
		}
		p, ok := bySlug[b.Provider]
		if !ok {
			return "", false, fmt.Errorf("model binding for %s names provider %q, which does not exist", purpose, b.Provider)
		}
		maxTokens := cfg.ReasonerMaxTokens
		jsonMode := cfg.ReasonerJSONMode
		if purpose == llmreg.PurposeTriage {
			// Triage always asks for JSON: it is a single short verdict, and the
			// environment path builds it that way too.
			maxTokens = triageTokens(cfg)
			jsonMode = true
		}
		// JSON mode follows the deployment's setting, exactly as the environment
		// path does. Forcing it here made every call through a dashboard binding
		// ask for response_format=json_object even on a model that answers with a
		// wrapper object or, worse, spends its whole budget reasoning and returns
		// an empty message — neither of which the parser could read.
		client, err := reasoner.NewOpenAI(p.BaseURL, p.APIKey, b.Model, maxTokens, jsonMode)
		if err != nil {
			return "", false, fmt.Errorf("build %s model %q: %w", purpose, b.Model, err)
		}
		switch purpose {
		case llmreg.PurposeTriage:
			br.SetTriage(client.WithLimitEnv(triageLimitEnv).WithGate(gate))
		case llmreg.PurposeCritic:
			br.SetCritic(client.WithGate(gate), b.Model)
		default:
			br.SetReasoner(client.WithGate(gate))
		}
	}
	return sig, true, nil
}

// bindingsFingerprint identifies the bindings that applyModelBindings acts on,
// together with the endpoint and key of the provider each one names, so a
// rotated key or a changed base URL counts as a change like a new model does.
// The key is compared in memory only; it is never logged.
func bindingsFingerprint(bindings map[string]llmreg.Binding, bySlug map[string]llmreg.Provider) string {
	purposes := make([]string, 0, len(bindings))
	for purpose := range bindings {
		if purpose == llmreg.PurposeReasoner || purpose == llmreg.PurposeTriage || purpose == llmreg.PurposeCritic {
			purposes = append(purposes, purpose)
		}
	}
	sort.Strings(purposes)
	var sb strings.Builder
	for _, purpose := range purposes {
		b := bindings[purpose]
		p := bySlug[b.Provider]
		fmt.Fprintf(&sb, "%s\x1f%s\x1f%s\x1f%s\x1f%s\x1e", purpose, b.Provider, b.Model, p.BaseURL, p.APIKey)
	}
	return sb.String()
}

// ReloadModelBindings applies the model choices stored in the database to this
// process when they differ from what it runs. The dashboard swaps the models of
// its own process the moment a binding is saved, but the process that
// consolidates is a different one and would otherwise keep the old model until
// it restarted — which is how a retired provider kept being called after the
// switch. It reports whether anything changed.
//
// Embedding and reranker stay as they are: they cannot change under a running
// instance. A binding that was cleared in the dashboard keeps the model the
// process already runs until the next restart.
func (c *Context) ReloadModelBindings(ctx context.Context) (bool, error) {
	c.bindingsMu.Lock()
	defer c.bindingsMu.Unlock()
	reg := c.Registry
	if reg == nil {
		reg = llmreg.NewStore(c.Pool)
	}
	sig, applied, err := applyModelBindings(ctx, reg, c.Brain, c.Config, c.bindingsSig, c.gate)
	if err != nil {
		return false, err
	}
	c.bindingsSig = sig
	return applied, nil
}
