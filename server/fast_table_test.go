package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestQuickTableStopsAfterOnePage(t *testing.T) {
	visits, scans := 0, 0
	scan := func(header func([]string) error, visit func(tableRecord) error) error {
		scans++
		if err := header([]string{"Value"}); err != nil {
			return err
		}
		for i := 0; i < 10000; i++ {
			visits++
			if err := visit(tableRecord{i, []any{i}, false}); err != nil {
				return err
			}
		}
		return nil
	}
	result, err := buildTable(context.Background(), scan, tableQuery{Quick: true, Limit: 50})
	if err != nil {
		t.Fatal(err)
	}
	if visits != 51 || scans != 1 || len(result["rows"].([][]any)) != 50 || result["hasMore"] != true || result["totalExact"] != false {
		t.Fatalf("first page should need only 51 visits and one scan: visits=%d scans=%d result=%v", visits, scans, result)
	}
}

func TestPeakCacheSeparatesSelectedNames(t *testing.T) {
	path := filepath.Join(t.TempDir(), "groups.csv")
	if err := os.WriteFile(path, []byte("Name,Date,KPI\nA,2026-06-07,10\nB,2026-06-07,20\n"), 0600); err != nil {
		t.Fatal(err)
	}
	item := &upload{source: source{path: path, kind: "csv"}}
	cfg := settings{Entity: 0, Date: 1, Time: -1, KPIs: []int{2}, Mode: "daily", DateFormat: "iso", Timezone: "UTC", Names: []string{"A"}}
	rows, err := item.cachedPeakRows(context.Background(), "", cfg)
	if err != nil || !rows[2] || rows[3] {
		t.Fatalf("wrong A peak: %v %v", rows, err)
	}
	// A cached winner remains available even if the source can't be reopened.
	item.source.path = filepath.Join(t.TempDir(), "missing.csv")
	if _, err = item.cachedPeakRows(context.Background(), "", cfg); err != nil {
		t.Fatal("cache hit rescanned source", err)
	}
	item.source.path = path
	cfg.Names = []string{"B"}
	rows, err = item.cachedPeakRows(context.Background(), "", cfg)
	if err != nil || !rows[3] || rows[2] {
		t.Fatalf("name change reused stale peak: %v %v", rows, err)
	}
}

func TestMappedColumnsAndNumericSourceExport(t *testing.T) {
	path := filepath.Join(t.TempDir(), "export.csv")
	if err := os.WriteFile(path, []byte("Name,Date,Time,KPI,Users,Rate (%)\n001,2026-06-07,09:05,10,1234.5,80%\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := settings{Entity: 0, Date: 1, Time: 2, KPIs: []int{3}, Mode: "daily", DateFormat: "iso", Timezone: "UTC", ExportColumns: []int{4, 5}}
	a, err := runAnalysis(context.Background(), source{path: path, kind: "csv"}, cfg, func(int) {})
	if err != nil {
		t.Fatal(err)
	}
	if len(a.exportColumns) != 6 {
		t.Fatal("mapped columns and KPI must be present alongside selected columns", a.exportColumns)
	}
	dir := t.TempDir()
	if _, err = writeOutputs(context.Background(), dir, a); err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(filepath.Join(dir, "peaks.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	headers, err := book.GetRows("Peak Results")
	if err != nil {
		t.Fatal(err)
	}
	wantHeaders := []string{"Name", "Date", "Time", "KPI", "Users", "Rate (%)"}
	if len(headers) != 2 || !reflect.DeepEqual(headers[0], wantHeaders) {
		t.Fatalf("XLSX must contain only source columns and the winning row: %v", headers)
	}
	start := 0
	for idx, id := range a.exportColumns {
		cell, _ := excelize.CoordinatesToCellName(start+idx+1, 2)
		typ, err := book.GetCellType("Peak Results", cell)
		if err != nil {
			t.Fatal(err)
		}
		// OOXML also represents numeric cells with an omitted t attribute.
		if id >= 3 && typ != excelize.CellTypeNumber && typ != excelize.CellTypeUnset {
			t.Fatalf("column %d must contain numeric cells, got %v", id, typ)
		}
		if id == 0 {
			value, _ := book.GetCellValue("Peak Results", cell)
			if value != "001" {
				t.Fatal("name must retain leading zeros", value)
			}
		}
		if id == 5 {
			value, _ := book.GetCellValue("Peak Results", cell)
			if value != "80.00%" {
				t.Fatal("percentage format lost", value)
			}
		}
	}
}
