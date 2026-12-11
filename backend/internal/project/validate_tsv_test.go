package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTSV(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "x.tsv")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestValidateMatrixTSV(t *testing.T) {
	cases := []struct {
		name, role, content string
		wantErr             string
	}{
		{"valid expr", "expr", "ID\ts1\ts2\ng1\t1.5\t2\ng2\t0\t3\n", ""},
		{"bom and crlf accepted", "expr", "\ufeffID\ts1\ts2\r\ng1\t1\t2\r\n", ""},
		{"ragged row", "expr", "ID\ts1\ts2\ng1\t1\n", "columns"},
		{"duplicate gene", "expr", "ID\ts1\ng1\t1\ng1\t2\n", "duplicate gene"},
		{"nan value", "expr", "ID\ts1\ng1\tNaN\n", "finite number"},
		{"inf value", "trait", "sample\tt1\ns1\tInf\n", "finite number"},
		{"text value", "trait", "sample\tt1\ns1\tabc\n", "finite number"},
		{"duplicate sample", "expr", "ID\ts1\ts1\ng1\t1\t2\n", "duplicate sample"},
		{"empty file", "expr", "", "empty"},
		{"no data rows", "trait", "sample\tt1\n", "no data rows"},
		{"single column header", "expr", "ID\ng1\n", "header"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := validateMatrixTSV(c.role, writeTSV(t, c.content))
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("want error containing %q, got %v", c.wantErr, err)
			}
		})
	}
}
