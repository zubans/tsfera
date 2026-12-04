package crm

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/zubans/tsfera/backend/pkg/platform"
)

const selectAssignmentSQL = `
	SELECT t.id, t.title, t.description, t.result, t.status, t.priority, t.created_by, t.assigned_user_id,
	       t.deadline, t.remind_at, t.reminded_at, t.started_at, t.completed_at, t.created_at, t.updated_at
	FROM crm_assignments t
`

// assignmentDateColumns — допустимые поля периода журнала (значение подставляется в SQL только из этого списка).
var assignmentDateColumns = map[string]string{
	"created":   "t.created_at",
	"deadline":  "t.deadline",
	"completed": "t.completed_at",
}

func scanAssignment(row pgx.Row) (*Assignment, error) {
	var a Assignment
	err := row.Scan(
		&a.ID, &a.Title, &a.Description, &a.Result, &a.Status, &a.Priority, &a.CreatedBy, &a.AssignedUserID,
		&a.Deadline, &a.RemindAt, &a.RemindedAt, &a.StartedAt, &a.CompletedAt, &a.CreatedAt, &a.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *PgRepository) CreateAssignment(ctx context.Context, a *Assignment) error {
	return r.db.QueryRow(ctx, `
		INSERT INTO crm_assignments (title, description, result, status, priority, created_by, assigned_user_id,
			deadline, remind_at, reminded_at, started_at, completed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		RETURNING id, created_at, updated_at
	`, a.Title, a.Description, a.Result, a.Status, a.Priority, a.CreatedBy, a.AssignedUserID,
		a.Deadline, a.RemindAt, a.RemindedAt, a.StartedAt, a.CompletedAt,
	).Scan(&a.ID, &a.CreatedAt, &a.UpdatedAt)
}

func (r *PgRepository) GetAssignment(ctx context.Context, id int64) (*Assignment, error) {
	return scanAssignment(r.db.QueryRow(ctx, selectAssignmentSQL+" WHERE t.id = $1 AND t.deleted = FALSE", id))
}

func (r *PgRepository) UpdateAssignment(ctx context.Context, a *Assignment) error {
	return platform.ExecExpectingOne(ctx, r.db, `
		UPDATE crm_assignments
		SET title=$2, description=$3, result=$4, status=$5, priority=$6, assigned_user_id=$7,
		    deadline=$8, remind_at=$9, reminded_at=$10, started_at=$11, completed_at=$12, updated_at=now()
		WHERE id = $1 AND deleted = FALSE
	`, "Задача не найдена", a.ID, a.Title, a.Description, a.Result, a.Status, a.Priority, a.AssignedUserID,
		a.Deadline, a.RemindAt, a.RemindedAt, a.StartedAt, a.CompletedAt)
}

func (r *PgRepository) SoftDeleteAssignment(ctx context.Context, id int64) error {
	return platform.ExecExpectingOne(ctx, r.db, `
		UPDATE crm_assignments SET deleted = TRUE, updated_at = now()
		WHERE id = $1 AND deleted = FALSE
	`, "Задача не найдена", id)
}

func (r *PgRepository) ListAssignments(ctx context.Context, f AssignmentFilter) ([]Assignment, error) {
	where := []string{"t.deleted = FALSE"}
	args := []any{}
	next := func(v any) string {
		args = append(args, v)
		return fmt.Sprintf("$%d", len(args))
	}
	if q := strings.TrimSpace(f.Query); q != "" {
		p := next(q)
		cond := fmt.Sprintf("t.title ILIKE '%%' || %s || '%%' OR t.description ILIKE '%%' || %s || '%%' OR t.result ILIKE '%%' || %s || '%%'", p, p, p)
		if id, ok := assignmentNumberQuery(q); ok {
			cond += " OR t.id = " + next(id)
		}
		where = append(where, "("+cond+")")
	}
	if len(f.Statuses) > 0 {
		statuses := make([]int16, len(f.Statuses))
		for i, s := range f.Statuses {
			statuses[i] = int16(s)
		}
		where = append(where, "t.status = ANY("+next(statuses)+")")
	}
	if len(f.Priorities) > 0 {
		where = append(where, "t.priority = ANY("+next(f.Priorities)+")")
	}
	if f.AssignedUserID != nil {
		where = append(where, "t.assigned_user_id = "+next(*f.AssignedUserID))
	}
	if f.CreatedByID != nil {
		where = append(where, "t.created_by = "+next(*f.CreatedByID))
	}
	if f.VisibleTo != nil {
		p := next(*f.VisibleTo)
		where = append(where, fmt.Sprintf("(t.assigned_user_id = %s OR t.created_by = %s)", p, p))
	}
	col, ok := assignmentDateColumns[f.DateBy]
	if !ok {
		col = assignmentDateColumns["created"]
	}
	if f.From != nil {
		where = append(where, col+" >= "+next(*f.From))
	}
	if f.To != nil {
		where = append(where, col+" < "+next(*f.To))
	}
	if f.OnlyOverdue {
		where = append(where, "t.deadline IS NOT NULL AND ((t.status < 3 AND t.deadline < "+next(f.Now)+") OR (t.status = 3 AND t.completed_at > t.deadline))")
	}
	limit := normalizeLimit(f.Limit, 100, 500)
	offset := max(0, f.Offset)
	order := "(t.status = 3) ASC, t.priority DESC, t.deadline ASC NULLS LAST, t.id DESC"
	if len(f.Statuses) == 1 && f.Statuses[0] == AssignmentDone {
		// В выполненных важнее свежие результаты, а не срочность.
		order = "t.completed_at DESC NULLS LAST, t.id DESC"
	}
	sql := fmt.Sprintf(`%s WHERE %s
		ORDER BY %s
		LIMIT %s OFFSET %s`, selectAssignmentSQL, strings.Join(where, " AND "), order, next(limit), next(offset))
	rows, err := r.db.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Assignment{}
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *PgRepository) CountAssignments(ctx context.Context, userID int64, now time.Time) (AssignmentCounts, error) {
	var c AssignmentCounts
	err := r.db.QueryRow(ctx, `
		SELECT COUNT(*),
		       COUNT(*) FILTER (WHERE status = 1),
		       COUNT(*) FILTER (WHERE priority = 3),
		       COUNT(*) FILTER (WHERE deadline IS NOT NULL AND deadline < $2)
		FROM crm_assignments
		WHERE deleted = FALSE AND status < 3 AND assigned_user_id = $1
	`, userID, now).Scan(&c.Active, &c.Planned, &c.Urgent, &c.Overdue)
	return c, err
}

func (r *PgRepository) ClaimDueAssignmentReminders(ctx context.Context, now time.Time, limit int) ([]Assignment, error) {
	// Отметка ставится до рассылки одним запросом: при сбое напоминание не повторится каждые 30 секунд,
	// а SKIP LOCKED не даст двум экземплярам сервера разослать его дважды.
	rows, err := r.db.Query(ctx, `
		WITH due AS (
			SELECT id FROM crm_assignments
			WHERE deleted = FALSE AND status < 3 AND reminded_at IS NULL
			  AND remind_at IS NOT NULL AND remind_at <= $1
			ORDER BY remind_at ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE crm_assignments t SET reminded_at = $1
		FROM due WHERE t.id = due.id
		RETURNING t.id, t.title, t.description, t.result, t.status, t.priority, t.created_by, t.assigned_user_id,
		          t.deadline, t.remind_at, t.reminded_at, t.started_at, t.completed_at, t.created_at, t.updated_at
	`, now, normalizeLimit(limit, 100, 500))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Assignment{}
	for rows.Next() {
		a, err := scanAssignment(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}
