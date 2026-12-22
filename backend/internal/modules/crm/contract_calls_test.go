package crm

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestContractCallPoolAvailability(t *testing.T) {
	ctx := context.Background()
	r := newMemRepo()
	r.rules.SkipBusy = true
	r.busy = map[int64]bool{1: true}
	r.queueUsers[1] = &QueueUser{UserID: 1, Active: true}
	users := &fakeUsers{users: map[int64]UserBrief{
		1: {ID: 1, Active: true, IsDispatcher: true},
		2: {ID: 2, Active: true, IsEngineer: true},
		3: {ID: 3, Active: false, IsDispatcher: true},
		4: {ID: 4, Active: true, IsDispatcher: true},
	}}
	svc := NewService(r, users, nil, nil, Config{}, nil)
	if err := r.SaveTaskPoolSetting(ctx, &TaskPoolSetting{Active: true, TimeFrom: "00:00", TimeTo: "23:59", TasksMaxCount: 1}); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []TaskType{TaskTypeProlongation, TaskTypeQuarterlyCall} {
		if err := r.CreateTask(ctx, &Task{TaskType: kind, Status: TaskStatusNew}); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := svc.DistributeTaskPool(ctx); err != nil || n != 1 {
		t.Fatalf("first pass %d %v", n, err)
	}
	for _, task := range r.tasks {
		if task.AssignedUserID != nil && *task.AssignedUserID != 4 {
			t.Fatal("assigned to unavailable worker")
		}
	}
	delete(r.busy, 1)
	if n, err := svc.DistributeTaskPool(ctx); err != nil || n != 1 {
		t.Fatalf("second pass %d %v", n, err)
	}
}

// Run on a dedicated migrated database. Roll back fixtures even after a failure.
func TestContractCallsPostgres(t *testing.T) {
	dsn := os.Getenv("CRM_CALL_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("CRM_CALL_TEST_DATABASE_URL is unset")
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	var now time.Time
	if err := tx.QueryRow(ctx, "SELECT now()").Scan(&now); err != nil {
		t.Fatal(err)
	}
	var ok bool
	if err := tx.QueryRow(ctx, `SELECT crm_call_period('2026-01-31','2026-05-02',3)='2026-04-30'::date
 AND crm_call_period('2026-01-31','2026-07-31',3)='2026-07-31'::date
 AND crm_call_period('2026-01-31','2026-04-29',3) IS NULL`).Scan(&ok); err != nil || !ok {
		t.Fatalf("period %v %v", ok, err)
	}
	exec(`UPDATE crm_call_rules SET lead_days=7,visit_days=14,renewal_enabled=true,auto_cancel=true;
 INSERT INTO crm_contractors(id,name) VALUES(-101,'test');
 INSERT INTO crm_contractor_addresses(id,contractor_id,address) VALUES(-102,-101,'test');
 INSERT INTO crm_maintenance_contracts(id,contractor_id,address_id,number,signed_at,valid_from,valid_to)
 SELECT -103,-101,-102,'test',d-360,d-360,d+8 FROM (SELECT (now() AT TIME ZONE 'Europe/Moscow')::date d) dates`)
	repo := NewPgRepository(tx)
	check := func(want bool) {
		t.Helper()
		cs, err := repo.ListContractsNeedingProlongationTask(ctx, now)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, c := range cs {
			if c.ID == -103 {
				found = true
			}
		}
		if found != want {
			t.Fatalf("renewal got %v want %v", found, want)
		}
	}
	check(false)
	exec("UPDATE crm_maintenance_contracts SET valid_to=valid_to-1 WHERE id=-103")
	check(true)
	exec(`INSERT INTO crm_applications(id,contractor_id,address_id,engineer_id,plan_datetime_from,plan_datetime_to)
 VALUES(-104,-101,-102,1,now()+interval '336 hours',now()+interval '337 hours')`)
	check(false)
	exec("UPDATE crm_applications SET status=4 WHERE id=-104")
	check(true)
	c, err := repo.GetContract(ctx, -103)
	if err != nil || c == nil || !c.NeedsProlongation {
		t.Fatalf("card %v %v", c, err)
	}
	task := Task{ContractID: &c.ID, TaskType: TaskTypeProlongation, autoPeriod: &c.ValidTo, Status: TaskStatusNew, PlanDatetimeTo: now}
	dup := task
	if err := repo.CreateTask(ctx, &task); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateTask(ctx, &dup); err != nil || dup.ID != 0 {
		t.Fatalf("duplicate %v %v", dup.ID, err)
	}
	check(false)
	exec("UPDATE crm_applications SET status=1,plan_datetime_from=now()+interval '1 day' WHERE id=-104")
	if err := repo.CancelObsoleteCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if claimed, err := repo.ClaimPoolTask(ctx, task.ID, 1); err != nil || claimed {
		t.Fatalf("obsolete assignment %v %v", claimed, err)
	}
	exec("UPDATE crm_applications SET status=4 WHERE id=-104")
	check(true)
	exec(`INSERT INTO crm_maintenance_contracts(contractor_id,address_id,number,signed_at,valid_from,valid_to)
 SELECT contractor_id,address_id,'new',signed_at,valid_to+1,valid_to+365 FROM crm_maintenance_contracts WHERE id=-103`)
	check(false)
}

func TestUrgencyOnlyOnceForActiveTasks(t *testing.T) {
	ctx := context.Background()
	r := newMemRepo()
	svc := NewService(r, nil, nil, nil, Config{}, nil)
	uid := int64(23)
	for _, status := range []TaskStatus{TaskStatusInProgress, TaskStatusDone, TaskStatusCancelled} {
		task := Task{Status: status, AssignedUserID: &uid, PlanDatetimeTo: time.Now().Add(-time.Hour)}
		if err := r.CreateTask(ctx, &task); err != nil {
			t.Fatal(err)
		}
	}
	for _, want := range []int{1, 0} {
		n, err := svc.CheckOverdueTasks(ctx)
		if err != nil || n != want {
			t.Fatalf("marked %d, want %d: %v", n, want, err)
		}
	}
	for _, task := range r.tasks {
		if task.IsUrgent != (task.Status == TaskStatusInProgress) || task.AssignedUserID == nil || *task.AssignedUserID != uid {
			t.Fatalf("unexpected task: %+v", task)
		}
	}
}
