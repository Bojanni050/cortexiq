package webui

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Bojanni050/cortexiq/internal/brain"
	"github.com/Bojanni050/cortexiq/internal/schedule"
)

func (h *Handler) runs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.ListConsolidationRuns(r.Context(), namespacesParam(r), pagination(r))
	if !hdl(w, err) {
		return
	}
	n, err := h.Brain.CountConsolidationRuns(r.Context(), namespacesParam(r))
	if !hdl(w, err) {
		return
	}
	total(w, n)
	writeJSON(w, http.StatusOK, nonNil(items))
}

// scheduleView is the stored schedule plus the choices the dashboard may offer,
// so the UI never has to hardcode them.
type scheduleView struct {
	schedule.Config
	Modes     []schedule.Mode `json:"modes"`
	Intervals []int           `json:"intervals"`
}

// schedule reads or replaces the global consolidation schedule. The background
// consolidator picks the new value up immediately; no restart is needed.
func (h *Handler) schedule(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		cfg, err := h.Brain.ScheduleConfig(r.Context())
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, scheduleView{
			Config:    cfg,
			Modes:     schedule.Modes(),
			Intervals: schedule.IntervalChoices(),
		})
	case http.MethodPut:
		var req schedule.Config
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
			writeErr(w, http.StatusBadRequest, fmt.Errorf("invalid schedule: %w", err))
			return
		}
		if err := h.Brain.SetScheduleConfig(r.Context(), req); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, req)
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

// consolidation reports the extraction backlog: how many episodes are waiting
// for consolidation and when it last ran. A memory that was just written is only
// an episode, so without this the dashboard looks broken for a few minutes.
func (h *Handler) consolidation(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	st, err := h.Brain.ConsolidationStatus(r.Context(), namespacesParam(r))
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// consolidationRun asks the background consolidator to start a full round now.
// The request is a Postgres notification, so it answers 202 as soon as it is
// sent: the round itself runs in the consolidator process and shows up under
// Runs. A read-only token is refused by readOnlyWeb, since this is a POST.
func (h *Handler) consolidationRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	if err := h.Brain.RequestConsolidationRound(r.Context()); !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]any{"requested": true})
}

// consolidationStages reports checkpoints that stopped moving while work waits
// behind them. A run that fails on the same batch looks healthy from every other
// angle — no error in the list, no counter moving — so this is the only place
// where "consolidation is stuck" is visible.
func (h *Handler) consolidationStages(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.ConsolidationStageStalls(r.Context(), namespacesParam(r))
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, nonNil(items))
}

func (h *Handler) stats(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	st, err := h.Brain.Stats(r.Context())
	if !hdl(w, err) {
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// generateMentalModelInBackground runs a refresh after the response is sent.
// The request context dies with the response, so the refresh gets its own
// lifetime; it keeps the request's values (trace/scope), not its cancellation.
func (h *Handler) generateMentalModelInBackground(ctx context.Context, id int64) {
	base := context.WithoutCancel(ctx)
	go func() {
		ctx, cancel := context.WithTimeout(base, 5*time.Minute)
		defer cancel()
		// A generation may already be running for this model (the sweep, or the
		// refresh that preceded an edit). Wait for it and try again: dropping the
		// request would leave the content answering the old question.
		for attempt := 0; attempt < 10; attempt++ {
			_, err := h.Brain.RefreshMentalModel(ctx, id)
			if err == nil {
				return
			}
			if errors.Is(err, brain.ErrMentalModelRefreshInFlight) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(3 * time.Second):
					continue
				}
			}
			log.Printf("mental model %d: background generation failed: %v", id, err)
			return
		}
		log.Printf("mental model %d: background generation still in flight after 30s", id)
	}()
}

func (h *Handler) mentalModels(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		var tags []string
		for _, v := range r.URL.Query()["tags"] {
			for _, t := range strings.Split(v, ",") {
				if t = strings.TrimSpace(t); t != "" {
					tags = append(tags, t)
				}
			}
		}
		items, err := h.Brain.ListMentalModels(r.Context(), namespacesParam(r), tags, pagination(r))
		if !hdl(w, err) {
			return
		}
		n, err := h.Brain.CountMentalModels(r.Context(), namespacesParam(r), tags)
		if !hdl(w, err) {
			return
		}
		total(w, n)
		writeJSON(w, http.StatusOK, nonNil(items))
	case http.MethodPost:
		var body struct {
			Name        string   `json:"name"`
			SourceQuery string   `json:"source_query"`
			Namespaces  []string `json:"namespaces"`
			Tags        []string `json:"tags"`
			MaxTokens   int      `json:"max_tokens"`
			mentalModelSettingsBody
			// Async returns as soon as the row exists and generates its content
			// in the background. The dashboard uses it so the dialog can close
			// immediately instead of holding the user for a 30-second reflect.
			Async bool `json:"async"`
		}
		if err := readBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if strings.TrimSpace(body.Name) == "" || strings.TrimSpace(body.SourceQuery) == "" {
			writeErr(w, http.StatusBadRequest, errors.New("name and source_query are required"))
			return
		}
		// No namespace (or "/") means a global model: it reads every namespace and
		// is available to reflect everywhere. A named namespace scopes it there.
		var nsID *int64
		if len(body.Namespaces) > 0 {
			nsPath := strings.TrimSpace(body.Namespaces[0])
			if nsPath != "" && nsPath != "/" {
				id, err := h.Brain.NamespaceIDByPath(r.Context(), nsPath)
				if !hdl(w, err) {
					return
				}
				nsID = &id
			}
		}
		opts := brain.CreateMentalModelOptions{
			Name:        body.Name,
			SourceQuery: body.SourceQuery,
			Tags:        body.Tags,
			MaxTokens:   body.MaxTokens,
			NamespaceID: nsID,
			Settings:    body.patch(),
		}
		if body.Async {
			mm, err := h.Brain.CreateMentalModelQueued(r.Context(), opts)
			if !hdl(w, err) {
				return
			}
			// The request context dies with the response, so the refresh needs
			// its own lifetime. It keeps the request's values (trace/scope) but
			// not its cancellation.
			h.generateMentalModelInBackground(r.Context(), mm.ID)
			writeJSON(w, http.StatusAccepted, mm)
			return
		}
		mm, err := h.Brain.CreateMentalModel(r.Context(), opts)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusCreated, mm)
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

// mentalModelSettingsBody is the settings part of a create or edit request. A
// field that is absent leaves the setting alone.
type mentalModelSettingsBody struct {
	AutoRefresh               *bool     `json:"auto_refresh"`
	MinRefreshIntervalSeconds *int      `json:"min_refresh_interval_seconds"`
	SourceTags                *[]string `json:"source_tags"`
	SourceTypes               *[]string `json:"source_types"`
	SourceLimit               *int      `json:"source_limit"`
}

func (b mentalModelSettingsBody) patch() brain.MentalModelSettingsPatch {
	return brain.MentalModelSettingsPatch{
		AutoRefresh:               b.AutoRefresh,
		MinRefreshIntervalSeconds: b.MinRefreshIntervalSeconds,
		SourceTags:                b.SourceTags,
		SourceTypes:               b.SourceTypes,
		SourceLimit:               b.SourceLimit,
	}
}

func (h *Handler) mentalModelItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			mm, err := h.Brain.GetMentalModel(r.Context(), id)
			if !hdl(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, mm)
		case http.MethodDelete:
			if !hdl(w, h.Brain.DeleteMentalModel(r.Context(), id)) {
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		case http.MethodPatch:
			var body struct {
				Name        string   `json:"name"`
				SourceQuery string   `json:"source_query"`
				Tags        []string `json:"tags"`
				MaxTokens   int      `json:"max_tokens"`
				mentalModelSettingsBody
			}
			if err := readBody(r, &body); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
			mm, err := h.Brain.UpdateMentalModel(r.Context(), id, brain.UpdateMentalModelOptions{
				Name:        body.Name,
				SourceQuery: body.SourceQuery,
				Tags:        body.Tags,
				MaxTokens:   body.MaxTokens,
				Settings:    body.patch(),
			})
			if !hdl(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, mm)
		default:
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		}
	case "refresh":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		var body struct {
			Async bool `json:"async"`
		}
		if r.ContentLength > 0 {
			if err := readBody(r, &body); err != nil {
				writeErr(w, http.StatusBadRequest, err)
				return
			}
		}
		if _, err := h.Brain.GetMentalModel(r.Context(), id); !hdl(w, err) {
			return
		}
		if body.Async {
			h.generateMentalModelInBackground(r.Context(), id)
			writeJSON(w, http.StatusAccepted, map[string]any{"mental_model_id": id, "status": "queued"})
			return
		}
		mm, err := h.Brain.RefreshMentalModel(r.Context(), id)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, mm)
	case "clear":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		mm, err := h.Brain.ClearMentalModel(r.Context(), id)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, mm)
	case "history":
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		versions, err := h.Brain.ListMentalModelVersions(r.Context(), id)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, versions)
	case "search":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		var body struct {
			Query      string   `json:"query"`
			Namespaces []string `json:"namespaces"`
			Tags       []string `json:"tags"`
			Limit      int      `json:"limit"`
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
		results, err := h.Brain.SearchMentalModels(r.Context(), body.Namespaces, body.Query, body.Limit, body.Tags)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"results": nonNil(results), "count": len(results)})
	default:
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	}
}
