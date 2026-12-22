package crm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

func validPoint(lat, lon float64) bool {
	return math.Abs(lat) <= 90 && math.Abs(lon) <= 180 && (lat != 0 || lon != 0)
}

// OSRM принимает долготу перед широтой. Последняя точка — адрес выезда.
func (s *Service) routeEstimate(ctx context.Context, t tariff, addr ContractorAddress, e *ApplicationEstimate) error {
	base := strings.TrimRight(strings.TrimSpace(s.cfg.OSRMBaseURL), "/")
	if base == "" || strings.TrimSpace(s.cfg.DaDataAPIKey) == "" {
		return platform.NewRuleError("Для маршрутов настройте OSRM и DaData")
	}
	subs, err := s.repo.ListSubdivisions(ctx)
	if err != nil {
		return err
	}
	names := map[int64]string{}
	for _, sub := range subs {
		if !sub.Deleted {
			names[sub.ID] = sub.Name
		}
	}
	points := make([]string, 0, len(t.Offices)+1)
	for _, o := range t.Offices {
		if names[o.ID] == "" {
			return platform.NewRuleError("Обновите список офисов выезда в настройках")
		}
		points = append(points, fmt.Sprintf("%.7f,%.7f", o.Lon, o.Lat))
	}
	query := addr.Address
	if strings.TrimSpace(query) == "" {
		query = strings.TrimSpace(addr.City + " " + addr.Street + " " + addr.House)
	}
	matches, err := s.SuggestAddressesDaData(ctx, query, 1)
	if err != nil {
		return platform.NewRuleError("DaData недоступна. Повторите расчёт или введите сумму вручную")
	}
	if len(matches) != 1 {
		return platform.NewRuleError("Не удалось определить координаты адреса")
	}
	m := matches[0]
	lat, errLat := strconv.ParseFloat(m.GeoLat, 64)
	lon, errLon := strconv.ParseFloat(m.GeoLon, 64)
	if errLat != nil || errLon != nil || !validPoint(lat, lon) || m.House == "" || (m.GeoQuality != "0" && m.GeoQuality != "1") || (addr.House != "" && !strings.EqualFold(strings.TrimSpace(addr.House), m.House)) {
		return platform.NewRuleError("Уточните адрес до дома или задайте сумму вручную")
	}
	e.Destination = m.Value
	e.Approximate = m.GeoQuality == "1"
	points = append(points, fmt.Sprintf("%.7f,%.7f", lon, lat))
	url := base + "/table/v1/driving/" + strings.Join(points, ";") + "?annotations=distance&radiuses=" + strings.TrimSuffix(strings.Repeat("500;", len(points)), ";")
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return platform.NewRuleError("Проверьте адрес сервера OSRM")
	}
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return platform.NewRuleError("Сервер маршрутов недоступен")
	}
	defer resp.Body.Close()
	var table struct {
		Code      string       `json:"code"`
		Distances [][]*float64 `json:"distances"`
	}
	if resp.StatusCode != 200 || json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&table) != nil || table.Code != "Ok" {
		return platform.NewRuleError("Не удалось построить маршрут. Проверьте покрытие карты и координаты")
	}
	idx, out, back, err := nearestOffice(table.Distances, len(t.Offices), t.RoundTrip)
	if err != nil {
		return err
	}
	e.OfficeID = t.Offices[idx].ID
	e.Office = names[e.OfficeID]
	return e.addTravel(t, out, back)
}

func nearestOffice(d [][]*float64, n int, roundTrip bool) (int, int64, int64, error) {
	bad := platform.NewRuleError("Некорректная матрица расстояний OSRM")
	if len(d) != n+1 || len(d[n]) != n+1 {
		return 0, 0, 0, bad
	}
	best := -1
	var out, back float64
	for i := 0; i < n; i++ {
		if len(d[i]) != n+1 {
			return 0, 0, 0, bad
		}
		a, b := d[i][n], d[n][i]
		if a == nil || roundTrip && b == nil {
			continue
		}
		if *a < 0 || *a > 1e8 || roundTrip && (*b < 0 || *b > 1e8) {
			return 0, 0, 0, bad
		}
		if best < 0 || *a < out {
			best, out = i, *a
			if roundTrip {
				back = *b
			}
		}
	}
	if best < 0 {
		return 0, 0, 0, platform.NewRuleError("Нет доступного автомобильного маршрута")
	}
	return best, int64(math.Round(out)), int64(math.Round(back)), nil
}
