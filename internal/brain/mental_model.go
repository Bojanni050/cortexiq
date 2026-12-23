// Modifications copyright (c) 2026 Bojan van der Heide
package brain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"
)

var (
	ErrMentalModelNotFound = fmt.Errorf("brain: mental model not found")
	// ErrMentalModelNotGrounded means the synthesis found no memories behind
	// the topic. A refresh in that state keeps the existing content instead of
	// replacing a good summary with "I don't know".
	ErrMentalModelNotGrounded = errors.New("brain: no memories found to ground the mental model")
	// ErrMentalModelRefreshInFlight means this process is already synthesizing
	// the model. Callers should retry later rather than queue a second LLM call.
	ErrMentalModelRefreshInFlight = errors.New("brain: mental model refresh already in progress")
	// ErrMentalModelSourcePurged means a memory was purged while the content
	// was being written from it. Nothing is stored; run the refresh again.
	ErrMentalModelSourcePurged = errors.New("brain: a source memory was purged during the synthesis")
)

// mentalModelInstructions steer the reflect call that writes a model. Reflect is
// also the chat-answer path; a durable reference document needs different rules.
// The citation links the model used to invent ("[Memories[2]](...)") and the
// agent's own bookkeeping have no place in stored knowledge.
const mentalModelInstructions = `You are writing a durable reference document about a topic, not answering a chat message.
- Write a self-contained summary that reads well without the source memories.
- Do not add citation links, memory ids, or source references. If a memory contains one, drop it.
- Do not describe the memory system, the agent, or the act of recalling, unless the question is explicitly about them.
- Prefer durable knowledge (decisions, preferences, architecture, processes) over one-off events and counts.
- Write clean, grammatical prose; paraphrase fragmentary memories instead of copying their wording.
- Use Markdown headings and lists when they help.`

const mentalModelColumns = `id, namespace_id, name, source_query, content, embedding,
	embedding_model, tags, max_tokens, last_refreshed_at, last_refreshed_source_query, last_memory_seen_at,
	last_refresh_failed_at, last_refresh_error, based_on, created_at, updated_at, deleted_at,
	auto_refresh, min_refresh_interval_seconds, source_tags, source_types, source_limit`

// maxMentalModelRefreshesPerConsolidation bounds the LLM work one consolidation
// run may add. Mental models are refreshed oldest-first, so a backlog drains
// over several runs instead of turning one consolidation into an unbounded bill.
const maxMentalModelRefreshesPerConsolidation = 3

// minAutomaticMentalModelRefresh is how often the consolidation sweep may touch
// the same model. A global model is stale as soon as anything anywhere changes,
// so without this floor it would be re-synthesized on every five-minute run.
// An explicit refresh ignores the floor.
const minAutomaticMentalModelRefresh = time.Hour

// MentalModelSearchResult is a mental model hit from a similarity search.
type MentalModelSearchResult struct {
	ID                       int64      `json:"id"`
	NamespaceID              *int64     `json:"namespace_id,omitempty"`
	Name                     string     `json:"name"`
	Content                  string     `json:"content"`
	SourceQuery              string     `json:"source_query"`
	LastRefreshedSourceQuery string     `json:"last_refreshed_source_query,omitempty"`
	Tags                     []string   `json:"tags"`
	Relevance                float32    `json:"relevance"`
	LastRefreshedAt          *time.Time `json:"last_refreshed_at,omitempty"`
	LastMemorySeenAt         *time.Time `json:"last_memory_seen_at,omitempty"`
	// BasedOn is carried for the staleness check and not exposed: the search
	// result is a snippet, and the grounding is available on mental_model_get.
	BasedOn     models.BasedOn `json:"-"`
	IsStale     bool           `json:"is_stale"`
	StaleReason string         `json:"stale_reason,omitempty"`
}

// CreateMentalModelOptions configures a new mental model.
type CreateMentalModelOptions struct {
	Name        string
	SourceQuery string
	Tags        []string
	MaxTokens   int
	// NamespaceID files the model in a namespace and scopes it to that
	// namespace's subtree. Nil makes it global: it reads every namespace and is
	// available to reflect from every namespace.
	NamespaceID *int64
	// Settings overrides the default refresh and source settings.
	Settings MentalModelSettingsPatch
}

// MentalModelRefreshSummary reports what an automatic sweep did. Individual
// failures never abort the sweep: one broken model must not keep the rest stale.
type MentalModelRefreshSummary struct {
	Refreshed int      `json:"refreshed"`
	Failed    int      `json:"failed"`
	Skipped   int      `json:"skipped"`
	Errors    []string `json:"errors,omitempty"`
}

// rowScanner is implemented by pgx.Row and pgx.Rows, so one scan function serves
// Get, List and the RETURNING clauses.
type rowScanner interface {
	Scan(dest ...any) error
}

func scanMentalModel(m *models.MentalModel, row rowScanner) error {
	var (
		basedOn        []byte
		lastRefreshErr *string
	)
	if err := row.Scan(
		&m.ID, &m.NamespaceID, &m.Name, &m.SourceQuery, &m.Content, &m.Embedding,
		&m.EmbeddingModel, &m.Tags, &m.MaxTokens, &m.LastRefreshedAt, &m.LastRefreshedSourceQuery,
		&m.LastMemorySeenAt, &m.LastRefreshFailedAt, &lastRefreshErr, &basedOn,
		&m.CreatedAt, &m.UpdatedAt, &m.DeletedAt,
		&m.AutoRefresh, &m.MinRefreshIntervalSeconds, &m.SourceTags, &m.SourceTypes, &m.SourceLimit,
	); err != nil {
		return err
	}
	if lastRefreshErr != nil {
		m.LastRefreshError = *lastRefreshErr
	}
	if len(basedOn) > 0 {
		if err := json.Unmarshal(basedOn, &m.BasedOn); err != nil {
			return fmt.Errorf("decode mental model based_on: %w", err)
		}
	}
	return nil
}

// basedOnFromSources turns the memories a reflect call read into the grounding
// record stored on the model. Ids are sorted and de-duplicated so the JSON is
// stable and comparable between refreshes.
func basedOnFromSources(sources []ReflectSource) models.BasedOn {
	var out models.BasedOn
	for _, s := range sources {
		switch s.Type {
		case "fact":
			out.Facts = append(out.Facts, s.ID)
		case "episode":
			out.Episodes = append(out.Episodes, s.ID)
		case "failure":
			out.Failures = append(out.Failures, s.ID)
		case "goal":
			out.Goals = append(out.Goals, s.ID)
		}
	}
	out.Facts = sortedUniqueIDs(out.Facts)
	out.Episodes = sortedUniqueIDs(out.Episodes)
	out.Failures = sortedUniqueIDs(out.Failures)
	out.Goals = sortedUniqueIDs(out.Goals)
	return out
}

func sortedUniqueIDs(ids []int64) []int64 {
	if len(ids) < 2 {
		return ids
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	out := ids[:1]
	for _, id := range ids[1:] {
		if id != out[len(out)-1] {
			out = append(out, id)
		}
	}
	return out
}

func marshalBasedOn(b models.BasedOn) ([]byte, error) {
	data, err := json.Marshal(b)
	if err != nil {
		return nil, fmt.Errorf("encode mental model based_on: %w", err)
	}
	return data, nil
}

// groundedReflect rejects a synthesis that has nothing behind it. A model built
// on zero memories is worse than no model: reflect would trust it as curated
// knowledge, and the prompt would carry a confident "no information" answer.
func groundedReflect(result *ReflectResult) error {
	if result == nil || len(result.Sources) == 0 {
		return ErrMentalModelNotGrounded
	}
	if strings.TrimSpace(result.Answer) == "" {
		return ErrMentalModelNotGrounded
	}
	return nil
}

// memoryCutoff returns the database clock, the reference for every watermark.
// It has to be database time because updated_at/created_at defaults are database
// time too; an application clock a few seconds ahead would silently skip
// memories written in the gap.
func (b *Brain) memoryCutoff(ctx context.Context) (time.Time, error) {
	var cutoff time.Time
	if err := b.pool.QueryRow(ctx, "SELECT now()").Scan(&cutoff); err != nil {
		return time.Time{}, fmt.Errorf("read database clock: %w", err)
	}
	return cutoff, nil
}

// CreateMentalModel creates a mental model and generates its content by running
// a reflect call on the source query. The mental model is embedded on its
// source query for semantic search.
//
// With opts.NamespaceID nil the model is global: the synthesis reads every
// namespace, staleness follows every namespace, and reflect finds it from any
// namespace. With a namespace it is scoped to that namespace and its children.
func (b *Brain) CreateMentalModel(ctx context.Context, opts CreateMentalModelOptions) (*models.MentalModel, error) {
	if err := requireWrite(ctx); err != nil {
		return nil, err
	}
	name, query, tags, maxTokens, err := createMentalModelInput(opts)
	if err != nil {
		return nil, err
	}
	settings, err := defaultMentalModelSettings().apply(opts.Settings)
	if err != nil {
		return nil, err
	}

	// "/" is the whole store; it needs no namespace row and works on an install
	// that never created one (prod has no "/" namespace).
	scope := []string{"/"}
	if opts.NamespaceID != nil {
		slug, err := b.namespaceSlug(ctx, *opts.NamespaceID)
		if err != nil {
			return nil, err
		}
		scope = []string{slug}
	}

	// Take the watermark before the synthesis reads anything: a memory written
	// while the LLM is running stays newer than the stamp and is picked up by
	// the next refresh instead of being lost.
	cutoff, err := b.memoryCutoff(ctx)
	if err != nil {
		return nil, err
	}

	reflectResult, err := b.Reflect(ctx, query, settings.reflectOptions(scope, maxTokens))
	if err != nil {
		return nil, fmt.Errorf("generate mental model content: %w", err)
	}
	if err := groundedReflect(reflectResult); err != nil {
		return nil, fmt.Errorf("create mental model %q: %w", name, err)
	}

	sources := basedOnFromSources(reflectResult.Sources)
	basedOn, err := marshalBasedOn(sources)
	if err != nil {
		return nil, err
	}

	vec, err := b.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed mental model query: %w", err)
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("insert mental model: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := lockMentalModelSources(ctx, tx, 0, sources); err != nil {
		return nil, fmt.Errorf("create mental model %q: %w", name, err)
	}

	var m models.MentalModel
	err = scanMentalModel(&m, tx.QueryRow(ctx, `
		INSERT INTO mental_models (namespace_id, name, source_query, content, embedding, embedding_model, tags, max_tokens, last_refreshed_at, last_refreshed_source_query, last_memory_seen_at, based_on,
			auto_refresh, min_refresh_interval_seconds, source_tags, source_types, source_limit)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), $3, $9, $10, $11, $12, $13, $14, $15)
		RETURNING `+mentalModelColumns,
		opts.NamespaceID, name, query, reflectResult.Answer,
		pgvector.NewVector(vec), b.embedder.Model(), tags, maxTokens, cutoff, basedOn,
		settings.AutoRefresh, settings.MinRefreshIntervalSeconds, settings.SourceTags, settings.SourceTypes, settings.SourceLimit))
	if err != nil {
		return nil, fmt.Errorf("insert mental model: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("insert mental model: commit: %w", err)
	}
	return &m, nil
}

// createMentalModelInput validates and normalizes the caller's options. Shared
// by the blocking and the queued create so both reject the same things.
func createMentalModelInput(opts CreateMentalModelOptions) (name, query string, tags []string, maxTokens int, err error) {
	name = strings.TrimSpace(opts.Name)
	if name == "" {
		return "", "", nil, 0, fmt.Errorf("brain: mental model name cannot be empty")
	}
	query = strings.TrimSpace(opts.SourceQuery)
	if query == "" {
		return "", "", nil, 0, fmt.Errorf("brain: mental model source query cannot be empty")
	}
	maxTokens = opts.MaxTokens
	if maxTokens <= 0 {
		maxTokens = 2048
	}
	// tags is NOT NULL: a model created without tags stores an empty array, not
	// NULL. Callers building their tag list with append hand us nil.
	tags = opts.Tags
	if tags == nil {
		tags = []string{}
	}
	return name, query, tags, maxTokens, nil
}

// CreateMentalModelQueued inserts an empty model and returns immediately. Its
// content is generated by RefreshMentalModel, which the caller runs in the
// background.
//
// The row deliberately has no watermark and no last_refreshed_at: until the
// refresh finishes it reads as "never refreshed", so a process that dies before
// generating it leaves it for the consolidation sweep instead of a model that
// looks fresh but holds nothing.
func (b *Brain) CreateMentalModelQueued(ctx context.Context, opts CreateMentalModelOptions) (*models.MentalModel, error) {
	if err := requireWrite(ctx); err != nil {
		return nil, err
	}
	name, query, tags, maxTokens, err := createMentalModelInput(opts)
	if err != nil {
		return nil, err
	}
	settings, err := defaultMentalModelSettings().apply(opts.Settings)
	if err != nil {
		return nil, err
	}
	// Fail a bad namespace at the call, not in the background where nobody sees it.
	if opts.NamespaceID != nil {
		if _, err := b.namespaceSlug(ctx, *opts.NamespaceID); err != nil {
			return nil, err
		}
	}

	vec, err := b.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed mental model query: %w", err)
	}

	var m models.MentalModel
	err = scanMentalModel(&m, b.pool.QueryRow(ctx, `
		INSERT INTO mental_models (namespace_id, name, source_query, embedding, embedding_model, tags, max_tokens,
			auto_refresh, min_refresh_interval_seconds, source_tags, source_types, source_limit)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
		RETURNING `+mentalModelColumns,
		opts.NamespaceID, name, query, pgvector.NewVector(vec), b.embedder.Model(), tags, maxTokens,
		settings.AutoRefresh, settings.MinRefreshIntervalSeconds, settings.SourceTags, settings.SourceTypes, settings.SourceLimit))
	if err != nil {
		return nil, fmt.Errorf("insert mental model: %w", err)
	}
	return &m, nil
}

// getMentalModel reads a model without computing its freshness.
func (b *Brain) getMentalModel(ctx context.Context, id int64) (*models.MentalModel, error) {
	var m models.MentalModel
	err := scanMentalModel(&m, b.pool.QueryRow(ctx,
		`SELECT `+mentalModelColumns+` FROM mental_models WHERE id = $1 AND deleted_at IS NULL`, id))
	if err == pgx.ErrNoRows {
		return nil, ErrMentalModelNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get mental model: %w", err)
	}
	return &m, nil
}

// GetMentalModel returns a mental model by ID, with its freshness computed.
func (b *Brain) GetMentalModel(ctx context.Context, id int64) (*models.MentalModel, error) {
	m, err := b.getMentalModel(ctx, id)
	if err != nil {
		return nil, err
	}
	items := []models.MentalModel{*m}
	if err := b.annotateMentalModels(ctx, items); err != nil {
		return nil, err
	}
	return &items[0], nil
}

// ListMentalModels returns mental models in the given namespaces, optionally
// filtered by tags (any match), with freshness computed for each.
func (b *Brain) ListMentalModels(ctx context.Context, namespaceSlugs []string, tags []string, page Pagination) ([]models.MentalModel, error) {
	nsIDs, err := b.ResolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return nil, err
	}
	if len(nsIDs) == 0 {
		return nil, nil
	}
	page = page.Sanitize()

	where := "deleted_at IS NULL AND (namespace_id IS NULL OR namespace_id = ANY($1))"
	args := []any{nsIDs}
	if len(tags) > 0 {
		where += " AND tags && $2"
		args = append(args, tags)
	}

	rows, err := b.pool.Query(ctx,
		`SELECT `+mentalModelColumns+` FROM mental_models WHERE `+where+` ORDER BY created_at DESC LIMIT $`+fmt.Sprint(len(args)+1)+` OFFSET $`+fmt.Sprint(len(args)+2),
		append(args, page.Limit, page.Offset)...)
	if err != nil {
		return nil, fmt.Errorf("list mental models: %w", err)
	}
	defer rows.Close()

	var result []models.MentalModel
	for rows.Next() {
		var m models.MentalModel
		if err := scanMentalModel(&m, rows); err != nil {
			return nil, fmt.Errorf("scan mental model: %w", err)
		}
		result = append(result, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := b.annotateMentalModels(ctx, result); err != nil {
		return nil, err
	}
	return result, nil
}

// CountMentalModels counts mental models matching the given filters.
func (b *Brain) CountMentalModels(ctx context.Context, namespaceSlugs []string, tags []string) (int, error) {
	nsIDs, err := b.ResolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return 0, err
	}
	if len(nsIDs) == 0 {
		return 0, nil
	}
	where := "deleted_at IS NULL AND (namespace_id IS NULL OR namespace_id = ANY($1))"
	args := []any{nsIDs}
	if len(tags) > 0 {
		where += " AND tags && $2"
		args = append(args, tags)
	}
	return b.countWhere(ctx, "mental_models", where, args...)
}

// SearchMentalModels finds mental models by semantic similarity to the query.
// Results are ordered by relevance. Tags filter (any match) when provided.
func (b *Brain) SearchMentalModels(ctx context.Context, namespaceSlugs []string, query string, limit int, tags []string) ([]MentalModelSearchResult, error) {
	nsIDs, err := b.ResolveNamespaceIDs(ctx, namespaceSlugs)
	if err != nil {
		return nil, err
	}
	if len(nsIDs) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 5
	}

	vec, err := b.embedder.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("embed mental model query: %w", err)
	}

	where := "deleted_at IS NULL AND (namespace_id IS NULL OR namespace_id = ANY($1)) AND embedding IS NOT NULL AND content <> ''"
	args := []any{nsIDs, pgvector.NewVector(vec)}
	argIdx := 3
	if len(tags) > 0 {
		where += fmt.Sprintf(" AND tags && $%d", argIdx)
		args = append(args, tags)
		argIdx++
	}
	args = append(args, limit)

	rows, err := b.pool.Query(ctx, `
		SELECT id, namespace_id, name, content, source_query, last_refreshed_source_query,
		       tags, last_refreshed_at, last_memory_seen_at, based_on,
		       1 - (embedding <=> $2) AS relevance
		FROM mental_models
		WHERE `+where+`
		ORDER BY embedding <=> $2
		LIMIT $`+fmt.Sprint(argIdx), args...)
	if err != nil {
		return nil, fmt.Errorf("search mental models: %w", err)
	}
	defer rows.Close()

	var results []MentalModelSearchResult
	for rows.Next() {
		var (
			r       MentalModelSearchResult
			basedOn []byte
		)
		if err := rows.Scan(&r.ID, &r.NamespaceID, &r.Name, &r.Content, &r.SourceQuery,
			&r.LastRefreshedSourceQuery, &r.Tags, &r.LastRefreshedAt, &r.LastMemorySeenAt,
			&basedOn, &r.Relevance); err != nil {
			return nil, fmt.Errorf("scan mental model search: %w", err)
		}
		if len(basedOn) > 0 {
			if err := json.Unmarshal(basedOn, &r.BasedOn); err != nil {
				return nil, fmt.Errorf("decode mental model based_on: %w", err)
			}
		}
		results = append(results, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := b.annotateMentalModelSearch(ctx, results); err != nil {
		return nil, err
	}
	return results, nil
}

// RefreshMentalModel regenerates the content of a mental model by re-running
// the reflect call on its source query.
//
// A refresh never overwrites good content with an ungrounded answer: when the
// synthesis finds no memories, the old content is kept and the failure is
// stamped on the row. Callers get an error either way, but the model survives.
func (b *Brain) RefreshMentalModel(ctx context.Context, id int64) (*models.MentalModel, error) {
	if err := requireWrite(ctx); err != nil {
		return nil, err
	}
	release, busy := b.beginMentalModelRefresh(id)
	if busy {
		return nil, ErrMentalModelRefreshInFlight
	}
	defer release()

	m, err := b.getMentalModel(ctx, id)
	if err != nil {
		return nil, err
	}

	// A global model (no namespace) re-reads everything; a scoped one re-reads
	// its own subtree.
	scope := []string{"/"}
	if m.NamespaceID != nil {
		slug, err := b.namespaceSlug(ctx, *m.NamespaceID)
		if err != nil {
			return nil, err
		}
		scope = []string{slug}
	}

	cutoff, err := b.memoryCutoff(ctx)
	if err != nil {
		return nil, err
	}

	settings := mentalModelSettingsOf(*m)
	reflectResult, err := b.Reflect(ctx, m.SourceQuery, settings.reflectOptions(scope, m.MaxTokens))
	if err != nil {
		return nil, fmt.Errorf("refresh mental model content: %w", err)
	}
	if err := groundedReflect(reflectResult); err != nil {
		b.recordMentalModelRefreshFailure(ctx, id, err)
		return nil, fmt.Errorf("refresh mental model %q: %w (existing content kept)", m.Name, err)
	}

	sources := basedOnFromSources(reflectResult.Sources)
	basedOn, err := marshalBasedOn(sources)
	if err != nil {
		return nil, err
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("update mental model: begin: %w", err)
	}
	defer tx.Rollback(ctx)
	if err := lockMentalModelSources(ctx, tx, id, sources); err != nil {
		return nil, fmt.Errorf("refresh mental model %q: %w", m.Name, err)
	}
	if err := archiveMentalModelContent(ctx, tx, id, reflectResult.Answer, "refresh"); err != nil {
		return nil, err
	}

	// When the source settings were edited while the synthesis ran, the content
	// answers the old definition: leave the model stale.
	var updated models.MentalModel
	err = scanMentalModel(&updated, tx.QueryRow(ctx, `
		UPDATE mental_models
		SET content = $1, based_on = $2, last_refreshed_at = now(), last_memory_seen_at = $3,
		    last_refreshed_source_query = CASE
		        WHEN source_tags = $6::text[] AND source_types = $7::text[] AND source_limit = $8 THEN $5::text
		        ELSE '' END,
		    last_refresh_failed_at = NULL, last_refresh_error = NULL, updated_at = now()
		WHERE id = $4 AND deleted_at IS NULL
		RETURNING `+mentalModelColumns,
		reflectResult.Answer, basedOn, cutoff, id, m.SourceQuery,
		settings.SourceTags, settings.SourceTypes, settings.SourceLimit))
	if err == pgx.ErrNoRows {
		return nil, ErrMentalModelNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update mental model: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("update mental model: commit: %w", err)
	}
	return &updated, nil
}

// recordMentalModelRefreshFailure stamps a refused refresh so the dashboard and
// the automatic sweep can see it. Bookkeeping is best effort: the caller already
// has the real error and must not lose it to a second failure.
func (b *Brain) recordMentalModelRefreshFailure(ctx context.Context, id int64, cause error) {
	_, _ = b.pool.Exec(ctx, `
		UPDATE mental_models
		SET last_refresh_failed_at = now(), last_refresh_error = $2, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`,
		id, truncateError(cause.Error(), 500))
}

func truncateError(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

// beginMentalModelRefresh claims the per-model refresh slot. The second return
// value is true when another goroutine already owns it.
func (b *Brain) beginMentalModelRefresh(id int64) (release func(), busy bool) {
	b.mmMu.Lock()
	defer b.mmMu.Unlock()
	if _, ok := b.mmRefreshing[id]; ok {
		return func() {}, true
	}
	b.mmRefreshing[id] = struct{}{}
	return func() {
		b.mmMu.Lock()
		delete(b.mmRefreshing, id)
		b.mmMu.Unlock()
	}, false
}

// UpdateMentalModelOptions edits the definition of a model. Scope (global vs a
// namespace) is fixed at creation: moving content between scopes is a different
// decision than fixing its name or question.
type UpdateMentalModelOptions struct {
	Name        string
	SourceQuery string
	Tags        []string
	MaxTokens   int
	// Settings changes only what it sets, so a caller that does not know about
	// the settings cannot reset them.
	Settings MentalModelSettingsPatch
}

// UpdateMentalModel edits a model's definition. Content and watermarks are left
// alone: a changed query or source setting is detected as source_changed and
// the next refresh rebuilds the document. The embedding
// follows the query, because search matches the question a model answers.
func (b *Brain) UpdateMentalModel(ctx context.Context, id int64, opts UpdateMentalModelOptions) (*models.MentalModel, error) {
	if err := requireWrite(ctx); err != nil {
		return nil, err
	}
	name, query, tags, maxTokens, err := createMentalModelInput(CreateMentalModelOptions{
		Name:        opts.Name,
		SourceQuery: opts.SourceQuery,
		Tags:        opts.Tags,
		MaxTokens:   opts.MaxTokens,
	})
	if err != nil {
		return nil, err
	}
	current, err := b.getMentalModel(ctx, id)
	if err != nil {
		return nil, err
	}

	settings, err := mentalModelSettingsOf(*current).apply(opts.Settings)
	if err != nil {
		return nil, err
	}
	// The stored document answers the old definition when its sources change,
	// exactly as it does when its question changes.
	sourcesChanged := !slices.Equal(settings.SourceTags, current.SourceTags) ||
		!slices.Equal(settings.SourceTypes, current.SourceTypes) ||
		settings.SourceLimit != current.SourceLimit

	embedding, embeddingModel := current.Embedding, current.EmbeddingModel
	if query != current.SourceQuery {
		vec, err := b.embedder.Embed(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("embed mental model query: %w", err)
		}
		embedding, embeddingModel = pgvector.NewVector(vec), b.embedder.Model()
	}

	var updated models.MentalModel
	err = scanMentalModel(&updated, b.pool.QueryRow(ctx, `
		UPDATE mental_models
		SET name = $1, source_query = $2, tags = $3, max_tokens = $4,
		    embedding = $5, embedding_model = $6,
		    auto_refresh = $8, min_refresh_interval_seconds = $9,
		    source_tags = $10, source_types = $11, source_limit = $12,
		    last_refreshed_source_query = CASE WHEN $13::boolean THEN '' ELSE last_refreshed_source_query END,
		    updated_at = now()
		WHERE id = $7 AND deleted_at IS NULL
		RETURNING `+mentalModelColumns,
		name, query, tags, maxTokens, embedding, embeddingModel, id,
		settings.AutoRefresh, settings.MinRefreshIntervalSeconds,
		settings.SourceTags, settings.SourceTypes, settings.SourceLimit, sourcesChanged))
	if err == pgx.ErrNoRows {
		return nil, ErrMentalModelNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update mental model: %w", err)
	}
	return &updated, nil
}

// DeleteMentalModel soft-deletes a mental model.
func (b *Brain) DeleteMentalModel(ctx context.Context, id int64) error {
	if err := requireWrite(ctx); err != nil {
		return err
	}
	tag, err := b.pool.Exec(ctx,
		`UPDATE mental_models SET deleted_at = now(), updated_at = now() WHERE id = $1 AND deleted_at IS NULL`, id)
	if err != nil {
		return fmt.Errorf("delete mental model: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrMentalModelNotFound
	}
	return nil
}

// UpdateMentalModelTags replaces the tags of a mental model.
func (b *Brain) UpdateMentalModelTags(ctx context.Context, id int64, tags []string) (*models.MentalModel, error) {
	if err := requireWrite(ctx); err != nil {
		return nil, err
	}
	if tags == nil {
		tags = []string{}
	}
	var m models.MentalModel
	err := scanMentalModel(&m, b.pool.QueryRow(ctx, `
		UPDATE mental_models
		SET tags = $1, updated_at = now()
		WHERE id = $2 AND deleted_at IS NULL
		RETURNING `+mentalModelColumns, tags, id))
	if err == pgx.ErrNoRows {
		return nil, ErrMentalModelNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("update mental model tags: %w", err)
	}
	return &m, nil
}
