package crm

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/zubans/tsfera/backend/pkg/platform"
)

func (h *Handler) mountAppeals(cr chi.Router) {
	view := platform.RequirePermission("crm.appeal.view")
	create := platform.RequirePermission("crm.appeal.create")
	update := platform.RequirePermission("crm.appeal.update")
	closePerm := platform.RequirePermission("crm.appeal.close")
	reopenPerm := platform.RequirePermission("crm.appeal.reopen")
	relinkPerm := platform.RequirePermission("crm.appeal.relink")
	reportPerm := platform.RequirePermission("crm.appeal.report")

	cr.With(view, platform.RequirePermission("crm.application.create")).Get("/appeals/intake", h.appealIntake)
	cr.With(view, platform.RequirePermission("crm.application.create")).Post("/appeals/intake/{id}", h.resolveIntake)
	cr.With(view).Get("/appeals", h.listAppeals)
	cr.With(view).Get("/appeals/candidates", h.findAppealCandidates)
	cr.With(reportPerm).Get("/appeals/report", h.getAppealReport)
	cr.With(reportPerm).Get("/appeals/report/export.csv", h.exportAppealReportCSV)
	cr.With(create).Post("/appeals", h.createAppeal)
	cr.With(view).Get("/appeals/{id}", h.getAppealDetail)
	cr.With(update).Put("/appeals/{id}", h.updateAppeal)
	cr.With(update).Post("/appeals/{id}/take", h.takeAppeal)
	cr.With(closePerm).Post("/appeals/{id}/close", h.closeAppeal)
	cr.With(reopenPerm).Post("/appeals/{id}/reopen", h.reopenAppeal)
	cr.With(relinkPerm).Post("/appeals/relink", h.relinkAppealEntity)
	cr.With(update, platform.RequirePermission("crm.call.view")).Post("/appeals/{id}/calls/{callId}", h.linkCallToAppeal)
	cr.With(relinkPerm).Delete("/appeals/{id}/calls/{callId}", h.unlinkCallFromAppeal)
	cr.With(update, platform.RequirePermission("crm.task.update")).Post("/appeals/{id}/tasks/{taskId}", h.linkTaskToAppeal)
	cr.With(update).Post("/appeals/{id}/contacts", h.createAppealContact)

	// Очередь разбора звонков
	cr.With(platform.RequirePermission("crm.call.view")).Get("/calls/triage", h.listTriageCalls)
	cr.With(platform.RequirePermission("crm.call.update")).Post("/calls/{id}/triage", h.updateCallTriage)
}

func (h *Handler) parseAppealFilter(r *http.Request) (AppealFilter, error) {
	q := r.URL.Query()
	f := AppealFilter{
		Query:             strings.TrimSpace(q.Get("q")),
		Status:            strings.TrimSpace(q.Get("status")),
		Outcome:           strings.TrimSpace(q.Get("outcome")),
		Initiative:        strings.TrimSpace(q.Get("initiative")),
		InitialChannel:    strings.TrimSpace(q.Get("initial_channel")),
		Direction:         strings.TrimSpace(q.Get("direction")),
		SubdivisionID:     parseOptionalInt64(q.Get("subdivision_id")),
		ResponsibleUserID: parseOptionalInt64(q.Get("responsible_user_id")),
		ContractorID:      parseOptionalInt64(q.Get("contractor_id")),
		Phone:             strings.TrimSpace(q.Get("phone")),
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
		end := to.AddDate(0, 0, 1)
		f.To = &end
	}
	f.Limit, f.Offset = parseLimitOffset(r)
	return f, nil
}

func (h *Handler) listAppeals(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	f, err := h.parseAppealFilter(r)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	items, total, err := h.svc.ListAppeals(r.Context(), ac, f)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *Handler) findAppealCandidates(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	phone := r.URL.Query().Get("phone")
	includeClosed := r.URL.Query().Get("include_closed") == "true" || r.URL.Query().Get("include_closed") == "1"
	items, err := h.svc.FindAppealCandidatesByPhone(r.Context(), ac, phone, includeClosed)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getAppealDetail(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	detail, err := h.svc.GetAppealDetail(r.Context(), ac, id)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, detail)
}

// Incoming requests from existing clients may rely on the server receipt time.
func hasAppealStart(in AppealInput) bool {
	if in.StartedAt != nil {
		return !in.StartedAt.IsZero()
	}
	if len(in.CallIDs) > 0 {
		return true
	}
	if strings.TrimSpace(in.Initiative) != "client" || strings.TrimSpace(in.Phone) == "" {
		return false
	}
	switch strings.TrimSpace(in.InitialChannel) {
	case AppealChannelPhone, AppealChannelSite, AppealChannelAvito, AppealChannelVK, AppealChannelChat:
		return true
	}
	return false
}

func (h *Handler) createAppeal(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	var in AppealInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	if !hasAppealStart(in) {
		platform.WriteError(w, h.logger, platform.NewValidation("Укажите дату первого контакта", nil))
		return
	}
	ap, err := h.svc.CreateAppeal(r.Context(), ac, in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, ap)
}

func (h *Handler) updateAppeal(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in AppealUpdateInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	ap, err := h.svc.UpdateAppeal(r.Context(), ac, id, in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, ap)
}

func (h *Handler) takeAppeal(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in struct {
		ResponsibleUserID *int64 `json:"responsible_user_id"`
		Version           int    `json:"version"`
	}
	_ = platform.DecodeJSON(r, &in)
	ap, err := h.svc.TakeAppeal(r.Context(), ac, id, in.ResponsibleUserID, in.Version)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, ap)
}

func (h *Handler) closeAppeal(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in AppealCloseInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	ap, err := h.svc.CloseAppeal(r.Context(), ac, id, in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, ap)
}

func (h *Handler) reopenAppeal(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in AppealReopenInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	ap, err := h.svc.ReopenAppeal(r.Context(), ac, id, in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, ap)
}

func (h *Handler) relinkAppealEntity(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	var in AppealRelinkInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	if err := h.svc.RelinkAppealEntity(r.Context(), ac, in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) linkCallToAppeal(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	callID, err := parseIDParam(r, "callId")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	if err := h.svc.LinkCallToAppeal(r.Context(), ac, id, callID); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) unlinkCallFromAppeal(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	callID, err := parseIDParam(r, "callId")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	if err := h.svc.UnlinkCallFromAppeal(r.Context(), ac, id, callID); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) linkTaskToAppeal(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	taskID, err := parseIDParam(r, "taskId")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	if err := h.svc.LinkTaskToAppeal(r.Context(), ac, id, taskID); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) createAppealContact(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in CRMContact
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	ct, err := h.svc.CreateAppealContact(r.Context(), ac, id, in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, ct)
}

func (h *Handler) listTriageCalls(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	limit, offset := parseLimitOffset(r)
	items, total, err := h.svc.ListTriageCalls(r.Context(), ac, limit, offset)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "total": total})
}

func (h *Handler) updateCallTriage(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in CallTriageInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	if err := h.svc.UpdateCallTriage(r.Context(), ac, id, in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) getAppealReport(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	f, err := h.parseAppealFilter(r)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	rep, err := h.svc.BuildAppealReport(r.Context(), ac, f)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, rep)
}

func (h *Handler) exportAppealReportCSV(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	f, err := h.parseAppealFilter(r)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	data, err := h.svc.ExportAppealReportCSV(r.Context(), ac, f)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="appeals-report.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
