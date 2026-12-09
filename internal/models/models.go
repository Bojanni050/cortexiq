// Modifications copyright (c) 2026 Bojan van der Heide
// Package models defines domain structs for pgx scanning.
// Every field tag matches the PostgreSQL column name exactly.
package models

import (
	"encoding/json"
	"time"

	"github.com/pgvector/pgvector-go"
)

// Namespace owns memory.
type Namespace struct {
	ID          int64     `db:"id" json:"id"`
	Slug        string    `db:"slug" json:"slug"`
	Name        string    `db:"name" json:"name"`
	Description string    `db:"description" json:"description"`
	CreatedAt   time.Time `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time `db:"updated_at" json:"updated_at"`
}

// NamespaceConfig holds the per-namespace configuration overrides. Overrides is
// a JSON object of key/value pairs; every key is optional and a namespace
// without a row inherits the global default.
type NamespaceConfig struct {
	NamespaceID int64          `db:"namespace_id" json:"namespace_id"`
	Overrides   map[string]any `db:"overrides" json:"overrides"`
	UpdatedAt   time.Time      `db:"updated_at" json:"updated_at"`
}

// NamespaceConfigResponse is what the API returns for one namespace: the
// effective configuration (defaults merged with the overrides of the namespace
// and its ancestors, nearest ancestor winning) plus the namespace's own
// overrides, so a UI can show both what applies and what is set locally.
type NamespaceConfigResponse struct {
	NamespaceID int64          `json:"namespace_id"`
	Slug        string         `json:"slug"`
	Effective   map[string]any `json:"effective"`
	Overrides   map[string]any `json:"overrides"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// Episode is an immutable, append-only raw event.
type Episode struct {
	ID             int64           `db:"id"`
	NamespaceID    int64           `db:"namespace_id"`
	Content        string          `db:"content"`
	Embedding      pgvector.Vector `db:"embedding"`
	EmbeddingModel string          `db:"embedding_model"`
	OccurredAt     time.Time       `db:"occurred_at"`
	CreatedAt      time.Time       `db:"created_at"`
	DeletedAt      *time.Time      `db:"deleted_at"`
	Tags           []string        `db:"tags"`
	// ExternalRefs is only filled by GetEpisode and ListEpisodesByRef.
	ExternalRefs []string `db:"external_refs"`
}

// Fact is a belief derived from episodes.
type Fact struct {
	ID             int64           `db:"id"`
	NamespaceID    int64           `db:"namespace_id"`
	Content        string          `db:"content"`
	Embedding      pgvector.Vector `db:"embedding"`
	EmbeddingModel string          `db:"embedding_model"`
	Confidence     float32         `db:"confidence"`
	Entity         *string         `db:"entity"`
	Property       *string         `db:"property"`
	Value          *string         `db:"value"`
	ValidFrom      *time.Time      `db:"valid_from"`
	ValidUntil     *time.Time      `db:"valid_until"`
	CreatedAt      time.Time       `db:"created_at"`
	UpdatedAt      time.Time       `db:"updated_at"`
	DeletedAt      *time.Time      `db:"deleted_at"`
	Tags           []string        `db:"tags"`
}

// Contradiction records a conflict between two facts about the same entity and property.
type Contradiction struct {
	ID          int64      `db:"id" json:"id"`
	NamespaceID int64      `db:"namespace_id" json:"namespace_id"`
	OldFactID   int64      `db:"old_fact_id" json:"old_fact_id"`
	NewFactID   int64      `db:"new_fact_id" json:"new_fact_id"`
	Entity      string     `db:"entity" json:"entity"`
	Property    string     `db:"property" json:"property"`
	OldValue    string     `db:"old_value" json:"old_value"`
	NewValue    string     `db:"new_value" json:"new_value"`
	Confidence  float32    `db:"confidence" json:"confidence"`
	Method      string     `db:"method" json:"method"`
	Resolved    bool       `db:"resolved" json:"resolved"`
	Resolution  *string    `db:"resolution" json:"resolution"`
	ResolvedAt  *time.Time `db:"resolved_at" json:"resolved_at"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`

	// The facts behind each side, resolved on read so the dashboard never has
	// to guess from a paged fact list. Empty means the fact is gone for good;
	// the id and the extracted value still stand.
	OldFactContent string `db:"-" json:"old_fact_content,omitempty"`
	NewFactContent string `db:"-" json:"new_fact_content,omitempty"`
}

// FactSource links a fact to the episodes that support it.
type FactSource struct {
	FactID    int64 `db:"fact_id"`
	EpisodeID int64 `db:"episode_id"`
}

// Relationship is an extracted entity edge.
type Relationship struct {
	ID           int64  `db:"id"`
	NamespaceID  int64  `db:"namespace_id"`
	FromEntity   string `db:"from_entity"`
	RelationType string `db:"relation_type"`
	// CanonicalType is the relation type mapped onto the fixed vocabulary; nil
	// when there is no confident mapping (RelationType is always the original).
	CanonicalType *string    `db:"canonical_type"`
	ToEntity      string     `db:"to_entity"`
	Confidence    float32    `db:"confidence"`
	SourceFactID  *int64     `db:"source_fact_id"`
	CreatedAt     time.Time  `db:"created_at"`
	DeletedAt     *time.Time `db:"deleted_at"`
}

// Pattern is an abstraction over facts and relationships.
type Pattern struct {
	ID             int64      `db:"id" json:"id"`
	NamespaceID    int64      `db:"namespace_id" json:"namespace_id"`
	Content        string     `db:"content" json:"content"`
	Confidence     float32    `db:"confidence" json:"confidence"`
	SourceFactIDs  []int64    `db:"source_fact_ids" json:"source_fact_ids"`
	SourceRelIDs   []int64    `db:"source_rel_ids" json:"source_rel_ids"`
	CoherenceScore float32    `db:"coherence_score" json:"coherence_score"`
	SourceEntities []string   `db:"source_entities" json:"source_entities"`
	CreatedAt      time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt      time.Time  `db:"updated_at" json:"updated_at"`
	DeletedAt      *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
}

// Context is the active working state for a namespace.
type Context struct {
	NamespaceID int64     `db:"namespace_id"`
	Focus       string    `db:"focus"`
	ExpiresAt   time.Time `db:"expires_at"`
	CreatedAt   time.Time `db:"created_at"`
	UpdatedAt   time.Time `db:"updated_at"`
}

// CausalLink records a cause-effect relationship between two facts.
type CausalLink struct {
	ID           int64      `db:"id" json:"id"`
	NamespaceID  int64      `db:"namespace_id" json:"namespace_id"`
	CauseFactID  int64      `db:"cause_fact_id" json:"cause_fact_id"`
	EffectFactID int64      `db:"effect_fact_id" json:"effect_fact_id"`
	Confidence   float32    `db:"confidence" json:"confidence"`
	Method       string     `db:"method" json:"method"`
	CreatedAt    time.Time  `db:"created_at" json:"created_at"`
	DeletedAt    *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
}

// Hypothesis is a belief held with uncertainty plus a plan to verify it.
type Hypothesis struct {
	ID               int64   `db:"id" json:"id"`
	NamespaceID      int64   `db:"namespace_id" json:"namespace_id"`
	Content          string  `db:"content" json:"content"`
	Confidence       float32 `db:"confidence" json:"confidence"`
	Status           string  `db:"status" json:"status"`
	VerificationPlan string  `db:"verification_plan" json:"verification_plan"`
	Method           string  `db:"method" json:"method"`
	ConfirmedFactID  *int64  `db:"confirmed_fact_id" json:"confirmed_fact_id"`
	RejectionReason  *string `db:"rejection_reason" json:"rejection_reason"`
	SourceFactIDs    []int64 `db:"source_fact_ids" json:"source_fact_ids"`
	// SupportedBy is every fact that has ever argued FOR this belief: what it
	// was created from plus each batch that came back supporting it. Its length
	// is the proof count.
	SupportedBy []int64 `db:"supported_by" json:"supported_by"`
	// CounterOf points at the hypothesis this one argues against. It is set on
	// the counter, not on the original, so the original stays a plain belief.
	CounterOf   *int64     `db:"counter_of" json:"counter_of"`
	TestedAt    *time.Time `db:"tested_at" json:"tested_at"`
	ConfirmedAt *time.Time `db:"confirmed_at" json:"confirmed_at"`
	RejectedAt  *time.Time `db:"rejected_at" json:"rejected_at"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
	DeletedAt   *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`

	// SourceFacts is filled in after the scan, not read from a column. Resolving
	// the evidence server-side keeps it honest: a client that looks the ids up
	// in its own list of facts silently loses everything past the page size.
	SourceFacts []FactRef `db:"-" json:"source_facts,omitempty"`

	// SupportFacts and SupportEpisodes are the proof count, derived per request.
	// Facts alone flatter a belief: six facts from one conversation are one leg,
	// not six. Episodes are what the facts actually came from.
	SupportFacts    int `db:"-" json:"support_facts"`
	SupportEpisodes int `db:"-" json:"support_episodes"`

	// ManualRevivalOnly marks a lapsed hypothesis that new evidence has already
	// brought back as often as it may. Derived from the log per request.
	ManualRevivalOnly bool `db:"-" json:"manual_revival_only,omitempty"`
}

// FactRef is a fact id with just enough content to show what a hypothesis
// rests on. Content is empty when the fact is gone (purged).
type FactRef struct {
	ID      int64  `json:"id"`
	Content string `json:"content"`
}

// HypothesisEvent is one entry in a hypothesis' history. It answers who moved
// the belief, from which state to which, and on what evidence — the hypothesis
// row itself only holds the latest state.
type HypothesisEvent struct {
	ID             int64           `db:"id" json:"id"`
	HypothesisID   int64           `db:"hypothesis_id" json:"hypothesis_id"`
	NamespaceID    int64           `db:"namespace_id" json:"namespace_id"`
	Event          string          `db:"event" json:"event"`
	Actor          string          `db:"actor" json:"actor"`
	StatusFrom     *string         `db:"status_from" json:"status_from"`
	StatusTo       string          `db:"status_to" json:"status_to"`
	ConfidenceFrom *float32        `db:"confidence_from" json:"confidence_from"`
	ConfidenceTo   *float32        `db:"confidence_to" json:"confidence_to"`
	Reason         *string         `db:"reason" json:"reason"`
	FactID         *int64          `db:"fact_id" json:"fact_id"`
	Detail         json.RawMessage `db:"detail" json:"detail,omitempty"`
	CreatedAt      time.Time       `db:"created_at" json:"created_at"`

	// HypothesisContent is joined in for display: a deleted hypothesis must
	// still be readable in the log, and the log is what explains the delete.
	HypothesisContent string `db:"hypothesis_content" json:"hypothesis_content"`
}

// Goal is an intended outcome that persists across sessions.
type Goal struct {
	ID          int64      `db:"id" json:"id"`
	NamespaceID int64      `db:"namespace_id" json:"namespace_id"`
	ParentID    *int64     `db:"parent_id" json:"parent_id"`
	Content     string     `db:"content" json:"content"`
	Status      string     `db:"status" json:"status"`
	Priority    int        `db:"priority" json:"priority"`
	Notes       string     `db:"notes" json:"notes"`
	CompletedAt *time.Time `db:"completed_at" json:"completed_at"`
	AbandonedAt *time.Time `db:"abandoned_at" json:"abandoned_at"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt   time.Time  `db:"updated_at" json:"updated_at"`
	DeletedAt   *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`

	// LatestEvent is the newest entry in the goal's history, joined in for
	// display. It answers "what does the reader think of this goal" without a
	// second call, and it is where a progress inference lives now that notes is
	// the user's own text again. Nil while nothing has happened since creation.
	LatestEvent *GoalEvent `db:"-" json:"latest_event,omitempty"`
}

// GoalEvent is one entry in a goal's history. The goal row only holds the latest
// status; this is the record of who moved it, on what evidence, and what the
// consolidator inferred along the way.
type GoalEvent struct {
	ID          int64           `db:"id" json:"id"`
	GoalID      int64           `db:"goal_id" json:"goal_id"`
	NamespaceID int64           `db:"namespace_id" json:"namespace_id"`
	Event       string          `db:"event" json:"event"`
	Actor       string          `db:"actor" json:"actor"`
	StatusFrom  *string         `db:"status_from" json:"status_from"`
	StatusTo    *string         `db:"status_to" json:"status_to"`
	Note        *string         `db:"note" json:"note"`
	Confidence  *float32        `db:"confidence" json:"confidence"`
	FactID      *int64          `db:"fact_id" json:"fact_id"`
	EpisodeID   *int64          `db:"episode_id" json:"episode_id"`
	Detail      json.RawMessage `db:"detail" json:"detail,omitempty"`
	CreatedAt   time.Time       `db:"created_at" json:"created_at"`

	// GoalContent is joined in for display: a goal that was deleted for good
	// takes its events with it, but while it lives the log should read as prose.
	GoalContent string `db:"goal_content" json:"goal_content"`
}

// WriteJob is one deferred memory write. The row is the durable promise: it
// exists before the caller is told "accepted", so a crash leaves work to recover
// instead of a memory that vanished.
type WriteJob struct {
	ID          int64      `db:"id" json:"id"`
	NamespaceID *int64     `db:"namespace_id" json:"namespace_id"`
	Namespace   string     `db:"namespace_slug" json:"namespace"`
	Actor       string     `db:"actor" json:"actor"`
	State       string     `db:"state" json:"state"`
	Attempts    int        `db:"attempts" json:"attempts"`
	EpisodeID   *int64     `db:"episode_id" json:"episode_id"`
	Error       *string    `db:"error" json:"error"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	StartedAt   *time.Time `db:"started_at" json:"started_at"`
	FinishedAt  *time.Time `db:"finished_at" json:"finished_at"`
	// Payload is the remember call as the caller asked for it. It is returned so
	// a caller can see what a job still owes, and it is omitted from list
	// responses to keep a queue overview readable.
	Payload json.RawMessage `db:"payload" json:"payload,omitempty"`
}

// Failure records what didn't work, why, and what to do instead.
type Failure struct {
	ID          int64      `db:"id" json:"id"`
	NamespaceID int64      `db:"namespace_id" json:"namespace_id"`
	GoalID      *int64     `db:"goal_id" json:"goal_id"`
	Content     string     `db:"content" json:"content"`
	Reason      string     `db:"reason" json:"reason"`
	Lesson      string     `db:"lesson" json:"lesson"`
	CreatedAt   time.Time  `db:"created_at" json:"created_at"`
	DeletedAt   *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
}

// ConsolidationProgress tracks per-stage checkpoint per namespace.
type ConsolidationProgress struct {
	NamespaceID                  int64      `db:"namespace_id"`
	LastEpisodeID                int64      `db:"last_episode_id"`
	LastFactID                   int64      `db:"last_fact_id"`
	LastRelationshipID           int64      `db:"last_relationship_id"`
	LastPatternFactID            int64      `db:"last_pattern_fact_id"`
	LastPatternRelID             int64      `db:"last_pattern_rel_id"`
	LastGoalProgressFactID       int64      `db:"last_goal_progress_fact_id"`
	LastFailureID                int64      `db:"last_failure_id"`
	LastFailureEpisodeID         int64      `db:"last_failure_episode_id"`
	LastHypothesisFactID         int64      `db:"last_hypothesis_fact_id"`
	LastHypothesisProposalFactID int64      `db:"last_hypothesis_proposal_fact_id"`
	LastCausalFactID             int64      `db:"last_causal_fact_id"`
	LastDecayRun                 *time.Time `db:"last_decay_run"`
	LastRun                      *time.Time `db:"last_run"`
	UpdatedAt                    time.Time  `db:"updated_at"`
}

// Setting is a key-value store for operational state.
type Setting struct {
	Key       string    `db:"key"`
	Value     string    `db:"value"`
	UpdatedAt time.Time `db:"updated_at"`
}

// EmbeddingCache stores computed embeddings by text hash and model.
type EmbeddingCache struct {
	TextHash  string          `db:"text_hash"`
	Model     string          `db:"model"`
	Text      string          `db:"text"`
	Embedding pgvector.Vector `db:"embedding"`
	CreatedAt time.Time       `db:"created_at"`
}

// RecallResult carries a row from recall queries.
type RecallResult struct {
	ID             int64           `db:"id"`
	NamespaceID    int64           `db:"namespace_id"`
	Content        string          `db:"content"`
	Embedding      pgvector.Vector `db:"embedding"`
	EmbeddingModel string          `db:"embedding_model"`
	OccurredAt     time.Time       `db:"occurred_at"`
	CreatedAt      time.Time       `db:"created_at"`
	Score          float32         `db:"score"`
}

// ConsolidationRun records the outcome of one consolidation run for a namespace.
type ConsolidationRun struct {
	ID                      int64     `db:"id" json:"id"`
	NamespaceID             int64     `db:"namespace_id" json:"namespace_id"`
	NamespaceSlug           string    `db:"namespace_slug" json:"namespace_slug"`
	StartedAt               time.Time `db:"started_at" json:"started_at"`
	DurationMS              int64     `db:"duration_ms" json:"duration_ms"`
	EpisodesRead            int       `db:"episodes_read" json:"episodes_read"`
	EpisodesSkipped         int       `db:"episodes_skipped" json:"episodes_skipped"`
	FactsCreated            int       `db:"facts_created" json:"facts_created"`
	FactsDeduplicated       int       `db:"facts_deduplicated" json:"facts_deduplicated"`
	RelationshipsFound      int       `db:"relationships_found" json:"relationships_found"`
	CausalLinksFound        int       `db:"causal_links_found" json:"causal_links_found"`
	PatternsFound           int       `db:"patterns_found" json:"patterns_found"`
	ContradictionsFound     int       `db:"contradictions_found" json:"contradictions_found"`
	GoalsAnnotated          int       `db:"goals_annotated" json:"goals_annotated"`
	GoalsSuggestedComplete  int       `db:"goals_suggested_complete" json:"goals_suggested_complete"`
	FailureRepeatsDetected  int       `db:"failure_repeats_detected" json:"failure_repeats_detected"`
	FailurePatternsFound    int       `db:"failure_patterns_found" json:"failure_patterns_found"`
	HypothesesAutoConfirmed int       `db:"hypotheses_auto_confirmed" json:"hypotheses_auto_confirmed"`
	HypothesesAutoRejected  int       `db:"hypotheses_auto_rejected" json:"hypotheses_auto_rejected"`
	HypothesesUpdated       int       `db:"hypotheses_updated" json:"hypotheses_updated"`
	HypothesesProposed      int       `db:"hypotheses_proposed" json:"hypotheses_proposed"`
	FactsDecayed            int       `db:"facts_decayed" json:"facts_decayed"`
	FactsExpired            int       `db:"facts_expired" json:"facts_expired"`
	DedupNearMisses         int       `db:"dedup_near_misses" json:"dedup_near_misses"`
	FactsRefused            int       `db:"facts_refused" json:"facts_refused"`
	LLMCalls                int       `db:"llm_calls" json:"llm_calls"`
	LLMCallsLimited         bool      `db:"llm_calls_limited" json:"llm_calls_limited"`
	Errors                  int       `db:"errors" json:"errors"`
	ErrorSample             string    `db:"error_sample" json:"error_sample"`
	CreatedAt               time.Time `db:"created_at" json:"created_at"`
}

// BasedOn records which memories a mental model was synthesized from, keyed by
// the table the ids belong to. Fact and episode ids come from independent
// sequences and overlap, so they are never mixed in one list.
//
// It is what lets a deletion invalidate a summary: a model that cites a fact
// which no longer exists is stale even when nothing new was written.
type BasedOn struct {
	Facts    []int64 `json:"facts,omitempty"`
	Episodes []int64 `json:"episodes,omitempty"`
	Failures []int64 `json:"failures,omitempty"`
	Goals    []int64 `json:"goals,omitempty"`
}

// MentalModel is a curated, high-quality summary about a specific topic,
// generated by a reflect call and stored for fast retrieval. Unlike facts
// (extracted from episodes), a mental model is a persistent artifact that is
// refreshed when new memories arrive.
type MentalModel struct {
	ID int64 `db:"id" json:"id"`
	// NamespaceID files the model in a namespace and scopes it to that
	// namespace's subtree. Nil means global: synthesized from every namespace
	// and available to reflect from any namespace.
	NamespaceID     *int64          `db:"namespace_id" json:"namespace_id,omitempty"`
	Name            string          `db:"name" json:"name"`
	SourceQuery     string          `db:"source_query" json:"source_query"`
	Content         string          `db:"content" json:"content"`
	Embedding       pgvector.Vector `db:"embedding" json:"-"`
	EmbeddingModel  string          `db:"embedding_model" json:"embedding_model,omitempty"`
	Tags            []string        `db:"tags" json:"tags"`
	MaxTokens       int             `db:"max_tokens" json:"max_tokens"`
	LastRefreshedAt *time.Time      `db:"last_refreshed_at" json:"last_refreshed_at,omitempty"`
	// LastRefreshedSourceQuery is the query the stored content answers. When the
	// model is edited to another source query, content and query disagree and
	// the model is stale until it is refreshed.
	LastRefreshedSourceQuery string `db:"last_refreshed_source_query" json:"last_refreshed_source_query,omitempty"`
	// LastMemorySeenAt is the database-time snapshot the current content was
	// synthesized from. Anything written later makes the model stale.
	LastMemorySeenAt *time.Time `db:"last_memory_seen_at" json:"last_memory_seen_at,omitempty"`
	// LastRefreshFailedAt is set when a refresh found nothing to ground a
	// summary on and kept the old content. Automatic refresh pauses on it until
	// an explicit refresh succeeds.
	LastRefreshFailedAt *time.Time `db:"last_refresh_failed_at" json:"last_refresh_failed_at,omitempty"`
	LastRefreshError    string     `db:"last_refresh_error" json:"last_refresh_error,omitempty"`
	// BasedOn is the grounding of the stored content, not of the source query.
	BasedOn   BasedOn    `db:"based_on" json:"based_on"`
	CreatedAt time.Time  `db:"created_at" json:"created_at"`
	UpdatedAt time.Time  `db:"updated_at" json:"updated_at"`
	DeletedAt *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`

	// AutoRefresh lets consolidation rewrite the model;
	// MinRefreshIntervalSeconds is the floor between two such rewrites (nil is
	// the default of one hour).
	AutoRefresh               bool `db:"auto_refresh" json:"auto_refresh"`
	MinRefreshIntervalSeconds *int `db:"min_refresh_interval_seconds" json:"min_refresh_interval_seconds,omitempty"`
	// SourceTags (any of), SourceTypes and SourceLimit select the memories the
	// content is written from.
	SourceTags  []string `db:"source_tags" json:"source_tags"`
	SourceTypes []string `db:"source_types" json:"source_types"`
	SourceLimit int      `db:"source_limit" json:"source_limit"`

	// The fields below are computed on read, never stored.
	IsStale        bool       `db:"-" json:"is_stale"`
	StaleReason    string     `db:"-" json:"stale_reason,omitempty"`
	LatestMemoryAt *time.Time `db:"-" json:"latest_memory_at,omitempty"`
}

// MentalModelVersion is content a mental model held before it was replaced.
type MentalModelVersion struct {
	ID            int64  `db:"id" json:"id"`
	MentalModelID int64  `db:"mental_model_id" json:"mental_model_id"`
	Content       string `db:"content" json:"content"`
	// SourceQuery is the question this version answered.
	SourceQuery string     `db:"source_query" json:"source_query"`
	BasedOn     BasedOn    `db:"based_on" json:"based_on"`
	RefreshedAt *time.Time `db:"refreshed_at" json:"refreshed_at,omitempty"`
	ReplacedAt  time.Time  `db:"replaced_at" json:"replaced_at"`
	// ReplacedBy is "refresh" or "clear".
	ReplacedBy string `db:"replaced_by" json:"replaced_by"`
}
