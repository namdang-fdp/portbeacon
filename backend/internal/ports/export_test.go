package ports

import (
	"encoding/csv"
	"os"
	"strings"
	"testing"
)

func TestCSVExportQuotesAndPreservesColumns(t *testing.T) {
	path, err := Export(t.TempDir(), "csv", []Listener{{
		Address: "::", Port: 3210,
		Owner: &Owner{Name: "=formula", Directory: "a,b\n\"c\""},
	}})
	if err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(output))).ReadAll()
	if err != nil || len(rows) != 2 || len(rows[1]) != 6 || rows[1][3] != "'=formula" || rows[1][4] != "a,b\n\"c\"" {
		t.Fatalf("unexpected CSV: %v %v", rows, err)
	}
}
