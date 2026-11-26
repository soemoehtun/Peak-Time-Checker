package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestNameFiltering(t *testing.T) {
	path := filepath.Join(t.TempDir(), "groups.csv")
	if err := os.WriteFile(path, []byte("Cell,Date,KPI\nA,2026-06-07,10\nB,2026-06-07,20\n A ,2026-06-07,15\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		names []string
		count int
	}{{nil, 2}, {[]string{"A"}, 1}, {[]string{"missing"}, 0}} {
		result, err := runAnalysis(context.Background(), source{path: path, kind: "csv"}, settings{Entity: 0, Date: 1, Time: -1, KPIs: []int{2}, Mode: "daily", DateFormat: "iso", Timezone: "UTC", Names: tc.names}, func(int) {})
		if err != nil {
			t.Fatal(err)
		}
		if len(result.peaks) != tc.count {
			t.Fatalf("names=%v: got %d peaks, want %d", tc.names, len(result.peaks), tc.count)
		}
		if tc.count == 1 && (result.peaks[0].key.entity != "A" || result.peaks[0].value != 15) {
			t.Fatal("filter must trim names and find the winning row")
		}
		dir := t.TempDir()
		if _, err := writeOutputs(context.Background(), dir, result); err != nil {
			t.Fatal(err)
		}
		book, err := excelize.OpenFile(filepath.Join(dir, "peaks.xlsx"))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(book.GetSheetList(), []string{"Peak Results", "Raw Data"}) {
			t.Fatal("export must contain Peak Results and Raw Data")
		}
		raw, err := book.GetRows("Raw Data")
		if err != nil || len(raw) != 4 || raw[2][0] != "B" {
			t.Fatalf("Raw Data must retain all source rows regardless of name filters: %v %v", raw, err)
		}
		book.Close()
	}
}
