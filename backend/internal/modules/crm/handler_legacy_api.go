package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

// --- Legacy / Mobile API {data, errors} exact PHP Yii2 compatibility ---

func writeLegacyResult(w http.ResponseWriter, status int, data any, err error) {
	if err != nil {
		st := platform.HTTPStatusForError(err)
		platform.WriteLegacyError(w, st, err.Error())
		return
	}
	platform.WriteLegacyOK(w, data)
}

func legacyNotFound(w http.ResponseWriter, r *http.Request) {
	platform.WriteLegacyError(w, http.StatusNotFound, "Method not found")
}

// legacyAuth возвращает AuthContext для legacy мобильного API с базовыми правами инженера
// (как в PHP BaseController с roles => ['@']), сохраняя ограничение ±3 дней по контрагентам.
func legacyAuth(r *http.Request) *platform.AuthContext {
	ac, ok := platform.AuthFromContext(r.Context())
	if !ok || ac == nil {
		return nil
	}
	perms := make(map[string]bool, len(ac.Permissions)+2)
	for k, v := range ac.Permissions {
		perms[k] = v
	}
	perms["crm.contractor.view"] = true
	perms["crm.application.close"] = true
	clone := *ac
	clone.Permissions = perms
	return &clone
}

func (h *Handler) parseLegacyDateTime(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, fmt.Errorf("пустая дата")
	}
	loc := h.svc.moscowLoc()
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.In(loc), nil
	}
	for _, layout := range []string{
		platform.LegacyDateTimeFormat,
		"2006-01-02 15:04",
		"2006-01-02T15:04:05",
		"2006-01-02T15:04",
		"02.01.2006 15:04:05",
		"02.01.2006 15:04",
		platform.LegacyDateFormat,
		"02.01.2006",
	} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("некорректный формат даты: %s", s)
}

func (h *Handler) formatLegacyDateTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(h.svc.moscowLoc()).Format(platform.LegacyDateTimeFormat)
}

func (h *Handler) formatLegacyDate(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.In(h.svc.moscowLoc()).Format(platform.LegacyDateFormat)
}

func legacyQueryParam(r *http.Request) string {
	if q := strings.TrimSpace(r.URL.Query().Get("query")); q != "" {
		return q
	}
	return strings.TrimSpace(r.URL.Query().Get("q"))
}

func legacyNumberStr(n *int64) string {
	if n == nil {
		return ""
	}
	return strconv.FormatInt(*n, 10)
}

func legacyModeRange(base time.Time, mode string) (time.Time, time.Time) {
	y, m, d := base.Date()
	loc := base.Location()
	dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "day":
		return dayStart, dayStart.Add(24*time.Hour - time.Second)
	case "week":
		wd := (int(dayStart.Weekday()) + 6) % 7 // понедельник = 0
		wStart := dayStart.AddDate(0, 0, -wd)
		return wStart, wStart.AddDate(0, 0, 7).Add(-time.Second)
	case "month":
		mStart := time.Date(y, m, 1, 0, 0, 0, 0, loc)
		return mStart, mStart.AddDate(0, 1, 0).Add(-time.Second)
	case "offline":
		return dayStart.AddDate(0, 0, -3), dayStart.AddDate(0, 0, 4).Add(-time.Second)
	default:
		return dayStart, dayStart.Add(24*time.Hour - time.Second)
	}
}

func (h *Handler) refMapByKind(ctx context.Context, kind string) (map[int64]string, map[string]int64) {
	byID := map[int64]string{}
	byName := map[string]int64{}
	items, err := h.svc.ListRefItems(ctx, kind)
	if err != nil {
		return byID, byName
	}
	for _, it := range items {
		byID[it.ID] = it.Name
		byName[strings.ToLower(strings.TrimSpace(it.Name))] = it.ID
	}
	return byID, byName
}

func paymentOptionIDByKeyOrLabel(val string) *int {
	v := strings.TrimSpace(val)
	if v == "" {
		return nil
	}
	for _, opt := range PaymentOptions {
		if strings.EqualFold(opt.Key, v) || strings.EqualFold(opt.Label, v) || strconv.Itoa(opt.ID) == v {
			id := opt.ID
			return &id
		}
	}
	return nil
}

func paymentOptionLabelByKeyOrID(val string) string {
	v := strings.TrimSpace(val)
	for _, opt := range PaymentOptions {
		if strings.EqualFold(opt.Key, v) || strings.EqualFold(opt.Label, v) || strconv.Itoa(opt.ID) == v {
			return opt.Label
		}
	}
	return v
}

func contractCategoryIDByKeyOrLabel(val string) int {
	v := strings.TrimSpace(val)
	for _, opt := range ExtendedContractCategories {
		if strings.EqualFold(opt.Key, v) || strings.EqualFold(opt.Label, v) || strconv.Itoa(opt.ID) == v {
			return opt.ID
		}
	}
	return 0
}

func contractCategoryLabelByKeyOrID(val string) string {
	v := strings.TrimSpace(val)
	for _, opt := range ExtendedContractCategories {
		if strings.EqualFold(opt.Key, v) || strings.EqualFold(opt.Label, v) || strconv.Itoa(opt.ID) == v {
			return opt.Label
		}
	}
	return v
}

// --- Applications (/api/doc/application-for-technical-work) ---

type legacyEquipmentRef struct {
	EquipmentID  int64   `json:"equipment_id"`
	Name         string  `json:"name"`
	SerialNumber *string `json:"serial_number"`
}

type legacyPhoneRef struct {
	ID    int64   `json:"id"`
	Phone string  `json:"phone"`
	Name  *string `json:"name"`
}

type legacyIDName struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type legacyAppIcons struct {
	Gears       bool `json:"gears"`
	Exclamation bool `json:"exclamation"`
	Complete    bool `json:"complete"`
	Warning     bool `json:"warning"`
}

type legacyAppLookup struct {
	workTypeByName    map[string]int64
	trafficSourceByID map[int64]string
}

func (h *Handler) loadLegacyAppLookup(ctx context.Context) legacyAppLookup {
	_, workTypeByName := h.refMapByKind(ctx, RefKindWorkType)
	tsByID := map[int64]string{}
	if sources, err := h.svc.ListTrafficSources(ctx, false); err == nil {
		for _, ts := range sources {
			tsByID[ts.ID] = ts.Name
		}
	}
	return legacyAppLookup{
		workTypeByName:    workTypeByName,
		trafficSourceByID: tsByID,
	}
}

func (h *Handler) buildLegacyApplicationItem(ctx context.Context, ac *platform.AuthContext, app Application, includeSingleFields bool, lookup legacyAppLookup) map[string]any {
	workTypeByName := lookup.workTypeByName

	equipments := make([]legacyEquipmentRef, 0, len(app.EquipmentIDs))
	if app.AddressID > 0 {
		if addrEqs, err := h.svc.GetAddressEquipments(ctx, ac, app.AddressID); err == nil {
			byEqID := map[int64]AddressEquipment{}
			for _, ae := range addrEqs {
				byEqID[ae.EquipmentID] = ae
			}
			for i, eqID := range app.EquipmentIDs {
				name := ""
				var sn *string
				if ae, ok := byEqID[eqID]; ok {
					name = ae.EquipmentName
					if ae.SerialNumber != "" {
						s := ae.SerialNumber
						sn = &s
					}
				}
				if sn == nil && i < len(app.SerialNumbers) && app.SerialNumbers[i] != "" {
					s := app.SerialNumbers[i]
					sn = &s
				}
				equipments = append(equipments, legacyEquipmentRef{
					EquipmentID:  eqID,
					Name:         name,
					SerialNumber: sn,
				})
			}
		}
	}

	phones := make([]legacyPhoneRef, 0, len(app.PhoneIDs))
	if app.ContractorID > 0 {
		if c, err := h.svc.GetContractor(ctx, ac, app.ContractorID); err == nil && c != nil {
			phoneSet := map[int64]bool{}
			for _, pid := range app.PhoneIDs {
				phoneSet[pid] = true
			}
			for _, p := range c.Phones {
				if len(phoneSet) == 0 || phoneSet[p.ID] {
					var note *string
					if p.Note != "" {
						n := p.Note
						note = &n
					}
					phones = append(phones, legacyPhoneRef{ID: p.ID, Phone: p.Phone, Name: note})
				}
			}
		}
	}

	typesOfJob := make([]legacyIDName, 0, len(app.WorkTypes))
	for _, wt := range app.WorkTypes {
		id := workTypeByName[strings.ToLower(strings.TrimSpace(wt))]
		typesOfJob = append(typesOfJob, legacyIDName{ID: id, Name: wt})
	}

	gears := false
	warning := !app.NotesViewed
	if certs, err := h.svc.ListCertificates(ctx, ac, CertificateFilter{ApplicationID: &app.ID, Limit: 50}); err == nil {
		for _, cert := range certs {
			if len(cert.SpareParts) > 0 {
				gears = true
			}
			if !cert.NotesViewed {
				warning = true
			}
		}
	}
	icons := legacyAppIcons{
		Gears:       gears,
		Exclamation: app.Rating != nil && *app.Rating < 4,
		Complete:    app.IsComplete,
		Warning:     warning,
	}

	isOwnSubdivision := true
	if ac != nil && ac.SubdivisionID != nil && app.SubdivisionID != nil {
		isOwnSubdivision = *ac.SubdivisionID == *app.SubdivisionID
	}

	var contractorID *int64
	if app.ContractorID > 0 {
		cid := app.ContractorID
		contractorID = &cid
	}
	var addressID *int64
	if app.AddressID > 0 {
		aid := app.AddressID
		addressID = &aid
	}

	executors := make([]legacyIDName, 0, len(app.ExecutorIDs))
	for i, eid := range app.ExecutorIDs {
		name := ""
		if i < len(app.ExecutorNames) {
			name = app.ExecutorNames[i]
		}
		executors = append(executors, legacyIDName{ID: eid, Name: name})
	}

	trafficSourceName := ""
	if app.TrafficSourceID != nil {
		trafficSourceName = lookup.trafficSourceByID[*app.TrafficSourceID]
	}

	var wwFrom, wwTo *string
	if app.WorkWindowFrom != nil && !app.WorkWindowFrom.IsZero() {
		s := h.formatLegacyDateTime(*app.WorkWindowFrom)
		wwFrom = &s
	}
	if app.WorkWindowTo != nil && !app.WorkWindowTo.IsZero() {
		s := h.formatLegacyDateTime(*app.WorkWindowTo)
		wwTo = &s
	}

	item := map[string]any{
		"id":                 app.ID,
		"number":             legacyNumberStr(app.Number),
		"contractor":         app.ContractorName,
		"contractor_id":      contractorID,
		"address":            app.AddressText,
		"address_id":         addressID,
		"comment":            app.Comment,
		"date_from":          h.formatLegacyDateTime(app.PlanDatetimeFrom),
		"date_to":            h.formatLegacyDateTime(app.PlanDatetimeTo),
		"work_window_from":   wwFrom,
		"work_window_to":     wwTo,
		"status":             app.Status.Label(),
		"is_duty":            app.IsDuty,
		"is_own_subdivision": isOwnSubdivision,
		"equipments":         equipments,
		"phones":             phones,
		"types_of_job":       typesOfJob,
		"icons":              icons,
		"traffic_source_id":  app.TrafficSourceID,
		"traffic_source":     trafficSourceName,
		"planned_sum":        app.PlannedSum,
		"executor":           app.EngineerName,
		"executor_id":        app.EngineerID,
		"executors":          executors,
	}

	if includeSingleFields {
		subName := ""
		if app.SubdivisionID != nil {
			if subs, err := h.svc.ListSubdivisions(ctx); err == nil {
				for _, s := range subs {
					if s.ID == *app.SubdivisionID {
						subName = s.Name
						break
					}
				}
			}
		}
		item["executor_user"] = app.EngineerName
		item["is_complete"] = app.IsComplete
		item["rating"] = app.Rating
		item["subdivision"] = subName
	}

	return item
}

func (h *Handler) legacyApplications(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	limit, offset := parseLimitOffset(r)
	f := ApplicationFilter{
		EngineerID: parseOptionalInt64(r.URL.Query().Get("engineer_id")),
		Limit:      limit,
		Offset:     offset,
	}
	mode := strings.TrimSpace(r.URL.Query().Get("mode"))
	dateStr := strings.TrimSpace(r.URL.Query().Get("date"))
	if mode != "" && !strings.EqualFold(mode, "day") && !strings.EqualFold(mode, "week") && !strings.EqualFold(mode, "month") && !strings.EqualFold(mode, "offline") {
		platform.WriteLegacyError(w, http.StatusBadRequest, `Не допустимое значение параметра "mode"`)
		return
	}
	if dateStr != "" || mode != "" {
		loc := h.svc.moscowLoc()
		base := h.svc.now().In(loc)
		if dateStr != "" {
			if parsed, err := time.ParseInLocation(platform.LegacyDateFormat, dateStr, loc); err == nil {
				base = parsed
			} else if parsedRFC, err := time.Parse(time.RFC3339, dateStr); err == nil {
				base = parsedRFC.In(loc)
			} else {
				platform.WriteLegacyError(w, http.StatusBadRequest, `Формат даты должен быть "Y-m-d"`)
				return
			}
		}
		if mode == "" {
			mode = "day"
		}
		from, to := legacyModeRange(base, mode)
		f.From = &from
		f.To = &to
	}
	items, err := h.svc.ListApplications(r.Context(), ac, f)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	lookup := h.loadLegacyAppLookup(r.Context())
	out := make([]map[string]any, 0, len(items))
	for _, app := range items {
		if app.Status == StatusFailed {
			continue
		}
		if f.EngineerID == nil && ac != nil && app.EngineerID != ac.UserID && !app.IsDuty {
			isCoExec := false
			for _, eid := range app.ExecutorIDs {
				if eid == ac.UserID {
					isCoExec = true
					break
				}
			}
			if !isCoExec {
				continue
			}
		}
		out = append(out, h.buildLegacyApplicationItem(r.Context(), ac, app, false, lookup))
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyGetApplication(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	app, err := h.svc.GetApplication(r.Context(), ac, id)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	lookup := h.loadLegacyAppLookup(r.Context())
	platform.WriteLegacyOK(w, h.buildLegacyApplicationItem(r.Context(), ac, *app, true, lookup))
}

type legacyApplicationInput struct {
	AppealID        *int64       `json:"appeal_id"`
	NewAppeal       *AppealInput `json:"new_appeal"`
	ContractorID    int64        `json:"contractor_id"`
	AddressID       int64        `json:"address_id"`
	TrafficSourceID *int64       `json:"traffic_source_id"`
	Phones          []int64      `json:"phones"`
	Phone           string       `json:"phone"`
	TypesOfJob      []int64      `json:"types_of_job"`
	DateFrom        string       `json:"date_from"`
	DateTo          string       `json:"date_to"`
	WorkWindowFrom  string       `json:"work_window_from"`
	WorkWindowTo    string       `json:"work_window_to"`
	Comment         string       `json:"comment"`
	PlannedSum      float64      `json:"planned_sum"`
	Equipments      []int64      `json:"equipments"`
	Executors       []int64      `json:"executors"`
}

func (h *Handler) decodeLegacyApplicationInput(ctx context.Context, ac *platform.AuthContext, r *http.Request, isOffline bool) (Application, error) {
	var req legacyApplicationInput
	if err := platform.DecodeJSON(r, &req); err != nil {
		return Application{}, err
	}
	from, err := h.parseLegacyDateTime(req.DateFrom)
	if err != nil {
		return Application{}, platform.NewValidation("Некорректная дата date_from", nil)
	}
	to, err := h.parseLegacyDateTime(req.DateTo)
	if err != nil {
		return Application{}, platform.NewValidation("Некорректная дата date_to", nil)
	}

	app := Application{AppealID: req.AppealID, NewAppeal: req.NewAppeal,
		ContractorID:     req.ContractorID,
		AddressID:        req.AddressID,
		TrafficSourceID:  req.TrafficSourceID,
		PlanDatetimeFrom: from,
		PlanDatetimeTo:   to,
		Comment:          req.Comment,
		PlannedSum:       req.PlannedSum,
		PhoneIDs:         req.Phones,
		EquipmentIDs:     req.Equipments,
		ExecutorIDs:      req.Executors,
		Status:           StatusProcessed,
	}
	if strings.TrimSpace(req.WorkWindowFrom) != "" {
		if wwFrom, err := h.parseLegacyDateTime(req.WorkWindowFrom); err == nil {
			app.WorkWindowFrom = &wwFrom
		}
	}
	if strings.TrimSpace(req.WorkWindowTo) != "" {
		if wwTo, err := h.parseLegacyDateTime(req.WorkWindowTo); err == nil {
			app.WorkWindowTo = &wwTo
		}
	}
	if ac != nil {
		app.EngineerID = ac.UserID
	}
	if isOffline {
		app.IsDuty = true
		if strings.TrimSpace(req.Phone) != "" {
			if strings.TrimSpace(app.Comment) != "" {
				app.Comment = strings.TrimSpace(app.Comment) + " Телефон:" + strings.TrimSpace(req.Phone)
			} else {
				app.Comment = "Телефон:" + strings.TrimSpace(req.Phone)
			}
		}
	} else {
		workTypeByID, _ := h.refMapByKind(ctx, RefKindWorkType)
		workTypes := make([]string, 0, len(req.TypesOfJob))
		for _, id := range req.TypesOfJob {
			if name, ok := workTypeByID[id]; ok {
				workTypes = append(workTypes, name)
			}
		}
		app.WorkTypes = workTypes
	}
	return app, nil
}

func (h *Handler) legacyCreateApplication(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	isOffline := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("mode")), "offline")
	in, err := h.decodeLegacyApplicationInput(r.Context(), ac, r, isOffline)
	if err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	if _, enabled := h.svc.repo.(AppealRepository); enabled && in.AppealID == nil && in.NewAppeal == nil {
		id, err := h.svc.queueLegacyApplication(r.Context(), ac, r.Header.Get("Idempotency-Key"), in)
		if err != nil {
			writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
			return
		}
		platform.WriteJSON(w, http.StatusAccepted, map[string]any{"data": map[string]any{"intake_id": id, "status": "pending"}, "errors": []string{}})
		return
	}
	out, err := h.svc.CreateApplication(r.Context(), ac, in)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

func (h *Handler) legacyUpdateApplication(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	isOffline := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("mode")), "offline")
	in, err := h.decodeLegacyApplicationInput(r.Context(), ac, r, isOffline)
	if err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	out, err := h.svc.UpdateApplication(r.Context(), ac, id, in)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

// --- Certificates (/api/doc/certificate-of-competition & certificate-of-completion) ---

func (h *Handler) buildLegacyCertificateItem(ctx context.Context, ac *platform.AuthContext, cert Certificate) map[string]any {
	_, workTypeByName := h.refMapByKind(ctx, RefKindWorkType)
	_, noteByName := h.refMapByKind(ctx, RefKindSpecialNote)

	typesOfJob := make([]legacyIDName, 0, len(cert.WorkTypes))
	for _, wt := range cert.WorkTypes {
		typesOfJob = append(typesOfJob, legacyIDName{
			ID:   workTypeByName[strings.ToLower(strings.TrimSpace(wt))],
			Name: wt,
		})
	}

	specialNotes := make([]legacyIDName, 0)
	if strings.TrimSpace(cert.SpecialNotes) != "" {
		for _, part := range strings.Split(cert.SpecialNotes, ",") {
			p := strings.TrimSpace(part)
			if p != "" {
				specialNotes = append(specialNotes, legacyIDName{
					ID:   noteByName[strings.ToLower(p)],
					Name: p,
				})
			}
		}
	}

	equipments := make([]legacyEquipmentRef, 0)
	if len(cert.Equipments) > 0 {
		var rawEqs []struct {
			EquipmentID  int64   `json:"equipment_id"`
			Name         string  `json:"name"`
			SerialNumber *string `json:"serial_number"`
		}
		if err := json.Unmarshal(cert.Equipments, &rawEqs); err == nil {
			for _, eq := range rawEqs {
				equipments = append(equipments, legacyEquipmentRef{
					EquipmentID:  eq.EquipmentID,
					Name:         eq.Name,
					SerialNumber: eq.SerialNumber,
				})
			}
		}
	}

	partsStr := ""
	if len(cert.SpareParts) > 0 {
		names := make([]string, 0, len(cert.SpareParts))
		for _, sp := range cert.SpareParts {
			if strings.TrimSpace(sp.Name) != "" {
				names = append(names, strings.TrimSpace(sp.Name))
			}
		}
		partsStr = strings.Join(names, ", ")
	}

	mcStr := ""
	if cert.MaintenanceContractID != nil {
		if mc, err := h.svc.GetContract(ctx, *cert.MaintenanceContractID); err == nil && mc != nil {
			mcStr = mc.Number
		}
	}

	return map[string]any{
		"number":                            legacyNumberStr(cert.Number),
		"contractor":                        cert.ContractorName,
		"contractor_id":                     cert.ContractorID,
		"address":                           map[string]any{"id": cert.AddressID, "name": cert.AddressText, "contractor_id": cert.ContractorID},
		"maintenance_contract_id":           cert.MaintenanceContractID,
		"maintenance_contract":              mcStr,
		"executor_user":                     cert.EngineerName,
		"date":                              h.formatLegacyDate(cert.WorkDate),
		"receipt_number":                    cert.ReceiptNumber,
		"payment_option":                    paymentOptionLabelByKeyOrID(cert.PaymentMethod),
		"payment_option_id":                 paymentOptionIDByKeyOrLabel(cert.PaymentMethod),
		"types_of_job":                      typesOfJob,
		"comment":                           cert.Comment,
		"results":                           cert.Results,
		"recommendation":                    cert.Recommendation,
		"sum":                               int64(cert.TotalAmount),
		"without_maintenance_contract":      cert.WithoutMaintenanceContract,
		"application_for_technical_work_id": cert.ApplicationID,
		"parts":                             partsStr,
		"cost_of_parts":                     int64(cert.CostOfParts),
		"other_note":                        cert.OtherNote,
		"special_notes":                     specialNotes,
		"equipments":                        equipments,
	}
}

func (h *Handler) legacyCertificates(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	limit, offset := parseLimitOffset(r)
	items, err := h.svc.ListCertificates(r.Context(), ac, CertificateFilter{
		EngineerID:    parseOptionalInt64(r.URL.Query().Get("engineer_id")),
		ApplicationID: parseOptionalInt64(r.URL.Query().Get("application_id")),
		Limit:         limit,
		Offset:        offset,
	})
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, cert := range items {
		out = append(out, h.buildLegacyCertificateItem(r.Context(), ac, cert))
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyGetCertificate(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	cert, err := h.svc.GetCertificate(r.Context(), ac, id)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, h.buildLegacyCertificateItem(r.Context(), ac, *cert))
}

type legacyCertificateInput struct {
	AddressID                  int64                `json:"address_id"`
	ContractorID               int64                `json:"contractor_id"`
	TypesOfJob                 []int64              `json:"types_of_job"`
	Date                       string               `json:"date"`
	Sum                        float64              `json:"sum"`
	PaymentOptionID            int                  `json:"payment_option_id"`
	WithoutMaintenanceContract bool                 `json:"without_maintenance_contract"`
	MaintenanceContractID      *int64               `json:"maintenance_contract_id"`
	ApplicationID              *int64               `json:"application_for_technical_work_id"`
	ReceiptNumber              string               `json:"receipt_number"`
	Comment                    string               `json:"comment"`
	Parts                      string               `json:"parts"`
	CostOfParts                float64              `json:"cost_of_parts"`
	OtherNote                  string               `json:"other_note"`
	Recommendation             string               `json:"recommendation"`
	SpecialNotes               []int64              `json:"special_notes"`
	Equipments                 json.RawMessage      `json:"equipments"`
	Results                    CertificateTelemetry `json:"results"`
}

func (h *Handler) decodeLegacyCertificateInput(ctx context.Context, ac *platform.AuthContext, r *http.Request) (Certificate, error) {
	var req legacyCertificateInput
	if err := platform.DecodeJSON(r, &req); err != nil {
		return Certificate{}, err
	}
	workDate, err := h.parseLegacyDateTime(req.Date)
	if err != nil {
		return Certificate{}, platform.NewValidation("Некорректная дата date", nil)
	}

	workTypeByID, _ := h.refMapByKind(ctx, RefKindWorkType)
	workTypes := make([]string, 0, len(req.TypesOfJob))
	for _, id := range req.TypesOfJob {
		if name, ok := workTypeByID[id]; ok {
			workTypes = append(workTypes, name)
		}
	}

	noteByID, _ := h.refMapByKind(ctx, RefKindSpecialNote)
	noteNames := make([]string, 0, len(req.SpecialNotes))
	for _, id := range req.SpecialNotes {
		if name, ok := noteByID[id]; ok {
			noteNames = append(noteNames, name)
		}
	}

	paymentMethod := ""
	for _, opt := range PaymentOptions {
		if opt.ID == req.PaymentOptionID {
			paymentMethod = opt.Key
			break
		}
	}

	var spareParts []SparePart
	if strings.TrimSpace(req.Parts) != "" {
		spareParts = []SparePart{{Name: strings.TrimSpace(req.Parts), Quantity: 1, Price: req.CostOfParts}}
	}

	cert := Certificate{
		AddressID:                  req.AddressID,
		ContractorID:               req.ContractorID,
		ApplicationID:              req.ApplicationID,
		MaintenanceContractID:      req.MaintenanceContractID,
		WithoutMaintenanceContract: req.WithoutMaintenanceContract,
		WorkDate:                   workDate,
		TotalAmount:                req.Sum,
		PaidAmount:                 req.Sum,
		CostOfParts:                req.CostOfParts,
		ReceiptNumber:              req.ReceiptNumber,
		PaymentMethod:              paymentMethod,
		WorkTypes:                  workTypes,
		SpareParts:                 spareParts,
		Results:                    req.Results,
		Equipments:                 req.Equipments,
		SpecialNotes:               strings.Join(noteNames, ", "),
		OtherNote:                  req.OtherNote,
		Recommendation:             req.Recommendation,
		Comment:                    req.Comment,
		Status:                     StatusProcessed,
	}
	if ac != nil {
		cert.EngineerID = ac.UserID
	}
	return cert, nil
}

func (h *Handler) legacyCreateCertificate(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	in, err := h.decodeLegacyCertificateInput(r.Context(), ac, r)
	if err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	out, err := h.svc.SaveCertificate(r.Context(), ac, 0, in)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	if in.ApplicationID != nil && *in.ApplicationID > 0 {
		_, _ = h.svc.CompleteApplication(r.Context(), ac, *in.ApplicationID, true, "")
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

func (h *Handler) legacyUpdateCertificate(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	in, err := h.decodeLegacyCertificateInput(r.Context(), ac, r)
	if err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	out, err := h.svc.SaveCertificate(r.Context(), ac, id, in)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	if in.ApplicationID != nil && *in.ApplicationID > 0 {
		_, _ = h.svc.CompleteApplication(r.Context(), ac, *in.ApplicationID, true, "")
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

// --- Maintenance Contracts (/api/doc/maintenance-contract) ---

func (h *Handler) buildLegacyContractItem(mc MaintenanceContract) map[string]any {
	eqs := make([]legacyEquipmentRef, 0, len(mc.Equipments))
	for _, eq := range mc.Equipments {
		var sn *string
		if eq.SerialNumber != "" {
			s := eq.SerialNumber
			sn = &s
		}
		eqs = append(eqs, legacyEquipmentRef{
			EquipmentID:  eq.EquipmentID,
			Name:         eq.EquipmentName,
			SerialNumber: sn,
		})
	}
	return map[string]any{
		"contractor":                        mc.ContractorName,
		"contractor_id":                     mc.ContractorID,
		"address":                           mc.AddressText,
		"address_id":                        mc.AddressID,
		"date_from":                         h.formatLegacyDateTime(mc.ValidFrom),
		"date_to":                           h.formatLegacyDateTime(mc.ValidTo),
		"number":                            mc.Number,
		"sum":                               int64(mc.Price),
		"application_for_technical_work_id": mc.ApplicationID,
		"comment":                           mc.Note,
		"category":                          contractCategoryLabelByKeyOrID(mc.Category),
		"category_id":                       contractCategoryIDByKeyOrLabel(mc.Category),
		"equipments":                        eqs,
	}
}

func (h *Handler) legacyContracts(w http.ResponseWriter, r *http.Request) {
	limit, offset := parseLimitOffset(r)
	items, err := h.svc.ListContracts(r.Context(), ContractFilter{
		ContractorID: parseOptionalInt64(r.URL.Query().Get("contractor_id")),
		AddressID:    parseOptionalInt64(r.URL.Query().Get("address_id")),
		Limit:        limit,
		Offset:       offset,
	})
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, mc := range items {
		out = append(out, h.buildLegacyContractItem(mc))
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyGetContract(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	mc, err := h.svc.GetContract(r.Context(), id)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, h.buildLegacyContractItem(*mc))
}

type legacyContractInput struct {
	ContractorID int64   `json:"contractor_id"`
	AddressID    int64   `json:"address_id"`
	Number       string  `json:"number"`
	DateFrom     string  `json:"date_from"`
	DateTo       string  `json:"date_to"`
	Sum          float64 `json:"sum"`
	CategoryID   int     `json:"category_id"`
	Comment      string  `json:"comment"`
	Equipments   []struct {
		EquipmentID  int64  `json:"equipment_id"`
		SerialNumber string `json:"serial_number"`
	} `json:"equipments"`
}

func (h *Handler) decodeLegacyContractInput(r *http.Request) (MaintenanceContract, error) {
	var req legacyContractInput
	if err := platform.DecodeJSON(r, &req); err != nil {
		return MaintenanceContract{}, err
	}
	from, err := h.parseLegacyDateTime(req.DateFrom)
	if err != nil {
		return MaintenanceContract{}, platform.NewValidation("Некорректная дата date_from", nil)
	}
	to, err := h.parseLegacyDateTime(req.DateTo)
	if err != nil {
		return MaintenanceContract{}, platform.NewValidation("Некорректная дата date_to", nil)
	}
	cat := ""
	for _, opt := range ExtendedContractCategories {
		if opt.ID == req.CategoryID {
			cat = opt.Key
			break
		}
	}
	eqs := make([]ContractEquipment, 0, len(req.Equipments))
	for _, eq := range req.Equipments {
		eqs = append(eqs, ContractEquipment{
			EquipmentID:  eq.EquipmentID,
			SerialNumber: eq.SerialNumber,
		})
	}
	return MaintenanceContract{
		ContractorID: req.ContractorID,
		AddressID:    req.AddressID,
		Number:       req.Number,
		ValidFrom:    from,
		ValidTo:      to,
		SignedAt:     from,
		Price:        req.Sum,
		Category:     cat,
		Note:         req.Comment,
		Equipments:   eqs,
		Status:       StatusProcessed,
	}, nil
}

func (h *Handler) legacyCreateContract(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	in, err := h.decodeLegacyContractInput(r)
	if err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	out, err := h.svc.CreateContract(r.Context(), ac, in)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

func (h *Handler) legacyUpdateContract(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	in, err := h.decodeLegacyContractInput(r)
	if err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	out, err := h.svc.UpdateContract(r.Context(), ac, id, in)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

// --- Contractors (/api/ref/contractor) ---

func (h *Handler) legacyContractors(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	if ac != nil {
		// Как в PHP ContractorController::actionSearch: поиск контрагентов при создании заявки идёт по всей базе.
		ac.Permissions["crm.contractor.view_all"] = true
	}
	limit, offset := parseLimitOffset(r)
	q := legacyQueryParam(r)
	items, _, err := h.svc.SearchContractors(r.Context(), ac, q, limit, offset)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, c := range items {
		var addr *string
		if len(c.Addresses) > 0 && c.Addresses[0].Address != "" {
			a := c.Addresses[0].Address
			addr = &a
		}
		var phone *string
		if len(c.Phones) > 0 && c.Phones[0].Phone != "" {
			p := c.Phones[0].Phone
			phone = &p
		}
		out = append(out, map[string]any{
			"id":      c.ID,
			"name":    c.Name,
			"address": addr,
			"phone":   phone,
		})
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyGetContractor(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	c, err := h.svc.GetContractor(r.Context(), ac, id)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}

	phones := make([]legacyPhoneRef, 0, len(c.Phones))
	for _, p := range c.Phones {
		var note *string
		if p.Note != "" {
			n := p.Note
			note = &n
		}
		phones = append(phones, legacyPhoneRef{ID: p.ID, Phone: p.Phone, Name: note})
	}

	emails := make([]string, 0, len(c.Emails))
	for _, e := range c.Emails {
		emails = append(emails, e.Email)
	}

	eqByAddr := make([]map[string]any, 0, len(c.Addresses))
	for _, addr := range c.Addresses {
		addrEqs, _ := h.svc.GetAddressEquipments(r.Context(), ac, addr.ID)
		eqList := make([]map[string]any, 0, len(addrEqs))
		for _, ae := range addrEqs {
			var sn *string
			if ae.SerialNumber != "" {
				s := ae.SerialNumber
				sn = &s
			}
			eqList = append(eqList, map[string]any{
				"id":            ae.ID,
				"equipment_id":  ae.EquipmentID,
				"name":          ae.EquipmentName,
				"serial_number": sn,
			})
		}
		eqByAddr = append(eqByAddr, map[string]any{
			"address":    map[string]any{"id": addr.ID, "name": addr.Address},
			"equipments": eqList,
		})
	}

	contractsOut := make([]map[string]any, 0)
	if contracts, err := h.svc.ListContracts(r.Context(), ContractFilter{ContractorID: &c.ID, Limit: 100}); err == nil {
		for _, mc := range contracts {
			contractsOut = append(contractsOut, map[string]any{
				"id":        mc.ID,
				"number":    mc.Number,
				"address":   mc.AddressText,
				"date_from": h.formatLegacyDateTime(mc.ValidFrom),
				"date_to":   h.formatLegacyDateTime(mc.ValidTo),
				"sum":       int64(mc.Price),
				"comment":   mc.Note,
				"category":  contractCategoryLabelByKeyOrID(mc.Category),
			})
		}
	}

	certsOut := make([]map[string]any, 0)
	if certs, err := h.svc.ListCertificates(r.Context(), ac, CertificateFilter{Limit: 100}); err == nil {
		for _, cert := range certs {
			if cert.ContractorID != c.ID {
				continue
			}
			certsOut = append(certsOut, map[string]any{
				"id":             cert.ID,
				"number":         legacyNumberStr(cert.Number),
				"date":           h.formatLegacyDate(cert.WorkDate),
				"recommendation": cert.Recommendation,
				"results":        cert.Results,
				"sum":            int64(cert.TotalAmount),
			})
		}
	}

	appsOut := make([]map[string]any, 0)
	if apps, err := h.svc.ListApplications(r.Context(), ac, ApplicationFilter{Limit: 100}); err == nil {
		for _, app := range apps {
			if app.ContractorID != c.ID {
				continue
			}
			appsOut = append(appsOut, map[string]any{
				"id":     app.ID,
				"name":   fmt.Sprintf("Заявка №%s от %s", legacyNumberStr(app.Number), h.formatLegacyDate(app.PlanDatetimeFrom)),
				"status": app.Status.Label(),
			})
		}
	}

	clientType := "Физическое лицо"
	if c.IsLegalEntity || c.Type == ContractorLegal {
		clientType = "Юридическое лицо"
	}
	subName := ""
	if c.SubdivisionID != nil {
		if subs, err := h.svc.ListSubdivisions(r.Context()); err == nil {
			for _, s := range subs {
				if s.ID == *c.SubdivisionID {
					subName = s.Name
					break
				}
			}
		}
	}

	platform.WriteLegacyOK(w, map[string]any{
		"id":                              c.ID,
		"name":                            c.Name,
		"first_name":                      c.FirstName,
		"second_name":                     c.SecondName,
		"last_name":                       c.LastName,
		"client_type":                     clientType,
		"subdivision":                     subName,
		"phones":                          phones,
		"emails":                          emails,
		"equipments_by_address":           eqByAddr,
		"maintenance_contracts":           contractsOut,
		"certificates_of_completion":      certsOut,
		"applications_for_technical_work": appsOut,
	})
}

func (h *Handler) legacyContractorSelects(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	if ac != nil {
		// Как в PHP ContractorController::actionSelects: выбор адресов и телефонов доступен для любого найденного контрагента.
		ac.Permissions["crm.contractor.view_all"] = true
	}
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	c, err := h.svc.GetContractor(r.Context(), ac, id)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	addresses := make([]legacyIDName, 0, len(c.Addresses))
	for _, a := range c.Addresses {
		addresses = append(addresses, legacyIDName{ID: a.ID, Name: a.Address})
	}
	phones := make([]legacyPhoneRef, 0, len(c.Phones))
	for _, p := range c.Phones {
		var note *string
		if p.Note != "" {
			n := p.Note
			note = &n
		}
		phones = append(phones, legacyPhoneRef{ID: p.ID, Phone: p.Phone, Name: note})
	}
	platform.WriteLegacyOK(w, map[string]any{
		"addresses": addresses,
		"phones":    phones,
	})
}

func (h *Handler) legacyCreateContractor(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	var in SaveContractorInput
	if err := platform.DecodeJSON(r, &in); err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	out, err := h.svc.CreateContractor(r.Context(), ac, in)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

func (h *Handler) legacyUpdateContractor(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	var req struct {
		FirstName  string `json:"first_name"`
		SecondName string `json:"second_name"`
		LastName   string `json:"last_name"`
		Phones     []struct {
			ID    *int64 `json:"id"`
			Phone string `json:"phone"`
			Name  string `json:"name"`
		} `json:"phones"`
	}
	if err := platform.DecodeJSON(r, &req); err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	existing, err := h.svc.GetContractor(r.Context(), ac, id)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	phones := make([]ContractorPhone, 0, len(req.Phones))
	for _, p := range req.Phones {
		var pid int64
		if p.ID != nil {
			pid = *p.ID
		}
		phones = append(phones, ContractorPhone{
			ID:           pid,
			ContractorID: id,
			Phone:        p.Phone,
			Note:         p.Name,
		})
	}
	name := strings.TrimSpace(strings.Join([]string{req.LastName, req.FirstName, req.SecondName}, " "))
	if name == "" {
		name = existing.Name
	}
	in := SaveContractorInput{
		Name:            name,
		FirstName:       req.FirstName,
		SecondName:      req.SecondName,
		LastName:        req.LastName,
		SubdivisionID:   existing.SubdivisionID,
		Type:            existing.Type,
		IsLegalEntity:   existing.IsLegalEntity,
		TrafficSourceID: existing.TrafficSourceID,
		LegalEntity:     existing.LegalEntity,
		Note:            existing.Note,
		Phones:          phones,
		Emails:          existing.Emails,
	}
	out, err := h.svc.UpdateContractor(r.Context(), ac, id, in)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

func (h *Handler) legacySyncContractorAddresses(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	contractorID, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	var items []struct {
		ID   *int64 `json:"id"`
		Name string `json:"name"`
	}
	if err := platform.DecodeJSON(r, &items); err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	c, err := h.svc.GetContractor(r.Context(), ac, contractorID)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	keepIDs := map[int64]bool{}
	for _, item := range items {
		if item.ID != nil && *item.ID > 0 {
			keepIDs[*item.ID] = true
			if _, err := h.svc.UpdateAddress(r.Context(), ac, *item.ID, ContractorAddress{
				ContractorID: contractorID,
				Address:      item.Name,
			}); err != nil {
				writeLegacyResult(w, http.StatusOK, nil, err)
				return
			}
		} else if strings.TrimSpace(item.Name) != "" {
			if _, err := h.svc.CreateAddress(r.Context(), ac, ContractorAddress{
				ContractorID: contractorID,
				Address:      item.Name,
			}); err != nil {
				writeLegacyResult(w, http.StatusOK, nil, err)
				return
			}
		}
	}
	for _, existing := range c.Addresses {
		if !keepIDs[existing.ID] {
			_ = h.svc.DeleteAddress(r.Context(), ac, existing.ID)
		}
	}
	platform.WriteLegacyOK(w, map[string]any{"id": contractorID})
}

func (h *Handler) legacyAddresses(w http.ResponseWriter, r *http.Request) {
	limit, _ := parseLimitOffset(r)
	items, err := h.svc.SearchAddresses(r.Context(), parseOptionalInt64(r.URL.Query().Get("contractor_id")), legacyQueryParam(r), limit)
	writeLegacyResult(w, http.StatusOK, items, err)
}

// --- Equipment (/api/ref/equipment) ---

func (h *Handler) legacyEquipments(w http.ResponseWriter, r *http.Request) {
	limit, _ := parseLimitOffset(r)
	q := legacyQueryParam(r)
	items, err := h.svc.ListEquipments(r.Context(), q, limit)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	_, mfgByName := h.refMapByKind(r.Context(), RefKindManufacturer)
	_, typeByName := h.refMapByKind(r.Context(), RefKindEquipmentType)

	out := make([]map[string]any, 0, len(items))
	for _, eq := range items {
		out = append(out, map[string]any{
			"id":                eq.ID,
			"name":              eq.Name,
			"manufacturer_id":   mfgByName[strings.ToLower(strings.TrimSpace(eq.Manufacturer))],
			"manufacturer":      eq.Manufacturer,
			"type_equipment_id": typeByName[strings.ToLower(strings.TrimSpace(eq.Type))],
			"type_equipment":    eq.Type,
		})
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyCreateEquipment(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	var in struct {
		ManufacturerID  int64  `json:"manufacturer_id"`
		TypeEquipmentID int64  `json:"type_equipment_id"`
		ModelName       string `json:"model_name"`
		// Fallback fields
		Type         string `json:"type"`
		Model        string `json:"model"`
		Manufacturer string `json:"manufacturer"`
	}
	if err := platform.DecodeJSON(r, &in); err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	eqType := in.Type
	if eqType == "" && in.TypeEquipmentID > 0 {
		typeByID, _ := h.refMapByKind(r.Context(), RefKindEquipmentType)
		eqType = typeByID[in.TypeEquipmentID]
	}
	mfg := in.Manufacturer
	if mfg == "" && in.ManufacturerID > 0 {
		mfgByID, _ := h.refMapByKind(r.Context(), RefKindManufacturer)
		mfg = mfgByID[in.ManufacturerID]
	}
	model := in.ModelName
	if model == "" {
		model = in.Model
	}
	out, err := h.svc.CreateEquipment(r.Context(), ac, eqType, model, mfg)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	platform.WriteLegacyOK(w, map[string]any{"id": out.ID})
}

func (h *Handler) legacyEquipmentsByAddress(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	if ac != nil {
		// Как в PHP EquipmentController::actionSelectByAddressId: выбор оборудования по адресу доступен при создании заявки.
		ac.Permissions["crm.contractor.view_all"] = true
	}
	addrID, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	items, err := h.svc.GetAddressEquipments(r.Context(), ac, addrID)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	out := make([]map[string]any, 0, len(items))
	for _, ae := range items {
		var sn *string
		if ae.SerialNumber != "" {
			s := ae.SerialNumber
			sn = &s
		}
		out = append(out, map[string]any{
			"id":            ae.ID,
			"equipment_id":  ae.EquipmentID,
			"name":          ae.EquipmentName,
			"serial_number": sn,
		})
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacySyncEquipmentByAddress(w http.ResponseWriter, r *http.Request) {
	ac := legacyAuth(r)
	addrID, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	var items []struct {
		ID           *int64 `json:"id"`
		EquipmentID  int64  `json:"equipment_id"`
		SerialNumber string `json:"serial_number"`
	}
	if err := platform.DecodeJSON(r, &items); err != nil {
		writeLegacyResult(w, http.StatusUnprocessableEntity, nil, err)
		return
	}
	existing, _ := h.svc.GetAddressEquipments(r.Context(), ac, addrID)
	keepIDs := map[int64]bool{}
	for _, item := range items {
		if item.ID != nil && *item.ID > 0 {
			keepIDs[*item.ID] = true
		}
		var aeID int64
		if item.ID != nil {
			aeID = *item.ID
		}
		if _, err := h.svc.AttachAddressEquipment(r.Context(), ac, AddressEquipment{
			ID:           aeID,
			AddressID:    addrID,
			EquipmentID:  item.EquipmentID,
			SerialNumber: item.SerialNumber,
		}); err != nil {
			writeLegacyResult(w, http.StatusOK, nil, err)
			return
		}
	}
	for _, ex := range existing {
		if !keepIDs[ex.ID] {
			_ = h.svc.DetachAddressEquipment(r.Context(), ac, ex.ID)
		}
	}
	platform.WriteLegacyOK(w, map[string]any{"id": addrID})
}

// --- Reference Directories (/api/ref/*) ---

func (h *Handler) legacyRefByKind(kind string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		items, err := h.svc.ListRefItems(r.Context(), kind)
		if err != nil {
			writeLegacyResult(w, http.StatusOK, nil, err)
			return
		}
		q := strings.ToLower(legacyQueryParam(r))
		out := make([]legacyIDName, 0, len(items))
		for _, it := range items {
			if q != "" && !strings.Contains(strings.ToLower(it.Name), q) {
				continue
			}
			out = append(out, legacyIDName{ID: it.ID, Name: it.Name})
		}
		platform.WriteLegacyOK(w, out)
	}
}

// --- Enums (/api/enum/*) ---

func (h *Handler) legacyEnumWorkTypes(w http.ResponseWriter, r *http.Request) {
	platform.WriteLegacyOK(w, StandardWorkTypes)
}

func (h *Handler) legacyEnumStatuses(w http.ResponseWriter, r *http.Request) {
	platform.WriteLegacyOK(w, []map[string]any{
		{"id": StatusActive, "name": StatusActive.Label()},
		{"id": StatusProcessed, "name": StatusProcessed.Label()},
		{"id": StatusFailed, "name": StatusFailed.Label()},
		{"id": StatusCancelled, "name": StatusCancelled.Label()},
	})
}

func (h *Handler) legacyEnumContractCategories(w http.ResponseWriter, r *http.Request) {
	out := make([]map[string]any, 0, len(ExtendedContractCategories))
	for _, opt := range ExtendedContractCategories {
		out = append(out, map[string]any{"id": opt.ID, "name": opt.Label})
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyEnumPaymentOptions(w http.ResponseWriter, r *http.Request) {
	out := make([]map[string]any, 0, len(PaymentOptions))
	for _, opt := range PaymentOptions {
		out = append(out, map[string]any{"id": opt.ID, "name": opt.Label})
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyEnumTaskResults(w http.ResponseWriter, r *http.Request) {
	out := make([]map[string]any, 0, len(TaskResults))
	for _, opt := range TaskResults {
		out = append(out, map[string]any{"id": opt.ID, "name": opt.Label})
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyEnumCallTypesOfAppeal(w http.ResponseWriter, r *http.Request) {
	out := make([]map[string]any, 0, len(ExtendedCallTypesOfAppeal))
	for _, opt := range ExtendedCallTypesOfAppeal {
		out = append(out, map[string]any{"id": opt.ID, "name": opt.Label})
	}
	platform.WriteLegacyOK(w, out)
}

// --- Calls (/api/doc/call, /api/doc/get-call-record) ---

func (h *Handler) legacyCalls(w http.ResponseWriter, r *http.Request) {
	platform.WriteLegacyOK(w, []any{})
}

func (h *Handler) legacyGetCallRecord(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "audio/mpeg")
	w.WriteHeader(http.StatusOK)
}

// --- Traffic Sources & Users (/api/ref/traffic-source, /api/ref/users, /api/ref/user/{id}) ---

func (h *Handler) legacyTrafficSources(w http.ResponseWriter, r *http.Request) {
	q := strings.ToLower(legacyQueryParam(r))
	if q == "" {
		platform.WriteLegacyOK(w, []any{})
		return
	}
	items, err := h.svc.ListTrafficSources(r.Context(), true)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	out := make([]legacyIDName, 0, len(items))
	for _, it := range items {
		if !strings.Contains(strings.ToLower(it.Name), q) {
			continue
		}
		out = append(out, legacyIDName{ID: it.ID, Name: it.Name})
	}
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyUsers(w http.ResponseWriter, r *http.Request) {
	if h.svc.users == nil {
		platform.WriteLegacyOK(w, []any{})
		return
	}
	workers, err := h.svc.users.ListActiveWorkers(r.Context(), false, false, nil)
	if err != nil {
		writeLegacyResult(w, http.StatusOK, nil, err)
		return
	}
	q := strings.ToLower(legacyQueryParam(r))
	out := make([]legacyIDName, 0, len(workers))
	for _, u := range workers {
		if q != "" && !strings.Contains(strings.ToLower(u.FullName), q) {
			continue
		}
		out = append(out, legacyIDName{ID: u.ID, Name: u.FullName})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	platform.WriteLegacyOK(w, out)
}

func (h *Handler) legacyGetUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		writeLegacyResult(w, http.StatusBadRequest, nil, err)
		return
	}
	if h.svc.users == nil {
		platform.WriteLegacyError(w, http.StatusNotFound, "Пользователь не найден.")
		return
	}
	u, err := h.svc.users.GetUserBrief(r.Context(), id)
	if err != nil || u == nil {
		platform.WriteLegacyError(w, http.StatusNotFound, "Пользователь не найден.")
		return
	}
	platform.WriteLegacyOK(w, legacyIDName{ID: u.ID, Name: u.FullName})
}
