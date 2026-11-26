package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"
)

type tableFilter struct {
	Column   int      `json:"column"`
	Values   []string `json:"values"`
	Excluded []string `json:"excluded"`
	Operator string   `json:"operator"`
	Value    string   `json:"value"`
}
type tableQuery struct {
	Offset         int           `json:"offset"`
	Limit          int           `json:"limit"`
	SortColumn     *int          `json:"sortColumn"`
	Descending     bool          `json:"descending"`
	Filters        []tableFilter `json:"filters"`
	OnlyQualifying bool          `json:"onlyQualifying"`
	Criteria       settings      `json:"criteria"`
	Mode           string        `json:"mode"`
	Column         int           `json:"column"`
	Search         string        `json:"search"`
	Quick          bool          `json:"-"`
}
type tableRecord struct {
	index      int
	cells      []any
	qualifying bool
}
type tableScan func(func([]string) error, func(tableRecord) error) error

func tableText(value any) string {
	if value == nil {
		return ""
	}
	return fmt.Sprint(value)
}
func tableCell(row []any, col int) string {
	if col < 0 || col >= len(row) {
		return ""
	}
	return tableText(row[col])
}
func matchesTable(row []any, filters []tableFilter, except int) bool {
	for _, filter := range filters {
		if filter.Column == except {
			continue
		}
		value := tableCell(row, filter.Column)
		if filter.Values != nil && !slices.Contains(filter.Values, value) {
			return false
		}
		if slices.Contains(filter.Excluded, value) {
			return false
		}
		switch filter.Operator {
		case "contains":
			if !strings.Contains(strings.ToLower(value), strings.ToLower(filter.Value)) {
				return false
			}
		case "equals":
			if !strings.EqualFold(value, filter.Value) {
				return false
			}
		case "gt", "gte", "lt", "lte":
			left, lok := number(value)
			right, rok := number(filter.Value)
			if !lok || !rok {
				return false
			}
			if filter.Operator == "gt" && left <= right || filter.Operator == "gte" && left < right || filter.Operator == "lt" && left >= right || filter.Operator == "lte" && left > right {
				return false
			}
		}
	}
	return true
}
func compareTable(a, b string) int {
	left, lok := number(a)
	right, rok := number(b)
	if lok && rok {
		if left < right {
			return -1
		}
		if left > right {
			return 1
		}
		return 0
	}
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

func buildTable(ctx context.Context, scan tableScan, query tableQuery) (map[string]any, error) {
	type reference struct {
		index int
		sort  string
	}
	var headers []string
	refs := make([]reference, 0)
	limit := min(max(1, query.Limit), 100)
	if query.Limit == 0 {
		limit = 50
	}
	start := max(0, query.Offset)
	inline := make(map[int]tableRecord, limit)
	stoppedEarly := false
	options := make(map[string]bool)
	truncated := false
	var totalRows int
	err := scan(func(columns []string) error {
		headers = columns
		valid := func(col int) bool { return col >= 0 && col < len(columns) }
		if query.SortColumn != nil && !valid(*query.SortColumn) || query.Mode == "values" && !valid(query.Column) {
			return errors.New("choose a valid table column")
		}
		for _, f := range query.Filters {
			if !valid(f.Column) {
				return errors.New("choose a valid filter column")
			}
			switch f.Operator {
			case "", "values", "contains", "equals", "gt", "gte", "lt", "lte":
			default:
				return errors.New("choose a supported filter condition")
			}
		}
		return nil
	}, func(row tableRecord) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		totalRows++
		if query.OnlyQualifying && !row.qualifying {
			return nil
		}
		except := -1
		if query.Mode == "values" {
			except = query.Column
		}
		if !matchesTable(row.cells, query.Filters, except) {
			return nil
		}
		if query.Mode == "values" {
			value := tableCell(row.cells, query.Column)
			if strings.Contains(strings.ToLower(value), strings.ToLower(query.Search)) {
				if len(options) < 1000 || options[value] {
					options[value] = true
				} else {
					truncated = true
				}
			}
			return nil
		}
		key := ""
		if query.SortColumn != nil {
			key = tableCell(row.cells, *query.SortColumn)
		}
		refs = append(refs, reference{row.index, key})
		if query.SortColumn == nil && len(refs) > start && len(refs) <= start+limit {
			inline[row.index] = row
		}
		if query.Quick && query.SortColumn == nil && len(refs) > start+limit {
			stoppedEarly = true
			return stopRows
		}
		return nil
	})
	if err != nil && !errors.Is(err, stopRows) {
		return nil, err
	}
	err = nil
	if query.Mode == "values" {
		values := make([]string, 0, len(options))
		for value := range options {
			values = append(values, value)
		}
		slices.SortFunc(values, compareTable)
		return map[string]any{"values": values, "truncated": truncated}, nil
	}
	if query.SortColumn != nil {
		slices.SortStableFunc(refs, func(a, b reference) int {
			cmp := compareTable(a.sort, b.sort)
			if query.Descending {
				return -cmp
			}
			return cmp
		})
	}
	offset := min(max(0, query.Offset), len(refs))
	page := refs[offset:min(offset+limit, len(refs))]
	wanted := make(map[int]int, len(page))
	for position, row := range page {
		wanted[row.index] = position
	}
	rows := make([][]any, len(page))
	highlights := make([]bool, len(page))
	if query.SortColumn == nil {
		for position, ref := range page {
			row := inline[ref.index]
			rows[position] = row.cells
			highlights[position] = row.qualifying
		}
	} else if len(page) > 0 {
		err = scan(func([]string) error { return nil }, func(row tableRecord) error {
			if position, found := wanted[row.index]; found {
				rows[position] = row.cells
				highlights[position] = row.qualifying
			}
			return nil
		})
	}
	return map[string]any{"headers": headers, "rows": rows, "qualifying": highlights, "total": len(refs), "sourceTotal": totalRows, "totalExact": !stoppedEarly, "hasMore": offset+len(page) < len(refs)}, err
}

func readTableQuery(w http.ResponseWriter, r *http.Request) (tableQuery, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 256<<10)
	var query tableQuery
	if err := json.NewDecoder(r.Body).Decode(&query); err != nil {
		reject(w, http.StatusBadRequest, "Invalid table filter request.")
		return query, false
	}
	return query, true
}

func (a *app) handleRawTable(w http.ResponseWriter, r *http.Request) {
	query, ok := readTableQuery(w, r)
	if !ok {
		return
	}
	a.mu.Lock()
	item := a.uploads[r.PathValue("id")]
	if item == nil || item.owner != owner(r) || time.Now().After(item.expires) {
		a.mu.Unlock()
		reject(w, http.StatusNotFound, "This upload was not found or has expired.")
		return
	}
	item.inUse++
	a.mu.Unlock()
	defer func() { a.mu.Lock(); item.inUse--; a.mu.Unlock() }()
	sheet := r.URL.Query().Get("sheet")
	if !item.hasSheet(sheet) {
		reject(w, http.StatusBadRequest, "Choose an available worksheet.")
		return
	}
	var winners map[int]bool
	if query.Mode == "highlights" || query.OnlyQualifying {
		var err error
		winners, err = item.cachedPeakRows(r.Context(), sheet, query.Criteria)
		if err != nil {
			reject(w, http.StatusUnprocessableEntity, a.cleanError(err))
			return
		}
		if query.Mode == "highlights" {
			ids := make([]int, 0, len(winners))
			for row := range winners {
				ids = append(ids, row)
			}
			respond(w, http.StatusOK, map[string]any{"peakRows": ids})
			return
		}
	}
	scan := rawNameScan(r.Context(), item.source, sheet, query.Criteria, winners)
	query.Quick = query.Mode != "values" && query.SortColumn == nil
	result, err := buildTable(r.Context(), scan, query)
	if err != nil {
		reject(w, http.StatusUnprocessableEntity, a.cleanError(err))
		return
	}
	respond(w, http.StatusOK, result)
}

// Use the same grouping, thresholds, priority and tie-breaking rules as export.
// Table filters change the view, never the identity of the peak-winning rows.
func rawTableScan(ctx context.Context, input source, sheet string, cfg settings) (tableScan, error) {
	winners, err := rawPeakRows(ctx, input, sheet, cfg)
	if err != nil {
		return nil, err
	}
	return rawNameScan(ctx, input, sheet, cfg, winners), nil
}

func (item *upload) cachedPeakRows(ctx context.Context, sheet string, cfg settings) (map[int]bool, error) {
	keyConfig := cfg
	keyConfig.Sheet = sheet
	keyConfig.ExportAll = false
	keyConfig.ExportColumns = nil
	keyConfig.DisplayFormat = ""
	keyJSON, _ := json.Marshal(keyConfig)
	key := string(keyJSON)
	item.peakMu.Lock()
	if item.peakKey == key && item.peakRows != nil {
		rows := item.peakRows
		item.peakMu.Unlock()
		return rows, nil
	}
	item.peakMu.Unlock()
	rows, err := rawPeakRows(ctx, item.source, sheet, cfg)
	if err != nil {
		return nil, err
	}
	item.peakMu.Lock()
	item.peakKey = key
	item.peakRows = rows
	item.peakMu.Unlock()
	return rows, nil
}

func rawPeakRows(ctx context.Context, input source, sheet string, cfg settings) (map[int]bool, error) {
	cfg.Sheet = sheet
	ready := false
	err := input.table(ctx, sheet, false, func(columns []column) error {
		if cfg.Names != nil && (cfg.Entity < 0 || cfg.Entity >= len(columns)) {
			return errors.New("choose a valid Name column before filtering names")
		}
		_, settingsErr := initAnalysis(cfg, columns)
		_, zoneErr := cfg.zone()
		ready = settingsErr == nil && zoneErr == nil
		return stopRows
	}, func(sourceRow, bool) error { return nil })
	if err != nil {
		return nil, err
	}
	peakRows := make(map[int]bool)
	if ready {
		// Highlighting needs only source-row identities, not exported source cells.
		cfg.ExportAll = false
		cfg.ExportColumns = nil
		result, err := runAnalysis(ctx, input, cfg, func(int) {})
		if err != nil {
			return nil, err
		}
		for _, peak := range result.peaks {
			peakRows[peak.row] = true
		}
	}
	return peakRows, nil
}

func rawNameScan(ctx context.Context, input source, sheet string, cfg settings, peakRows map[int]bool) tableScan {
	selected := make(map[string]bool, len(cfg.Names))
	for _, name := range cfg.Names {
		selected[strings.TrimSpace(name)] = true
	}
	return func(header func([]string) error, visit func(tableRecord) error) error {
		return input.table(ctx, sheet, false, func(columns []column) error {
			if cfg.Names != nil && (cfg.Entity < 0 || cfg.Entity >= len(columns)) {
				return errors.New("choose a valid Name column before filtering names")
			}
			headers := []string{"Row"}
			for _, column := range columns {
				headers = append(headers, column.Name)
			}
			return header(headers)
		}, func(row sourceRow, _ bool) error {
			if cfg.Names != nil && !selected[strings.TrimSpace(cell(row.Cells, cfg.Entity))] {
				return nil
			}
			cells := []any{row.Number}
			for _, value := range row.Cells {
				cells = append(cells, value)
			}
			return visit(tableRecord{row.Number, cells, peakRows[row.Number]})
		})
	}
}

func (a *app) handlePeakTable(w http.ResponseWriter, r *http.Request) {
	query, ok := readTableQuery(w, r)
	if !ok {
		return
	}
	file, published := a.openResult(w, r, "peaks.jsonl")
	if file == nil {
		return
	}
	defer file.Close()
	scan := func(header func([]string) error, visit func(tableRecord) error) error {
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
		if err := header(published.headers); err != nil {
			return err
		}
		decoder := json.NewDecoder(file)
		for idx := 0; idx < len(published.offsets); idx++ {
			if err := r.Context().Err(); err != nil {
				return err
			}
			var cells []any
			if err := decoder.Decode(&cells); err != nil {
				return err
			}
			if err := visit(tableRecord{idx, cells, true}); err != nil {
				return err
			}
		}
		return nil
	}
	result, err := buildTable(r.Context(), scan, query)
	if err != nil {
		reject(w, http.StatusUnprocessableEntity, a.cleanError(err))
		return
	}
	respond(w, http.StatusOK, result)
}
