package crm

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

type estimateTransport func(*http.Request) (*http.Response, error)

func (f estimateTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestEstimateRouteAndSave(t *testing.T) {
	ctx := context.Background()
	repo := newMemRepo()
	repo.appSettings[estimateKey] = &AppSetting{Data: json.RawMessage(`{"enabled":true,"prices":{"ТО":1500.11,"Монтаж":200},"fixed":500,"travel":true,"round_trip":true,"charge_fuel":true,"consumption":10,"fuel_price":65,"offices":[{"id":1,"lat":51,"lon":36},{"id":2,"lat":52,"lon":37}]}`)}
	repo.subdivisions[1] = &Subdivision{ID: 1, Name: "Первый"}
	repo.subdivisions[2] = &Subdivision{ID: 2, Name: "Второй"}
	repo.contractors[11] = &Contractor{ID: 11}
	repo.addresses[22] = &ContractorAddress{ID: 22, ContractorID: 11, Address: "Курск, Ленина, 1", House: "1"}
	svc := NewService(repo, nil, nil, nil, Config{OSRMBaseURL: "http://osrm", DaDataAPIKey: "test", DaDataBaseURL: "http://dadata"}, nil)
	quality := "0"
	svc.httpClient.Transport = estimateTransport(func(r *http.Request) (*http.Response, error) {
		var data string
		switch r.URL.Host {
		case "dadata":
			var body struct {
				Query string
				Count int
			}
			if json.NewDecoder(r.Body).Decode(&body) != nil || body.Count != 1 || body.Query != repo.addresses[22].Address {
				t.Fatal("bad geocoder request")
			}
			data = `{"suggestions":[{"value":"Курск, Ленина, 1","data":{"house":"1","geo_lat":"51.7","geo_lon":"36.2","qc_geo":"` + quality + `"}}]}`
		case "osrm":
			if r.URL.Path != "/table/v1/driving/36.0000000,51.0000000;37.0000000,52.0000000;36.2000000,51.7000000" || r.URL.Query().Get("annotations") != "distance" {
				t.Fatal(r.URL)
			}
			data = `{"code":"Ok","distances":[[0,15000,17000],[15000,0,12100],[10000,13200,0]]}`
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
	})
	admin := &platform.AuthContext{UserID: 1, IsSuperAdmin: true}
	a := Application{ContractorID: 11, AddressID: 22, EngineerID: 3, WorkTypes: []string{"ТО", "Монтаж"}, PlanDatetimeFrom: time.Now(), PlanDatetimeTo: time.Now().Add(time.Hour), EstimateMode: "auto"}
	if _, err := svc.estimate(ctx, &platform.AuthContext{}, &a); err == nil {
		t.Fatal("contractor access bypass")
	}
	a.AddressID = 23
	if _, err := svc.estimate(ctx, admin, &a); err == nil {
		t.Fatal("foreign address")
	}
	a.AddressID = 22
	quality = "2"
	if _, err := svc.estimate(ctx, admin, &a); err == nil {
		t.Fatal("street centroid")
	}
	quality = "0"
	e, err := svc.estimate(ctx, admin, &a)
	if err != nil || e.OfficeID != 2 || e.OutMeters != 12100 || e.BackMeters != 13200 || e.FuelCost != 164.45 || e.Total != 2364.56 {
		t.Fatalf("estimate %+v %v", e, err)
	}
	a.Estimate = &ApplicationEstimate{Total: 1}
	a.PlannedSum = 1
	if _, err := svc.CreateApplication(ctx, admin, a); err == nil {
		t.Fatal("stale quote accepted")
	}
	a.PlannedSum = e.Total
	saved, err := svc.CreateApplication(ctx, admin, a)
	if err != nil || saved.Estimate == nil || saved.Estimate.Total != e.Total {
		t.Fatalf("create %+v %v", saved, err)
	}
	repo.appSettings[estimateKey].Data = json.RawMessage(`{"enabled":true,"prices":{"ТО":9000}}`)
	saved.EstimateMode = ""
	saved.PlanDatetimeTo = saved.PlanDatetimeTo.Add(time.Hour)
	updated, err := svc.UpdateApplication(ctx, admin, saved.ID, *saved)
	if err != nil || updated.Estimate == nil || updated.Estimate.Total != e.Total {
		t.Fatalf("snapshot %+v %v", updated, err)
	}
	updated.EstimateMode = "manual"
	updated.PlannedSum = 1200
	manual, err := svc.UpdateApplication(ctx, admin, saved.ID, *updated)
	if err != nil || manual.Estimate != nil || manual.PlannedSum != 1200 {
		t.Fatalf("manual %+v %v", manual, err)
	}
}

func TestEstimateTariff(t *testing.T) {
	for _, raw := range []string{`{"prices":{"А":-1}}`, `{"prices":{"А":null}}`, `{"prices":{"А":1.001}}`, `{"prices":{},"enabled":true,"travel":true}`} {
		if _, err := parseTariff([]byte(raw)); err == nil {
			t.Fatal(raw)
		}
	}
	cfg, err := parseTariff([]byte(`{"prices":{"А":0,"Б":10.50},"enabled":true,"fixed":2.01}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, works := range [][]string{{"А", "А"}, {"В"}} {
		if _, err := cfg.quote(works); err == nil {
			t.Fatal(works)
		}
	}
	e, err := cfg.quote([]string{"А", "Б"})
	if err != nil || e.Total != 12.51 {
		t.Fatalf("%+v %v", e, err)
	}
	if err = e.addTravel(tariff{Consumption: 10, FuelPrice: 65}, 1001, 0); err != nil || e.FuelCost != 6.51 || e.Total != 12.51 {
		t.Fatalf("%+v %v", e, err)
	}
}

func TestEstimateNoReturn(t *testing.T) {
	x := 1000.0
	d := [][]*float64{{nil, &x}, {nil, nil}}
	if _, _, _, err := nearestOffice(d, 1, true); err == nil {
		t.Fatal("missing return trip")
	}
	if i, out, back, err := nearestOffice(d, 1, false); err != nil || i != 0 || out != 1000 || back != 0 {
		t.Fatal(i, out, back, err)
	}
	for _, bad := range [][][]*float64{nil, {{nil}, {nil, nil}}, {{nil, nil}, {nil, nil}}} {
		if _, _, _, err := nearestOffice(bad, 1, false); err == nil {
			t.Fatal("invalid matrix")
		}
	}
}
