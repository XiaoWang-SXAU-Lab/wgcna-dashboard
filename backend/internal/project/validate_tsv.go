package project

import (
	"bufio"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
)

// validateMatrixTSV checks the structure of a gene-by-sample (expr) or
// sample-by-trait (trait) table before it is committed. The worker would reject
// the same problems later, but only after a run has started and the previous
// results have been invalidated.
func validateMatrixTSV(role, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 64<<20)

	if !sc.Scan() {
		if err := sc.Err(); err != nil {
			return fmt.Errorf("%s: %w", role, err)
		}
		return fmt.Errorf("%s: file is empty", role)
	}
	header := strings.TrimRight(strings.TrimPrefix(sc.Text(), "\ufeff"), "\r")
	cols := strings.Split(header, "\t")
	if len(cols) < 2 {
		return fmt.Errorf("%s: header needs an ID column and at least one sample column", role)
	}
	seenCols := make(map[string]struct{}, len(cols))
	for _, c := range cols[1:] {
		if c == "" {
			return fmt.Errorf("%s: empty sample name in header", role)
		}
		if _, dup := seenCols[c]; dup {
			return fmt.Errorf("%s: duplicate sample name %q", role, c)
		}
		seenCols[c] = struct{}{}
	}

	seenRows := map[string]struct{}{}
	lineNo := 1
	rows := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" {
			continue
		}
		fields := strings.Split(line, "\t")
		if len(fields) != len(cols) {
			return fmt.Errorf("%s: line %d has %d columns, header has %d", role, lineNo, len(fields), len(cols))
		}
		if fields[0] == "" {
			return fmt.Errorf("%s: line %d has an empty ID", role, lineNo)
		}
		if role == "expr" {
			if _, dup := seenRows[fields[0]]; dup {
				return fmt.Errorf("%s: duplicate gene ID %q at line %d", role, fields[0], lineNo)
			}
			seenRows[fields[0]] = struct{}{}
		}
		for j, v := range fields[1:] {
			x, err := strconv.ParseFloat(v, 64)
			if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
				return fmt.Errorf("%s: line %d column %q is not a finite number", role, lineNo, cols[j+1])
			}
		}
		rows++
	}
	if err := sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return fmt.Errorf("%s: a line is longer than 64 MB", role)
		}
		return fmt.Errorf("%s: %w", role, err)
	}
	if rows == 0 {
		return fmt.Errorf("%s: no data rows", role)
	}
	return nil
}
