package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"github.com/xuri/excelize/v2"
)

const (
	maxPeaks       = 100_000
	maxPeakBytes   = 64 << 20
	maxIssueSample = 2_000
)

type settings struct {
	UploadID      string           `json:"uploadId"`
	Sheet         string           `json:"sheet"`
	Entity        int              `json:"entity"`
	Names         []string         `json:"names"`
	Date          int              `json:"date"`
	Time          int              `json:"time"`
	KPIs          []int            `json:"kpis"`
	PriorityKPI   *int             `json:"priorityKpi"`
	Thresholds    []thresholdInput `json:"thresholds"`
	Mode          string           `json:"mode"`
	DateFormat    string           `json:"dateFormat"`
	DisplayFormat string           `json:"displayFormat"`
	Timezone      string           `json:"timezone"`
	ExportAll     bool             `json:"exportAll"`
	ExportColumns []int            `json:"exportColumns"`
}

type thresholdInput struct {
	Column   int    `json:"column"`
	Operator string `json:"operator"`
	Value    string `json:"value"`
}

type threshold struct {
	operator string
	value    float64
}

func (t threshold) matches(value float64) bool {
	if t.operator == "min" {
		return value >= t.value
	}
	return value <= t.value
}

type timestamp struct {
	value   time.Time
	hasTime bool
}

func inZone(t time.Time, zone *time.Location) (time.Time, error) {
	local := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), zone)
	if local.Format(time.DateTime) != t.Format(time.DateTime) {
		return time.Time{}, errors.New("the local time does not exist in the source timezone")
	}
	return local, nil
}

func parseDate(raw, display, format string, use1904 bool, zone *time.Location) (timestamp, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return timestamp{}, errors.New("missing date")
	}
	if iso, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return timestamp{iso.In(zone), true}, nil
	}
	if serial, err := strconv.ParseFloat(raw, 64); err == nil && serial >= 0 && serial < 2_958_000 {
		if !use1904 && int(serial) == 60 {
			return timestamp{}, errors.New("invalid Excel date: February 29, 1900")
		}
		date, err := excelize.ExcelDateToTime(serial, use1904)
		if err != nil {
			return timestamp{}, err
		}
		local, err := inZone(date, zone)
		hasTime := math.Abs(serial-math.Round(serial)) > 1e-10 || strings.Contains(display, ":")
		return timestamp{local, hasTime}, err
	}
	patterns := []string{"2006-01-02", "2006/01/02"}
	switch format {
	case "dmy":
		patterns = append(patterns, "2/1/2006", "2-1-2006")
	case "mdy":
		patterns = append(patterns, "1/2/2006", "1-2-2006")
	}
	for _, datePattern := range patterns {
		for _, clockPattern := range []string{"T15:04:05", "T15:04", " 15:04:05", " 15:04", " 3:04:05 PM", " 3:04 PM", ""} {
			parsed, err := time.Parse(datePattern+clockPattern, strings.ToUpper(raw))
			if err != nil {
				continue
			}
			local, err := inZone(parsed, zone)
			return timestamp{local, clockPattern != ""}, err
		}
	}
	return timestamp{}, errors.New("unrecognized date; check the date column and text date format")
}

func readTimestamp(row sourceRow, config settings, use1904 bool, zone *time.Location) (timestamp, error) {
	date, err := parseDate(cell(row.raw, config.Date), cell(row.Cells, config.Date), config.DateFormat, use1904, zone)
	if err != nil || config.Time < 0 {
		return date, err
	}
	raw := strings.TrimSpace(cell(row.raw, config.Time))
	if raw == "" {
		day := date.value
		return timestamp{time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone), false}, nil
	}
	var clock time.Time
	if serial, err := strconv.ParseFloat(raw, 64); err == nil && serial >= 0 && serial < 1 {
		ticks := time.Duration(math.Round(serial * float64(24*time.Hour)))
		clock = time.Time{}.Add(ticks)
	} else {
		var parsed bool
		for _, format := range []string{"15:04:05", "15:04", "3:04:05 PM", "3:04 PM"} {
			clock, err = time.Parse(format, strings.ToUpper(raw))
			if err == nil {
				parsed = true
				break
			}
		}
		if !parsed {
			return timestamp{}, errors.New("unrecognized time")
		}
	}
	day := date.value
	combined := time.Date(day.Year(), day.Month(), day.Day(), clock.Hour(), clock.Minute(), clock.Second(), clock.Nanosecond(), time.UTC)
	local, err := inZone(combined, zone)
	return timestamp{local, true}, err
}

func number(raw string) (float64, bool) {
	input := strings.TrimSpace(raw)
	percent := strings.HasSuffix(input, "%")
	if percent {
		input = strings.TrimSpace(strings.TrimSuffix(input, "%"))
	}
	value, err := strconv.ParseFloat(input, 64)
	if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, false
	}
	if percent {
		value /= 100
	}
	return value, true
}

type group struct {
	entity string
	day    string
}

type peak struct {
	key       group
	timestamp timestamp
	value     float64
	ties      int
	row       int
	extra     []any
	bytes     int
}

type summary struct {
	SourceRows            int `json:"sourceRows"`
	Entities              int `json:"entities"`
	Peaks                 int `json:"peaks"`
	ExcludedRows          int `json:"excludedRows"`
	InvalidKPIs           int `json:"invalidKpis"`
	ThresholdRejectedRows int `json:"thresholdRejectedRows"`
	MissingTimes          int `json:"missingTimes"`
	NoValidPeak           int `json:"noValidPeak"`
	IssueCount            int `json:"issueCount"`
}

type issue struct {
	row     int
	column  string
	message string
}

type analysis struct {
	input         source
	headers       []string
	columnNames   []column
	exportColumns []int
	priority      int
	thresholds    map[int]threshold
	peaks         []*peak
	summary       summary
	issues        []issue
	config        settings
}

func (cfg settings) zone() (*time.Location, error) {
	if cfg.Timezone == "" || cfg.Timezone == "Local" {
		return nil, errors.New("choose a source timezone")
	}
	zone, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, errors.New("unrecognized timezone; use an IANA name such as Asia/Yangon")
	}
	return zone, nil
}

func initAnalysis(cfg settings, headers []column) (*analysis, error) {
	if cfg.Names != nil && len(cfg.Names) == 0 {
		return nil, errors.New("select at least one name or choose All")
	}
	// A mapping change may remove the separate time column. Reset a known
	// format from the other family to the default shown by the form.
	if _, current := displayLayouts(cfg.Time >= 0)[cfg.DisplayFormat]; !current {
		if _, other := displayLayouts(cfg.Time < 0)[cfg.DisplayFormat]; other {
			cfg.DisplayFormat = ""
		}
	}
	if cfg.DisplayFormat == "" {
		cfg.DisplayFormat = "DD-MMM"
		if cfg.Time >= 0 {
			cfg.DisplayFormat = "D-MMM HH:MM"
		}
	}
	if _, ok := displayLayouts(cfg.Time >= 0)[cfg.DisplayFormat]; !ok {
		return nil, errors.New("choose a supported date display format")
	}
	if cfg.Mode != "daily" && cfg.Mode != "all" {
		return nil, errors.New("choose Per Day or All Time")
	}
	if cfg.DateFormat != "iso" && cfg.DateFormat != "dmy" && cfg.DateFormat != "mdy" {
		return nil, errors.New("choose a supported text date format")
	}
	valid := func(id int) bool { return id >= 0 && id < len(headers) }
	if !valid(cfg.Entity) || !valid(cfg.Date) || cfg.Time < -1 || (cfg.Time >= 0 && !valid(cfg.Time)) {
		return nil, errors.New("choose valid entity and date columns")
	}
	if cfg.Entity == cfg.Date || cfg.Time == cfg.Entity || cfg.Time == cfg.Date {
		return nil, errors.New("select different columns for entity, date and time")
	}
	if len(cfg.KPIs) == 0 || len(cfg.KPIs) > len(headers) {
		return nil, errors.New("choose at least one KPI column")
	}
	seen := make(map[int]bool)
	for _, id := range cfg.KPIs {
		if !valid(id) || id == cfg.Entity || id == cfg.Date || id == cfg.Time || seen[id] {
			return nil, errors.New("choose distinct KPI columns apart from the entity and date/time mappings")
		}
		seen[id] = true
	}
	selected := make(map[int]bool)
	for _, id := range append([]int{cfg.Entity, cfg.Date, cfg.Time}, cfg.KPIs...) {
		if id >= 0 {
			selected[id] = true
		}
	}
	for _, id := range cfg.ExportColumns {
		if !valid(id) {
			return nil, errors.New("choose valid source columns to export")
		}
		selected[id] = true
	}
	a := &analysis{columnNames: headers, config: cfg, priority: cfg.KPIs[0], headers: []string{"Entity"}}
	if len(cfg.KPIs) > 1 {
		if cfg.PriorityKPI == nil || !seen[*cfg.PriorityKPI] {
			return nil, errors.New("choose one of the selected KPIs as the Priority KPI")
		}
		a.priority = *cfg.PriorityKPI
		a.thresholds = make(map[int]threshold, len(cfg.KPIs))
		for _, input := range cfg.Thresholds {
			if !seen[input.Column] {
				return nil, errors.New("thresholds must belong to the selected KPIs")
			}
			if _, exists := a.thresholds[input.Column]; exists {
				return nil, fmt.Errorf("enter one threshold for %s", headers[input.Column].Name)
			}
			value, ok := number(input.Value)
			if !ok || (input.Operator != "min" && input.Operator != "max") {
				return nil, fmt.Errorf("enter a valid threshold for %s", headers[input.Column].Name)
			}
			a.thresholds[input.Column] = threshold{operator: input.Operator, value: value}
		}
		for _, id := range cfg.KPIs {
			if _, exists := a.thresholds[id]; !exists {
				return nil, fmt.Errorf("enter a threshold for %s", headers[id].Name)
			}
			// The values that qualified the winning row are part of the result.
			selected[id] = true
		}
	}
	if cfg.Mode == "daily" {
		a.headers = append(a.headers, "Group Date")
	}
	a.headers = append(a.headers, "Priority KPI", "Peak Value", "Peak Date", "Peak Timestamp", "Tie Count", "Source Sheet", "Source Row")
	used := make(map[string]bool)
	for _, h := range a.headers {
		used[strings.ToLower(h)] = true
	}
	for _, input := range headers {
		if !cfg.ExportAll && !selected[input.ID] {
			continue
		}
		label := input.Name
		if used[strings.ToLower(label)] {
			label = "Source: " + label
		}
		base := label
		for suffix := 2; used[strings.ToLower(label)]; suffix++ {
			label = fmt.Sprintf("%s (%d)", base, suffix)
		}
		used[strings.ToLower(label)] = true
		a.headers = append(a.headers, label)
		a.exportColumns = append(a.exportColumns, input.ID)
	}
	return a, nil
}

func (a *analysis) addIssue(row int, column, message string) {
	a.summary.IssueCount++
	if len(a.issues) < maxIssueSample {
		a.issues = append(a.issues, issue{row, column, message})
	}
}

func (a *analysis) eligibleValue(row sourceRow) (float64, bool) {
	var priorityValue float64
	valid, passesThresholds := true, true
	for _, id := range a.config.KPIs {
		value, ok := number(cell(row.raw, id))
		if !ok {
			a.summary.InvalidKPIs++
			a.addIssue(row.Number, a.columnNames[id].Name, "Blank or invalid KPI value")
			valid = false
			continue
		}
		if id == a.priority {
			priorityValue = value
		}
		if limit, hasLimit := a.thresholds[id]; hasLimit && !limit.matches(value) {
			passesThresholds = false
		}
	}
	if valid && !passesThresholds {
		a.summary.ThresholdRejectedRows++
	}
	return priorityValue, valid && passesThresholds
}

func runAnalysis(ctx context.Context, input source, cfg settings, progress func(int)) (*analysis, error) {
	zone, err := cfg.zone()
	if err != nil {
		return nil, err
	}
	var a *analysis
	var retainedBytes int
	winners := make(map[group]*peak)
	groups := make(map[group]int)
	var groupOrder []group
	entities := make(map[string]struct{})
	selectedNames := make(map[string]bool, len(cfg.Names))
	for _, name := range cfg.Names {
		selectedNames[strings.TrimSpace(name)] = true
	}
	err = input.table(ctx, cfg.Sheet, true, func(columns []column) error {
		var err error
		a, err = initAnalysis(cfg, columns)
		if a != nil {
			a.input = input
		}
		return err
	}, func(row sourceRow, use1904 bool) error {
		a.summary.SourceRows++
		if a.summary.SourceRows%500 == 0 {
			progress(a.summary.SourceRows)
		}
		entity := strings.TrimSpace(cell(row.Cells, cfg.Entity))
		if cfg.Names != nil && !selectedNames[entity] {
			a.summary.ExcludedRows++
			return nil
		}
		if entity == "" {
			a.summary.ExcludedRows++
			a.addIssue(row.Number, a.columnNames[cfg.Entity].Name, "Missing entity identifier")
			return nil
		}
		date, dateErr := readTimestamp(row, cfg, use1904, zone)
		if dateErr != nil {
			a.summary.ExcludedRows++
			a.addIssue(row.Number, a.columnNames[cfg.Date].Name, dateErr.Error())
			return nil
		}
		if !date.hasTime {
			a.summary.MissingTimes++
			a.addIssue(row.Number, a.columnNames[cfg.Date].Name, "Date available, peak time unavailable for this row")
		}
		entities[entity] = struct{}{}
		day := ""
		if cfg.Mode == "daily" {
			day = date.value.Format(time.DateOnly)
		}
		key := group{entity, day}
		if _, exists := groups[key]; !exists {
			groups[key] = row.Number
			groupOrder = append(groupOrder, key)
			if len(groups) > maxPeaks {
				return fmt.Errorf("more than %d result groups; try All Time or split the file", maxPeaks)
			}
		}
		value, qualifies := a.eligibleValue(row)
		if !qualifies {
			return nil
		}
		previous := winners[key]
		ties := 1
		if previous != nil {
			if value < previous.value {
				return nil
			}
			if value == previous.value {
				previous.ties++
				ties = previous.ties
				newDay := date.value.Format(time.DateOnly)
				oldDay := previous.timestamp.value.Format(time.DateOnly)
				earlier := newDay < oldDay || (newDay == oldDay &&
					date.hasTime && previous.timestamp.hasTime && date.value.Before(previous.timestamp.value))
				if !earlier {
					return nil
				}
			}
			retainedBytes -= previous.bytes
		}
		winner := &peak{key: key, timestamp: date, value: value, ties: ties, row: row.Number}
		for _, idx := range a.exportColumns {
			extra := cell(row.Cells, idx)
			var value any = extra
			if idx != cfg.Entity && idx != cfg.Date && idx != cfg.Time {
				if numeric, ok := number(cell(row.raw, idx)); ok {
					value = numeric
				}
			}
			winner.extra = append(winner.extra, value)
			winner.bytes += len(extra) + 16
		}
		retainedBytes += winner.bytes
		if retainedBytes > maxPeakBytes {
			return errors.New("selected source columns exceed the analysis memory limit; select fewer export columns")
		}
		winners[key] = winner
		return nil
	})
	if err != nil {
		return nil, err
	}
	progress(a.summary.SourceRows)
	a.summary.Entities = len(entities)
	a.summary.Peaks = len(winners)
	a.summary.NoValidPeak = len(groups) - len(winners)
	for _, key := range groupOrder {
		if _, exists := winners[key]; exists {
			continue
		}
		label := key.entity
		if key.day != "" {
			label += " on " + key.day
		}
		a.addIssue(groups[key], a.columnNames[a.priority].Name, "No qualifying row for "+label)
	}
	for _, winner := range winners {
		a.peaks = append(a.peaks, winner)
	}
	slices.SortFunc(a.peaks, func(a, b *peak) int {
		if cmp := strings.Compare(a.key.entity, b.key.entity); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.key.day, b.key.day)
	})
	return a, nil
}

func displayLayouts(withTime bool) map[string]string {
	if withTime {
		return map[string]string{"D-MMM HH:MM": "2-Jan 15:04", "D-MMM-YYYY HH:MM": "2-Jan-2006 15:04"}
	}
	return map[string]string{"DD-MMM": "02-Jan", "DD-MMM-YYYY": "02-Jan-2006", "YYYY-MM-DD": "2006-01-02", "MM/DD/YYYY": "01/02/2006"}
}

func (a *analysis) result(w *peak) []any {
	layout := displayLayouts(a.config.Time >= 0)[a.config.DisplayFormat]
	if layout == "" {
		layout = "02-Jan"
		if a.config.Time >= 0 {
			layout = "2-Jan 15:04"
		}
	}
	dateLayout := strings.Split(layout, " ")[0]
	row := []any{w.key.entity}
	if a.config.Mode == "daily" {
		row = append(row, w.timestamp.value.Format(dateLayout))
	}
	clock := ""
	if w.timestamp.hasTime {
		clock = w.timestamp.value.Format(layout)
	}
	row = append(row, a.columnNames[a.priority].Name, w.value, w.timestamp.value.Format(dateLayout), clock,
		w.ties, a.config.Sheet, w.row)
	for _, field := range w.extra {
		row = append(row, field)
	}
	return row
}
