package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestValidateInputAcceptsGoodFiles(t *testing.T) {
	dir := t.TempDir()
	expr := writeTemp(t, dir, "expr.tsv", "ID\tS1\tS2\tS3\nG1\t10\t20\t30\nG2\t1\t2\t3\n")
	if err := validateInput(dir, "expr", expr, nil, true); err != nil {
		t.Fatalf("good expr rejected: %v", err)
	}
	trait := writeTemp(t, dir, "trait.tsv", "sample\tht\nS1\t1.5\nS2\t2.5\nS3\t3\n")
	inputs := map[string]Artifact{"expr": {Path: "expr.tsv"}}
	if err := validateInput(dir, "trait", trait, inputs, true); err != nil {
		t.Fatalf("good trait rejected: %v", err)
	}
}

func TestValidateInputRejectsProblems(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name, role, body, want string
	}{
		{"empty", "expr", "", "为空"},
		{"gzip", "expr", "\x1f\x8b\x08\x00", "gzip"},
		{"binary", "expr", "ID\tS1\tS2\x00\nG1\t1\t2\n", "二进制"},
		{"na value", "expr", "ID\tS1\tS2\nG1\tNA\t2\nG2\t1\t2\n", "NA"},
		{"non-numeric", "expr", "ID\tS1\tS2\nG1\tabc\t2\nG2\t1\t2\n", "不是数字"},
		{"duplicate gene", "expr", "ID\tS1\tS2\nG1\t1\t2\nG1\t1\t2\n", "重复"},
		{"duplicate sample", "expr", "ID\tS1\tS1\nG1\t1\t2\nG2\t1\t2\n", "样本名重复"},
		{"trait NA", "trait", "sample\tht\nS1\tNA\nS2\t2\n", "缺失"},
		{"trait non-numeric", "trait", "sample\tht\nS1\tx\nS2\t2\n", "不是数字"},
		{"sample_info no id", "sample_info", "name\tgroup\nS1\ta\n", "sample_id"},
		{"annotation no gene id", "annotation", "name\tsymbol\nG1\tX\n", "基因 ID"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := writeTemp(t, dir, c.name+".tsv", c.body)
			err := validateInput(dir, c.role, p, nil, true)
			if err == nil {
				t.Fatalf("expected rejection containing %q", c.want)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Fatalf("message %q does not mention %q", err.Error(), c.want)
			}
		})
	}
}

func TestValidateInputSampleMismatch(t *testing.T) {
	dir := t.TempDir()
	writeTemp(t, dir, "expr.tsv", "ID\tS1\tS2\tS3\nG1\t1\t2\t3\nG2\t1\t2\t3\n")
	inputs := map[string]Artifact{"expr": {Path: "expr.tsv"}}
	trait := writeTemp(t, dir, "trait.tsv", "sample\tht\nS1\t1\nS2\t2\nS9\t3\n")
	err := validateInput(dir, "trait", trait, inputs, true)
	if err == nil || !strings.Contains(err.Error(), "S9") {
		t.Fatalf("expected sample mismatch naming S9, got %v", err)
	}
	if err := validateInput(dir, "trait", trait, inputs, false); err != nil {
		t.Fatalf("bundled import must skip cross-file sample check, got %v", err)
	}
}
