package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

const estimateKey = "app.estimate"

type departure struct {
	ID  int64   `json:"id"`
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type tariff struct {
	Enabled     bool                `json:"enabled"`
	Prices      map[string]*float64 `json:"prices"`
	Fixed       float64             `json:"fixed"`
	Travel      bool                `json:"travel"`
	RoundTrip   bool                `json:"round_trip"`
	ChargeFuel  bool                `json:"charge_fuel"`
	Consumption float64             `json:"consumption"`
	FuelPrice   float64             `json:"fuel_price"`
	Offices     []departure         `json:"offices"`
}

type ApplicationEstimate struct {
	Prices      map[string]float64 `json:"prices"`
	Fixed       float64            `json:"fixed"`
	OfficeID    int64              `json:"office_id,omitempty"`
	Office      string             `json:"office,omitempty"`
	Approximate bool               `json:"approximate,omitempty"`
	Destination string             `json:"destination,omitempty"`
	OutMeters   int64              `json:"out_meters"`
	BackMeters  int64              `json:"back_meters"`
	RoundTrip   bool               `json:"round_trip"`
	ChargeFuel  bool               `json:"charge_fuel"`
	Consumption float64            `json:"consumption"`
	FuelPrice   float64            `json:"fuel_price"`
	FuelCost    float64            `json:"fuel_cost"`
	Total       float64            `json:"total"`
}

func validPrice(v float64) bool {
	return v >= 0 && v <= 9999999999.99 && math.Abs(v-math.Round(v*100)/100) < 0.000001
}

func parseTariff(data json.RawMessage) (tariff, error) {
	var t tariff
	if json.Unmarshal(data, &t) != nil || !validPrice(t.Fixed) || t.Prices == nil {
		return t, platform.NewRuleError("Проверьте прайс и фиксированную оплату")
	}
	for name, v := range t.Prices {
		if strings.TrimSpace(name) == "" || v == nil || !validPrice(*v) {
			return t, platform.NewRuleError("Укажите неотрицательную цену с точностью до копеек")
		}
	}
	if !t.Enabled || !t.Travel {
		return t, nil
	}
	if t.Consumption <= 0 || t.Consumption > 1000 || !validPrice(t.Consumption) || t.FuelPrice <= 0 || !validPrice(t.FuelPrice) || t.FuelPrice > 100000 || len(t.Offices) == 0 || len(t.Offices) > 99 {
		return t, platform.NewRuleError("Укажите расход, цену топлива и от 1 до 99 офисов")
	}
	seen := map[int64]bool{}
	for _, o := range t.Offices {
		if o.ID <= 0 || seen[o.ID] || !validPoint(o.Lat, o.Lon) {
			return t, platform.NewRuleError("Проверьте координаты и список офисов")
		}
		seen[o.ID] = true
	}
	return t, nil
}

func (t tariff) quote(works []string) (*ApplicationEstimate, error) {
	e := &ApplicationEstimate{Prices: map[string]float64{}, Fixed: t.Fixed, Total: t.Fixed}
	for _, w := range works {
		price := t.Prices[w]
		if price == nil {
			return nil, platform.NewRuleError(fmt.Sprintf("Нет цены для работы «%s»", w))
		}
		if _, ok := e.Prices[w]; ok {
			return nil, platform.NewRuleError("Работа указана дважды")
		}
		e.Prices[w] = *price
		e.Total += *price
	}
	e.Total = math.Round(e.Total*100) / 100
	if !validPrice(e.Total) {
		return nil, platform.NewRuleError("Слишком большая сумма работ")
	}
	return e, nil
}

func (e *ApplicationEstimate) addTravel(t tariff, out, back int64) error {
	e.OutMeters, e.BackMeters = out, back
	e.Consumption, e.FuelPrice = t.Consumption, t.FuelPrice
	e.RoundTrip, e.ChargeFuel = t.RoundTrip, t.ChargeFuel
	// Метры × сотые литра на 100 км × копейки за литр. Округляем один раз.
	cost := float64(out+back) * math.Round(t.Consumption*100) * math.Round(t.FuelPrice*100) / 1e7
	e.FuelCost = math.Round(cost) / 100
	if t.ChargeFuel {
		e.Total = math.Round((e.Total+e.FuelCost)*100) / 100
	}
	if !validPrice(e.Total) {
		return platform.NewRuleError("Слишком большая плановая сумма")
	}
	return nil
}

func (s *Service) estimate(ctx context.Context, auth *platform.AuthContext, a *Application) (*ApplicationEstimate, error) {
	setting, err := s.repo.GetAppSetting(ctx, estimateKey)
	if err != nil {
		return nil, err
	}
	if setting == nil {
		return nil, nil
	}
	t, err := parseTariff(setting.Data)
	if err != nil || !t.Enabled {
		return nil, err
	}
	e, err := t.quote(a.WorkTypes)
	if err != nil || !t.Travel {
		return e, err
	}
	ctx, cancel := context.WithTimeout(ctx, 9*time.Second)
	defer cancel()
	c, err := s.GetContractor(ctx, auth, a.ContractorID)
	if err != nil {
		return nil, err
	}
	for _, addr := range c.Addresses {
		if addr.ID == a.AddressID && !addr.Deleted {
			if err := s.routeEstimate(ctx, t, addr, e); err != nil {
				return nil, err
			}
			return e, nil
		}
	}
	return nil, platform.NewRuleError("Выберите адрес этого контрагента")
}

func (s *Service) applyEstimate(ctx context.Context, auth *platform.AuthContext, a, old *Application) error {
	// Входящий снимок никогда не используем как источник цен.
	a.Estimate = nil
	switch a.EstimateMode {
	case "":
		if old != nil && old.AddressID == a.AddressID && old.ContractorID == a.ContractorID && old.PlannedSum == a.PlannedSum && slices.Equal(old.WorkTypes, a.WorkTypes) {
			a.Estimate = old.Estimate
		}
	case "manual":
	case "auto":
		e, err := s.estimate(ctx, auth, a)
		if err != nil {
			return err
		}
		if e == nil || a.PlannedSum != e.Total {
			return platform.NewRuleError("Расчёт изменился. Пересчитайте плановую сумму")
		}
		a.Estimate = e
		a.PlannedSum = e.Total
	default:
		return platform.NewRuleError("Неизвестный режим расчёта")
	}
	return nil
}

func (h *Handler) previewEstimate(w http.ResponseWriter, r *http.Request) {
	ac, _ := platform.AuthFromContext(r.Context())
	var in Application
	if err := platform.DecodeJSON(r, &in); err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	e, err := h.svc.estimate(r.Context(), ac, &in)
	if err != nil {
		platform.WriteError(w, h.logger, err)
		return
	}
	platform.WriteJSON(w, http.StatusOK, map[string]any{"estimate": e})
}
