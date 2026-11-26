package main

import (
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

func (a *app) handleNames(w http.ResponseWriter, r *http.Request) {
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
	q := r.URL.Query()
	id, err := strconv.Atoi(q.Get("column"))
	if err != nil || !item.hasSheet(q.Get("sheet")) {
		reject(w, http.StatusBadRequest, "Choose a valid worksheet and name column.")
		return
	}
	values := make(map[string]bool)
	err = item.source.table(r.Context(), q.Get("sheet"), false, func(columns []column) error {
		if id < 0 || id >= len(columns) {
			return errors.New("choose a valid name column")
		}
		return nil
	}, func(row sourceRow, _ bool) error {
		value := strings.TrimSpace(cell(row.Cells, id))
		if value != "" {
			values[value] = true
		}
		if len(values) > maxPeaks {
			return errors.New("too many distinct names; split the file into smaller worksheets")
		}
		return nil
	})
	if err != nil {
		reject(w, http.StatusUnprocessableEntity, a.cleanError(err))
		return
	}
	names := make([]string, 0, len(values))
	for value := range values {
		names = append(names, value)
	}
	slices.Sort(names)
	respond(w, http.StatusOK, map[string]any{"names": names})
}
