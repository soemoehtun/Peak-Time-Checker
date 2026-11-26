package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	sessionCookie = "peak_session"
	maxUploads    = 24
	maxJobs       = 24
)

type upload struct {
	id, owner, name string
	cloudPath       string
	source          source
	sheets          []string
	expires         time.Time
	inUse           int
	peakMu          sync.Mutex
	peakKey         string
	peakRows        map[int]bool
}

type jobState struct {
	ID            string   `json:"id"`
	Status        string   `json:"status"`
	RowsProcessed int      `json:"rowsProcessed"`
	Summary       *summary `json:"summary,omitempty"`
	Error         string   `json:"error,omitempty"`
}

type job struct {
	owner, dir string
	input      *upload
	config     settings
	ctx        context.Context
	cancel     context.CancelFunc
	expires    time.Time
	state      jobState
	results    publishedResults
}

func (j *job) active() bool {
	switch j.state.Status {
	case "queued", "analyzing", "writing":
		return true
	default:
		return false
	}
}

type app struct {
	ctx         context.Context
	cancel      context.CancelFunc
	dir         string
	uploadLimit int64
	unzipLimit  int64
	ttl         time.Duration
	mu          sync.Mutex
	uploads     map[string]*upload
	jobs        map[string]*job
	queue       chan *job
	workers     sync.WaitGroup
	cloudSlots  chan struct{}
}

func newApp(workers int, uploadLimit, unzipLimit int64, ttl time.Duration) (*app, error) {
	dir, err := os.MkdirTemp("", "peak-time-")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &app{
		ctx: ctx, cancel: cancel, dir: dir, ttl: ttl,
		uploadLimit: uploadLimit, unzipLimit: unzipLimit,
		uploads: make(map[string]*upload), jobs: make(map[string]*job),
		queue: make(chan *job, maxJobs), cloudSlots: make(chan struct{}, workers),
	}
	for range workers {
		a.workers.Go(a.worker)
	}
	a.workers.Go(a.sweep)
	return a, nil
}

func (a *app) close() {
	a.cancel()
	a.workers.Wait()
	if err := os.RemoveAll(a.dir); err != nil {
		log.Printf("temporary files cleanup: %v", err)
	}
}

func (a *app) sweep() {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case now := <-tick.C:
			a.mu.Lock()
			var remove []string
			for id, item := range a.uploads {
				if now.After(item.expires) && item.inUse == 0 {
					remove = append(remove, filepath.Dir(item.source.path))
					delete(a.uploads, id)
				}
			}
			for id, item := range a.jobs {
				if now.After(item.expires) {
					if item.active() {
						item.cancel()
					} else {
						remove = append(remove, item.dir)
						delete(a.jobs, id)
					}
				}
			}
			a.mu.Unlock()
			for _, dir := range remove {
				if err := os.RemoveAll(dir); err != nil {
					log.Printf("expired files cleanup: %v", err)
				}
			}
		}
	}
}

func token() string {
	var buf [24]byte
	rand.Read(buf[:])
	return hex.EncodeToString(buf[:])
}

func owner(r *http.Request) string {
	cookie, err := r.Cookie(sessionCookie)
	if err != nil || len(cookie.Value) != 48 {
		return ""
	}
	if _, err := hex.DecodeString(cookie.Value); err != nil {
		return ""
	}
	return cookie.Value
}

func (a *app) session(w http.ResponseWriter, r *http.Request) string {
	id := owner(r)
	if id == "" {
		id = token()
	}
	http.SetCookie(w, &http.Cookie{
		Name: sessionCookie, Value: id, Path: "/api", HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: r.TLS != nil, MaxAge: int((2 * a.ttl).Seconds()),
	})
	return id
}

func respond(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		log.Printf("write HTTP response: %v", err)
	}
}

func reject(w http.ResponseWriter, code int, message string) {
	respond(w, code, map[string]string{"error": message})
}

func (a *app) routes(static http.Handler) http.Handler {
	api := http.NewServeMux()
	api.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		respond(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	api.HandleFunc("POST /api/uploads", a.handleUpload)
	api.HandleFunc("GET /api/uploads/{id}/preview", a.handleSourcePreview)
	api.HandleFunc("GET /api/uploads/{id}/names", a.handleNames)
	api.HandleFunc("POST /api/uploads/{id}/table", a.handleRawTable)
	api.HandleFunc("POST /api/analyses/{id}/table", a.handlePeakTable)
	api.HandleFunc("POST /api/analyses", a.handleStart)
	api.HandleFunc("GET /api/analyses/{id}", a.handleStatus)
	api.HandleFunc("DELETE /api/analyses/{id}", a.handleCancel)
	api.HandleFunc("GET /api/analyses/{id}/results", a.handleResults)
	api.HandleFunc("GET /api/analyses/{id}/download/{format}", a.handleDownload)
	mux := http.NewServeMux()
	mux.Handle("/api/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		a.cloudHydrate(api).ServeHTTP(w, r)
	}))
	if static != nil {
		mux.Handle("/", static)
	}
	return mux
}

func safeName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(r rune) rune {
		if r < ' ' || r == 0x7f {
			return -1
		}
		return r
	}, name)
	if name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}

func (a *app) handleUpload(w http.ResponseWriter, r *http.Request) {
	if cloudEnabled() {
		a.handleCloudUpload(w, r)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, a.uploadLimit+(1<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		reject(w, http.StatusBadRequest, "Select an Excel or CSV file to upload.")
		return
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "file" {
		reject(w, http.StatusBadRequest, "The upload must contain a file field.")
		return
	}
	defer r.Body.Close()
	name := safeName(part.FileName())
	kind := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	if kind != "csv" && kind != "xlsx" {
		reject(w, http.StatusUnsupportedMediaType, "Choose an .xlsx or .csv file.")
		return
	}
	dir, err := os.MkdirTemp(a.dir, "upload-")
	if err != nil {
		reject(w, http.StatusInternalServerError, "Could not create temporary upload storage.")
		return
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	source := source{path: filepath.Join(dir, "input."+kind), kind: kind, unzipLimit: a.unzipLimit}
	file, err := os.Create(source.path)
	if err != nil {
		reject(w, http.StatusInternalServerError, "Could not store the upload.")
		return
	}
	written, copyErr := io.Copy(file, io.LimitReader(part, a.uploadLimit+1))
	closeErr := file.Close()
	var bodyLimit *http.MaxBytesError
	if written > a.uploadLimit || errors.As(copyErr, &bodyLimit) {
		reject(w, http.StatusRequestEntityTooLarge, fmt.Sprintf("The file exceeds the %d MB upload limit.", a.uploadLimit>>20))
		return
	}
	if copyErr != nil || closeErr != nil || written == 0 {
		reject(w, http.StatusBadRequest, "The uploaded file was empty or could not be read.")
		return
	}
	sheets, err := source.sheets()
	if err != nil || (kind == "xlsx" && len(sheets) == 0) {
		reject(w, http.StatusUnprocessableEntity, "Could not read this workbook. Check that it is a valid, unlocked .xlsx file within the workbook size limit.")
		return
	}
	item := &upload{id: token(), name: name, owner: a.session(w, r), source: source, sheets: sheets, expires: time.Now().Add(a.ttl)}
	a.mu.Lock()
	if len(a.uploads) >= maxUploads {
		a.mu.Unlock()
		reject(w, http.StatusServiceUnavailable, "Upload storage is full. Try again after older files expire.")
		return
	}
	a.uploads[item.id] = item
	a.mu.Unlock()
	keep = true
	respond(w, http.StatusCreated, map[string]any{"id": item.id, "name": name, "sheets": sheets, "bytes": written})
}

func (item *upload) hasSheet(sheet string) bool {
	if item.source.kind == "csv" {
		return sheet == ""
	}
	for _, name := range item.sheets {
		if name == sheet {
			return true
		}
	}
	return false
}

func pagination(r *http.Request) (offset, limit int) {
	offset, _ = strconv.Atoi(r.URL.Query().Get("offset"))
	limit, _ = strconv.Atoi(r.URL.Query().Get("limit"))
	if limit <= 0 {
		limit = 25
	}
	return min(max(0, offset), maxRows), min(100, limit)
}

type dateSample struct {
	Row   int    `json:"row"`
	Value string `json:"value,omitempty"`
	Issue string `json:"issue,omitempty"`
}

func (a *app) handleSourcePreview(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	item := a.uploads[r.PathValue("id")]
	if item == nil || item.owner != owner(r) || time.Now().After(item.expires) {
		a.mu.Unlock()
		reject(w, http.StatusNotFound, "This upload was not found or has expired.")
		return
	}
	item.inUse++
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		item.inUse--
		a.mu.Unlock()
	}()
	q := r.URL.Query()
	sheet := q.Get("sheet")
	if !item.hasSheet(sheet) {
		reject(w, http.StatusBadRequest, "Choose an available worksheet.")
		return
	}
	offset, limit := pagination(r)
	rows := make([]sourceRow, 0, limit)
	var columns []column
	var count int
	samples := make([]dateSample, 0, 3)
	dateID, dateErr := strconv.Atoi(q.Get("date"))
	cfg := settings{Date: dateID, Time: -1, DateFormat: q.Get("dateFormat"), Timezone: q.Get("timezone")}
	zone, zoneErr := cfg.zone()
	if clock, clockErr := strconv.Atoi(q.Get("time")); clockErr == nil {
		cfg.Time = clock
	}
	sample := dateErr == nil && zoneErr == nil
	err := item.source.table(r.Context(), sheet, sample, func(header []column) error {
		columns = header
		sample = sample && cfg.Date >= 0 && cfg.Date < len(header) && cfg.Time < len(header)
		return nil
	}, func(row sourceRow, use1904 bool) error {
		count++
		if count <= offset {
			return nil
		}
		if count > offset+limit {
			return stopRows
		}
		if sample && len(samples) < 3 {
			parsed, err := readTimestamp(row, cfg, use1904, zone)
			value := dateSample{Row: row.Number}
			switch {
			case err != nil:
				value.Issue = err.Error()
			case !parsed.hasTime:
				value.Value = parsed.value.Format(time.DateOnly) + " (date only)"
			default:
				value.Value = parsed.value.Format(time.RFC3339Nano)
			}
			samples = append(samples, value)
		}
		rows = append(rows, row)
		return nil
	})
	if err != nil {
		reject(w, http.StatusUnprocessableEntity, a.cleanError(err))
		return
	}
	respond(w, http.StatusOK, map[string]any{
		"columns": columns, "rows": rows, "hasMore": count > offset+limit, "dateSamples": samples,
	})
}

func (a *app) cleanError(err error) string {
	message := strings.ReplaceAll(err.Error(), a.dir, "temporary storage")
	runes := []rune(message)
	return string(runes[:min(250, len(runes))])
}

func (a *app) handleStart(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var cfg settings
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&cfg) != nil || decoder.Decode(new(any)) != io.EOF {
		reject(w, http.StatusBadRequest, "Invalid analysis settings.")
		return
	}
	if _, err := cfg.zone(); err != nil {
		reject(w, http.StatusBadRequest, err.Error())
		return
	}
	a.mu.Lock()
	item := a.uploads[cfg.UploadID]
	if item == nil || item.owner != owner(r) || time.Now().After(item.expires) {
		a.mu.Unlock()
		reject(w, http.StatusNotFound, "This upload was not found or has expired.")
		return
	}
	if !item.hasSheet(cfg.Sheet) {
		a.mu.Unlock()
		reject(w, http.StatusBadRequest, "Choose an available worksheet.")
		return
	}
	if len(a.jobs) >= maxJobs {
		a.mu.Unlock()
		reject(w, http.StatusServiceUnavailable, "The analysis queue is full. Try again shortly.")
		return
	}
	dir, err := os.MkdirTemp(a.dir, "job-")
	if err != nil {
		a.mu.Unlock()
		reject(w, http.StatusInternalServerError, "Could not start the analysis.")
		return
	}
	ctx, cancel := context.WithCancel(a.ctx)
	state := jobState{ID: token(), Status: "queued"}
	j := &job{owner: item.owner, dir: dir, input: item, config: cfg, ctx: ctx, cancel: cancel, state: state, expires: time.Now().Add(a.ttl)}
	a.jobs[state.ID] = j
	item.inUse++
	if cloudEnabled() {
		select {
		case a.cloudSlots <- struct{}{}:
		default:
			delete(a.jobs, state.ID)
			item.inUse--
			a.mu.Unlock()
			cancel()
			os.RemoveAll(dir)
			reject(w, http.StatusServiceUnavailable, "Processing is busy. Try again shortly.")
			return
		}
		a.mu.Unlock()
		defer func() { <-a.cloudSlots }()
		stop := context.AfterFunc(r.Context(), cancel)
		defer stop()
		// Cloud work stays inside the request lifetime; completed files and job
		// metadata are published before replying, so any instance can serve them.
		a.process(j)
		if err := a.persistCloudJob(r.Context(), j); err != nil {
			reject(w, 503, a.cleanError(err))
			return
		}
		respond(w, http.StatusAccepted, j.state)
		return
	}
	// The number of registered jobs cannot exceed the queue capacity.
	a.queue <- j
	a.mu.Unlock()
	respond(w, http.StatusAccepted, state)
}

func (a *app) lookupJob(r *http.Request) *job {
	j := a.jobs[r.PathValue("id")]
	if j == nil || j.owner != owner(r) || time.Now().After(j.expires) {
		return nil
	}
	return j
}

func (a *app) handleStatus(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	j := a.lookupJob(r)
	if j == nil {
		a.mu.Unlock()
		reject(w, http.StatusNotFound, "This analysis was not found or has expired.")
		return
	}
	state := j.state
	a.mu.Unlock()
	respond(w, http.StatusOK, state)
}

func (a *app) handleCancel(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	j := a.lookupJob(r)
	if j == nil {
		a.mu.Unlock()
		reject(w, http.StatusNotFound, "This analysis was not found or has expired.")
		return
	}
	j.cancel()
	a.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (a *app) worker() {
	for {
		select {
		case <-a.ctx.Done():
			return
		case j := <-a.queue:
			a.process(j)
		}
	}
}

func (a *app) process(j *job) {
	a.mu.Lock()
	j.state.Status = "analyzing"
	a.mu.Unlock()
	var results publishedResults
	extracted, err := runAnalysis(j.ctx, j.input.source, j.config, func(n int) {
		a.mu.Lock()
		j.state.RowsProcessed = n
		a.mu.Unlock()
	})
	if err == nil {
		a.mu.Lock()
		j.state.Status = "writing"
		a.mu.Unlock()
		results, err = writeOutputs(j.ctx, j.dir, extracted)
	}
	a.mu.Lock()
	switch {
	case j.ctx.Err() != nil:
		j.state.Status = "cancelled"
	case err != nil:
		j.state.Status = "failed"
		j.state.Error = a.cleanError(err)
	default:
		j.state.Status = "ready"
		j.results = results
		j.state.Summary = &j.results.summary
	}
	ready := j.state.Status == "ready"
	j.expires = time.Now().Add(a.ttl)
	j.input.inUse--
	j.cancel()
	a.mu.Unlock()
	if !ready {
		os.RemoveAll(j.dir)
	}
}

func (a *app) openResult(w http.ResponseWriter, r *http.Request, name string) (*os.File, publishedResults) {
	a.mu.Lock()
	j := a.lookupJob(r)
	if j == nil {
		a.mu.Unlock()
		reject(w, http.StatusNotFound, "This analysis was not found or has expired.")
		return nil, publishedResults{}
	}
	if j.state.Status != "ready" {
		a.mu.Unlock()
		reject(w, http.StatusConflict, "The analysis has not finished.")
		return nil, publishedResults{}
	}
	file, err := os.Open(filepath.Join(j.dir, name))
	results := j.results
	a.mu.Unlock()
	if err != nil {
		reject(w, http.StatusInternalServerError, "The result file could not be opened.")
		return nil, publishedResults{}
	}
	return file, results
}

func (a *app) handleResults(w http.ResponseWriter, r *http.Request) {
	file, result := a.openResult(w, r, "peaks.jsonl")
	if file == nil {
		return
	}
	defer file.Close()
	offset, limit := pagination(r)
	rows := make([]json.RawMessage, 0, limit)
	if offset < len(result.offsets) {
		if _, err := file.Seek(result.offsets[offset], io.SeekStart); err != nil {
			reject(w, http.StatusInternalServerError, "Could not read the requested page.")
			return
		}
		decoder := json.NewDecoder(bufio.NewReader(file))
		for idx := offset; idx < min(offset+limit, len(result.offsets)); idx++ {
			var row json.RawMessage
			if err := decoder.Decode(&row); err != nil {
				reject(w, http.StatusInternalServerError, "Could not read the requested page.")
				return
			}
			rows = append(rows, row)
		}
	}
	respond(w, http.StatusOK, map[string]any{
		"headers": result.headers, "rows": rows, "total": len(result.offsets),
		"hasMore": offset+limit < len(result.offsets),
	})
}

func (a *app) handleDownload(w http.ResponseWriter, r *http.Request) {
	format := r.PathValue("format")
	var contentType string
	switch format {
	case "xlsx":
		contentType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	default:
		reject(w, http.StatusBadRequest, "Only XLSX export is supported.")
		return
	}
	file, _ := a.openResult(w, r, "peaks."+format)
	if file == nil {
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		reject(w, http.StatusInternalServerError, "Could not read the exported file.")
		return
	}
	requested := []rune(strings.TrimSpace(safeName(r.URL.Query().Get("filename"))))
	base := string(requested[:min(160, len(requested))])
	if ext := filepath.Ext(base); strings.EqualFold(ext, ".xlsx") || strings.EqualFold(ext, ".csv") {
		base = strings.TrimSuffix(base, ext)
	}
	if base == "" {
		base = "Peak_Values"
	}
	name := base + "." + format
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	http.ServeContent(w, r, name, info.ModTime(), file)
}
