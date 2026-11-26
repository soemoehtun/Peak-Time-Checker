package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

const (
	maxColumns = 512
	maxRows    = 500_000
)

var stopRows = errors.New("stop scanning")

type column struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

type sourceRow struct {
	Number int      `json:"number"`
	Cells  []string `json:"cells"`
	raw    []string
}

type source struct {
	path       string
	kind       string
	unzipLimit int64
}

func (s source) workbook() (*excelize.File, error) {
	return excelize.OpenFile(s.path, excelize.Options{
		UnzipSizeLimit:    s.unzipLimit,
		UnzipXMLSizeLimit: min(s.unzipLimit, 8<<20),
		TmpDir:            filepath.Dir(s.path),
	})
}

func csvReader(file io.Reader) *csv.Reader {
	buffered := bufio.NewReader(file)
	if prefix, _ := buffered.Peek(3); string(prefix) == "\uFEFF" {
		buffered.Discard(3)
	}
	reader := csv.NewReader(buffered)
	reader.FieldsPerRecord = -1
	return reader
}

func (s source) sheets() ([]string, error) {
	if s.kind == "csv" {
		return []string{}, nil
	}
	book, err := s.workbook()
	if err != nil {
		return nil, err
	}
	defer book.Close()
	return book.GetSheetList(), nil
}

func (s source) scan(ctx context.Context, sheet string, rawValues bool, visit func(sourceRow, bool) error) error {
	var count int
	consume := func(row sourceRow, use1904 bool) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if len(row.Cells) > maxColumns || len(row.raw) > maxColumns {
			return fmt.Errorf("the worksheet exceeds the %d column limit", maxColumns)
		}
		count++
		if count > maxRows+1 {
			return fmt.Errorf("the worksheet exceeds the %d row limit", maxRows)
		}
		return visit(row, use1904)
	}
	if s.kind == "csv" {
		file, err := os.Open(s.path)
		if err != nil {
			return err
		}
		defer file.Close()
		reader := csvReader(file)
		for {
			cells, err := reader.Read()
			if errors.Is(err, io.EOF) {
				return nil
			}
			if err != nil {
				return err
			}
			line, _ := reader.FieldPos(0)
			if err := consume(sourceRow{Number: line, Cells: cells, raw: cells}, false); err != nil {
				return err
			}
		}
	}

	book, err := s.workbook()
	if err != nil {
		return err
	}
	defer book.Close()
	props, err := book.GetWorkbookProps()
	if err != nil {
		return err
	}
	use1904 := props.Date1904 != nil && *props.Date1904
	rows, err := book.Rows(sheet)
	if err != nil {
		return err
	}
	defer rows.Close()
	var rawRows *excelize.Rows
	if rawValues {
		rawRows, err = book.Rows(sheet)
		if err != nil {
			return err
		}
		defer rawRows.Close()
	}
	for number := 1; rows.Next(); number++ {
		cells, err := rows.Columns()
		if err != nil {
			return err
		}
		row := sourceRow{Number: number, Cells: cells}
		if rawRows != nil {
			// A second cursor preserves formatting in source exports while supplying
			// exact serial dates and numeric values to the calculation.
			if !rawRows.Next() {
				return fmt.Errorf("could not read the raw values in row %d", number)
			}
			row.raw, err = rawRows.Columns(excelize.Options{RawCellValue: true})
			if err != nil {
				return err
			}
		}
		if err := consume(row, use1904); err != nil {
			return err
		}
	}
	if rawRows != nil && rawRows.Error() != nil {
		return rawRows.Error()
	}
	return rows.Error()
}

func (s source) table(ctx context.Context, sheet string, rawValues bool, header func([]column) error, row func(sourceRow, bool) error) error {
	found := false
	err := s.scan(ctx, sheet, rawValues, func(item sourceRow, use1904 bool) error {
		empty := true
		for _, value := range item.Cells {
			if strings.TrimSpace(value) != "" {
				empty = false
				break
			}
		}
		if empty {
			return nil
		}
		if found {
			return row(item, use1904)
		}
		found = true
		columns := make([]column, len(item.Cells))
		for idx, value := range item.Cells {
			name := strings.TrimSpace(value)
			if name == "" {
				name = fmt.Sprintf("Column %d", idx+1)
			}
			columns[idx] = column{ID: idx, Name: name}
		}
		return header(columns)
	})
	if errors.Is(err, stopRows) {
		return nil
	}
	if err == nil && !found {
		return errors.New("the file or worksheet is empty")
	}
	return err
}

func cell(cells []string, idx int) string {
	if idx >= 0 && idx < len(cells) {
		return cells[idx]
	}
	return ""
}
