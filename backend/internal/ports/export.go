package ports

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func Export(directory, format string, rows []Listener) (string, error) {
	if !filepath.IsAbs(directory) || (format != "json" && format != "csv") {
		return "", fmt.Errorf("invalid export location or format")
	}
	stamp := time.Now().Format("20060102-150405")
	file, err := os.CreateTemp(directory, "portbeacon-"+stamp+"-*."+format)
	if err != nil {
		return "", fmt.Errorf("create export: %w", err)
	}
	name := file.Name()

	switch format {
	case "json":
		writer := json.NewEncoder(file)
		writer.SetIndent("", "  ")
		err = writer.Encode(rows)
	case "csv":
		err = writeCSV(file, rows)
	}
	closeErr := file.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(name)
		return "", fmt.Errorf("write export: %w", err)
	}
	return name, nil
}

func writeCSV(file *os.File, rows []Listener) error {
	writer := csv.NewWriter(file)
	if err := writer.Write([]string{"address", "port", "pid", "process", "directory", "memory_bytes"}); err != nil {
		return err
	}
	for _, row := range rows {
		record := []string{spreadsheetCell(row.Address), strconv.FormatUint(uint64(row.Port), 10), strconv.Itoa(int(row.PID)), "", "", ""}
		if row.Owner != nil {
			record[3] = spreadsheetCell(row.Owner.Name)
			record[4] = spreadsheetCell(row.Owner.Directory)
			record[5] = strconv.FormatUint(row.Owner.Memory, 10)
		}
		if err := writer.Write(record); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

func spreadsheetCell(value string) string {
	if strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") ||
		strings.HasPrefix(value, "=") || strings.HasPrefix(value, "+") || strings.HasPrefix(value, "-") || strings.HasPrefix(value, "@") {
		return "'" + value
	}
	return value
}
