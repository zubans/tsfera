package crm

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/zubans/tsfera/backend/pkg/platform"
)

func buildTestPayrollTemplate(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	add("xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets>
    <sheet name="Нормативы" sheetId="1" r:id="rId1"/>
    <sheet name="Работа по городам" sheetId="2" r:id="rId2"/>
  </sheets>
  <calcPr calcId="191029"/>
</workbook>`)
	add("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Target="worksheets/sheet1.xml"/>
  <Relationship Id="rId2" Target="worksheets/sheet2.xml"/>
</Relationships>`)
	add("xl/sharedStrings.xml", `<?xml version="1.0" encoding="UTF-8"?>
<sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">
  <si><t>Нормативы всех городов — ноябрь 2026</t></si>
  <si><t>01.11-08.11</t></si>
  <si><t>09.11-15.11</t></si>
  <si><t>Белухин Дмитрий Геннадьевич</t></si>
  <si><t>Ковров</t></si>
  <si><t>Горячев Вадим Владимирович

0,5 ст.</t></si>
  <si><t>Вязники</t></si>
</sst>`)
	add("xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
  <row r="2"><c r="A2" t="s"><v>0</v></c></row>
  <row r="5"><c r="I5"><v>1</v></c><c r="J5" t="s"><v>1</v></c></row>
  <row r="6"><c r="I6"><v>2</v></c><c r="J6" t="s"><v>2</v></c></row>
</sheetData></worksheet>`)
	add("xl/worksheets/sheet2.xml", `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
  <row r="5">
    <c r="A5" s="1"><v>1</v></c>
    <c r="B5" s="1" t="s"><v>3</v></c>
    <c r="C5" s="1" t="s"><v>4</v></c>
    <c r="D5" s="231"/>
    <c r="E5" s="232"/>
    <c r="F5" s="232"/>
    <c r="G5" s="227"/>
    <c r="H5" s="233"><f>VLOOKUP(C5,Нормативы!$A$5:$G$11,2,FALSE)</f><v>17000</v></c>
  </row>
  <row r="6">
    <c r="A6" s="1"><v>1</v></c>
    <c r="B6" s="1" t="s"><v>5</v></c>
    <c r="C6" s="1" t="s"><v>6</v></c>
    <c r="D6" s="231"/>
    <c r="E6" s="232"/>
    <c r="F6" s="232"/>
    <c r="G6" s="227"/>
  </row>
</sheetData></worksheet>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestFillPayrollXLSX(t *testing.T) {
	repo := newMemRepo()
	repo.subdivisions[1] = &Subdivision{ID: 1, Name: "Ковров"}
	repo.subdivisions[2] = &Subdivision{ID: 2, Name: "Вязники"}
	sub1, sub2 := int64(1), int64(2)
	users := &fakeUsers{users: map[int64]UserBrief{
		10: {ID: 10, Username: "beluhin", FullName: "Белухин Дмитрий Геннадьевич", SubdivisionID: &sub1, IsEngineer: true, Active: true},
		11: {ID: 11, Username: "goryachev", FullName: "Горячев Вадим Владимирович", SubdivisionID: &sub2, IsEngineer: true, Active: true},
	}}
	svc := NewService(repo, nil, nil, nil, Config{}, nil)
	svc.users = users
	mgr := &platform.AuthContext{UserID: 1, Permissions: map[string]bool{"crm.timesheet.manage": true, "crm.plan.manage": true}}
	ctx := context.Background()

	// 2 рабочие смены у Белухина в Коврове на 1-й неделе (02.11 и 03.11) и 1 смена у Горячева в Вязниках (02.11).
	_, _ = svc.CreateTimesheetEntry(ctx, mgr, TimesheetEntry{UserID: 10, Kind: TimesheetWork, StartsAt: at(2, 8, 0), EndsAt: at(2, 17, 0)})
	_, _ = svc.CreateTimesheetEntry(ctx, mgr, TimesheetEntry{UserID: 10, Kind: TimesheetWork, StartsAt: at(3, 8, 0), EndsAt: at(3, 17, 0)})
	_, _ = svc.CreateTimesheetEntry(ctx, mgr, TimesheetEntry{UserID: 11, Kind: TimesheetWork, StartsAt: at(2, 8, 0), EndsAt: at(2, 17, 0)})

	// 3 акта у Белухина в Коврове: обычный (12000), дежурный по виду работ (5000) и нулевой (0) — все 3 идут в количество заявок.
	repo.contractors[1] = &Contractor{ID: 1, Name: "Клиент 1", SubdivisionID: &sub1}
	repo.contractors[2] = &Contractor{ID: 2, Name: "Клиент 2", SubdivisionID: &sub2}
	repo.certs[1] = &Certificate{ID: 1, ContractorID: 1, EngineerID: 10, WorkDate: at(2, 10, 0), TotalAmount: 12000, PaidAmount: 12000, WorkTypes: []string{"ТО"}}
	repo.certs[2] = &Certificate{ID: 2, ContractorID: 1, EngineerID: 10, WorkDate: at(3, 20, 0), TotalAmount: 5000, PaidAmount: 5000, WorkTypes: []string{"Дежурные работы"}}
	repo.certs[3] = &Certificate{ID: 3, ContractorID: 1, EngineerID: 10, WorkDate: at(3, 12, 0), TotalAmount: 0, PaidAmount: 0, WorkTypes: []string{"Гарантия"}}
	repo.certs[4] = &Certificate{ID: 4, ContractorID: 2, EngineerID: 11, WorkDate: at(2, 14, 0), TotalAmount: 8000, PaidAmount: 8000, WorkTypes: []string{"ТО"}}

	out, err := svc.FillPayrollXLSX(ctx, mgr, buildTestPayrollTemplate(t), "2026-11")
	if err != nil {
		t.Fatalf("FillPayrollXLSX: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	if err != nil {
		t.Fatalf("invalid output zip: %v", err)
	}
	readEntry := func(name string) string {
		for _, f := range zr.File {
			if f.Name == name {
				rc, _ := f.Open()
				b, _ := io.ReadAll(rc)
				_ = rc.Close()
				return string(b)
			}
		}
		t.Fatalf("entry %s missing", name)
		return ""
	}
	wb := readEntry("xl/workbook.xml")
	if !strings.Contains(wb, `fullCalcOnLoad="1"`) {
		t.Fatalf("expected fullCalcOnLoad in workbook.xml: %s", wb)
	}
	sh2 := readEntry("xl/worksheets/sheet2.xml")
	for _, want := range []string{
		`<c r="D5" s="231"><v>2</v></c>`,
		`<c r="E5" s="232"><v>17000</v></c>`,
		`<c r="F5" s="232"><v>5000</v></c>`,
		`<c r="G5" s="227"><v>3</v></c>`,
		`<f>VLOOKUP(C5,Нормативы!$A$5:$G$11,2,FALSE)</f>`,
		`<c r="D6" s="231"><v>1</v></c>`,
		`<c r="E6" s="232"><v>8000</v></c>`,
		`<c r="F6" s="232"><v>0</v></c>`,
		`<c r="G6" s="227"><v>1</v></c>`,
	} {
		if !strings.Contains(sh2, want) {
			t.Fatalf("missing %s in sheet2.xml:\n%s", want, sh2)
		}
	}

	// Руководитель подразделения без доступа ко всем городам видит только своё подразделение (Ковров).
	scoped := &platform.AuthContext{UserID: 2, SubdivisionID: &sub1, Permissions: map[string]bool{"crm.plan.view": true}}
	scopedOut, err := svc.FillPayrollXLSX(ctx, scoped, buildTestPayrollTemplate(t), "2026-11")
	if err != nil {
		t.Fatalf("scoped FillPayrollXLSX: %v", err)
	}
	szr, err := zip.NewReader(bytes.NewReader(scopedOut), int64(len(scopedOut)))
	if err != nil {
		t.Fatalf("invalid scoped zip: %v", err)
	}
	zr = szr
	scopedSheet := readEntry("xl/worksheets/sheet2.xml")
	if !strings.Contains(scopedSheet, `<c r="E5" s="232"><v>17000</v></c>`) || !strings.Contains(scopedSheet, `<c r="E6" s="232"/>`) {
		t.Fatalf("expected only own subdivision rows filled:\n%s", scopedSheet)
	}

	// Если в селекторе UI выбран декабрь ("2026-12"), но в самом шаблоне на листе «Нормативы» явно прописаны недели ноября,
	// заполнение должно опираться на недели шаблона, а не затирать книгу пустым декабрём.
	decPickerOut, err := svc.FillPayrollXLSX(ctx, mgr, buildTestPayrollTemplate(t), "2026-12")
	if err != nil {
		t.Fatalf("decPicker FillPayrollXLSX: %v", err)
	}
	dzr, err := zip.NewReader(bytes.NewReader(decPickerOut), int64(len(decPickerOut)))
	if err != nil {
		t.Fatalf("invalid decPicker zip: %v", err)
	}
	zr = dzr
	if !strings.Contains(readEntry("xl/worksheets/sheet2.xml"), `<c r="E5" s="232"><v>17000</v></c>`) {
		t.Fatalf("expected November weeks from template Normativy to win over mismatched UI month")
	}

	// Повторное заполнение уже заполненного файла после удаления смены и акта у Горячева очищает старые числа D6:G6.
	delete(repo.certs, 4)
	repo.timesheet = slices.DeleteFunc(repo.timesheet, func(e TimesheetEntry) bool { return e.UserID == 11 })
	refilledOut, err := svc.FillPayrollXLSX(ctx, mgr, out, "2026-11")
	if err != nil {
		t.Fatalf("refill FillPayrollXLSX: %v", err)
	}
	rzr, err := zip.NewReader(bytes.NewReader(refilledOut), int64(len(refilledOut)))
	if err != nil {
		t.Fatalf("invalid refilled zip: %v", err)
	}
	zr = rzr
	refilledSheet := readEntry("xl/worksheets/sheet2.xml")
	if !strings.Contains(refilledSheet, `<c r="D6" s="231"/>`) || !strings.Contains(refilledSheet, `<c r="E6" s="232"/>`) {
		t.Fatalf("expected stale D6/E6 values cleared on refill:\n%s", refilledSheet)
	}

	// Реальный шаблон ведомости проверяется, если путь к нему передан через окружение.
	if realTemplate := os.Getenv("TSFERA_PAYROLL_TEMPLATE"); realTemplate != "" {
		raw, err := os.ReadFile(realTemplate)
		if err != nil {
			t.Fatalf("read real template: %v", err)
		}
		filled, err := svc.FillPayrollXLSX(ctx, mgr, raw, "2026-12")
		if err != nil {
			t.Fatalf("real template FillPayrollXLSX: %v", err)
		}
		if _, err := zip.NewReader(bytes.NewReader(filled), int64(len(filled))); err != nil {
			t.Fatalf("real template zip invalid: %v", err)
		}
	}
}

func TestFillPayrollXLSXInlineStrMissingCellsAndInactiveWorker(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	add := func(name, content string) {
		w, _ := zw.Create(name)
		_, _ = io.WriteString(w, content)
	}
	add("xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">
  <sheets><sheet name="Работа по городам" sheetId="1" r:id="rId1"/></sheets>
</workbook>`)
	add("xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">
  <Relationship Id="rId1" Target="worksheets/sheet1.xml"/>
</Relationships>`)
	add("xl/worksheets/sheet1.xml", `<?xml version="1.0" encoding="UTF-8"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>
  <row r="5"><c r="A5"><v>1</v></c><c r="B5" t="inlineStr"><is><t>Уволенный Инженер</t></is></c><c r="C5" t="inlineStr"><is><t>г. Ковров</t></is></c><c r="H5"><f>SUM(D5:G5)</f></c></row>
</sheetData></worksheet>`)
	_ = zw.Close()

	repo := newMemRepo()
	sub1 := int64(1)
	repo.subdivisions[1] = &Subdivision{ID: 1, Name: "Ковров"}
	repo.contractors[1] = &Contractor{ID: 1, SubdivisionID: &sub1}
	repo.certs[1] = &Certificate{ID: 1, ContractorID: 1, EngineerID: 77, WorkDate: at(2, 12, 0), TotalAmount: 9500, PaidAmount: 9500}
	svc := NewService(repo, nil, nil, nil, Config{}, nil)
	svc.users = &fakeUsers{users: map[int64]UserBrief{
		77: {ID: 77, FullName: "Уволенный Инженер", SubdivisionID: &sub1, IsEngineer: true, Active: false},
	}}
	out, err := svc.FillPayrollXLSX(context.Background(), nil, buf.Bytes(), "2026-11")
	if err != nil {
		t.Fatalf("FillPayrollXLSX: %v", err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(out), int64(len(out)))
	var sh string
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			sh = string(b)
		}
	}
	wantOrder := `<c r="D5"><v>0</v></c><c r="E5"><v>9500</v></c><c r="F5"><v>0</v></c><c r="G5"><v>1</v></c><c r="H5">`
	if !strings.Contains(sh, wantOrder) {
		t.Fatalf("expected D5:G5 inserted before H5 for inactive worker, got:\n%s", sh)
	}
}

func TestFillPayrollXLSXRejectsZipBomb(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("xl/worksheets/huge.xml")
	if err != nil {
		t.Fatal(err)
	}
	chunk := bytes.Repeat([]byte{' '}, 1<<20)
	for range (maxPayrollUnpackedBytes >> 20) + 1 {
		if _, err := w.Write(chunk); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	svc := NewService(newMemRepo(), nil, nil, nil, Config{}, nil)
	svc.users = &fakeUsers{users: map[int64]UserBrief{}}
	_, err = svc.FillPayrollXLSX(context.Background(), nil, buf.Bytes(), "2026-11")
	if !errors.Is(err, platform.ErrValidation) {
		t.Fatalf("expected validation error for zip bomb, got %v", err)
	}
}

func TestFilledPayrollFilename(t *testing.T) {
	cases := map[string]string{
		"Недельный_расчет.xlsx":      "Недельный_расчет_filled.xlsx",
		`C:\Users\me\Ведомость.XLSX`: "Ведомость_filled.xlsx",
		"../../etc/passwd":           "payroll-filled.xlsx",
		".xlsx":                      "payroll-filled.xlsx",
	}
	for in, want := range cases {
		if got := filledPayrollFilename(&multipart.FileHeader{Filename: in}); got != want {
			t.Errorf("filledPayrollFilename(%q) = %q, want %q", in, got, want)
		}
	}
	if got := filledPayrollFilename(nil); got != "payroll-filled.xlsx" {
		t.Errorf("nil header: got %q", got)
	}
}

func TestWriteExportPayloadEncodesCyrillicFilename(t *testing.T) {
	rec := httptest.NewRecorder()
	writeExportPayload(rec, `Ведомость "ноябрь".xlsx`, "application/octet-stream", []byte("x"))
	_, params, err := mime.ParseMediaType(rec.Header().Get("Content-Disposition"))
	if err != nil {
		t.Fatalf("invalid Content-Disposition: %v", err)
	}
	if params["filename"] != `Ведомость "ноябрь".xlsx` {
		t.Fatalf("filename not preserved: %q", params["filename"])
	}
}
