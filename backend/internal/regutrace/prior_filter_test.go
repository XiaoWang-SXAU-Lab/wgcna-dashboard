package regutrace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyPriorUnifiedFilterThresholdsClustersNonspecific(t *testing.T) {
	header := "tf_id\ttf_symbol\ttarget_id\ttarget_symbol\tevidence_type\tevidence_level\tmethod\tsource\tpmid\tcondition\tpromoter_start\tpromoter_end\tmotif_id\thit_start\thit_end\tstrand\tscore\tp_value\tnotes"
	row := func(tf, target, motif, hs, he, p string) string {
		return strings.Join([]string{tf, tf, target, target, "prediction_motif", "D", "JASPAR", "", "", "heat", "101", "1100", motif, hs, he, "+", "5.0", p, ""}, "\t")
	}
	rows := []string{header,
		// TF1 -> g1 via M1: two independent sites p<=1e-5 -> keep
		row("TF1", "g1", "M1", "10", "17", "1e-6"),
		row("TF1", "g1", "M1", "18", "25", "1e-5"),
		// TF1 -> g2 via M1: overlapping sites -> independent count 1 < k=2 -> drop
		row("TF1", "g2", "M1", "10", "17", "1e-5"),
		row("TF1", "g2", "M1", "15", "22", "5e-6"),
		// TF2 -> g1 via M2: single site p<=1e-4, k=1 -> keep, but TF2 clusters with TF1 (J=1) and only TF1 rep is written
		row("TF2", "g1", "M2", "10", "17", "1e-5"),
		// TF9 has 6/50 targets (12% > 10%) -> nonspecific, excluded entirely
		row("TF9", "g1", "M2", "10", "17", "1e-6"),
		row("TF9", "g2", "M2", "10", "17", "1e-6"),
		row("TF9", "g3", "M2", "10", "17", "1e-6"),
		row("TF9", "g4", "M2", "10", "17", "1e-6"),
		row("TF9", "g5", "M2", "10", "17", "1e-6"),
		row("TF9", "g6", "M2", "10", "17", "1e-6"),
	}
	dir := t.TempDir()
	input := filepath.Join(dir, "evidence.tsv")
	if err := os.WriteFile(input, []byte(strings.Join(rows, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	thresholds := map[string]priorThreshold{
		"M1": {T: 1e-5, K: 2},
		"M2": {T: 1e-4, K: 1},
	}
	var out strings.Builder
	kept, err := applyPriorUnifiedFilter(input, &out, priorFilterSpec{
		allowed:          func(string) bool { return true },
		testable:         func(string) bool { return true },
		thresholds:       thresholds,
		totalGenes:       50,
		jaccard:          0.95,
		nonspecificRatio: 0.10,
	})
	if err != nil {
		t.Fatalf("filter: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 3 || kept != 2 {
		t.Fatalf("expected header + 2 rows (kept=2), got lines=%d kept=%d:\n%s", len(lines), kept, out.String())
	}
	for _, l := range lines[1:] {
		f := strings.Split(l, "\t")
		if f[0] != "TF1" || f[12] != "M1" || f[2] != "g1" {
			t.Fatalf("unexpected kept row: %s", l)
		}
	}
}
