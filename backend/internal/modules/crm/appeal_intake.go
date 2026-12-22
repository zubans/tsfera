package crm

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

type intakeRow struct {
	ID      int64       `json:"id"`
	Client  string      `json:"client"`
	Payload Application `json:"payload"`
}

func (s *Service) queueLegacyApplication(ctx context.Context, auth *platform.AuthContext, key string, in Application) (int64, error) {
	r, ok := s.repo.(*PgRepository)
	if !ok {
		return 0, platform.NewNotConfigured("Очередь заявок недоступна")
	}
	if err := scopeAppeals(auth, &in.SubdivisionID); err != nil {
		return 0, err
	}
	data, err := json.Marshal(in)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(key) == "" {
		key = fmt.Sprintf("body-%x", sha256.Sum256(data))
	}
	var id int64
	err = r.db.QueryRow(ctx, `INSERT INTO crm_application_intake(created_by,request_key,payload,subdivision_id)
 VALUES($1,$2,$3,$4) ON CONFLICT(created_by,request_key) DO UPDATE SET request_key=excluded.request_key
 WHERE crm_application_intake.payload=EXCLUDED.payload RETURNING id`, auth.UserID, key, data, in.SubdivisionID).Scan(&id)
	return id, err
}

func (h *Handler) appealIntake(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	ac, _ := platform.AuthFromContext(ctx)
	repo, ok := h.svc.repo.(*PgRepository)
	if !ok {
		platform.WriteError(w, h.logger, platform.NewNotConfigured("Очередь заявок недоступна"))
		return
	}
	var sub *int64
	if err := scopeAppeals(ac, &sub); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	rows, err := repo.db.Query(ctx, `SELECT q.id,COALESCE(c.name,''),q.payload FROM crm_application_intake q
 LEFT JOIN crm_contractors c ON c.id=(q.payload->>'contractor_id')::bigint
 WHERE q.application_id IS NULL AND ($1::bigint IS NULL OR q.subdivision_id=$1)
 ORDER BY q.id LIMIT 100`, sub)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	defer rows.Close()
	result := []intakeRow{}
	for rows.Next() {
		var item intakeRow
		if err := rows.Scan(&item.ID, &item.Client, &item.Payload); err != nil {
			platform.WriteError(w, h.logger, err)
			return
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, result)
}

func (h *Handler) resolveIntake(w http.ResponseWriter, req *http.Request) {
	ctx := req.Context()
	auth, _ := platform.AuthFromContext(ctx)
	id, err := parseIDParam(req, "id")
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var link struct {
		AppealID  *int64       `json:"appeal_id"`
		NewAppeal *AppealInput `json:"new_appeal"`
	}
	if err = platform.DecodeJSON(req, &link); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	var in Application
	repo, ok := h.svc.repo.(*PgRepository)
	if !ok {
		platform.WriteError(w, h.logger, platform.NewNotConfigured("Очередь заявок недоступна"))
		return
	}
	var sub *int64
	if err = scopeAppeals(auth, &sub); err == nil {
		err = repo.db.QueryRow(ctx, `SELECT payload FROM crm_application_intake WHERE id=$1 AND application_id IS NULL AND ($2::bigint IS NULL OR subdivision_id=$2)`, id, sub).Scan(&in)
	}
	if err != nil {
		platform.WriteError(w, h.logger, platform.NewNotFound("Запись недоступна или уже обработана"))
		return
	}
	in.AppealID = link.AppealID
	in.NewAppeal = link.NewAppeal
	out, err := h.svc.createApplication(ctx, auth, in, id)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusCreated, out)
}
