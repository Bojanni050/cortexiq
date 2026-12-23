package webui

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
)

func readOptionalBody(r *http.Request, v any) error {
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	if len(data) == 0 {
		return nil
	}
	return json.Unmarshal(data, v)
}

func (h *Handler) goals(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := h.Brain.ListGoals(r.Context(), namespacesParam(r), r.URL.Query().Get("status"), ptrInt64(r, "parent_id"), pagination(r))
		if !hdl(w, err) {
			return
		}
		n, err := h.Brain.CountGoals(r.Context(), namespacesParam(r), r.URL.Query().Get("status"), ptrInt64(r, "parent_id"))
		if !hdl(w, err) {
			return
		}
		total(w, n)
		writeJSON(w, http.StatusOK, nonNil(items))
	case http.MethodPost:
		var body struct {
			Namespaces []string `json:"namespaces"`
			Content    string   `json:"content"`
			ParentID   *int64   `json:"parent_id"`
			Priority   int      `json:"priority"`
		}
		if err := readBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if len(body.Namespaces) == 0 {
			body.Namespaces = []string{"/"}
		}
		nsIDs, err := h.Brain.ResolveNamespaceIDs(r.Context(), body.Namespaces)
		if !hdl(w, err) {
			return
		}
		g, err := h.Brain.CreateGoal(r.Context(), nsIDs[0], body.Content, body.ParentID, body.Priority)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusCreated, g)
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

func (h *Handler) goalItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Notes    string `json:"notes"`
		Content  string `json:"content"`
		Priority int    `json:"priority"`
	}
	if r.Method == http.MethodPost {
		if err := readOptionalBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			g, err := h.Brain.GetGoal(r.Context(), id)
			if !hdl(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, g)
		case http.MethodDelete:
			if !hdl(w, h.Brain.DeleteGoal(r.Context(), id)) {
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		default:
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		}
	case "complete":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		g, err := h.Brain.CompleteGoal(r.Context(), id, body.Notes)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, g)
	case "abandon":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		g, err := h.Brain.AbandonGoal(r.Context(), id, body.Notes)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, g)
	case "update":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		g, err := h.Brain.UpdateGoal(r.Context(), id, body.Content, body.Priority, body.Notes)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, g)
	default:
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	}
}

func (h *Handler) hypotheses(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := h.Brain.ListHypotheses(r.Context(), namespacesParam(r), r.URL.Query().Get("status"), pagination(r))
		if !hdl(w, err) {
			return
		}
		n, err := h.Brain.CountHypotheses(r.Context(), namespacesParam(r), r.URL.Query().Get("status"))
		if !hdl(w, err) {
			return
		}
		total(w, n)
		writeJSON(w, http.StatusOK, nonNil(items))
	case http.MethodPost:
		var body struct {
			Namespaces       []string `json:"namespaces"`
			Content          string   `json:"content"`
			VerificationPlan string   `json:"verification_plan"`
			Confidence       float32  `json:"confidence"`
			SourceFactIDs    []int64  `json:"source_fact_ids"`
		}
		if err := readBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if len(body.Namespaces) == 0 {
			body.Namespaces = []string{"/"}
		}
		nsIDs, err := h.Brain.ResolveNamespaceIDs(r.Context(), body.Namespaces)
		if !hdl(w, err) {
			return
		}
		hp, err := h.Brain.CreateHypothesis(r.Context(), nsIDs[0], body.Content, body.VerificationPlan, body.Confidence, body.SourceFactIDs)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusCreated, hp)
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

// hypothesisEvents serves the append-only log of what happened to hypotheses:
// who moved one, from which state to which, on what evidence. The hypothesis
// row only keeps the latest state, so this is the only way to see a rejection
// that was later reopened, or a confidence that drifted call by call.
// goalEvents is the read side of the goal log: newest first, optionally for one
// goal. It is how "why does this goal say suggested_complete" gets an answer.
func (h *Handler) goalEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var goalID int64
	if raw := r.URL.Query().Get("goal_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("goal_id must be a number"))
			return
		}
		goalID = id
	}
	items, err := h.Brain.ListGoalEvents(r.Context(), namespacesParam(r), goalID, pagination(r))
	if !hdl(w, err) {
		return
	}
	n, err := h.Brain.CountGoalEvents(r.Context(), namespacesParam(r), goalID)
	if !hdl(w, err) {
		return
	}
	total(w, n)
	writeJSON(w, http.StatusOK, nonNil(items))
}

func (h *Handler) hypothesisEvents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	var hypothesisID int64
	if raw := r.URL.Query().Get("hypothesis_id"); raw != "" {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil {
			writeErr(w, http.StatusBadRequest, errors.New("hypothesis_id must be a number"))
			return
		}
		hypothesisID = id
	}
	items, err := h.Brain.ListHypothesisEvents(r.Context(), namespacesParam(r), hypothesisID, pagination(r))
	if !hdl(w, err) {
		return
	}
	n, err := h.Brain.CountHypothesisEvents(r.Context(), namespacesParam(r), hypothesisID)
	if !hdl(w, err) {
		return
	}
	total(w, n)
	writeJSON(w, http.StatusOK, nonNil(items))
}

func (h *Handler) hypothesisItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	var body struct {
		Reason           string  `json:"reason"`
		Content          string  `json:"content"`
		VerificationPlan string  `json:"verification_plan"`
		Confidence       float32 `json:"confidence"`
		Status           string  `json:"status"`
	}
	if r.Method == http.MethodPost || r.Method == http.MethodPut {
		if err := readOptionalBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
	}
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			hp, err := h.Brain.GetHypothesis(r.Context(), id)
			if !hdl(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, hp)
		case http.MethodDelete:
			if !hdl(w, h.Brain.DeleteHypothesis(r.Context(), id)) {
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		default:
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		}
	case "confirm":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		hp, fact, err := h.Brain.ConfirmHypothesis(r.Context(), id)
		if !hdl(w, err) {
			return
		}
		resp := map[string]any{"hypothesis": hp}
		if fact != nil {
			resp["fact"] = factToJSON(*fact)
		}
		writeJSON(w, http.StatusOK, resp)
	case "reject":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		hp, err := h.Brain.RejectHypothesis(r.Context(), id, body.Reason)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, hp)
	case "revive":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		hp, err := h.Brain.ReviveHypothesis(r.Context(), id, body.Reason)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, hp)
	case "reopen":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		hp, err := h.Brain.ReopenHypothesis(r.Context(), id, body.Reason)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, hp)
	case "refine":
		if r.Method != http.MethodPost && r.Method != http.MethodPut {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		hp, err := h.Brain.RefineHypothesis(r.Context(), id, body.Content, body.VerificationPlan, body.Confidence)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, hp)
	case "status":
		if r.Method != http.MethodPost && r.Method != http.MethodPut {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		hp, err := h.Brain.UpdateHypothesisStatus(r.Context(), id, body.Status)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, hp)
	default:
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	}
}

func (h *Handler) contradictions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.ListContradictions(r.Context(), namespacesParam(r), r.URL.Query().Get("status"), pagination(r))
	if !hdl(w, err) {
		return
	}
	n, err := h.Brain.CountContradictions(r.Context(), namespacesParam(r), r.URL.Query().Get("status"))
	if !hdl(w, err) {
		return
	}
	total(w, n)
	writeJSON(w, http.StatusOK, nonNil(items))
}

func (h *Handler) contradictionItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch action {
	case "":
		c, err := h.Brain.GetContradiction(r.Context(), id)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, c)
	case "resolve":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		var body struct {
			Resolution string `json:"resolution"`
		}
		if err := readBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if !hdl(w, h.Brain.ResolveContradiction(r.Context(), id, body.Resolution)) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "resolved"})
	case "unresolve":
		if r.Method != http.MethodPost {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		if !hdl(w, h.Brain.UnresolveContradiction(r.Context(), id)) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "open"})
	default:
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	}
}

func (h *Handler) failures(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		items, err := h.Brain.ListFailures(r.Context(), namespacesParam(r), ptrInt64(r, "goal_id"), pagination(r))
		if !hdl(w, err) {
			return
		}
		n, err := h.Brain.CountFailures(r.Context(), namespacesParam(r), ptrInt64(r, "goal_id"))
		if !hdl(w, err) {
			return
		}
		total(w, n)
		writeJSON(w, http.StatusOK, nonNil(items))
	case http.MethodPost:
		var body struct {
			Namespaces []string `json:"namespaces"`
			GoalID     *int64   `json:"goal_id"`
			Content    string   `json:"content"`
			Reason     string   `json:"reason"`
			Lesson     string   `json:"lesson"`
		}
		if err := readBody(r, &body); err != nil {
			writeErr(w, http.StatusBadRequest, err)
			return
		}
		if len(body.Namespaces) == 0 {
			body.Namespaces = []string{"/"}
		}
		nsIDs, err := h.Brain.ResolveNamespaceIDs(r.Context(), body.Namespaces)
		if !hdl(w, err) {
			return
		}
		f, err := h.Brain.CreateFailure(r.Context(), nsIDs[0], body.Content, body.Reason, body.Lesson, body.GoalID)
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusCreated, f)
	default:
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
	}
}

func (h *Handler) failureItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch action {
	case "":
		switch r.Method {
		case http.MethodGet:
			f, err := h.Brain.GetFailure(r.Context(), id)
			if !hdl(w, err) {
				return
			}
			writeJSON(w, http.StatusOK, f)
		case http.MethodDelete:
			if !hdl(w, h.Brain.DeleteFailure(r.Context(), id)) {
				return
			}
			writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
		default:
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		}
	default:
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	}
}

func (h *Handler) causalLinks(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
		return
	}
	items, err := h.Brain.ListCausalLinks(r.Context(), namespacesParam(r), pagination(r))
	if !hdl(w, err) {
		return
	}
	n, err := h.Brain.CountCausalLinks(r.Context(), namespacesParam(r))
	if !hdl(w, err) {
		return
	}
	total(w, n)
	writeJSON(w, http.StatusOK, nonNil(items))
}

func (h *Handler) causalLinkItem(w http.ResponseWriter, r *http.Request) {
	id, action, err := pathID(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	switch action {
	case "":
		if r.Method != http.MethodDelete {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		if !hdl(w, h.Brain.DeleteCausalLink(r.Context(), id)) {
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "deleted"})
	case "trace":
		if r.Method != http.MethodGet {
			writeErr(w, http.StatusMethodNotAllowed, errors.New("method not allowed"))
			return
		}
		direction := r.URL.Query().Get("direction")
		if direction == "" {
			direction = "forward"
		}
		items, err := h.Brain.TraceCausalChain(r.Context(), id, direction, intQuery(r, "depth"))
		if !hdl(w, err) {
			return
		}
		writeJSON(w, http.StatusOK, nonNil(items))
	default:
		writeErr(w, http.StatusNotFound, errors.New("not found"))
	}
}
