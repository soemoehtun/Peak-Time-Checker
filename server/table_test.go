package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestTableSortFilterAndPaging(t *testing.T) {
	scan := func(header func([]string) error, visit func(tableRecord) error) error {
		if err := header([]string{"Name", "Value"}); err != nil {
			return err
		}
		for i := 1; i <= 120; i++ {
			name := "A"
			if i%2 == 0 {
				name = "B"
			}
			if err := visit(tableRecord{i, []any{name, i}, i >= 100}); err != nil {
				return err
			}
		}
		return nil
	}
	column := 1
	for _, tc := range []struct {
		query        tableQuery
		first, count int
	}{
		{tableQuery{SortColumn: &column, Offset: 50, Limit: 50}, 51, 120},
		{tableQuery{SortColumn: &column, Descending: true, Limit: 10}, 120, 120},
		{tableQuery{SortColumn: &column, Filters: []tableFilter{{Column: 1, Operator: "gt", Value: "100"}}}, 101, 20},
		{tableQuery{SortColumn: &column, Filters: []tableFilter{{Column: 0, Values: []string{"B"}}}}, 2, 60},
		{tableQuery{SortColumn: &column, Filters: []tableFilter{{Column: 0, Excluded: []string{"A"}}}}, 2, 60},
		{tableQuery{SortColumn: &column, OnlyQualifying: true}, 100, 21},
	} {
		result, err := buildTable(context.Background(), scan, tc.query)
		if err != nil {
			t.Fatal(err)
		}
		if result["total"] != tc.count || result["rows"].([][]any)[0][1] != tc.first {
			t.Fatalf("wrong full-dataset query result: %v", result)
		}
	}
	result, err := buildTable(context.Background(), scan, tableQuery{Mode: "values", Column: 0, Filters: []tableFilter{{Column: 0, Values: []string{"A"}}}})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result["values"], []string{"A", "B"}) {
		t.Fatal("filter value menu must include unselected values")
	}
	result, err = buildTable(context.Background(), scan, tableQuery{Filters: []tableFilter{{Column: 0, Values: []string{}}}})
	if err != nil || result["total"] != 0 {
		t.Fatal("clearing every value must return zero rows")
	}
}

func TestRawNameScopeAndActualPeakHighlights(t *testing.T) {
	path := filepath.Join(t.TempDir(), "peaks.csv")
	data := "Group,Date,Time,Traffic,Quality\n" +
		"A,2026-06-07,10:00,10,0.9\n" +
		"A,2026-06-07,11:00,20,0.9\n" +
		"A,2026-06-07,09:00,20,0.95\n" +
		"A,2026-06-07,08:00,200,0.5\n" +
		"A,2026-06-08,09:00,12,0.9\n" +
		"B,2026-06-07,09:00,100,0.9\n" +
		"A,2026-06-08,10:00,9,0.9\n" +
		"A,invalid,08:00,999,0.9\n" +
		"A,2026-06-08,11:00,invalid,0.9\n"
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	priority := 3
	base := settings{Entity: 0, Date: 1, Time: 2, KPIs: []int{3, 4}, PriorityKPI: &priority,
		Thresholds: []thresholdInput{{Column: 3, Operator: "min", Value: "10"}, {Column: 4, Operator: "min", Value: "80%"}},
		Mode:       "daily", DateFormat: "iso", Timezone: "UTC", Names: []string{"A"}}
	for _, tc := range []struct {
		name    string
		names   []string
		mode    string
		noKPI   bool
		filters []tableFilter
		count   int
		winners []int
	}{
		{"selected daily", []string{"A"}, "daily", false, nil, 8, []int{4, 6}},
		{"all names", nil, "daily", false, nil, 9, []int{4, 6, 7}},
		{"selected all time", []string{"A"}, "all", false, nil, 8, []int{4}},
		{"other name", []string{"B"}, "daily", false, nil, 1, []int{7}},
		{"no names", []string{}, "daily", false, nil, 0, []int{}},
		{"names without KPI config", []string{"A"}, "daily", true, nil, 8, []int{}},
		{"view filter keeps winner identity", []string{"A"}, "daily", false, []tableFilter{{Column: 4, Operator: "lte", Value: "12"}}, 3, []int{6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base
			cfg.Names = tc.names
			cfg.Mode = tc.mode
			if tc.noKPI {
				cfg.KPIs = nil
			}
			scan, err := rawTableScan(context.Background(), source{path: path, kind: "csv"}, "", cfg)
			if err != nil {
				t.Fatal(err)
			}
			result, err := buildTable(context.Background(), scan, tableQuery{Filters: tc.filters})
			if err != nil {
				t.Fatal(err)
			}
			if result["total"] != tc.count {
				t.Fatalf("got %v rows, want %d", result["total"], tc.count)
			}
			winners := []int{}
			for idx, row := range result["rows"].([][]any) {
				if tc.names != nil && len(tc.names) > 0 && row[1] != tc.names[0] {
					t.Fatalf("unselected name visible: %v", row)
				}
				if result["qualifying"].([]bool)[idx] {
					winners = append(winners, row[0].(int))
				}
			}
			if !reflect.DeepEqual(winners, tc.winners) {
				t.Fatalf("highlighted source rows %v, want %v", winners, tc.winners)
			}
		})
	}
}
