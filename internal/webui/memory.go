package webui

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/models"
)

// episodeDetail is one episode plus the facts it was consolidated into. The
// dashboard's context panel is the only caller: it answers "what did this
// memory become?" without a second round trip.
type episodeDetail struct {
	Episode episodeJSON `json:"episode"`
	Facts   []factJSON  `json:"facts"`
}

func (h *Handler) episodes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var (
		items []models.Episode
		n     int
		err   error
	)
	// ?ref= reads one conversation back: oldest first, tags do not apply.
	if ref := r.URL.Query().Get("ref"); ref != "" {
		items, n, err = h.Brain.ListEpisodesByRef(r.Context(), namespacesParam(r), ref, pagination(r))
	} else {
		items, err = h.Brain.ListEpisodes(r.Context(), namespacesParam(r), tagsParam(r), pagination(r))
		if err == nil {
			n, err = h.Brain.CountEpisodes(r.Context(), namespacesParam(r), tagsParam(r))
		}
	}
	if !hdl(w, err) {
		return
	}
	total(w, n)
	out := make([]episodeJSON, 0, len(items))
	for _, e := range items {
		out = append(out, episodeToJSON(e))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) episodeItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			e, err := h.Brain.GetEpisode(r.Context(), id)
			if !hdl(w, err) {
				return
			}
			facts, err := h.Brain.FactsFromEpisode(r.Context(), id)
			if !hdl(w, err) {
				return
			}
			out := make([]factJSON, 0, len(facts))
			for _, f := range facts {
				out = append(out, factToJSON(f))
			}
			writeJSON(w, http.StatusOK, episodeDetail{Episode: episodeToJSON(*e), Facts: out})
		case http.MethodDelete:
			counts, err := h.Brain.PurgeEpisode(r.Context(), id, brain.PurgeOptions{
				Reason: "deleted from the dashboard",
				Actor:  "dashboard",
			})
			if !hdl(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"status": "purged", "removed": counts})
		default:
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		}
	case "retract":
		// The dashboard works from an id: retracting by query would let a
		// near-duplicate episode answer for the one the reader clicked.
		h.doRetract(w, r, func(reason, actor string) (*brain.Retraction, error) {
			return h.Brain.RetractEpisodeByID(r.Context(), id, reason, actor)
		})
	default:
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	}
}

func (h *Handler) facts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	query := r.URL.Query()
	// ids resolves a known set of facts regardless of age or ordering. The
	// dashboard uses it for causal-link labels, which point at facts that may sit
	// outside the newest page. It ignores every other filter on purpose.
	if raw := query.Get("ids"); raw != "" {
		ids, err := parseIDList(raw)
		if err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		items, err := h.Brain.FactsByIDs(r.Context(), ids)
		if !hdl(w, err) {
			return
		}
		out := make([]factJSON, 0, len(items))
		for _, f := range items {
			out = append(out, factToJSON(f))
		}
		total(w, len(out))
		writeJSON(w, http.StatusOK, map[string]any{"items": out, "total": len(out)})
		return
	}
	from, err := parseTimeBound(query.Get("from"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid from: %w", err))
		return
	}
	to, err := parseTimeBound(query.Get("to"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid to: %w", err))
		return
	}
	asOf, err := parseTimeBound(query.Get("as_of"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid as_of: %w", err))
		return
	}
	knownFrom, err := parseTimeBound(query.Get("known_from"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid known_from: %w", err))
		return
	}
	knownTo, err := parseTimeBound(query.Get("known_to"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid known_to: %w", err))
		return
	}
	items, err := h.Brain.QueryFactsWindow(r.Context(), namespacesParam(r), nil, nil, asOf, from, to, knownFrom, knownTo, tagsParam(r), pagination(r))
	if !hdl(w, err) {
		return
	}
	count, err := h.Brain.CountFactsWindow(r.Context(), namespacesParam(r), nil, nil, asOf, from, to, knownFrom, knownTo, tagsParam(r))
	if !hdl(w, err) {
		return
	}
	total(w, count)
	out := make([]factJSON, 0, len(items))
	for _, f := range items {
		out = append(out, factToJSON(f))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": out, "total": count})
}

func (h *Handler) factItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			f, err := h.Brain.GetFact(r.Context(), id)
			if !hdl(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, factToJSON(*f))
		case http.MethodDelete:
			counts, err := h.Brain.PurgeFact(r.Context(), id, brain.PurgeOptions{
				Reason: "deleted from the dashboard",
				Actor:  "dashboard",
			})
			if !hdl(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"status": "purged", "removed": counts})
		default:
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		}
	case "confidence":
		if r.Method != http.MethodPost && r.Method != http.MethodPut {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		var body struct {
			Confidence float32 `json:"confidence"`
		}
		if err := readBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !hdl(w, h.Brain.UpdateFactConfidence(r.Context(), id, body.Confidence)) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "updated"})
	case "sources":
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		episodes, err := h.Brain.EpisodesForFact(r.Context(), id)
		if !hdl(w, err) {
			return
		}
		out := make([]episodeJSON, 0, len(episodes))
		for _, e := range episodes {
			out = append(out, episodeToJSON(e))
		}
		writeJSON(w, http.StatusOK, map[string]any{"episodes": out})
	case "retract":
		h.doRetract(w, r, func(reason, actor string) (*brain.Retraction, error) {
			return h.Brain.RetractFact(r.Context(), id, reason, actor)
		})
	default:
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	}
}

// retractBody is what the dashboard sends when it withdraws a memory. The
// reason is required: brain rejects a retraction without one, because it would
// then be indistinguishable from a forget.
type retractBody struct {
	Reason string `json:"reason"`
	Actor  string `json:"actor"`
}

// doRetract runs the shared part of both retract handlers: read the reason, pick
// the actor, and answer with the recorded retraction.
func (h *Handler) doRetract(w http.ResponseWriter, r *http.Request, retract func(reason, actor string) (*brain.Retraction, error)) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var body retractBody
	if err := readBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	actor := strings.TrimSpace(body.Actor)
	if actor == "" {
		actor = "dashboard"
	}
	res, err := retract(body.Reason, actor)
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, res)
}

// retractions lists recorded withdrawals. They are the counterweight to a purge:
// the claim is gone from memory but not from the record.
func (h *Handler) retractions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.Retractions(r.Context(), namespacesParam(r), intQuery(r, "limit"))
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// purgeLog lists hard deletes. It is deliberately global and not filtered by
// namespace: a purge record outlives the namespace it happened in, which may
// itself have been purged since.
func (h *Handler) purgeLog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.PurgeLog(r.Context(), intQuery(r, "limit"))
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, items)
}

// patterns lists the regularities consolidation extracted. They were written and
// never read: no route, no tool, no tab. Reading them is how you decide whether
// they are patterns or just facts written twice.
func (h *Handler) patterns(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.QueryPatterns(r.Context(), namespacesParam(r), pagination(r))
	if !hdl(w, err) {
		return
	}
	n, err := h.Brain.CountPatterns(r.Context(), namespacesParam(r))
	if !hdl(w, err) {
		return
	}
	total(w, n)
	writeJSON(w, http.StatusOK, nonNil(items))
}

// patternItem deletes one pattern. A soft delete: the row stops being listed and
// the consolidation that produced it is not touched.
func (h *Handler) patternItem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	id, _, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if err := h.Brain.DeletePattern(r.Context(), id); errors.Is(err, brain.ErrPatternNotFound) {
		writeErr(w, http.StatusNotFound, err)
		return
	} else if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
}

// invalidate retires the live episode holding an external_key — the pure
// invalidation of a rejection, for mirrors keyed by the caller's own ids
// (design-gaia-parity.md, phase 3). With a reason the withdrawal is recorded
// as a retraction. 200 on retirement as on a replay; 404 when the key never
// held an episode in this namespace, which is how a desynchronised mirror
// announces itself.
func (h *Handler) invalidate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var body struct {
		Namespace   string `json:"namespace"`
		ExternalKey string `json:"external_key"`
		Reason      string `json:"reason"`
		Actor       string `json:"actor"`
	}
	if err := readBody(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if strings.TrimSpace(body.ExternalKey) == "" {
		writeErr(w, http.StatusBadRequest, errors.New("external_key is required"))
		return
	}
	out, err := h.Brain.InvalidateKeyed(r.Context(),
		rememberNamespace(body.Namespace, nil), body.ExternalKey, body.Reason, body.Actor)
	if !hdl(w, err) {
		return
	}
	resp := map[string]any{
		"id":                  out.ID,
		"content":             out.Content,
		"already_invalidated": out.AlreadyInvalidated,
		"facts_ended":         out.FactsEnded,
	}
	if out.Retraction != nil {
		resp["retraction"] = out.Retraction
	}
	if out.AlreadyInvalidated {
		resp["message"] = "Already invalidated"
	} else {
		resp["message"] = "Memory invalidated"
	}
	writeJSON(w, http.StatusOK, resp)
}

func (h *Handler) tags(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.ListTags(r.Context(), namespacesParam(r), sinceParam(r), pagination(r).Limit)
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, nonNil(items))
}

func (h *Handler) tagTimeline(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.TagTimeline(r.Context(), namespacesParam(r), tagsParam(r), monthsParam(r))
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, nonNil(items))
}

func (h *Handler) namespaces(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := h.Brain.ListNamespaces(r.Context(), nil, pagination(r))
		if !hdl(w, err) {
			return
		}
		n, err := h.Brain.CountNamespaces(r.Context(), nil)
		if !hdl(w, err) {
			return
		}
		total(w, n)
		writeJSON(w, http.StatusOK, nonNil(items))
	case http.MethodPost:
		var body struct {
			Slug        string `json:"slug"`
			Name        string `json:"name"`
			Description string `json:"description"`
		}
		if err := readBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if body.Name == "" {
			body.Name = body.Slug
		}
		id, err := h.Brain.CreateNamespace(r.Context(), body.Slug, body.Name, body.Description)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusCreated, map[string]int64{"id": id})
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

// namespacePath reads /api/v1/namespaces/{slug}[/config]. A slug starts with
// "/" and may have several segments; it arrives percent-encoded (the dashboard)
// or as plain path segments. The escaped path is split, so an encoded slug that
// ends in "config" stays a slug. An empty slug means there is none.
func namespacePath(r *http.Request) (slug string, config bool) {
	rest := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v1/namespaces/")
	rest, config = strings.CutSuffix(strings.TrimSuffix(rest, "/"), "/config")
	slug, err := url.PathUnescape(rest)
	if err != nil || slug == "" {
		return "", false
	}
	if !strings.HasPrefix(slug, "/") {
		slug = "/" + slug
	}
	return slug, config
}

func (h *Handler) namespaceItem(w http.ResponseWriter, r *http.Request) {
	slug, config := namespacePath(r)
	if slug == "" {
		writeErr(w, http.StatusNotFound, errors.New("not found"))
		return
	}
	if config {
		h.namespaceConfig(w, r, slug)
		return
	}
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	ns, err := h.Brain.GetNamespace(r.Context(), slug)
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, ns)
}

// namespaceConfig serves /api/v1/namespaces/{slug}/config: GET returns the
// effective configuration (defaults merged with ancestor and own overrides) and
// the namespace's own overrides; PUT replaces the own overrides; DELETE removes
// them so the namespace inherits again. DELETE with ?key= removes one key.
func (h *Handler) namespaceConfig(w http.ResponseWriter, r *http.Request, slug string) {
	switch r.Method {
	case http.MethodGet:
		cfg, err := h.Brain.GetNamespaceConfig(r.Context(), slug)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, cfg)
	case http.MethodPut:
		var body struct {
			Overrides map[string]any `json:"overrides"`
		}
		if err := readBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if err := h.Brain.SetNamespaceConfig(r.Context(), slug, body.Overrides); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		cfg, err := h.Brain.GetNamespaceConfig(r.Context(), slug)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, cfg)
	case http.MethodDelete:
		if key := r.URL.Query().Get("key"); key != "" {
			if err := h.Brain.DeleteNamespaceConfigKey(r.Context(), slug, key); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		} else {
			if err := h.Brain.DeleteNamespaceConfig(r.Context(), slug); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

// namespaceOverrides serves which config keys each namespace overrides itself,
// so the namespaces screen can mark the ones that differ from the default.
func (h *Handler) namespaceOverrides(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	keys, err := h.Brain.NamespaceOverrideKeys(r.Context())
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, keys)
}

// namespaceCounts serves what each namespace holds, counted in the database.
// The namespaces screen used to count list pages, which stop at 1000 rows.
func (h *Handler) namespaceCounts(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	counts, err := h.Brain.NamespaceCounts(r.Context())
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, counts)
}
