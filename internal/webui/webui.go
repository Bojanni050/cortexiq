// Package webui serves a single-page dashboard and a read/write JSON API
// on top of the brain layer. It is mounted on the existing HTTP server.
package webui

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/account"
	"github.com/Bojanni050/cortexiq/internal/auth"
	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/llmreg"
	"github.com/Bojanni050/cortexiq/internal/modelprice"
	"github.com/Bojanni050/cortexiq/internal/models"
	"github.com/Bojanni050/cortexiq/internal/observability"
	"github.com/Bojanni050/cortexiq/internal/scope"
)

//go:embed static/index.html static/app.css static/app.js static/graph3d.js static/vendor/* static/brand/*
var staticFS embed.FS

// Handler serves the dashboard UI and the /api/v1 JSON endpoints.
type Handler struct {
	Brain *brain.Brain
	// Registry holds the providers and per-purpose model choices made in the
	// dashboard. When nil, the model endpoints report that they are unavailable
	// rather than falling back to the environment silently.
	Registry *llmreg.Store
	// Models is what the environment configured, shown next to a dashboard
	// choice so an override never hides the deployment's own settings.
	Models ModelEnv
	// Auth, when enabled, requires a Bearer token on every /api/v1 call and
	// carries the token's read/write scope. The static dashboard shell itself
	// holds no data and stays public.
	Auth *auth.Set
	// MetricsSource is the /metrics URL of the process that owns the
	// consolidation and reasoner counters. The split deployment runs the
	// dashboard as its own process, so its local registry never sees them. Empty
	// keeps this process's registry.
	MetricsSource string
	// MetricsToken authenticates that scrape when the peer requires a Bearer
	// token.
	MetricsToken string
	// CostBaseline loads a stored reasoner-cost snapshot from around target,
	// used to project monthly and yearly LLM spend on the Metrics tab. Nil
	// disables the projection (e.g. a handler without database access).
	CostBaseline func(ctx context.Context, target time.Time) (observability.CostBaseline, bool, error)
	// Prices is the refresher that owns the cost table, so a saved rate is
	// republished here at once instead of waiting for the next catalogue
	// refresh. When nil, the rate is stored and only a refresher that reads the
	// table (one per process, every minute) will apply it.
	Prices *modelprice.Refresher
	// Route, when set, wraps the API after authentication and may answer from
	// another memoryspace than this handler's.
	Route func(own http.Handler) http.Handler
	// Login, when set, also lets people in with a session from a login link.
	Login *Login
}

// Register mounts the UI and API routes on the given mux.
func (h *Handler) Register(mux *http.ServeMux) {
	// The bare root has no page of its own; send it to the dashboard.
	mux.Handle("/{$}", securityHeaders(http.HandlerFunc(h.redirectToUI)))
	mux.Handle("/ui", securityHeaders(http.HandlerFunc(h.serveIndex)))
	mux.Handle("/ui/", securityHeaders(http.HandlerFunc(h.serveIndex)))
	mux.Handle("/ui/app.css", securityHeaders(h.serveStatic("static/app.css", "text/css; charset=utf-8")))
	mux.Handle("/ui/app.js", securityHeaders(h.serveStatic("static/app.js", "text/javascript; charset=utf-8")))
	mux.Handle("/ui/graph3d.js", securityHeaders(h.serveStatic("static/graph3d.js", "text/javascript; charset=utf-8")))
	mux.Handle("/ui/vendor/", securityHeaders(http.HandlerFunc(h.serveVendor)))
	mux.Handle("/ui/brand/", securityHeaders(http.HandlerFunc(h.serveBrand)))
	api := h.API()
	if h.Route != nil {
		api = h.Route(api)
	}
	protected := auth.Require(h.Auth, api)
	// Without authentication everything is open already, and a session would
	// only narrow what a visitor sees without protecting anything.
	if h.Login != nil && h.Auth.Enabled() {
		h.Login.register(mux)
		protected = h.Login.sessionOr(protected, api)
	}
	mux.Handle("/api/v1/", securityHeaders(protected))
}

// API is the /api/v1 handler on this handler's brain, without authentication:
// the caller is expected to have put a principal on the request already.
func (h *Handler) API() http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("/api/v1/recall", h.recall)
	api.HandleFunc("/api/v1/reflect", h.reflect)
	api.HandleFunc("/api/v1/remember", h.remember)
	api.HandleFunc("/api/v1/jobs", h.jobs)
	api.HandleFunc("/api/v1/jobs/", h.jobItem)
	api.HandleFunc("/api/v1/invalidate", h.invalidate)
	api.HandleFunc("/api/v1/tags/timeline", h.tagTimeline)
	api.HandleFunc("/api/v1/tags", h.tags)
	api.HandleFunc("/api/v1/namespaces", h.namespaces)
	api.HandleFunc("/api/v1/namespace-counts", h.namespaceCounts)
	api.HandleFunc("/api/v1/namespace-overrides", h.namespaceOverrides)
	api.HandleFunc("/api/v1/namespaces/", h.namespaceItem)
	api.HandleFunc("/api/v1/episodes", h.episodes)
	api.HandleFunc("/api/v1/episodes/", h.episodeItem)
	api.HandleFunc("/api/v1/patterns", h.patterns)
	api.HandleFunc("/api/v1/patterns/", h.patternItem)
	api.HandleFunc("/api/v1/facts", h.facts)
	api.HandleFunc("/api/v1/facts/", h.factItem)
	api.HandleFunc("/api/v1/goals", h.goals)
	api.HandleFunc("/api/v1/goals/", h.goalItem)
	api.HandleFunc("/api/v1/goal-events", h.goalEvents)
	api.HandleFunc("/api/v1/hypotheses", h.hypotheses)
	api.HandleFunc("/api/v1/hypotheses/", h.hypothesisItem)
	api.HandleFunc("/api/v1/hypothesis-events", h.hypothesisEvents)
	api.HandleFunc("/api/v1/contradictions", h.contradictions)
	api.HandleFunc("/api/v1/contradictions/", h.contradictionItem)
	api.HandleFunc("/api/v1/failures", h.failures)
	api.HandleFunc("/api/v1/failures/", h.failureItem)
	api.HandleFunc("/api/v1/causal-links", h.causalLinks)
	api.HandleFunc("/api/v1/causal-links/", h.causalLinkItem)
	api.HandleFunc("/api/v1/mental-models", h.mentalModels)
	api.HandleFunc("/api/v1/mental-models/", h.mentalModelItem)
	api.HandleFunc("/api/v1/runs", h.runs)
	api.HandleFunc("/api/v1/status", h.status)
	api.HandleFunc("/api/v1/retractions", h.retractions)
	api.HandleFunc("/api/v1/purge-log", h.purgeLog)
	api.HandleFunc("/api/v1/consolidation", h.consolidation)
	api.HandleFunc("/api/v1/consolidation/stages", h.consolidationStages)
	api.HandleFunc("/api/v1/consolidation/live", h.consolidationLive)
	api.HandleFunc("/api/v1/graph", h.graph)
	api.HandleFunc("/api/v1/timeline", h.timeline)
	api.HandleFunc("/api/v1/cleanup", h.cleanup)
	api.HandleFunc("/api/v1/relationships/", h.relationshipItem)
	api.HandleFunc("/api/v1/entities/merge", h.mergeEntities)
	api.HandleFunc("/api/v1/entities/rename", h.renameEntity)
	api.HandleFunc("/api/v1/entities/context", h.entityContext)
	api.HandleFunc("/api/v1/stats", h.stats)
	api.HandleFunc("/api/v1/settings/schedule", h.schedule)
	api.HandleFunc("/api/v1/consolidation/run", h.consolidationRun)
	api.HandleFunc("/api/v1/metrics", h.metrics)
	api.HandleFunc("/api/v1/providers", h.providers)
	api.HandleFunc("/api/v1/providers/", h.providerItem)
	api.HandleFunc("/api/v1/models", h.models)
	api.HandleFunc("/api/v1/models/", h.modelItem)
	api.HandleFunc("/api/v1/prices", h.prices)
	api.HandleFunc("/api/v1/prices/", h.priceItem)
	return readOnlyWeb(h.namespacePaths(api))
}

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

// readOnlyWeb blocks writes for read-only tokens. GET and HEAD are reads, and
// the dashboard's POST /api/v1/recall is a read as well.
func readOnlyWeb(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if scope.ReadOnly(r.Context()) && !isReadRequest(r) {
			writeErr(w, http.StatusForbidden, brain.ErrReadOnly)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isReadRequest(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		return true
	case http.MethodPost:
		// Recall and reflect are reads: they retrieve memories and synthesize
		// an answer, but store nothing. Mental model search is also a read.
		path := strings.TrimSuffix(r.URL.Path, "/")
		return path == "/api/v1/recall" || path == "/api/v1/reflect" || path == "/api/v1/mental-models/search"
	default:
		return false
	}
}

// namespacePaths puts the namespace path next to every namespace id in the
// JSON a read returns.
func (h *Handler) namespacePaths(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.Brain == nil || !isReadRequest(r) {
			next.ServeHTTP(w, r)
			return
		}
		buf := &bufferedResponse{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(buf, r)
		body := buf.body.Bytes()
		if buf.status == http.StatusOK && strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			body = h.Brain.AnnotateNamespaces(r.Context(), body)
			w.Header().Del("Content-Length")
		}
		w.WriteHeader(buf.status)
		_, _ = w.Write(body)
	})
}

// bufferedResponse holds an answer back so it can be annotated. Headers go
// straight to the real writer.
type bufferedResponse struct {
	http.ResponseWriter
	status int
	body   bytes.Buffer
}

func (b *bufferedResponse) WriteHeader(status int)      { b.status = status }
func (b *bufferedResponse) Write(p []byte) (int, error) { return b.body.Write(p) }

// redirectToUI sends the bare root path to the dashboard, so a visitor who
// opens the host without a path lands on the UI instead of a 404.
func (h *Handler) redirectToUI(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/ui", http.StatusFound)
}

func (h *Handler) serveIndex(w http.ResponseWriter, r *http.Request) {
	h.serveStatic("static/index.html", "text/html; charset=utf-8").ServeHTTP(w, r)
}

func (h *Handler) serveStatic(name, contentType string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		data, err := staticFS.ReadFile(name)
		if err != nil {
			http.Error(w, "ui asset missing", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", contentType)
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write(data)
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

// nonNil makes sure empty lists serialise as [] instead of null.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func writeErr(w http.ResponseWriter, status int, err error) {
	if status >= http.StatusInternalServerError {
		log.Printf("webui: %d: %v", status, err)
		writeJSON(w, status, map[string]string{"error": "internal server error"})
		return
	}
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

func errStatus(err error) int {
	switch {
	// A resource addressed by the path does not exist.
	case errors.Is(err, brain.ErrFactNotFound),
		errors.Is(err, brain.ErrEpisodeNotFound),
		errors.Is(err, brain.ErrGoalNotFound),
		errors.Is(err, brain.ErrFailureNotFound),
		errors.Is(err, brain.ErrContradictionNotFound),
		errors.Is(err, brain.ErrCausalLinkNotFound),
		errors.Is(err, brain.ErrHypothesisNotFound),
		errors.Is(err, brain.ErrMentalModelNotFound),
		errors.Is(err, brain.ErrNamespaceNotFound):
		return http.StatusNotFound
	// The request itself is wrong, so a client can tell its own mistake from a
	// server failure.
	case errors.Is(err, brain.ErrEmptyContent),
		errors.Is(err, brain.ErrContentTooLong),
		errors.Is(err, brain.ErrUnknownSourceFacts),
		errors.Is(err, brain.ErrInvalidPath),
		errors.Is(err, brain.ErrNamespacesRequired),
		errors.Is(err, brain.ErrMentalModelNotGrounded),
		errors.Is(err, brain.ErrMentalModelRefreshInFlight),
		errors.Is(err, brain.ErrReasonRequired),
		errors.Is(err, brain.ErrInvalidExternalKey),
		errors.Is(err, brain.ErrSupersedesNeedsKey),
		errors.Is(err, brain.ErrMergeInvalid),
		errors.Is(err, brain.ErrMergeNote),
		errors.Is(err, brain.ErrRenameInvalid),
		errors.Is(err, brain.ErrEntityNameRequired):
		return http.StatusBadRequest
	case errors.Is(err, brain.ErrResolutionRequired):
		return http.StatusBadRequest
	// The target is still there and still readable, but it already carries a
	// retraction: a second one would say the same thing twice.
	case errors.Is(err, brain.ErrAlreadyRetracted),
		errors.Is(err, brain.ErrExternalKeyExists):
		return http.StatusConflict
	case errors.Is(err, brain.ErrExternalKeyNotFound),
		errors.Is(err, brain.ErrEntityNotFound),
		errors.Is(err, brain.ErrRelationshipNotFound):
		return http.StatusNotFound
	case errors.Is(err, llmreg.ErrProviderNotFound):
		return http.StatusNotFound
	case errors.Is(err, llmreg.ErrModelRequired), errors.Is(err, llmreg.ErrPurposeUnknown),
		errors.Is(err, llmreg.ErrPriceInvalid), errors.Is(err, llmreg.ErrInvalidBaseURL):
		return http.StatusBadRequest
	case errors.Is(err, brain.ErrReadOnly):
		return http.StatusForbidden
	case errors.Is(err, account.ErrMemoryLimit), errors.Is(err, account.ErrLLMLimit):
		return http.StatusTooManyRequests
	default:
		return http.StatusInternalServerError
	}
}

func readBody(r *http.Request, v any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return errors.New("empty request body")
	}
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}

func namespacesParam(r *http.Request) []string {
	values := r.URL.Query()["namespaces"]
	var out []string
	for _, v := range values {
		for _, part := range strings.Split(v, ",") {
			if p := strings.TrimSpace(part); p != "" {
				out = append(out, p)
			}
		}
	}
	if len(out) == 0 {
		out = []string{"/"}
	}
	return out
}

func pagination(r *http.Request) brain.Pagination {
	return brain.Pagination{
		Offset: intQuery(r, "offset"),
		Limit:  intQuery(r, "limit"),
	}.Sanitize()
}

func intQuery(r *http.Request, name string) int {
	n, _ := strconv.Atoi(r.URL.Query().Get(name))
	return n
}

// parseIDList reads a comma-separated list of positive ids. The cap matches one
// page of list rows: a dashboard page can name at most two facts per link, and a
// larger list means the caller is asking for something other than labels.
func parseIDList(raw string) ([]int64, error) {
	const maxIDs = 200
	parts := strings.Split(raw, ",")
	if len(parts) > maxIDs {
		return nil, fmt.Errorf("ids: at most %d per request", maxIDs)
	}
	seen := make(map[int64]bool, len(parts))
	ids := make([]int64, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		id, err := strconv.ParseInt(p, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("ids: %q is not a positive id", p)
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, errors.New("ids: empty list")
	}
	return ids, nil
}

// pathID reads the id (and optional action) from /api/v1/<resource>/<id>[/<action>].
// It used to index the whole path, so it read the resource name as the id and every
// GET/DELETE/POST on an item answered "invalid id".
func pathID(r *http.Request) (int64, string, error) {
	rest := strings.TrimPrefix(strings.Trim(r.URL.Path, "/"), "api/v1/")
	parts := strings.Split(rest, "/") // <resource>, <id>, <action>
	if len(parts) < 2 {
		return 0, "", errors.New("missing id")
	}
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || id <= 0 {
		return 0, "", errors.New("invalid id")
	}
	action := ""
	if len(parts) > 2 {
		action = parts[2]
	}
	return id, action, nil
}

func ptrInt64(r *http.Request, name string) *int64 {
	s := r.URL.Query().Get(name)
	if s == "" {
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return nil
	}
	return &n
}

func hdl(w http.ResponseWriter, err error) bool {
	if err != nil {
		writeErr(w, errStatus(err), err)
		return false
	}
	return true
}

// total tells the client how many rows the unpaged list holds, so a dashboard
// can show "showing 101-200 of 1,240" instead of silently stopping at one page.
func total(w http.ResponseWriter, n int) {
	w.Header().Set("X-Total-Count", strconv.Itoa(n))
}

type factJSON struct {
	ID          int64      `json:"id"`
	NamespaceID int64      `json:"namespace_id"`
	Content     string     `json:"content"`
	Confidence  float32    `json:"confidence"`
	Entity      *string    `json:"entity"`
	Property    *string    `json:"property"`
	Value       *string    `json:"value"`
	ValidFrom   *time.Time `json:"valid_from"`
	ValidUntil  *time.Time `json:"valid_until"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
	Tags        []string   `json:"tags"`
}

func factToJSON(f models.Fact) factJSON {
	return factJSON{
		ID: f.ID, NamespaceID: f.NamespaceID, Content: f.Content,
		Confidence: f.Confidence, Entity: f.Entity, Property: f.Property,
		Value: f.Value, ValidFrom: f.ValidFrom, ValidUntil: f.ValidUntil,
		CreatedAt: f.CreatedAt, UpdatedAt: f.UpdatedAt, Tags: nonNilStrings(f.Tags),
	}
}

// nonNilStrings keeps a JSON list from turning into null when a memory carries no
// tags; the dashboard then renders "" instead of having to special-case null.
func nonNilStrings(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// tagsParam reads ?tags=a,b&tags=c into a list, the same shape the mental-model
// endpoints accept.
func tagsParam(r *http.Request) []string {
	var tags []string
	for _, v := range r.URL.Query()["tags"] {
		for _, t := range strings.Split(v, ",") {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, t)
			}
		}
	}
	return tags
}

// sinceParam reads ?since= as the lower bound for reporting endpoints. A bound
// that cannot be parsed is ignored rather than fatal: the endpoint still answers
// the unfiltered question, which is more useful than a 400 for a typo.
func sinceParam(r *http.Request) *time.Time {
	since, err := parseTimeBound(r.URL.Query().Get("since"))
	if err != nil {
		return nil
	}
	return since
}

// monthsParam reads how many months a trend looks back, defaulting to a year.
func monthsParam(r *http.Request) int {
	n := intQuery(r, "months")
	if n <= 0 {
		return 12
	}
	return n
}

type episodeJSON struct {
	ID          int64     `json:"id"`
	NamespaceID int64     `json:"namespace_id"`
	Content     string    `json:"content"`
	OccurredAt  time.Time `json:"occurred_at"`
	CreatedAt   time.Time `json:"created_at"`
	Tags        []string  `json:"tags"`
	// ExternalRefs is only present on a single episode and on a ?ref= list.
	ExternalRefs []string `json:"external_refs,omitempty"`
}

func episodeToJSON(e models.Episode) episodeJSON {
	return episodeJSON{
		ID: e.ID, NamespaceID: e.NamespaceID, Content: e.Content,
		OccurredAt: e.OccurredAt, CreatedAt: e.CreatedAt, Tags: nonNilStrings(e.Tags),
		ExternalRefs: e.ExternalRefs,
	}
}
