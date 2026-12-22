package crm

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/zubans/tsfera/backend/pkg/platform"
)

// Run only against a dedicated migrated test database. All fixtures are rolled back.
func TestAppealsPostgres(t *testing.T) {
	dsn := os.Getenv("APPEALS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set APPEALS_TEST_DATABASE_URL to a migrated test database")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	repo := NewPgRepository(tx)
	svc := NewService(repo, nil, nil, nil, Config{}, nil)
	auth := &platform.AuthContext{UserID: 1, IsSuperAdmin: true}
	insert := func(q string, args ...any) int64 {
		var id int64
		if err := tx.QueryRow(ctx, q, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	sub := insert("INSERT INTO crm_subdivisions(name) VALUES('test') RETURNING id")
	client := insert("INSERT INTO crm_contractors(name,subdivision_id) VALUES('test',$1) RETURNING id", sub)
	addr := insert("INSERT INTO crm_contractor_addresses(contractor_id,address) VALUES($1,'test') RETURNING id", client)
	call := func(direction, status string) int64 {
		return insert(`INSERT INTO crm_calls(external_call_id,direction,status,caller_phone,callee_phone,ended_at)
 VALUES('fixture-'||random()::text,$1,$2,'123','321',now()) RETURNING id`, direction, status)
	}
	first, callback, shared := call("inbound", "missed"), call("outbound", "ended"), call("inbound", "ended")
	count := func(q string, args ...any) int {
		var n int
		if err := tx.QueryRow(ctx, q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count("SELECT count(*) FROM crm_calls WHERE id=ANY($1) AND triage_status='pending'", []int64{first, callback, shared}) != 1 {
		t.Fatal("queue classification")
	}
	// Explicit savepoint tests rollback even when an earlier link succeeded.
	failed := &Appeal{StartedAt: time.Now(), SubdivisionID: &sub, Subject: "rollback"}
	if err := repo.CreateAppealWithCalls(ctx, failed, []int64{first, 9223372036854775806}, 1); err == nil {
		t.Fatal("invalid call accepted")
	}
	if count("SELECT count(*) FROM crm_appeals WHERE id=$1", failed.ID) != 0 {
		t.Fatal("orphan after failed link")
	}
	create := func(subject string, ids ...int64) *Appeal {
		a, err := svc.CreateAppeal(ctx, auth, AppealInput{SubdivisionID: &sub, ContractorID: &client, Subject: subject, CallIDs: ids, InitialChannel: AppealChannelPhone})
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	a, b, c := create("boiler", first, callback), create("repair", shared), create("air", shared)
	if count("SELECT count(*) FROM crm_calls WHERE id=$1 AND triage_status='linked'", first) != 1 {
		t.Fatal("missed call not linked")
	}
	app := func(parent int64) int64 {
		return insert(`INSERT INTO crm_applications(appeal_id,contractor_id,address_id,engineer_id,is_complete,plan_datetime_from,plan_datetime_to)
 VALUES($1,$2,$3,1,true,now(),now()+interval '1 hour') RETURNING id`, parent, client, addr)
	}
	x, y, z := app(a.ID), app(a.ID), app(b.ID)
	for _, id := range []int64{x, y} {
		insert(`INSERT INTO crm_certificates(application_id,contractor_id,address_id,engineer_id,work_date,total_amount,status)
 VALUES($1,$2,$3,1,current_date,0,2) RETURNING id`, id, client, addr)
	}
	if _, err := tx.Exec(ctx, "SET CONSTRAINTS ALL IMMEDIATE"); err != nil {
		t.Fatal(err)
	}
	detail, err := svc.GetAppealDetail(ctx, auth, a.ID)
	if err != nil || len(detail.Calls) != 2 || len(detail.Applications) != 2 || len(detail.Certificates) != 2 {
		t.Fatalf("detail: %+v %v", detail, err)
	}
	report, err := repo.BuildAppealReport(ctx, AppealFilter{SubdivisionID: &sub})
	if err != nil || report.TotalAppeals != 3 || report.UniqueCallsCount != 3 || report.UniqueApplicationsCount != 3 || report.UniqueCertificatesCount != 2 || report.ConversionRate == nil || *report.ConversionRate != 66.67 {
		t.Fatalf("report: %+v %v", report, err)
	}
	if err := svc.RelinkAppealEntity(ctx, auth, AppealRelinkInput{EntityType: "application", EntityID: z, FromAppealID: b.ID, ToAppealID: c.ID, Reason: "correction"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CloseAppeal(ctx, auth, a.ID, AppealCloseInput{Outcome: AppealOutcomeCompleted, Version: a.Version}); err != nil {
		t.Fatal(err)
	}
}
