package api

import (
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestLooksLikePlantRegMapFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	good := write("regulation_merged_Bna.txt", "TF1\tregulates\tG1\tBrassica napus\tmotif, motif_CE\n")
	if ok, err := looksLikePlantRegMapFile(good); err != nil || !ok {
		t.Fatalf("PlantRegMap file not detected: ok=%v err=%v", ok, err)
	}
	if ok, err := looksLikePlantRegMapFile(write("four.txt", "TF1\tregulates\tG1\tBrassica napus\n")); err != nil || ok {
		t.Fatalf("4-column file detected as PlantRegMap: ok=%v err=%v", ok, err)
	}
	if ok, err := looksLikePlantRegMapFile(write("verb.txt", "TF1\tactivates\tG1\tBrassica napus\tmotif\n")); err != nil || ok {
		t.Fatalf("non-regulates verb detected as PlantRegMap: ok=%v err=%v", ok, err)
	}
	if ok, err := looksLikePlantRegMapFile(write("tsv.txt", "tf_id\ttf_symbol\ttarget_id\ttarget_symbol\tevidence_type\n")); err != nil || ok {
		t.Fatalf("ReguTrace TSV detected as PlantRegMap: ok=%v err=%v", ok, err)
	}

	gzPath := filepath.Join(dir, "regulation_merged_Bna.txt.gz")
	f, err := os.Create(gzPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := gzip.NewWriter(f)
	_, _ = zw.Write([]byte("TF1\tregulates\tG2\tBrassica napus\tmotif\n"))
	_ = zw.Close()
	_ = f.Close()
	if ok, err := looksLikePlantRegMapFile(gzPath); err != nil || !ok {
		t.Fatalf("gzipped PlantRegMap file not detected: ok=%v err=%v", ok, err)
	}
}
