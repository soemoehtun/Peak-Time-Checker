package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCloudUploadAndResultsSurviveInstanceReplacement(t *testing.T) {
	session := strings.Repeat("a", 48)
	sourcePath := "uploads/" + session + "/source.csv"
	objects := map[string][]byte{sourcePath: []byte("Name,Date,KPI\n001,2026-06-07,10\n001,2026-06-07,20\nB,2026-06-07,30\n")}
	var mu sync.Mutex
	bridge := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			w.WriteHeader(403)
			return
		}
		path := r.URL.Query().Get("path")
		mu.Lock()
		defer mu.Unlock()
		if r.Method == http.MethodPut {
			data, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
				w.WriteHeader(500)
				return
			}
			objects[path] = data
			w.WriteHeader(200)
			return
		}
		data, ok := objects[path]
		if !ok {
			w.WriteHeader(404)
			return
		}
		w.Write(data)
	}))
	defer bridge.Close()
	t.Setenv("PEAK_STORE_BRIDGE", bridge.URL)
	t.Setenv("PEAK_STORE_KEY", "test-key")
	makeApp := func() *app {
		a, err := newApp(2, 30<<20, 128<<20, 2*time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	request := func(a *app, method, path string, body any, owner string) *httptest.ResponseRecorder {
		data, _ := json.Marshal(body)
		req := httptest.NewRequest(method, path, bytes.NewReader(data))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(&http.Cookie{Name: sessionCookie, Value: owner})
		response := httptest.NewRecorder()
		a.routes(nil).ServeHTTP(response, req)
		return response
	}
	first := makeApp()
	response := request(first, "POST", "/api/uploads", map[string]string{"name": "source.csv", "pathname": sourcePath}, session)
	if response.Code != 201 {
		t.Fatalf("upload failed: %d %s", response.Code, response.Body.String())
	}
	var uploaded struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &uploaded); err != nil {
		t.Fatal(err)
	}
	first.close() // Remove all process memory and local input files.
	second := makeApp()
	cfg := settings{UploadID: uploaded.ID, Entity: 0, Date: 1, Time: -1, KPIs: []int{2}, Mode: "daily", DateFormat: "iso", Timezone: "UTC"}
	response = request(second, "POST", "/api/analyses", cfg, session)
	if response.Code != 202 {
		t.Fatalf("analysis failed: %d %s", response.Code, response.Body.String())
	}
	var state jobState
	if err := json.Unmarshal(response.Body.Bytes(), &state); err != nil {
		t.Fatal(err)
	}
	if state.Status != "ready" || state.Summary == nil || state.Summary.Peaks != 2 {
		t.Fatalf("wrong analysis result: %+v", state)
	}
	mu.Lock()
	xlsx := objects[jobFilePath(session, state.ID, "peaks.xlsx")]
	mu.Unlock()
	if len(xlsx) < 2 || string(xlsx[:2]) != "PK" {
		t.Fatal("workbook was not persisted")
	}
	second.close() // A third instance must serve results from private storage.
	third := makeApp()
	defer third.close()
	response = request(third, "GET", "/api/analyses/"+state.ID+"/results", nil, session)
	if response.Code != 200 {
		t.Fatalf("cold results failed: %d %s", response.Code, response.Body.String())
	}
	var results struct {
		Rows [][]any `json:"rows"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &results); err != nil {
		t.Fatal(err)
	}
	if len(results.Rows) != 2 {
		t.Fatal("published rows were not restored", results.Rows)
	}
	response = request(third, "GET", "/api/uploads/"+uploaded.ID+"/preview?sheet=", nil, session)
	if response.Code != 200 {
		t.Fatalf("cold preview failed: %s", response.Body.String())
	}
	response = request(third, "GET", "/api/analyses/"+state.ID+"/results", nil, strings.Repeat("b", 48))
	if response.Code != 404 {
		t.Fatal("another session accessed private results", response.Code)
	}
	// Restored files are temporary and still cleaned with the app lifecycle.
	third.mu.Lock()
	path := third.uploads[uploaded.ID].source.path
	third.mu.Unlock()
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
