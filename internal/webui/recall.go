package webui

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/brain"
)

func (h *Handler) recall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var body struct {
		Query      string   `json:"query"`
		Namespaces []string `json:"namespaces"`
		Limit      int      `json:"limit"`
		// Trace asks for an explanation of the ranking next to the results: per
		// result where each search arm placed it, plus the steps of the recall.
		// A traced recall does not count as use of the facts it returns.
		Trace bool `json:"trace"`
		// Types limits the search to "fact", "episode", "failure" and/or "goal";
		// empty means facts and episodes.
		Types []string `json:"types"`
		// Tags narrows the search to memories carrying every listed tag (AND).
		Tags []string `json:"tags"`
		// TagsAny narrows the search to memories carrying at least one of these
		// tags (OR). Combined with tags it means every tag in tags and one here.
		TagsAny []string `json:"tags_any"`
		// AsOf is an RFC 3339 moment: recall what was known then.
		AsOf string `json:"as_of"`
		From string `json:"from"`
		To   string `json:"to"`
		// KnownFrom and KnownTo are a half-open knowledge-time window; as_of is its
		// point form and cannot be combined with them.
		KnownFrom string `json:"known_from"`
		KnownTo   string `json:"known_to"`
		// Graph overrides the configured graph arm for this call: true forces it
		// on, false forces it off, absent keeps the configuration.
		Graph *bool `json:"graph"`
		// MMR overrides the configured MMR lambda for this call: 0 disables MMR,
		// 1 maximises diversity, 0.5 balances. Absent keeps the configuration.
		MMR *float64 `json:"mmr"`
	}
	if err := readBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if len(body.Namespaces) == 0 {
		body.Namespaces = []string{"/"}
	}
	opts := brain.RecallOptions{Types: body.Types, Tags: body.Tags, TagsAny: body.TagsAny}
	for _, t := range body.Types {
		if t != "fact" && t != "episode" && t != "failure" && t != "goal" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid type %q: use fact, episode, failure or goal", t))
			return
		}
	}
	if body.AsOf != "" {
		t, err := time.Parse(time.RFC3339, body.AsOf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid as_of: %w", err))
			return
		}
		opts.AsOf = &t
	}
	from, err := parseTimeBound(body.From)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid from: %w", err))
		return
	}
	opts.From = from
	to, err := parseTimeBound(body.To)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid to: %w", err))
		return
	}
	opts.To = to
	knownFrom, err := parseTimeBound(body.KnownFrom)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid known_from: %w", err))
		return
	}
	opts.KnownFrom = knownFrom
	knownTo, err := parseTimeBound(body.KnownTo)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid known_to: %w", err))
		return
	}
	opts.KnownTo = knownTo
	opts.Graph = body.Graph
	opts.MMR = body.MMR
	if body.Trace {
		results, trace, err := h.Brain.RecallDetailed(r.Context(), body.Namespaces, body.Query, body.Limit, opts)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"results": results, "trace": trace})
		return
	}
	results, err := h.Brain.RecallWith(r.Context(), body.Namespaces, body.Query, body.Limit, opts)
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// reflect answers a question by recalling relevant memories and synthesizing
// an answer with the LLM. It is a read operation: it recalls memories and calls
// the reasoner, but stores nothing.
func (h *Handler) reflect(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var body struct {
		Query            string   `json:"query"`
		Namespaces       []string `json:"namespaces"`
		Limit            int      `json:"limit"`
		Context          string   `json:"context"`
		Types            []string `json:"types"`
		AsOf             string   `json:"as_of"`
		From             string   `json:"from"`
		To               string   `json:"to"`
		KnownFrom        string   `json:"known_from"`
		KnownTo          string   `json:"known_to"`
		MMR              *float64 `json:"mmr"`
		SkipMentalModels bool     `json:"skip_mental_models"`
		SkipPatterns     bool     `json:"skip_patterns"`
		MentalModelTags  []string `json:"mental_model_tags"`
		// Tags ground the answer only on memories carrying every listed tag;
		// TagsAny on memories carrying at least one of them. They compose.
		Tags    []string `json:"tags"`
		TagsAny []string `json:"tags_any"`
	}
	if err := readBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(body.Query) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("query is required"))
		return
	}
	if len(body.Namespaces) == 0 {
		body.Namespaces = []string{"/"}
	}
	for _, t := range body.Types {
		if t != "fact" && t != "episode" && t != "failure" && t != "goal" {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid type %q: use fact, episode, failure or goal", t))
			return
		}
	}
	opts := brain.ReflectOptions{
		Namespaces:       body.Namespaces,
		Limit:            body.Limit,
		Context:          body.Context,
		Types:            body.Types,
		Tags:             body.Tags,
		TagsAny:          body.TagsAny,
		MMR:              body.MMR,
		SkipMentalModels: body.SkipMentalModels,
		SkipPatterns:     body.SkipPatterns,
		MentalModelTags:  body.MentalModelTags,
	}
	if body.AsOf != "" {
		t, err := time.Parse(time.RFC3339, body.AsOf)
		if err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid as_of: %w", err))
			return
		}
		opts.AsOf = &t
	}
	from, err := parseTimeBound(body.From)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid from: %w", err))
		return
	}
	opts.From = from
	to, err := parseTimeBound(body.To)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid to: %w", err))
		return
	}
	opts.To = to
	knownFrom, err := parseTimeBound(body.KnownFrom)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid known_from: %w", err))
		return
	}
	opts.KnownFrom = knownFrom
	knownTo, err := parseTimeBound(body.KnownTo)
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid known_to: %w", err))
		return
	}
	opts.KnownTo = knownTo

	result, err := h.Brain.Reflect(r.Context(), body.Query, opts)
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func parseTimeBound(value string) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return &parsed, nil
		}
	}
	return nil, fmt.Errorf("use RFC3339 or YYYY-MM-DD")
}

// remember stores a new episode (a memory). It mirrors the MCP "remember" tool:
// content is required; namespace defaults to the token's first allowed namespace
// (or "/"), importance to 0.5, and occurred_at to now. The response shape is the
// same as the MCP tool's, so headless clients can share one parser.
func (h *Handler) remember(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var body struct {
		Content    string   `json:"content"`
		Namespace  string   `json:"namespace"`
		Namespaces []string `json:"namespaces"`
		Importance *float32 `json:"importance"`
		OccurredAt string   `json:"occurred_at"`
		Tags       []string `json:"tags"`
		// ExternalKey makes the write keyed (idempotent; see brain.RememberOptions).
		// Sources is accepted as an alias of ExternalRefs so a client ported from
		// Hindsight keeps its field name.
		ExternalKey  string   `json:"external_key"`
		ExternalRefs []string `json:"external_refs"`
		Sources      []string `json:"sources"`
		Supersedes   bool     `json:"supersedes"`
		// Async answers 202 with a job id instead of waiting for the write. The
		// gates still run now; only the embedding and the insert are deferred.
		Async bool `json:"async"`
		// CompleteGoal closes that goal in the same write (see brain.RememberOptions).
		CompleteGoal *int64 `json:"complete_goal"`
	}
	if err := readBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var occurredAt *time.Time
	if body.OccurredAt != "" {
		t, err := time.Parse(time.RFC3339, body.OccurredAt)
		if err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid occurred_at: %w", err))
			return
		}
		occurredAt = &t
	}
	importance := brain.DefaultImportance
	if body.Importance != nil {
		importance = *body.Importance
		if importance < 0 || importance > 1 || importance != importance {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("importance must be between 0 and 1, got %v", importance))
			return
		}
	}
	namespace := rememberNamespace(body.Namespace, body.Namespaces)

	// A deferred write is accepted before it is stored, so the caller must be
	// able to see how it ended. Only the embedding and the insert move; the
	// gates run here, and a refused write is still refused now.
	if body.Async {
		payload, decision, err := h.Brain.AdmitWrite(r.Context(), namespace, body.Content, importance, body.Tags)
		if errors.Is(err, brain.ErrSocialCloser) {
			writeJSON(w, http.StatusOK, map[string]any{"skipped": true, "reason": brain.ErrSocialCloser.Error()})
			return
		}
		if errors.Is(err, brain.ErrWriteFiltered) {
			writeJSON(w, http.StatusOK, map[string]any{
				"skipped":       true,
				"reason":        err.Error(),
				"secret_labels": decision.SecretLabels,
				"noise_score":   decision.NoiseScore,
			})
			return
		}
		if !hdl(w, err) {
			return
		}
		payload.OccurredAt = occurredAt
		payload.ExternalKey = body.ExternalKey
		payload.ExternalRefs = append(body.ExternalRefs, body.Sources...)
		payload.Supersedes = body.Supersedes
		payload.CompleteGoal = body.CompleteGoal

		jobID, err := h.Brain.EnqueueWrite(r.Context(), payload)
		if !hdl(w, err) {
			return
		}
		w.Header().Set("Location", fmt.Sprintf("/api/v1/jobs/%d", jobID))
		resp := map[string]any{
			"job_id":    jobID,
			"state":     brain.WriteJobQueued,
			"namespace": namespace,
			"message":   "Write accepted; it is stored as soon as a worker picks it up",
		}
		if decision.Action == "warn" {
			resp["warning"] = "queued with warnings"
			resp["reasons"] = decision.Reasons
			resp["secret_labels"] = decision.SecretLabels
			resp["noise_score"] = decision.NoiseScore
		}
		writeJSON(w, http.StatusAccepted, resp)
		return
	}

	out, err := h.Brain.RememberWithOutcome(r.Context(), namespace, body.Content, brain.RememberOptions{
		OccurredAt:   occurredAt,
		Importance:   importance,
		Tags:         body.Tags,
		ExternalKey:  body.ExternalKey,
		ExternalRefs: append(body.ExternalRefs, body.Sources...),
		Supersedes:   body.Supersedes,
	})
	id, decision := out.ID, out.Decision
	if errors.Is(err, brain.ErrSocialCloser) {
		// Nothing is wrong with the request; the content just is not a memory.
		// 200 (not 201) keeps clients from reporting a row that was never created,
		// and "skipped" tells an automatic capture loop to move on quietly.
		writeJSON(w, http.StatusOK, map[string]any{
			"skipped": true,
			"reason":  brain.ErrSocialCloser.Error(),
		})
		return
	}
	if errors.Is(err, brain.ErrWriteFiltered) {
		writeJSON(w, http.StatusOK, map[string]any{
			"skipped":       true,
			"reason":        err.Error(),
			"secret_labels": decision.SecretLabels,
			"noise_score":   decision.NoiseScore,
		})
		return
	}
	if !hdl(w, err) {
		return
	}
	resp := map[string]any{"id": id, "message": "Memory remembered successfully"}
	if decision.Action == "warn" {
		resp["warning"] = "stored with warnings"
		resp["reasons"] = decision.Reasons
		resp["secret_labels"] = decision.SecretLabels
		resp["noise_score"] = decision.NoiseScore
	}
	if out.SupersededID != 0 {
		resp["superseded"] = out.SupersededID
		resp["facts_ended"] = out.FactsEnded
	}
	if out.Unchanged {
		// A replay of a keyed write: nothing was created, so 200 and not 201.
		resp["unchanged"] = true
		resp["message"] = "Memory already up to date"
		writeJSON(w, http.StatusOK, resp)
		return
	}
	writeJSON(w, http.StatusCreated, resp)
}

// jobs serves the deferred write queue: what is waiting, what failed, and what a
// client's 202 turned into. A queue nobody can read is a queue nobody trusts.
func (h *Handler) jobs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	state := r.URL.Query().Get("state")
	switch state {
	case "", brain.WriteJobQueued, brain.WriteJobRunning, brain.WriteJobDone,
		brain.WriteJobSkipped, brain.WriteJobFailed:
	default:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid state %q", state))
		return
	}
	items, err := h.Brain.ListWriteJobs(r.Context(), state, pagination(r))
	if !hdl(w, err) {
		return
	}
	n, err := h.Brain.CountWriteJobs(r.Context(), state)
	if !hdl(w, err) {
		return
	}
	total(w, n)
	writeJSON(w, http.StatusOK, nonNil(items))
}

// jobItem answers one job. This is how a caller learns what its accepted write
// became: done with an episode id, skipped with the refusal, or failed with the
// reason.
func (h *Handler) jobItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	id, _, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	job, err := h.Brain.GetWriteJob(r.Context(), id)
	if errors.Is(err, brain.ErrWriteJobNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, job)
}

// rememberNamespace picks the target namespace for a write: the first explicit
// slug in the request, or the first entry of the array, or the root namespace.
func rememberNamespace(single string, many []string) string {
	if s := strings.TrimSpace(single); s != "" {
		return s
	}
	for _, s := range many {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return "/"
}
