package main

import (
	"testing"
	"time"
)

func TestDateDisplayFormats(t *testing.T) {
	columns := []column{{ID: 0, Name: "Cell"}, {ID: 1, Name: "Date"}, {ID: 2, Name: "Time"}, {ID: 3, Name: "Traffic"}}
	for _, tc := range []struct {
		format      string
		withTime    bool
		date, stamp string
	}{
		{"", false, "07-Jun", "07-Jun"},
		{"DD-MMM", false, "07-Jun", "07-Jun"},
		{"DD-MMM-YYYY", false, "07-Jun-2026", "07-Jun-2026"},
		{"YYYY-MM-DD", false, "2026-06-07", "2026-06-07"},
		{"MM/DD/YYYY", false, "06/07/2026", "06/07/2026"},
		{"", true, "7-Jun", "7-Jun 09:05"},
		{"D-MMM HH:MM", true, "7-Jun", "7-Jun 09:05"},
		{"D-MMM-YYYY HH:MM", true, "7-Jun-2026", "7-Jun-2026 09:05"},
		{"D-MMM HH:MM", false, "07-Jun", "07-Jun"},
		{"DD-MMM", true, "7-Jun", "7-Jun 09:05"},
	} {
		t.Run(tc.format+tc.stamp, func(t *testing.T) {
			clockColumn := -1
			if tc.withTime {
				clockColumn = 2
			}
			a, err := initAnalysis(settings{Entity: 0, Date: 1, Time: clockColumn, KPIs: []int{3}, Mode: "daily", DateFormat: "iso", DisplayFormat: tc.format}, columns)
			if err != nil {
				t.Fatal(err)
			}
			winner := &peak{key: group{"A", "2026-06-07"}, timestamp: timestamp{time.Date(2026, 6, 7, 9, 5, 0, 0, time.UTC), true}}
			row := a.result(winner)
			if row[1] != tc.date || row[4] != tc.date || row[5] != tc.stamp {
				t.Fatalf("unexpected dates: %v", row)
			}
			winner.timestamp.hasTime = false
			if a.result(winner)[5] != "" {
				t.Fatal("missing time must stay blank")
			}
		})
	}
}
