package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The bridge is a loopback-only server in the hosting adapter. It uses Vercel's
// Blob SDK/OIDC credentials; Go only sees a per-instance random bridge key.
func cloudEnabled() bool { return os.Getenv("PEAK_STORE_BRIDGE") != "" }

var cloudHTTP = &http.Client{Timeout: 90 * time.Second}
var cloudLoadMu sync.Mutex

func cloudRequest(ctx context.Context, method, path string, body io.Reader) (*http.Response, error) {
	endpoint := strings.TrimRight(os.Getenv("PEAK_STORE_BRIDGE"), "/") + "/?path=" + url.QueryEscape(path)
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Authorization", "Bearer "+os.Getenv("PEAK_STORE_KEY"))
	response, err := cloudHTTP.Do(request)
	if err != nil {
		return nil, errors.New("private file storage is unavailable; please try again")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		response.Body.Close()
		if response.StatusCode == 404 {
			return nil, os.ErrNotExist
		}
		return nil, fmt.Errorf("private file storage returned status %d", response.StatusCode)
	}
	return response, nil
}
func cloudJSON(ctx context.Context, path string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	response, err := cloudRequest(ctx, http.MethodPut, path, bytes.NewReader(data))
	if err != nil {
		return err
	}
	return response.Body.Close()
}
func readCloudJSON(ctx context.Context, path string, value any) error {
	response, err := cloudRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	return json.NewDecoder(io.LimitReader(response.Body, 16<<20)).Decode(value)
}
func cloudDownload(ctx context.Context, path, target string, maxBytes int64) error {
	response, err := cloudRequest(ctx, http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	file, err := os.Create(target)
	if err != nil {
		return err
	}
	size, copyErr := io.Copy(file, io.LimitReader(response.Body, maxBytes+1))
	closeErr := file.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if size > maxBytes {
		return errors.New("stored file exceeds the permitted size")
	}
	return nil
}
func cloudUploadFile(ctx context.Context, path, local string) error {
	file, err := os.Open(local)
	if err != nil {
		return err
	}
	defer file.Close()
	response, err := cloudRequest(ctx, http.MethodPut, path, file)
	if err != nil {
		return err
	}
	return response.Body.Close()
}
func validCloudID(id string) bool {
	decoded, err := hex.DecodeString(id)
	return err == nil && len(decoded) == 24
}
func uploadManifestPath(owner, id string) string {
	return "state/" + owner + "/uploads/" + id + ".json"
}
func jobManifestPath(owner, id string) string   { return "state/" + owner + "/jobs/" + id + ".json" }
func jobFilePath(owner, id, name string) string { return "results/" + owner + "/" + id + "/" + name }

type cloudUploadManifest struct {
	ID, Owner, Name, Kind, Path string
	Sheets                      []string
	Expires                     time.Time
}
type cloudJobManifest struct {
	Owner   string    `json:"owner"`
	Expires time.Time `json:"expires"`
	State   jobState  `json:"state"`
	Headers []string  `json:"headers"`
	Summary summary   `json:"summary"`
	Offsets []int64   `json:"offsets"`
}

func (a *app) handleCloudUpload(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name string `json:"name"`
		Path string `json:"pathname"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	if json.NewDecoder(r.Body).Decode(&input) != nil {
		reject(w, 400, "Choose a valid uploaded file.")
		return
	}
	session := owner(r)
	if !validCloudID(session) || !strings.HasPrefix(input.Path, "uploads/"+session+"/") || strings.Contains(input.Path, "..") {
		reject(w, 400, "Upload this file again from the current browser.")
		return
	}
	name := safeName(input.Name)
	kind := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	if kind != "xlsx" && kind != "csv" {
		reject(w, 415, "Choose an .xlsx or .csv file.")
		return
	}
	dir, err := os.MkdirTemp(a.dir, "upload-")
	if err != nil {
		reject(w, 500, "Could not store the upload.")
		return
	}
	keep := false
	defer func() {
		if !keep {
			os.RemoveAll(dir)
		}
	}()
	inputSource := source{path: filepath.Join(dir, "input."+kind), kind: kind, unzipLimit: a.unzipLimit}
	if err := cloudDownload(r.Context(), input.Path, inputSource.path, a.uploadLimit); err != nil {
		reject(w, 422, a.cleanError(err))
		return
	}
	sheets, err := inputSource.sheets()
	if err != nil || kind == "xlsx" && len(sheets) == 0 {
		reject(w, 422, "Could not read this workbook. Choose a valid, unlocked .xlsx file.")
		return
	}
	item := &upload{id: token(), owner: session, name: name, source: inputSource, sheets: sheets, expires: time.Now().Add(a.ttl), cloudPath: input.Path}
	manifest := cloudUploadManifest{ID: item.id, Owner: session, Name: name, Kind: kind, Path: input.Path, Sheets: sheets, Expires: item.expires}
	if err := cloudJSON(r.Context(), uploadManifestPath(session, item.id), manifest); err != nil {
		reject(w, 503, a.cleanError(err))
		return
	}
	a.mu.Lock()
	a.uploads[item.id] = item
	a.mu.Unlock()
	keep = true
	info, _ := os.Stat(inputSource.path)
	respond(w, 201, map[string]any{"id": item.id, "name": name, "sheets": sheets, "bytes": info.Size()})
}
func (a *app) loadCloudUpload(ctx context.Context, session, id string) error {
	if !validCloudID(id) || !validCloudID(session) {
		return os.ErrNotExist
	}
	cloudLoadMu.Lock()
	defer cloudLoadMu.Unlock()
	a.mu.Lock()
	known := a.uploads[id]
	a.mu.Unlock()
	if known != nil && known.owner == session && time.Now().Before(known.expires) {
		return nil
	}
	var m cloudUploadManifest
	if err := readCloudJSON(ctx, uploadManifestPath(session, id), &m); err != nil {
		return err
	}
	if m.ID != id || m.Owner != session || time.Now().After(m.Expires) || (m.Kind != "csv" && m.Kind != "xlsx") || !strings.HasPrefix(m.Path, "uploads/"+session+"/") {
		return os.ErrNotExist
	}
	dir, err := os.MkdirTemp(a.dir, "upload-")
	if err != nil {
		return err
	}
	source := source{path: filepath.Join(dir, "input."+m.Kind), kind: m.Kind, unzipLimit: a.unzipLimit}
	if err := cloudDownload(ctx, m.Path, source.path, a.uploadLimit); err != nil {
		os.RemoveAll(dir)
		return err
	}
	a.mu.Lock()
	a.uploads[id] = &upload{id: id, owner: session, name: m.Name, source: source, sheets: m.Sheets, expires: m.Expires, cloudPath: m.Path}
	a.mu.Unlock()
	return nil
}
func (a *app) persistCloudJob(ctx context.Context, j *job) error {
	a.mu.Lock()
	m := cloudJobManifest{Owner: j.owner, Expires: j.expires, State: j.state, Headers: j.results.headers, Summary: j.results.summary, Offsets: j.results.offsets}
	a.mu.Unlock()
	if m.State.Status == "ready" {
		for _, name := range []string{"peaks.xlsx", "peaks.jsonl"} {
			if err := cloudUploadFile(ctx, jobFilePath(m.Owner, m.State.ID, name), filepath.Join(j.dir, name)); err != nil {
				return err
			}
		}
	}
	return cloudJSON(ctx, jobManifestPath(m.Owner, m.State.ID), m)
}
func (a *app) loadCloudJob(ctx context.Context, session, id string) error {
	if !validCloudID(id) || !validCloudID(session) {
		return os.ErrNotExist
	}
	cloudLoadMu.Lock()
	defer cloudLoadMu.Unlock()
	a.mu.Lock()
	known := a.jobs[id]
	a.mu.Unlock()
	if known != nil && known.owner == session && time.Now().Before(known.expires) {
		return nil
	}
	var m cloudJobManifest
	if err := readCloudJSON(ctx, jobManifestPath(session, id), &m); err != nil {
		return err
	}
	if m.Owner != session || m.State.ID != id || time.Now().After(m.Expires) {
		return os.ErrNotExist
	}
	dir, err := os.MkdirTemp(a.dir, "job-")
	if err != nil {
		return err
	}
	// The workbook is streamed directly from private Blob by the Node adapter.
	if m.State.Status == "ready" {
		if err := cloudDownload(ctx, jobFilePath(session, id, "peaks.jsonl"), filepath.Join(dir, "peaks.jsonl"), 256<<20); err != nil {
			os.RemoveAll(dir)
			return err
		}
	}
	jobCtx, cancel := context.WithCancel(a.ctx)
	j := &job{owner: session, dir: dir, ctx: jobCtx, cancel: cancel, expires: m.Expires, state: m.State, results: publishedResults{headers: m.Headers, summary: m.Summary, offsets: m.Offsets}}
	a.mu.Lock()
	a.jobs[id] = j
	a.mu.Unlock()
	return nil
}
func (a *app) cloudHydrate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !cloudEnabled() {
			next.ServeHTTP(w, r)
			return
		}
		var err error
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) >= 3 && parts[0] == "api" {
			if parts[1] == "uploads" {
				err = a.loadCloudUpload(r.Context(), owner(r), parts[2])
			}
			if parts[1] == "analyses" {
				err = a.loadCloudJob(r.Context(), owner(r), parts[2])
			}
		} else if r.URL.Path == "/api/analyses" && r.Method == http.MethodPost {
			data, readErr := io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
			if readErr != nil {
				reject(w, 400, "Invalid analysis settings.")
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(data))
			var cfg settings
			if json.Unmarshal(data, &cfg) == nil {
				err = a.loadCloudUpload(r.Context(), owner(r), cfg.UploadID)
			}
		}
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				reject(w, 404, "This file or analysis was not found or has expired.")
			} else {
				reject(w, 503, a.cleanError(err))
			}
			return
		}
		next.ServeHTTP(w, r)
	})
}
