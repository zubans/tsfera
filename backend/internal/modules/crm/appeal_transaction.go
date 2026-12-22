package crm

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/zubans/tsfera/backend/pkg/platform"
)

// Nested operations share the caller's transaction. Only the outer operation commits.
func withAppealTx[T any](ctx context.Context, s *Service, fn func(*Service) (T, error)) (T, error) {
	r, ok := s.repo.(*PgRepository)
	if !ok {
		return fn(s)
	}
	if _, nested := r.db.(pgx.Tx); nested {
		return fn(s)
	}
	var zero T
	b, ok := r.db.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return zero, platform.NewNotConfigured("Недоступна транзакция CRM")
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return zero, err
	}
	defer tx.Rollback(context.Background())
	scoped := NewService(NewPgRepository(tx), s.users, s.bus, nil, s.cfg, s.logger)
	result, err := fn(scoped)
	if err != nil {
		return zero, err
	}
	if err = tx.Commit(ctx); err != nil {
		return zero, err
	}
	return result, nil
}
func appealWrite(ctx context.Context, s *Service, fn func(*Service) error) error {
	_, err := withAppealTx(ctx, s, func(t *Service) (struct{}, error) { return struct{}{}, fn(t) })
	return err
}
func scopeAppeals(auth *platform.AuthContext, sub **int64) error {
	if hasWithoutSubdivisionAccess(auth) {
		return nil
	}
	if auth == nil || auth.SubdivisionID == nil || (*sub != nil && **sub != *auth.SubdivisionID) {
		return platform.NewForbidden("Нет доступа к подразделению обращения")
	}
	*sub = auth.SubdivisionID
	return nil
}
func sameAppealScope(auth *platform.AuthContext, sub *int64) bool {
	return hasWithoutSubdivisionAccess(auth) || auth != nil && auth.SubdivisionID != nil && sub != nil && *sub == *auth.SubdivisionID
}
func accessibleAppeal(ctx context.Context, repo AppealRepository, auth *platform.AuthContext, id int64) (*Appeal, error) {
	a, err := repo.GetAppeal(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, platform.NewNotFound("Обращение не найдено")
	}
	if !sameAppealScope(auth, a.SubdivisionID) {
		return nil, platform.NewForbidden("Нет доступа к обращению")
	}
	return a, nil
}

func (s *Service) checkAppealCall(ctx context.Context, auth *platform.AuthContext, id int64) error {
	if err := requireCapability(auth, "crm.call.view"); err != nil {
		return err
	}
	r, ok := s.repo.(*PgRepository)
	if !ok || hasWithoutSubdivisionAccess(auth) {
		return nil
	}
	if auth.SubdivisionID == nil {
		return platform.NewForbidden("Нет подразделения")
	}
	var allowed bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM crm_calls cl LEFT JOIN crm_contractors c ON c.id=cl.contractor_id WHERE cl.id=$1 AND `+triageScope+`)`, id, auth.SubdivisionID).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return platform.NewForbidden("Звонок недоступен")
	}
	return nil
}
