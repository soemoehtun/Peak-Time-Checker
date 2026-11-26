package main

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestRawExportUsesCompleteSelectedWorksheet(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "source.xlsx")
	sourceBook := excelize.NewFile()
	sourceBook.NewSheet("Selected")
	sourceBook.SetCellValue("Sheet1", "A1", "Other worksheet")
	rows := [][]any{{"Name", "Date", "Time", "KPI", "Extra"}, {"001", "2026-06-07", "09:00", 10, "keep"}, {"B", "2026-06-07", "10:00", 20, "also keep"}, {"001", "2026-06-07", "11:00", 5, "non-peak"}}
	for idx, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, idx+1)
		if err := sourceBook.SetSheetRow("Selected", cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	if err := sourceBook.SaveAs(path); err != nil {
		t.Fatal(err)
	}
	sourceBook.Close()
	cfg := settings{Sheet: "Selected", Entity: 0, Date: 1, Time: 2, KPIs: []int{3}, Mode: "daily", DateFormat: "iso", Timezone: "UTC", Names: []string{"001"}}
	a, err := runAnalysis(context.Background(), source{path: path, kind: "xlsx", unzipLimit: 128 << 20}, cfg, func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := writeOutputs(context.Background(), dir, a); err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(filepath.Join(dir, "peaks.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	raw, err := book.GetRows("Raw Data")
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 4 || !reflect.DeepEqual(raw[0], []string{"Name", "Date", "Time", "KPI", "Extra"}) || raw[1][0] != "001" || raw[2][0] != "B" || raw[3][4] != "non-peak" {
		t.Fatalf("incomplete selected raw worksheet: %v", raw)
	}
	peaks, err := book.GetRows("Peak Results")
	if err != nil || len(peaks) != 2 {
		t.Fatalf("peak filtering changed: %v %v", peaks, err)
	}
}

func TestRawXLSXPreservesSourceCellsTypesAndFormats(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "formatted.xlsx")
	sourceBook := excelize.NewFile()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(sourceBook.SetSheetName("Sheet1", "Input"))
	headers := []any{"Name", "Date", "Time", "KPI", "Numeric text", "Percent", "Error", "NULL", "NIL", "Slash zero", "Blank", "Decimal", "Boolean", "Zero"}
	must(sourceBook.SetSheetRow("Input", "A1", &headers))
	row := []any{"001", "2026-06-07", "09:00", 10, "00123", .87654, "error placeholder", "NULL", "NIL", "/0", "", 1234.56789, true, 0}
	must(sourceBook.SetSheetRow("Input", "A2", &row))
	for cell, format := range map[string]string{"E2": "@", "F2": "0.000%", "L2": "#,##0.0000", "N2": "0.00"} {
		style, err := sourceBook.NewStyle(&excelize.Style{CustomNumFmt: &format, Font: &excelize.Font{Bold: true, Color: "#123456"}, Fill: excelize.Fill{Type: "pattern", Color: []string{"#E2F0D9"}, Pattern: 1}})
		must(err)
		must(sourceBook.SetCellStyle("Input", cell, cell, style))
	}
	must(sourceBook.SetColWidth("Input", "E", "F", 25))
	must(sourceBook.SetRowHeight("Input", 2, 32))
	must(sourceBook.MergeCell("Input", "A4", "C4"))
	must(sourceBook.SetCellStr("Input", "A4", "Original merged note"))
	must(sourceBook.SaveAs(path))
	must(sourceBook.Close())
	// Make a real OOXML error cell with its original formula and cached error.
	rawZip, err := zip.OpenReader(path)
	must(err)
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, entry := range rawZip.File {
		reader, err := entry.Open()
		must(err)
		contents, err := io.ReadAll(reader)
		must(err)
		must(reader.Close())
		if entry.Name == "xl/worksheets/sheet1.xml" {
			pattern := regexp.MustCompile(`<c\b[^>]*\br="G2"[^>]*>.*?</c>`)
			if !pattern.Match(contents) {
				t.Fatal("fixture error cell not found")
			}
			contents = pattern.ReplaceAll(contents, []byte(`<c r="G2" t="e"><f>1/0</f><v>#DIV/0!</v></c>`))
		}
		target, err := writer.CreateHeader(&entry.FileHeader)
		must(err)
		_, err = target.Write(contents)
		must(err)
	}
	must(writer.Close())
	must(rawZip.Close())
	must(os.WriteFile(path, buffer.Bytes(), 0600))
	cfg := settings{Sheet: "Input", Entity: 0, Date: 1, Time: 2, KPIs: []int{3}, Mode: "daily", DateFormat: "iso", Timezone: "UTC"}
	a, err := runAnalysis(context.Background(), source{path: path, kind: "xlsx", unzipLimit: 128 << 20}, cfg, func(int) {})
	must(err)
	_, err = writeOutputs(context.Background(), dir, a)
	must(err)
	original, err := excelize.OpenFile(path)
	must(err)
	defer original.Close()
	exported, err := excelize.OpenFile(filepath.Join(dir, "peaks.xlsx"))
	must(err)
	defer exported.Close()
	for _, cell := range []string{"A1", "A2", "B2", "C2", "D2", "E2", "F2", "G2", "H2", "I2", "J2", "K2", "L2", "M2", "N2", "A4"} {
		for _, raw := range []bool{false, true} {
			want, err := original.GetCellValue("Input", cell, excelize.Options{RawCellValue: raw})
			must(err)
			got, err := exported.GetCellValue("Raw Data", cell, excelize.Options{RawCellValue: raw})
			must(err)
			if got != want {
				t.Errorf("%s raw=%v: value changed: %q -> %q", cell, raw, want, got)
			}
		}
		wantType, err := original.GetCellType("Input", cell)
		must(err)
		gotType, err := exported.GetCellType("Raw Data", cell)
		must(err)
		if gotType != wantType {
			t.Errorf("%s: type changed: %v -> %v", cell, wantType, gotType)
		}
		wantStyle, err := original.GetCellStyle("Input", cell)
		must(err)
		gotStyle, err := exported.GetCellStyle("Raw Data", cell)
		must(err)
		if gotStyle != wantStyle {
			t.Errorf("%s: style changed: %d -> %d", cell, wantStyle, gotStyle)
		}
	}
	formula, err := exported.GetCellFormula("Raw Data", "G2")
	must(err)
	if formula != "1/0" {
		t.Fatal("raw formula changed", formula)
	}
	width, err := exported.GetColWidth("Raw Data", "F")
	must(err)
	height, err := exported.GetRowHeight("Raw Data", 2)
	must(err)
	merges, err := exported.GetMergeCells("Raw Data")
	must(err)
	if width != 25 || height != 32 || len(merges) != 1 {
		t.Fatalf("raw layout changed: width=%v height=%v merges=%v", width, height, merges)
	}
}

func TestRawCSVLeavesNumericLookingFieldsAsText(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "input.csv")
	if err := os.WriteFile(path, []byte("Name,Date,KPI,Code,Rate,Error,Null,Nil,Slash,Blank,Zero\n001,2026-06-07,10,00012,80%,#DIV/0!,NULL,NIL,/0,,0\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := settings{Entity: 0, Date: 1, Time: -1, KPIs: []int{2}, Mode: "daily", DateFormat: "iso", Timezone: "UTC"}
	a, err := runAnalysis(context.Background(), source{path: path, kind: "csv"}, cfg, func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writeOutputs(context.Background(), dir, a); err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(filepath.Join(dir, "peaks.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	for index, want := range []string{"001", "2026-06-07", "10", "00012", "80%", "#DIV/0!", "NULL", "NIL", "/0", "", "0"} {
		cell, _ := excelize.CoordinatesToCellName(index+1, 2)
		got, err := book.GetCellValue("Raw Data", cell)
		if err != nil || got != want {
			t.Errorf("%s: want %q got %q (%v)", cell, want, got, err)
		}
		if want != "" {
			typ, err := book.GetCellType("Raw Data", cell)
			if err != nil || typ != excelize.CellTypeInlineString && typ != excelize.CellTypeSharedString {
				t.Errorf("%s must remain text, got %v (%v)", cell, typ, err)
			}
		}
	}
}
