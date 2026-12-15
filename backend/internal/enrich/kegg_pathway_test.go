package enrich

import "testing"

func TestPathwayIDDetection(t *testing.T) {
	if !isPathwayID("ko00230") || isPathwayID("K14400") || isPathwayID("ko0023") {
		t.Fatal("pathway ID detection wrong")
	}
}

func TestPathwayTableEnrichment(t *testing.T) {
	src := []byte("gene_id\tko_id\tpathway_name\n" +
		"g1\tko00230\tPurine metabolism\n" +
		"g2\tko00230\tPurine metabolism\n" +
		"g3\tko00230\tPurine metabolism\n" +
		"g4\tko00230\tPurine metabolism\n" +
		"g5\tko04016\tMAPK signaling\n" +
		"g6\tko04016\tMAPK signaling\n" +
		"g7\tko04016\tMAPK signaling\n" +
		"g8\tko04016\tMAPK signaling\n" +
		"g9\tko00500\tStarch and sucrose\n" +
		"g10\tko00500\tStarch and sucrose\n")
	bg, ok, err := pathwayBackground(src)
	if err != nil || !ok {
		t.Fatalf("pathway table not recognized: ok=%v err=%v", ok, err)
	}
	if len(bg.Universe) != 10 {
		t.Fatalf("universe should be all genes in the table, got %d", len(bg.Universe))
	}
	if bg.TermName["ko00230"] != "Purine metabolism" {
		t.Fatalf("pathway name not kept: %q", bg.TermName["ko00230"])
	}
	rows := Run([]string{"g1", "g2", "g3", "g4"}, bg, 1, 0)
	if len(rows) == 0 || rows[0].ID != "ko00230" {
		t.Fatalf("expected purine pathway first, got %+v", rows)
	}
}

func TestKOTableStillUsesKOPath(t *testing.T) {
	src := []byte("gene_id\tko_id\ng1\tK14400\n")
	if _, ok, _ := pathwayBackground(src); ok {
		t.Fatal("KO-number table must not be treated as pathway table")
	}
}
