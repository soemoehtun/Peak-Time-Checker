package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/xuri/excelize/v2"
)

type publishedResults struct {
	headers []string
	summary summary
	offsets []int64
}

func writeOutputs(ctx context.Context, dir string, a *analysis) (publishedResults, error) {
	var output publishedResults
	book, err := resultsWorkbook(ctx, dir, a)
	if err != nil {
		return output, err
	}
	defer book.Close()
	heading, err := book.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#176941"}, Pattern: 1},
	})
	if err != nil {
		return output, err
	}
	main, err := book.NewStreamWriter("Peak Results")
	if err != nil {
		return output, err
	}
	numberFormat := "#,##0.###############"
	numberStyle, err := book.NewStyle(&excelize.Style{CustomNumFmt: &numberFormat})
	if err != nil {
		return output, err
	}
	percentStyle, err := book.NewStyle(&excelize.Style{NumFmt: 10})
	if err != nil {
		return output, err
	}
	jsonFile, err := os.Create(filepath.Join(dir, "peaks.jsonl"))
	if err != nil {
		return output, err
	}
	defer jsonFile.Close()
	jsonOut := bufio.NewWriter(jsonFile)
	// The XLSX contains the winning source rows without analysis metadata.
	firstSource := len(a.headers) - len(a.exportColumns)
	header := make([]any, len(a.exportColumns))
	for idx, label := range a.headers[firstSource:] {
		header[idx] = excelize.Cell{StyleID: heading, Value: label}
	}
	if err := main.SetRow("A1", header); err != nil {
		return output, err
	}
	var offset int64
	offsets := make([]int64, 0, len(a.peaks))
	for idx, winner := range a.peaks {
		if err := ctx.Err(); err != nil {
			return output, err
		}
		values := a.result(winner)
		excelValues := append([]any(nil), values[firstSource:]...)
		for col := firstSource; col < len(values); col++ {
			if _, numeric := values[col].(float64); numeric {
				style := numberStyle
				if strings.Contains(a.headers[col], "%") {
					style = percentStyle
				}
				excelValues[col-firstSource] = excelize.Cell{StyleID: style, Value: values[col]}
			}
		}
		if err := main.SetRow(fmt.Sprintf("A%d", idx+2), excelValues); err != nil {
			return output, err
		}
		record, err := json.Marshal(values)
		if err != nil {
			return output, err
		}
		if _, err := jsonOut.Write(record); err != nil {
			return output, err
		}
		if err := jsonOut.WriteByte('\n'); err != nil {
			return output, err
		}
		offsets = append(offsets, offset)
		offset += int64(len(record)) + 1
	}
	if err := main.Flush(); err != nil {
		return output, err
	}
	if err := jsonOut.Flush(); err != nil {
		return output, err
	}
	if err := jsonFile.Close(); err != nil {
		return output, err
	}
	if err := ctx.Err(); err != nil {
		return output, err
	}
	if err := writeRawData(ctx, book, a); err != nil {
		return output, err
	}
	if err := book.SaveAs(filepath.Join(dir, "peaks.xlsx")); err != nil {
		return output, err
	}
	return publishedResults{headers: a.headers, summary: a.summary, offsets: offsets}, nil
}

func addSheet(book *excelize.File, name string, rows [][]any) error {
	if _, err := book.NewSheet(name); err != nil {
		return err
	}
	for idx, values := range rows {
		if err := book.SetSheetRow(name, fmt.Sprintf("A%d", idx+1), &values); err != nil {
			return err
		}
	}
	return nil
}

// Start XLSX exports from the source workbook so the selected worksheet's cells,
// types, number formats, styles and layout are retained instead of reconstructed.
func resultsWorkbook(ctx context.Context, dir string, a *analysis) (*excelize.File, error) {
	if a.input.kind != "xlsx" {
		book := excelize.NewFile(excelize.Options{TmpDir: dir})
		if err := book.SetSheetName("Sheet1", "Peak Results"); err != nil {
			book.Close()
			return nil, err
		}
		return book, nil
	}
	book, err := a.input.workbook()
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			book.Close()
		}
	}()
	for _, sheet := range book.GetSheetList() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if sheet != a.config.Sheet {
			if err := book.DeleteSheet(sheet); err != nil {
				return nil, err
			}
		}
	}
	if err := book.SetSheetName(a.config.Sheet, "Raw Data"); err != nil {
		return nil, err
	}
	if _, err := book.NewSheet("Peak Results"); err != nil {
		return nil, err
	}
	if err := book.MoveSheet("Peak Results", "Raw Data"); err != nil {
		return nil, err
	}
	if err := book.SetSheetVisible("Raw Data", true); err != nil {
		return nil, err
	}
	book.SetActiveSheet(0)
	keep = true
	return book, nil
}

func writeRawData(ctx context.Context, book *excelize.File, a *analysis) error {
	// The XLSX worksheet is already present with its source cells untouched.
	if a.input.kind == "xlsx" {
		return ctx.Err()
	}
	if _, err := book.NewSheet("Raw Data"); err != nil {
		return err
	}
	stream, err := book.NewStreamWriter("Raw Data")
	if err != nil {
		return err
	}
	// CSV has no cell styles or native types: retain every parsed field as text,
	// including numeric-looking strings, percentages, leading zeros and errors.
	rowNumber := 0
	err = a.input.scan(ctx, a.config.Sheet, false, func(row sourceRow, _ bool) error {
		rowNumber++
		values := make([]any, len(row.Cells))
		for col, value := range row.Cells {
			values[col] = value
		}
		return stream.SetRow(fmt.Sprintf("A%d", rowNumber), values)
	})
	if err != nil {
		return err
	}
	return stream.Flush()
}
