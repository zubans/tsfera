package crm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/zubans/tsfera/backend/pkg/platform"
)

func TestLegacyPHPMobileAPIContract(t *testing.T) {
	repo := newMemRepo()
	svc := NewService(repo, nil, nil, nil, Config{}, nil)

	admin := &platform.AuthContext{UserID: 1, IsSuperAdmin: true}
	ctx := context.Background()

	// Seed refs
	mfg, _ := svc.CreateRefItem(ctx, admin, RefKindManufacturer, "Baxi")
	eqType, _ := svc.CreateRefItem(ctx, admin, RefKindEquipmentType, "Газовый котёл")
	jobType, _ := svc.CreateRefItem(ctx, admin, RefKindWorkType, "ТО")
	noteRef, _ := svc.CreateRefItem(ctx, admin, RefKindSpecialNote, "Нет заземления")

	c, _ := svc.CreateContractor(ctx, admin, SaveContractorInput{
		Name:       "Иванов Иван",
		FirstName:  "Иван",
		LastName:   "Иванов",
		SecondName: "Иванович",
		Type:       ContractorIndividual,
		Phones:     []ContractorPhone{{Phone: "79991112233", Note: "Основной"}},
	})
	addr, _ := svc.CreateAddress(ctx, admin, ContractorAddress{ContractorID: c.ID, Address: "ул. Ленина, 10"})
	eq, _ := svc.CreateEquipment(ctx, admin, eqType.Name, "Luna 3", mfg.Name)

	h := NewHandler(svc, staticAuthorizer{ac: admin}, nil)
	r := chi.NewRouter()
	h.Mount(r)

	// 1. POST /api/doc/application-for-technical-work (normal PHP payload)
	appPayload := map[string]any{
		"contractor_id": c.ID,
		"address_id":    addr.ID,
		"phones":        []int64{c.Phones[0].ID},
		"types_of_job":  []int64{jobType.ID},
		"date_from":     "2026-11-13 10:00:00",
		"date_to":       "2026-11-13 12:00:00",
		"comment":       "Плановое ТО",
		"equipments":    []int64{eq.ID},
	}
	b, _ := json.Marshal(appPayload)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/doc/application-for-technical-work", bytes.NewReader(b)))
	if rec.Code != http.StatusOK {
		t.Fatalf("POST application status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var createEnv struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createEnv); err != nil || createEnv.Data.ID == 0 || createEnv.Errors == nil {
		t.Fatalf("unexpected create application envelope: %s", rec.Body.String())
	}

	// 2. GET /api/doc/application-for-technical-work?date=2026-11-13&mode=day
	recList := httptest.NewRecorder()
	r.ServeHTTP(recList, httptest.NewRequest(http.MethodGet, "/api/doc/application-for-technical-work?date=2026-11-13&mode=day", nil))
	if recList.Code != http.StatusOK {
		t.Fatalf("GET applications status = %d, body = %s", recList.Code, recList.Body.String())
	}
	var listEnv struct {
		Data []struct {
			ID        int64          `json:"id"`
			DateFrom  string         `json:"date_from"`
			DateTo    string         `json:"date_to"`
			Icons     legacyAppIcons `json:"icons"`
			TypesOfJob []legacyIDName `json:"types_of_job"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.Unmarshal(recList.Body.Bytes(), &listEnv); err != nil || len(listEnv.Data) != 1 {
		t.Fatalf("unexpected applications list: %s", recList.Body.String())
	}
	if listEnv.Data[0].DateFrom != "2026-11-13 10:00:00" || listEnv.Data[0].DateTo != "2026-11-13 12:00:00" {
		t.Fatalf("expected PHP datetime format, got from=%q to=%q", listEnv.Data[0].DateFrom, listEnv.Data[0].DateTo)
	}

	// 3. POST /api/doc/application-for-technical-work?mode=offline
	offBody := `{"phone":"79990001122","date_from":"2026-11-14 09:00:00","date_to":"2026-11-14 10:00:00","comment":"Срочно"}`
	recOff := httptest.NewRecorder()
	r.ServeHTTP(recOff, httptest.NewRequest(http.MethodPost, "/api/doc/application-for-technical-work?mode=offline", bytes.NewBufferString(offBody)))
	if recOff.Code != http.StatusOK {
		t.Fatalf("POST offline application status = %d, body = %s", recOff.Code, recOff.Body.String())
	}

	// 4. POST & GET /api/doc/certificate-of-competition
	certPayload := map[string]any{
		"address_id":                        addr.ID,
		"contractor_id":                     c.ID,
		"types_of_job":                      []int64{jobType.ID},
		"date":                              "2026-11-13",
		"sum":                               5000,
		"payment_option_id":                 1,
		"without_maintenance_contract":      true,
		"application_for_technical_work_id": createEnv.Data.ID,
		"parts":                             "Прокладка",
		"cost_of_parts":                     500,
		"special_notes":                     []int64{noteRef.ID},
	}
	cb, _ := json.Marshal(certPayload)
	recCert := httptest.NewRecorder()
	r.ServeHTTP(recCert, httptest.NewRequest(http.MethodPost, "/api/doc/certificate-of-competition", bytes.NewReader(cb)))
	if recCert.Code != http.StatusOK {
		t.Fatalf("POST certificate status = %d, body = %s", recCert.Code, recCert.Body.String())
	}
	var certCreate struct {
		Data struct {
			ID int64 `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recCert.Body.Bytes(), &certCreate)
	recCertGet := httptest.NewRecorder()
	r.ServeHTTP(recCertGet, httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/doc/certificate-of-competition/%d", certCreate.Data.ID), nil))
	if recCertGet.Code != http.StatusOK {
		t.Fatalf("GET certificate status = %d, body = %s", recCertGet.Code, recCertGet.Body.String())
	}
	var certGet struct {
		Data struct {
			Date            string `json:"date"`
			Sum             int64  `json:"sum"`
			PaymentOptionID *int   `json:"payment_option_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(recCertGet.Body.Bytes(), &certGet)
	if certGet.Data.Date != "2026-11-13" || certGet.Data.Sum != 5000 || certGet.Data.PaymentOptionID == nil || *certGet.Data.PaymentOptionID != 1 {
		t.Fatalf("unexpected certificate GET payload: %s", recCertGet.Body.String())
	}

	// 5. Enum /api/enum/payment-option returns [{id, name}]
	recEnum := httptest.NewRecorder()
	r.ServeHTTP(recEnum, httptest.NewRequest(http.MethodGet, "/api/enum/payment-option", nil))
	if recEnum.Code != http.StatusOK {
		t.Fatalf("GET payment-option status = %d", recEnum.Code)
	}
	var enumEnv struct {
		Data []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"data"`
		Errors []any `json:"errors"`
	}
	if err := json.Unmarshal(recEnum.Body.Bytes(), &enumEnv); err != nil || len(enumEnv.Data) == 0 || enumEnv.Data[0].Name == "" {
		t.Fatalf("expected [{id, name}] in payment-option: %s", recEnum.Body.String())
	}

	// 6. Unknown route under /api returns 404 in legacy envelope
	rec404 := httptest.NewRecorder()
	r.ServeHTTP(rec404, httptest.NewRequest(http.MethodGet, "/api/unknown/route", nil))
	if rec404.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown /api route, got %d: %s", rec404.Code, rec404.Body.String())
	}

	// 7. v2 applications, call, traffic-source, users endpoints
	recV2 := httptest.NewRecorder()
	r.ServeHTTP(recV2, httptest.NewRequest(http.MethodGet, "/api/v2/doc/application-for-technical-work?date=2026-11-13&mode=day", nil))
	if recV2.Code != http.StatusOK {
		t.Fatalf("GET v2 applications status = %d, body = %s", recV2.Code, recV2.Body.String())
	}
	recCall := httptest.NewRecorder()
	r.ServeHTTP(recCall, httptest.NewRequest(http.MethodGet, "/api/doc/call?contractorId=1", nil))
	if recCall.Code != http.StatusOK {
		t.Fatalf("GET /api/doc/call status = %d", recCall.Code)
	}
	recAudio := httptest.NewRecorder()
	r.ServeHTTP(recAudio, httptest.NewRequest(http.MethodGet, "/api/doc/get-call-record?extTrackingId=1", nil))
	if recAudio.Code != http.StatusOK || recAudio.Header().Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("GET /api/doc/get-call-record status=%d ct=%q", recAudio.Code, recAudio.Header().Get("Content-Type"))
	}
	recTS := httptest.NewRecorder()
	r.ServeHTTP(recTS, httptest.NewRequest(http.MethodGet, "/api/ref/traffic-source?query=yandex", nil))
	if recTS.Code != http.StatusOK {
		t.Fatalf("GET /api/ref/traffic-source status = %d", recTS.Code)
	}
	recUsers := httptest.NewRecorder()
	r.ServeHTTP(recUsers, httptest.NewRequest(http.MethodGet, "/api/ref/users", nil))
	if recUsers.Code != http.StatusOK {
		t.Fatalf("GET /api/ref/users status = %d", recUsers.Code)
	}

	// 8. Full engineer flow with ZERO RBAC permissions (like mobile engineer login)
	eng := &platform.AuthContext{UserID: 55, Permissions: map[string]bool{}}
	engApp, _ := svc.CreateApplication(ctx, admin, Application{
		ContractorID:     c.ID,
		AddressID:        addr.ID,
		EngineerID:       55,
		PlanDatetimeFrom: svc.now(),
		PlanDatetimeTo:   svc.now().Add(2 * 3600 * 1e9),
	})
	hEng := NewHandler(svc, staticAuthorizer{ac: eng}, nil)
	rEng := chi.NewRouter()
	hEng.Mount(rEng)
	for _, path := range []string{
		"/api/ref/type-of-job",
		"/api/ref/special-note",
		"/api/ref/users",
		"/api/enum/payment-option",
		"/api/enum/maintenance-contract-category",
		"/api/v2/doc/application-for-technical-work?date=" + svc.now().Format("2006-01-02") + "&mode=day",
		fmt.Sprintf("/api/v2/doc/application-for-technical-work/%d", engApp.ID),
		"/api/ref/contractor?query=Иванов",
		fmt.Sprintf("/api/ref/contractor/%d", c.ID),
		fmt.Sprintf("/api/ref/contractor/selects/%d", c.ID),
		"/api/ref/equipment?query=Luna",
		fmt.Sprintf("/api/ref/equipment/select-by-address-id/%d", addr.ID),
	} {
		recE := httptest.NewRecorder()
		rEng.ServeHTTP(recE, httptest.NewRequest(http.MethodGet, path, nil))
		if recE.Code != http.StatusOK {
			t.Fatalf("engineer GET %s expected 200, got %d: %s", path, recE.Code, recE.Body.String())
		}
	}
}
