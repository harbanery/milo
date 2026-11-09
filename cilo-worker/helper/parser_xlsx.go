package helper

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ParseXLSX extracts text from every sheet of an XLSX workbook: cells in a row
// are joined with " | ", rows with "\n" (SPEC section 5). Each sheet is
// prefixed with a "[sheet: Name]" marker for context. Note: legacy binary
// .xls is not a zip container and cannot be read by excelize — such documents
// fail with the open error and are marked failed.
func ParseXLSX(data []byte) (string, error) {
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return "", fmt.Errorf("open spreadsheet: %w", err)
	}
	defer file.Close()

	var lines []string
	for _, sheet := range file.GetSheetList() {
		lines = append(lines, fmt.Sprintf("[sheet: %s]", sheet))

		rows, err := file.GetRows(sheet)
		if err != nil {
			return "", fmt.Errorf("read sheet %q: %w", sheet, err)
		}
		for _, row := range rows {
			cells := make([]string, 0, len(row))
			empty := true
			for _, cell := range row {
				cell = strings.TrimSpace(cell)
				if cell != "" {
					empty = false
				}
				cells = append(cells, cell)
			}
			if empty {
				continue
			}
			lines = append(lines, strings.Join(cells, " | "))
		}
	}

	result := strings.Join(lines, "\n")
	if strings.TrimSpace(result) == "" {
		return "", fmt.Errorf("spreadsheet: no readable content found")
	}
	return result, nil
}
