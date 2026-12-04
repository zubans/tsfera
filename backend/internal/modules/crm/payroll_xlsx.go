package crm

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

type payrollWeek struct {
	Num  int
	From time.Time // включительно, начало суток МСК
	To   time.Time // исключительно, начало следующих суток после конца недели МСК
}

type payrollKey struct {
	Week   int
	UserID int64
	SubID  int64
}

type payrollCellValues struct {
	Days      int
	TotalRev  float64
	DutyRev   float64
	AppsCount int
}

// Ограничения распаковки пользовательского .xlsx для защиты от zip-бомб по реальному потоку.
const (
	maxPayrollUnpackedBytes = 200 << 20
	maxPayrollSingleXML     = 32 << 20
	maxPayrollZipEntries    = 500
)

var (
	reWeekRange   = regexp.MustCompile(`(\d{1,2})\.(\d{1,2})\s*[-–]\s*(\d{1,2})\.(\d{1,2})`)
	reYearInTitle = regexp.MustCompile(`20\d{2}`)
	reRateSuffix  = regexp.MustCompile(`(?i)\b0[.,]\d+\s*ст\.?`)
	reMultiSpace  = regexp.MustCompile(`\s+`)
	reCalcPr      = regexp.MustCompile(`<calcPr\b([^>]*?)(/?)>`)
	reFullCalc    = regexp.MustCompile(`fullCalcOnLoad="[^"]*"`)
	reSheetRow    = regexp.MustCompile(`(?s)<row\b([^>]*\br="(\d+)"[^>]*)>(.*?)</row>`)
	reSheetCell   = regexp.MustCompile(`(?s)<c\b([^>]*?)(?:/>|>.*?</c>)`)
	reCellRefAttr = regexp.MustCompile(`\br="([A-Z]+)\d+"`)
	reCellTypeAt  = regexp.MustCompile(`\s+t="[^"]*"`)
)

// FillPayrollXLSX заполняет колонки D:G листа «Работа по городам» в переданном шаблоне .xlsx
// данными из табеля и актов за указанный месяц (month = "YYYY-MM", если в «Нормативах» нет дат недель),
// сохраняя все остальные листы, оформление и формулы книги нетронутыми.
// Пользователь без доступа ко всем подразделениям получает данные только своего подразделения.
func (s *Service) FillPayrollXLSX(ctx context.Context, auth *platform.AuthContext, templateBytes []byte, monthStr string) ([]byte, error) {
	if len(templateBytes) == 0 {
		return nil, platform.NewValidation("Загрузите шаблон Excel (.xlsx)", nil)
	}
	if s.users == nil {
		return nil, platform.NewNotConfigured("Справочник сотрудников недоступен")
	}
	zr, err := zip.NewReader(bytes.NewReader(templateBytes), int64(len(templateBytes)))
	if err != nil {
		return nil, platform.NewValidation("Файл не является корректным архивом .xlsx", nil)
	}
	if len(zr.File) > maxPayrollZipEntries {
		return nil, platform.NewValidation("Шаблон содержит слишком много внутренних файлов", nil)
	}
	files := map[string]*zip.File{}
	var declaredTotal uint64
	for _, f := range zr.File {
		files[f.Name] = f
		if f.UncompressedSize64 > maxPayrollUnpackedBytes || declaredTotal > maxPayrollUnpackedBytes-f.UncompressedSize64 {
			return nil, platform.NewValidation("Шаблон слишком большой после распаковки", nil)
		}
		declaredTotal += f.UncompressedSize64
	}

	var actualRead int64
	readZipText := func(name string) (string, error) {
		f, ok := files[name]
		if !ok {
			return "", fmt.Errorf("missing %s", name)
		}
		rc, err := f.Open()
		if err != nil {
			return "", err
		}
		defer rc.Close()
		b, err := io.ReadAll(io.LimitReader(rc, maxPayrollSingleXML+1))
		if err != nil {
			return "", err
		}
		if int64(len(b)) > maxPayrollSingleXML || actualRead+int64(len(b)) > maxPayrollUnpackedBytes {
			return "", platform.NewValidation("Шаблон слишком большой после распаковки", nil)
		}
		actualRead += int64(len(b))
		return string(b), nil
	}

	wbXML, err := readZipText("xl/workbook.xml")
	if err != nil {
		if errors.Is(err, platform.ErrValidation) {
			return nil, err
		}
		return nil, platform.NewValidation("В .xlsx отсутствует xl/workbook.xml", nil)
	}
	relsXML, err := readZipText("xl/_rels/workbook.xml.rels")
	if err != nil {
		if errors.Is(err, platform.ErrValidation) {
			return nil, err
		}
		return nil, platform.NewValidation("В .xlsx отсутствует xl/_rels/workbook.xml.rels", nil)
	}
	sharedStrings := []string{}
	if ssXML, err := readZipText("xl/sharedStrings.xml"); err == nil {
		sharedStrings = parseSharedStrings(ssXML)
	} else if errors.Is(err, platform.ErrValidation) {
		return nil, err
	}

	sheetPaths := resolveSheetPaths(wbXML, relsXML)
	workSheetPath, ok := sheetPaths["Работа по городам"]
	if !ok {
		return nil, platform.NewValidation("В шаблоне не найден лист «Работа по городам»", nil)
	}
	workSheetXML, err := readZipText(workSheetPath)
	if err != nil {
		if errors.Is(err, platform.ErrValidation) {
			return nil, err
		}
		return nil, platform.NewValidation("Не удалось прочитать лист «Работа по городам»", nil)
	}

	loc := s.moscowLoc()
	var normXML string
	if p, ok := sheetPaths["Нормативы"]; ok {
		normXML, err = readZipText(p)
		if errors.Is(err, platform.ErrValidation) {
			return nil, err
		}
	}
	weeks, err := resolvePayrollWeeks(normXML, sharedStrings, monthStr, s.now().In(loc), loc)
	if err != nil {
		return nil, err
	}
	minFrom, maxTo := weeks[0].From, weeks[0].To
	for _, w := range weeks[1:] {
		if w.From.Before(minFrom) {
			minFrom = w.From
		}
		if w.To.After(maxTo) {
			maxTo = w.To
		}
	}

	workers, err := s.users.ListActiveWorkers(ctx, true, false, nil)
	if err != nil {
		return nil, err
	}
	subs, err := s.repo.ListSubdivisions(ctx)
	if err != nil {
		return nil, err
	}
	entries, err := s.repo.ListTimesheetEntries(ctx, TimesheetFilter{From: minFrom, To: maxTo})
	if err != nil {
		return nil, err
	}
	certStats, err := s.repo.ListCertificatePayrollStats(ctx, minFrom, maxTo)
	if err != nil {
		return nil, err
	}

	// Добираем сотрудников, у которых были смены или акты в расчётном месяце, даже если сейчас они деактивированы.
	knownWorkerIDs := map[int64]bool{}
	for _, w := range workers {
		knownWorkerIDs[w.ID] = true
	}
	appendMissingWorker := func(uid int64) {
		if uid <= 0 || knownWorkerIDs[uid] {
			return
		}
		knownWorkerIDs[uid] = true
		if u, err := s.users.GetUserBrief(ctx, uid); err == nil && u != nil {
			workers = append(workers, *u)
		}
	}
	for _, e := range entries {
		appendMissingWorker(e.UserID)
	}
	for _, st := range certStats {
		appendMissingWorker(st.EngineerID)
	}

	workerByName := map[string]UserBrief{}
	for _, w := range workers {
		if k := normalizePayrollName(w.FullName); k != "" {
			workerByName[k] = w
		}
	}
	subByName := map[string]int64{}
	for _, sb := range subs {
		if k := normalizeCityName(sb.Name); k != "" {
			subByName[k] = sb.ID
		}
	}

	entriesByUser := map[int64][]TimesheetEntry{}
	for _, e := range entries {
		entriesByUser[e.UserID] = append(entriesByUser[e.UserID], e)
	}

	var scopeSub *int64
	if auth != nil && !hasWithoutSubdivisionAccess(auth) && auth.SubdivisionID != nil {
		scopeSub = auth.SubdivisionID
	}
	inScope := func(subID int64) bool { return scopeSub == nil || *scopeSub == subID }

	agg := map[payrollKey]*payrollCellValues{}
	ensureAgg := func(k payrollKey) *payrollCellValues {
		if v, ok := agg[k]; ok {
			return v
		}
		v := &payrollCellValues{}
		agg[k] = v
		return v
	}

	// 1. Рабочие дни для плана из табеля по городу смены (или закреплённому подразделению).
	for _, w := range workers {
		for _, wk := range weeks {
			days := CountPlanDays(entriesByUser[w.ID], wk.From, wk.To, loc)
			for _, d := range days {
				sub := w.SubdivisionID
				if d.SubdivisionID != nil {
					sub = d.SubdivisionID
				}
				if sub == nil || *sub <= 0 || !inScope(*sub) {
					continue
				}
				ensureAgg(payrollKey{Week: wk.Num, UserID: w.ID, SubID: *sub}).Days++
			}
		}
	}

	// 2. Выручка (общая и дежурная) и количество актов (включая нулевые) по городу работ.
	for _, st := range certStats {
		if st.SubdivisionID <= 0 || !inScope(st.SubdivisionID) {
			continue
		}
		// Дата работ — календарная дата без времени: относим её к неделе по московским суткам.
		workDay := time.Date(st.WorkDate.Year(), st.WorkDate.Month(), st.WorkDate.Day(), 0, 0, 0, 0, loc)
		wkNum := weekNumberFor(weeks, workDay)
		if wkNum == 0 {
			continue
		}
		cell := ensureAgg(payrollKey{Week: wkNum, UserID: st.EngineerID, SubID: st.SubdivisionID})
		cell.AppsCount++
		paid := math.Max(0, st.PaidAmount)
		cell.TotalRev += paid
		if st.IsDuty {
			cell.DutyRev += paid
		}
	}

	// 3. Патчим только ячейки D:G нужных строк на листе «Работа по городам».
	// Если шаблон перезаполняется повторно и по строке больше нет данных, очищаем D:G до пустых ячеек.
	rowSpecs := parseWorkSheetRowSpecs(workSheetXML, sharedStrings)
	rowUpdates := map[int]payrollCellValues{}
	rowClears := map[int]bool{}
	for _, rs := range rowSpecs {
		worker, okW := workerByName[normalizePayrollName(rs.Employee)]
		subID, okS := subByName[normalizeCityName(rs.City)]
		if !okW || !okS || !inScope(subID) {
			continue
		}
		v := agg[payrollKey{Week: rs.Week, UserID: worker.ID, SubID: subID}]
		if v == nil || (v.Days == 0 && v.TotalRev == 0 && v.DutyRev == 0 && v.AppsCount == 0) {
			rowClears[rs.RowNum] = true
			continue
		}
		totalRev := math.Round(v.TotalRev*100) / 100
		dutyRev := math.Min(totalRev, math.Round(v.DutyRev*100)/100)
		rowUpdates[rs.RowNum] = payrollCellValues{
			Days:      v.Days,
			TotalRev:  totalRev,
			DutyRev:   dutyRev,
			AppsCount: v.AppsCount,
		}
	}

	patchedSheetXML := patchWorkSheetXML(workSheetXML, rowUpdates, rowClears)
	patchedWBXML := ensureFullCalcOnLoad(wbXML)

	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		var patched string
		switch f.Name {
		case workSheetPath:
			patched = patchedSheetXML
		case "xl/workbook.xml":
			patched = patchedWBXML
		default:
			// Остальные части книги переносим как есть, без распаковки и повторного сжатия.
			if err := zw.Copy(f); err != nil {
				return nil, err
			}
			continue
		}
		hdr := &zip.FileHeader{
			Name:     f.Name,
			Method:   zip.Deflate,
			Modified: f.Modified,
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(w, patched); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func weekNumberFor(weeks []payrollWeek, t time.Time) int {
	for _, w := range weeks {
		if !t.Before(w.From) && t.Before(w.To) {
			return w.Num
		}
	}
	return 0
}

func normalizePayrollName(raw string) string {
	line := strings.TrimSpace(raw)
	if idx := strings.IndexAny(line, "\r\n"); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	line = reRateSuffix.ReplaceAllString(line, "")
	line = strings.ToLower(strings.TrimSpace(line))
	line = strings.ReplaceAll(line, "ё", "е")
	return reMultiSpace.ReplaceAllString(line, " ")
}

func normalizeCityName(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimPrefix(s, "г.")
	s = strings.TrimPrefix(s, "г ")
	s = strings.ReplaceAll(s, "ё", "е")
	return reMultiSpace.ReplaceAllString(strings.TrimSpace(s), " ")
}

func parseSharedStrings(ssXML string) []string {
	type rElem struct {
		T string `xml:"t"`
	}
	type siElem struct {
		T string  `xml:"t"`
		R []rElem `xml:"r"`
	}
	type sstDoc struct {
		SI []siElem `xml:"si"`
	}
	var doc sstDoc
	if err := xml.Unmarshal([]byte(ssXML), &doc); err != nil {
		return nil
	}
	out := make([]string, 0, len(doc.SI))
	for _, si := range doc.SI {
		if len(si.R) > 0 {
			var sb strings.Builder
			for _, r := range si.R {
				sb.WriteString(r.T)
			}
			out = append(out, sb.String())
		} else {
			out = append(out, si.T)
		}
	}
	return out
}

func resolveSheetPaths(wbXML, relsXML string) map[string]string {
	type rel struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
	}
	type relsDoc struct {
		Rels []rel `xml:"Relationship"`
	}
	var rd relsDoc
	_ = xml.Unmarshal([]byte(relsXML), &rd)
	byRel := map[string]string{}
	for _, r := range rd.Rels {
		target := strings.TrimPrefix(r.Target, "/")
		if !strings.HasPrefix(target, "xl/") {
			target = "xl/" + target
		}
		byRel[r.ID] = target
	}

	type sheet struct {
		Name string `xml:"name,attr"`
		RID  string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
	}
	type wbDoc struct {
		Sheets []sheet `xml:"sheets>sheet"`
	}
	var wd wbDoc
	_ = xml.Unmarshal([]byte(wbXML), &wd)
	out := map[string]string{}
	for _, sh := range wd.Sheets {
		if p, ok := byRel[sh.RID]; ok {
			out[sh.Name] = p
		}
	}
	return out
}

type wsInlineRun struct {
	T string `xml:"t"`
}

type wsInlineStr struct {
	T string        `xml:"t"`
	R []wsInlineRun `xml:"r"`
}

type wsCellSpec struct {
	Ref  string      `xml:"r,attr"`
	Type string      `xml:"t,attr"`
	Val  string      `xml:"v"`
	IS   wsInlineStr `xml:"is"`
}

type wsRowSpec struct {
	Num   int          `xml:"r,attr"`
	Cells []wsCellSpec `xml:"c"`
}

type wsDocSpec struct {
	Rows []wsRowSpec `xml:"sheetData>row"`
}

func cellText(c wsCellSpec, ss []string) string {
	switch c.Type {
	case "s":
		if idx, err := strconv.Atoi(strings.TrimSpace(c.Val)); err == nil && idx >= 0 && idx < len(ss) {
			return ss[idx]
		}
	case "inlineStr":
		if len(c.IS.R) > 0 {
			var sb strings.Builder
			for _, r := range c.IS.R {
				sb.WriteString(r.T)
			}
			return strings.TrimSpace(sb.String())
		}
		return strings.TrimSpace(c.IS.T)
	}
	return strings.TrimSpace(c.Val)
}

func resolvePayrollWeeks(normXML string, ss []string, monthStr string, now time.Time, loc *time.Location) ([]payrollWeek, error) {
	var targetYear int
	var targetMonth time.Month
	if strings.TrimSpace(monthStr) != "" {
		t, err := time.ParseInLocation("2006-01", strings.TrimSpace(monthStr), loc)
		if err != nil {
			return nil, platform.NewValidation("Укажите месяц в формате ГГГГ-ММ", nil)
		}
		targetYear, targetMonth = t.Year(), t.Month()
	}

	// Читаем диапазоны недель из листа «Нормативы» (I5:J9): если они явно заданы в книге,
	// опираемся именно на них, чтобы шаблон за ноябрь не заполнился декабрём из селектора UI.
	if normXML != "" {
		var doc wsDocSpec
		if err := xml.Unmarshal([]byte(normXML), &doc); err == nil {
			sheetYear := 0
			for _, r := range doc.Rows {
				for _, c := range r.Cells {
					if m := reYearInTitle.FindString(cellText(c, ss)); m != "" {
						if y, err := strconv.Atoi(m); err == nil && sheetYear == 0 {
							sheetYear = y
						}
					}
				}
			}
			type rawWeek struct {
				num            int
				d1, m1, d2, m2 int
			}
			var rawWeeks []rawWeek
			for _, r := range doc.Rows {
				var wkNum int
				var rangeStr string
				for _, c := range r.Cells {
					col := strings.TrimRight(c.Ref, "0123456789")
					if col == "I" {
						wkNum, _ = strconv.Atoi(cellText(c, ss))
					} else if col == "J" {
						rangeStr = cellText(c, ss)
					}
				}
				if wkNum <= 0 || rangeStr == "" {
					continue
				}
				m := reWeekRange.FindStringSubmatch(rangeStr)
				if len(m) != 5 {
					continue
				}
				d1, _ := strconv.Atoi(m[1])
				m1, _ := strconv.Atoi(m[2])
				d2, _ := strconv.Atoi(m[3])
				m2, _ := strconv.Atoi(m[4])
				rawWeeks = append(rawWeeks, rawWeek{num: wkNum, d1: d1, m1: m1, d2: d2, m2: m2})
			}
			if len(rawWeeks) > 0 {
				year := sheetYear
				if year == 0 {
					if targetYear > 0 {
						year = targetYear
					} else {
						year = now.Year()
					}
				}
				// Если месяц в селекторе совпадает с месяцем книги, берём год из селектора
				// (например, при копировании прошлогоднего шаблона на январь нового года).
				if targetYear > 0 && time.Month(rawWeeks[0].m1) == targetMonth {
					year = targetYear
				}
				var parsed []payrollWeek
				for _, rw := range rawWeeks {
					endYear := year
					if rw.m2 < rw.m1 {
						endYear++
					}
					from := time.Date(year, time.Month(rw.m1), rw.d1, 0, 0, 0, 0, loc)
					to := time.Date(endYear, time.Month(rw.m2), rw.d2, 0, 0, 0, 0, loc).AddDate(0, 0, 1)
					if to.After(from) {
						parsed = append(parsed, payrollWeek{Num: rw.num, From: from, To: to})
					}
				}
				if len(parsed) > 0 {
					return parsed, nil
				}
			}
		}
	}

	if targetYear == 0 {
		targetYear, targetMonth = now.Year(), now.Month()
	}
	return defaultMonthWeeks(targetYear, targetMonth, loc), nil
}

// defaultMonthWeeks делит месяц на 4 календарные недели (как в шаблоне ведомости).
func defaultMonthWeeks(year int, month time.Month, loc *time.Location) []payrollWeek {
	start := time.Date(year, month, 1, 0, 0, 0, 0, loc)
	nextMonth := start.AddDate(0, 1, 0)
	// Первая неделя: с 1-го числа до первого воскресенья (если 1-е число — пт/сб/вс, до следующего воскресенья, как 01.11–08.11).
	wd := int(start.Weekday())
	if wd == 0 {
		wd = 7
	}
	firstEnd := start.AddDate(0, 0, 7-wd+1)
	if wd >= 5 {
		firstEnd = firstEnd.AddDate(0, 0, 7)
	}
	w2End := firstEnd.AddDate(0, 0, 7)
	w3End := w2End.AddDate(0, 0, 7)
	if w3End.After(nextMonth) {
		w3End = nextMonth
	}
	return []payrollWeek{
		{Num: 1, From: start, To: firstEnd},
		{Num: 2, From: firstEnd, To: w2End},
		{Num: 3, From: w2End, To: w3End},
		{Num: 4, From: w3End, To: nextMonth},
	}
}

type workRowSpec struct {
	RowNum   int
	Week     int
	Employee string
	City     string
}

func parseWorkSheetRowSpecs(sheetXML string, ss []string) []workRowSpec {
	var doc wsDocSpec
	if err := xml.Unmarshal([]byte(sheetXML), &doc); err != nil {
		return nil
	}
	var out []workRowSpec
	for _, r := range doc.Rows {
		if r.Num < 5 {
			continue
		}
		var spec workRowSpec
		spec.RowNum = r.Num
		for _, c := range r.Cells {
			switch strings.TrimRight(c.Ref, "0123456789") {
			case "A":
				spec.Week, _ = strconv.Atoi(cellText(c, ss))
			case "B":
				spec.Employee = cellText(c, ss)
			case "C":
				spec.City = cellText(c, ss)
			}
		}
		if spec.Week > 0 && spec.Employee != "" && spec.City != "" {
			out = append(out, spec)
		}
	}
	return out
}

func formatExcelNumber(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-6 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func excelColIndex(col string) int {
	n := 0
	for i := 0; i < len(col); i++ {
		n = n*26 + int(col[i]-'A'+1)
	}
	return n
}

var payrollTargetCols = []string{"D", "E", "F", "G"}

// patchWorkSheetXML обходит строки листа и обновляет или очищает колонки D:G только в нужных строках.
// Существующий стиль ячеек (s="...") сохраняется; если в строке отсутствовал тег <c> для D..G,
// он вставляется в правильном порядке колонок OOXML.
func patchWorkSheetXML(sheetXML string, updates map[int]payrollCellValues, clears map[int]bool) string {
	if len(updates) == 0 && len(clears) == 0 {
		return sheetXML
	}
	return reSheetRow.ReplaceAllStringFunc(sheetXML, func(rowXML string) string {
		rm := reSheetRow.FindStringSubmatch(rowXML)
		if rm == nil {
			return rowXML
		}
		rowAttrs, rowNumStr, rowBody := rm[1], rm[2], rm[3]
		rowNum, err := strconv.Atoi(rowNumStr)
		if err != nil {
			return rowXML
		}
		vals, hasUpdate := updates[rowNum]
		if !hasUpdate && !clears[rowNum] {
			return rowXML
		}

		if !hasUpdate {
			// Очищаем ранее заполненные значения D:G до пустых ячеек, сохраняя стиль s="...".
			clearedBody := reSheetCell.ReplaceAllStringFunc(rowBody, func(cell string) string {
				attrs := reSheetCell.FindStringSubmatch(cell)[1]
				ref := reCellRefAttr.FindStringSubmatch(attrs)
				if ref == nil {
					return cell
				}
				switch ref[1] {
				case "D", "E", "F", "G":
					if !strings.Contains(cell, "<v>") && !strings.Contains(cell, "<is>") {
						return cell
					}
					return `<c` + reCellTypeAt.ReplaceAllString(attrs, "") + `/>`
				default:
					return cell
				}
			})
			if clearedBody == rowBody {
				return rowXML
			}
			return `<row` + rowAttrs + `>` + clearedBody + `</row>`
		}

		colValues := map[string]string{
			"D": strconv.Itoa(vals.Days),
			"E": formatExcelNumber(vals.TotalRev),
			"F": formatExcelNumber(vals.DutyRev),
			"G": strconv.Itoa(vals.AppsCount),
		}
		seen := map[string]bool{}
		patchedBody := reSheetCell.ReplaceAllStringFunc(rowBody, func(cell string) string {
			attrs := reSheetCell.FindStringSubmatch(cell)[1]
			ref := reCellRefAttr.FindStringSubmatch(attrs)
			if ref == nil {
				return cell
			}
			num, ok := colValues[ref[1]]
			if !ok {
				return cell
			}
			seen[ref[1]] = true
			return `<c` + reCellTypeAt.ReplaceAllString(attrs, "") + `><v>` + num + `</v></c>`
		})

		for _, col := range payrollTargetCols {
			if seen[col] {
				continue
			}
			newCell := `<c r="` + col + rowNumStr + `"><v>` + colValues[col] + `</v></c>`
			targetIdx := excelColIndex(col)
			inserted := false
			locs := reSheetCell.FindAllStringIndex(patchedBody, -1)
			for _, loc := range locs {
				attrs := reSheetCell.FindStringSubmatch(patchedBody[loc[0]:loc[1]])[1]
				if ref := reCellRefAttr.FindStringSubmatch(attrs); ref != nil && excelColIndex(ref[1]) > targetIdx {
					patchedBody = patchedBody[:loc[0]] + newCell + patchedBody[loc[0]:]
					inserted = true
					break
				}
			}
			if !inserted {
				patchedBody += newCell
			}
		}
		return `<row` + rowAttrs + `>` + patchedBody + `</row>`
	})
}

func ensureFullCalcOnLoad(wbXML string) string {
	if reCalcPr.MatchString(wbXML) {
		return reCalcPr.ReplaceAllStringFunc(wbXML, func(m string) string {
			if reFullCalc.MatchString(m) {
				return reFullCalc.ReplaceAllString(m, `fullCalcOnLoad="1"`)
			}
			if strings.HasSuffix(m, "/>") {
				return strings.TrimSuffix(m, "/>") + ` fullCalcOnLoad="1"/>`
			}
			return strings.TrimSuffix(m, ">") + ` fullCalcOnLoad="1">`
		})
	}
	return strings.Replace(wbXML, "</workbook>", `<calcPr fullCalcOnLoad="1"/></workbook>`, 1)
}
