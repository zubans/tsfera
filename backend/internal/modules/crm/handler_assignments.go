package crm

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/zubans/tsfera/backend/pkg/platform"
)

func (h *Handler) mountAssignments(cr chi.Router) {
	view := platform.RequirePermission("crm.assignment.view")
	author := platform.RequireAnyPermission("crm.assignment.create", "crm.assignment.manage")
	cr.With(view).Get("/assignments", h.listAssignments)
	cr.With(view).Get("/assignments/summary", h.assignmentSummary)
	cr.With(view).Get("/assignments/{id}", h.getAssignment)
	cr.With(platform.RequirePermission("crm.assignment.create")).Post("/assignments", h.createAssignment)
	cr.With(author).Put("/assignments/{id}", h.updateAssignment)
	cr.With(author).Delete("/assignments/{id}", h.deleteAssignment)
	cr.With(view).Post("/assignments/{id}/start", h.startAssignment)
	cr.With(view).Post("/assignments/{id}/complete", h.completeAssignment)
}

func (h *Handler) parseAssignmentFilter(r *http.Request) (AssignmentFilter, error) {
	q := r.URL.Query()
	f := AssignmentFilter{
		Query:          strings.TrimSpace(q.Get("q")),
		DateBy:         q.Get("date_by"),
		AssignedUserID: parseOptionalInt64(q.Get("assigned_user_id")),
		CreatedByID:    parseOptionalInt64(q.Get("created_by")),
		OnlyOverdue:    q.Get("overdue") == "true" || q.Get("overdue") == "1",
	}
	for _, id := range parseInt64List(r, "status", "statuses") {
		if st := AssignmentStatus(id); st.Valid() {
			f.Statuses = append(f.Statuses, st)
		}
	}
	for _, id := range parseInt64List(r, "priority", "priorities") {
		f.Priorities = append(f.Priorities, int(id))
	}
	if raw := q.Get("from"); raw != "" {
		from, err := h.svc.ParseLocalDate(raw)
		if err != nil {
			return f, err
		}
		f.From = &from
	}
	if raw := q.Get("to"); raw != "" {
		to, err := h.svc.ParseLocalDate(raw)
		if err != nil {
			return f, err
		}
		// Конец периода включительно: берём начало следующих суток.
		end := to.AddDate(0, 0, 1)
		f.To = &end
	}
	f.Limit, f.Offset = parseLimitOffset(r)
	return f, nil
}

func (h *Handler) listAssignments(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	f, err := h.parseAssignmentFilter(r)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	items, err := h.svc.ListAssignments(r.Context(), ac, f)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, items)
}

func (h *Handler) assignmentSummary(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	counts, err := h.svc.AssignmentSummary(r.Context(), ac)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, counts)
}

func (h *Handler) getAssignment(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	item, err := h.svc.GetAssignment(r.Context(), ac, id)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) createAssignment(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	var in AssignmentInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	item, err := h.svc.CreateAssignment(r.Context(), ac, in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, item)
}

func (h *Handler) updateAssignment(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in AssignmentInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	item, err := h.svc.UpdateAssignment(r.Context(), ac, id, in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteAssignment(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	if err := h.svc.DeleteAssignment(r.Context(), ac, id); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) startAssignment(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	item, err := h.svc.StartAssignment(r.Context(), ac, id)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, item)
}

func (h *Handler) completeAssignment(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in AssignmentCompleteInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	item, err := h.svc.CompleteAssignment(r.Context(), ac, id, in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, item)
}
