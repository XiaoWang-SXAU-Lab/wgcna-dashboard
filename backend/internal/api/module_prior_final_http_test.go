package api

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// This test drives the real project HTTP handler + module-prior decomposition
// against a synthetic FINAL relations fixture via a tiny fake `regutrace`
// sidecar. The real Phase 1 DB / binary acceptance is separate; this locks the
// dashboard-side contract: default layer, explicit extended layer + warning,
// excluded aggregation, coverage, row/edge fields, and rejection of legacy raw
// pairs unless explicitly opted in.

const fakePriorCLISource = `package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "missing command")
		os.Exit(2)
	}
	switch args[0] {
	case "validate-db":
		db := ""
		for i := 1; i+1 < len(args); i++ {
			if args[i] == "--db" {
				db = args[i+1]
			}
		}
		if db == "" {
			fmt.Fprintln(os.Stderr, "missing --db")
			os.Exit(2)
		}
		if _, err := os.Stat(db); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	case "module-prior":
		opts := map[string]string{}
		extended := false
		for i := 1; i < len(args); i++ {
			switch {
			case args[i] == "--include-extended":
				extended = true
			case args[i] == "--require-relations":
				// accepted; this fake serves only final/legacy fixtures
			case strings.HasPrefix(args[i], "--") && i+1 < len(args):
				opts[args[i]] = args[i+1]
				i++
			}
		}
		db, out := opts["--db"], opts["--out"]
		if db == "" || out == "" {
			fmt.Fprintln(os.Stderr, "missing --db/--out")
			os.Exit(2)
		}
		data, err := os.ReadFile(db)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		name := "default.json"
		if bytes.Contains(data, []byte("LEGACY_DB")) {
			name = "legacy.json"
		} else if extended {
			name = "extended.json"
		}
		fixture := filepath.Join(os.Getenv("WGCNA_MODULE_PRIOR_FAKE_DIR"), name)
		body, err := os.ReadFile(fixture)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := os.WriteFile(out, body, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	default:
		fmt.Fprintf(os.Stderr, "unsupported command %q\n", args[0])
		os.Exit(2)
	}
}
`

func buildFakePriorCLI(t *testing.T) string {
	t.Helper()
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not available to build the fake prior sidecar")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "main.go")
	if err := os.WriteFile(src, []byte(fakePriorCLISource), 0o600); err != nil {
		t.Fatal(err)
	}
	name := "fake-regutrace"
	if strings.Contains(strings.ToLower(os.Getenv("OS")), "windows") || filepath.Separator == '\\' {
		name += ".exe"
	}
	bin := filepath.Join(dir, name)
	cmd := exec.Command(goBin, "build", "-o", bin, src)
	cmd.Env = os.Environ()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake prior CLI: %v\n%s", err, out)
	}
	return bin
}

// Schema-exact fixture: 260 TFs / 237,311 pairs default, 365 / 447,311 extended,
// excluded breakdown from DEFAULT-SCHEME §2; 26-column relation rows plus edges.
const fakeDefaultPriorJSON = `{
  "rows": [
    {"tf_id":"TF1","tf_symbol":"TF1","family":"MYB","module_targets":2,"background_targets":3,"n_sites":4,"best_p":1e-6,"evidence_levels":"D","expected_targets":1.5,"fold_enrichment":1.3333,"enrichment_p":0.0004,"fdr":0.02,"mapping_statuses":["strict_rbh"],"motif_group":"PWM-aaaaaaaaaaaaaaaa","shared_group_tfs":1,
     "motif_id":"MA1","motif_name":"MYB motif","best_score":9.5,"motif_threshold_t":0.0001,"mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"high","confidence_label":"high","stat_weight":2.5,"n_supporting_motifs":1,"target_fraction":0.001,"truncated":false,"n_targets_before_cap":3,"broad":false,"cluster_id":"","is_representative":true,"excluded_reason":null},
    {"tf_id":"TF2","tf_symbol":"TF2","family":"bHLH","module_targets":1,"background_targets":2,"n_sites":3,"best_p":2e-5,"evidence_levels":"D","expected_targets":1.0,"fold_enrichment":1.0,"enrichment_p":0.4,"fdr":0.4,"mapping_statuses":["strict_rbh"],"motif_group":"PWM-bbbbbbbbbbbbbbbb","shared_group_tfs":1,
     "motif_id":"MA2","motif_name":"bHLH motif","best_score":7.5,"motif_threshold_t":0.0001,"mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"medium","confidence_label":"medium","stat_weight":0.7,"n_supporting_motifs":2,"target_fraction":0.003,"truncated":false,"n_targets_before_cap":2,"broad":false,"cluster_id":"","is_representative":true,"excluded_reason":null}
  ],
  "edges": [
    {"tf_id":"TF1","tf_symbol":"TF1","family":"MYB","target_id":"G1","target_symbol":"GENE1","motif_id":"MA1","motif_name":"MYB motif","evidence_level":"D","mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"high","confidence_label":"high","stat_weight":2.5,"n_sites":4,"n_supporting_motifs":1,"best_p":1e-6,"best_score":9.5,"motif_threshold_t":0.0001,"target_fraction":0.001,"truncated":false,"n_targets_before_cap":3,"target_rank":1},
    {"tf_id":"TF1","tf_symbol":"TF1","family":"MYB","target_id":"G2","target_symbol":"GENE2","motif_id":"MA1","motif_name":"MYB motif","evidence_level":"D","mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"medium","confidence_label":"medium","stat_weight":1.2,"n_sites":2,"n_supporting_motifs":1,"best_p":5e-5,"best_score":8,"motif_threshold_t":0.0001,"target_fraction":0.001,"truncated":false,"n_targets_before_cap":3,"target_rank":2},
    {"tf_id":"TF2","tf_symbol":"TF2","family":"bHLH","target_id":"G1","target_symbol":"GENE1","motif_id":"MA2","motif_name":"bHLH motif","evidence_level":"D","mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"medium","confidence_label":"medium","stat_weight":0.7,"n_sites":3,"n_supporting_motifs":2,"best_p":2e-5,"best_score":7.5,"motif_threshold_t":0.0001,"target_fraction":0.003,"truncated":false,"n_targets_before_cap":2,"target_rank":1}
  ],
  "gene_count": 3,
  "requested_gene_count": 3,
  "universe_size": 4,
  "requested_universe_size": 4,
  "tested_tfs": 2,
  "enrichment_available": true,
  "correlation_available": false,
  "provenance": {"schema_version":"regutrace-tf-target-relations-v1","site_count_mode":"independent","mapping_mode":"strict"},
  "warnings": ["Exploratory one-sided Fisher test with BH across all TFs having background targets, including zero module overlaps."],
  "prior_layer": "default",
  "include_extended": false,
  "layer": {"key":"default","tf_count":260,"pair_count":237311,"promoter_upstream":500,"promoter_downstream":100,"alpha":0.05,"max_target_fraction":0.02,"target_cap":2000,"min_sites":2,"mapping_policy":"strict_rbh","rules_version":"default-scheme-2026-12-17","method_version":"v1","target_fraction_denominator":101040},
  "layer_counts": {"default":{"tf_count":260,"pair_count":237311},"extended":{"tf_count":365,"pair_count":447311}},
  "excluded": {"overbroad":21,"broad":105,"cluster_nonrepresentative":25,"no_target":56,"no_motif":5301,"ambiguous":191,"tied":69,"in_default":260,"in_extended":365},
  "catalogue_available": true,
  "catalogue_tf_count": 6028
}`

const fakeExtendedPriorJSON = `{
  "rows": [
    {"tf_id":"TF1","tf_symbol":"TF1","family":"MYB","module_targets":2,"background_targets":3,"n_sites":4,"best_p":1e-6,"evidence_levels":"D","expected_targets":1.5,"fold_enrichment":1.3333,"enrichment_p":0.0004,"fdr":0.02,"mapping_statuses":["strict_rbh"],"motif_group":"PWM-aaaaaaaaaaaaaaaa","shared_group_tfs":1,
     "motif_id":"MA1","motif_name":"MYB motif","best_score":9.5,"motif_threshold_t":0.0001,"mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"high","confidence_label":"high","stat_weight":2.5,"n_supporting_motifs":1,"target_fraction":0.001,"truncated":false,"n_targets_before_cap":3,"broad":false,"cluster_id":"","is_representative":true,"excluded_reason":null},
    {"tf_id":"TF2","tf_symbol":"TF2","family":"bHLH","module_targets":1,"background_targets":2,"n_sites":3,"best_p":2e-5,"evidence_levels":"D","expected_targets":1.0,"fold_enrichment":1.0,"enrichment_p":0.4,"fdr":0.4,"mapping_statuses":["strict_rbh"],"motif_group":"PWM-bbbbbbbbbbbbbbbb","shared_group_tfs":1,
     "motif_id":"MA2","motif_name":"bHLH motif","best_score":7.5,"motif_threshold_t":0.0001,"mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"medium","confidence_label":"medium","stat_weight":0.7,"n_supporting_motifs":2,"target_fraction":0.003,"truncated":false,"n_targets_before_cap":2,"broad":false,"cluster_id":"","is_representative":true,"excluded_reason":null},
    {"tf_id":"TF3","tf_symbol":"TF3","family":"ERF","module_targets":1,"background_targets":50,"n_sites":3,"best_p":4e-5,"evidence_levels":"D","expected_targets":1.0,"fold_enrichment":1.0,"enrichment_p":0.35,"fdr":0.35,"mapping_statuses":["strict_rbh"],"motif_group":"PWM-cccccccccccccccc","shared_group_tfs":1,
     "motif_id":"MA3","motif_name":"ERF motif","best_score":6.5,"motif_threshold_t":0.0001,"mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"medium","confidence_label":"medium","stat_weight":1.1,"n_supporting_motifs":1,"target_fraction":0.05,"truncated":false,"n_targets_before_cap":50,"broad":true,"cluster_id":"","is_representative":true,"excluded_reason":null}
  ],
  "edges": [
    {"tf_id":"TF1","tf_symbol":"TF1","family":"MYB","target_id":"G1","target_symbol":"GENE1","motif_id":"MA1","motif_name":"MYB motif","evidence_level":"D","mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"high","confidence_label":"high","stat_weight":2.5,"n_sites":4,"n_supporting_motifs":1,"best_p":1e-6,"best_score":9.5,"motif_threshold_t":0.0001,"target_fraction":0.001,"truncated":false,"n_targets_before_cap":3,"target_rank":1},
    {"tf_id":"TF1","tf_symbol":"TF1","family":"MYB","target_id":"G2","target_symbol":"GENE2","motif_id":"MA1","motif_name":"MYB motif","evidence_level":"D","mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"medium","confidence_label":"medium","stat_weight":1.2,"n_sites":2,"n_supporting_motifs":1,"best_p":5e-5,"best_score":8,"motif_threshold_t":0.0001,"target_fraction":0.001,"truncated":false,"n_targets_before_cap":3,"target_rank":2},
    {"tf_id":"TF2","tf_symbol":"TF2","family":"bHLH","target_id":"G1","target_symbol":"GENE1","motif_id":"MA2","motif_name":"bHLH motif","evidence_level":"D","mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"medium","confidence_label":"medium","stat_weight":0.7,"n_sites":3,"n_supporting_motifs":2,"best_p":2e-5,"best_score":7.5,"motif_threshold_t":0.0001,"target_fraction":0.003,"truncated":false,"n_targets_before_cap":2,"target_rank":1},
    {"tf_id":"TF3","tf_symbol":"TF3","family":"ERF","target_id":"G2","target_symbol":"GENE2","motif_id":"MA3","motif_name":"ERF motif","evidence_level":"D","mapping_status":"strict_rbh","mapping_tier":"high","site_tier":"medium","confidence_label":"low","stat_weight":1.1,"n_sites":3,"n_supporting_motifs":1,"best_p":4e-5,"best_score":6.5,"motif_threshold_t":0.0001,"target_fraction":0.05,"truncated":false,"n_targets_before_cap":50,"target_rank":1}
  ],
  "gene_count": 3,
  "requested_gene_count": 3,
  "universe_size": 4,
  "requested_universe_size": 4,
  "tested_tfs": 3,
  "enrichment_available": true,
  "correlation_available": false,
  "provenance": {"schema_version":"regutrace-tf-target-relations-v1","site_count_mode":"independent","mapping_mode":"strict"},
  "warnings": ["Exploratory one-sided Fisher test with BH across all TFs having background targets, including zero module overlaps."],
  "prior_layer": "extended",
  "include_extended": true,
  "layer": {"key":"extended","tf_count":365,"pair_count":447311,"promoter_upstream":500,"promoter_downstream":100,"alpha":0.05,"max_target_fraction":0.1,"target_cap":2000,"min_sites":2,"mapping_policy":"strict_rbh","rules_version":"default-scheme-2026-12-17","method_version":"v1","target_fraction_denominator":101040},
  "layer_counts": {"default":{"tf_count":260,"pair_count":237311},"extended":{"tf_count":365,"pair_count":447311}},
  "excluded": {"overbroad":21,"broad":105,"cluster_nonrepresentative":25,"no_target":56,"no_motif":5301,"ambiguous":191,"tied":69,"in_default":260,"in_extended":365},
  "catalogue_available": true,
  "catalogue_tf_count": 6028
}`

const fakeLegacyPriorJSON = `{
  "rows": [
    {"tf_id":"TF1","tf_symbol":"TF1","module_targets":2,"background_targets":3,"n_sites":5,"best_p":1e-6,"evidence_levels":"D","expected_targets":1.5,"fold_enrichment":1.3333,"enrichment_p":0.0004,"fdr":0.02,"mapping_statuses":["strict_rbh"],"motif_group":"PWM-aaaaaaaaaaaaaaaa","shared_group_tfs":1},
    {"tf_id":"TF2","tf_symbol":"TF2","module_targets":1,"background_targets":2,"n_sites":5,"best_p":2e-5,"evidence_levels":"D","expected_targets":1.0,"fold_enrichment":1.0,"enrichment_p":0.4,"fdr":0.4,"mapping_statuses":["strict_rbh"],"motif_group":"PWM-bbbbbbbbbbbbbbbb","shared_group_tfs":1}
  ],
  "gene_count": 3,
  "requested_gene_count": 3,
  "universe_size": 4,
  "requested_universe_size": 4,
  "tested_tfs": 2,
  "enrichment_available": false,
  "correlation_available": false,
  "provenance": {"schema_version":"3"},
  "warnings": ["Legacy prior has no scanned-promoter universe: enrichment/FDR disabled; counts only."],
  "prior_layer": "legacy",
  "include_extended": false
}`

func projectUploadBytes(t *testing.T, mux *http.ServeMux, id, role, filename string, data []byte) projectReply {
	t.Helper()
	var b bytes.Buffer
	writer := multipart.NewWriter(&b)
	f, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.Write(data)
	_ = writer.Close()
	r := httptest.NewRequest("POST", "/api/projects/"+id+"/inputs/"+role, &b)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("upload %s: %d %s", role, w.Code, w.Body.String())
	}
	var out projectReply
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func setupPriorModuleProject(t *testing.T, mux *http.ServeMux, h *ProjectHandler, dbBytes []byte, name string) (string, *projectSession) {
	t.Helper()
	created := projectJSON(t, mux, "POST", "/api/projects", map[string]string{"parent": t.TempDir(), "name": name}, 201)
	id := created.State.ID
	session := h.sessions[id]
	projectUpload(t, mux, id, "expr", "gene\ts1\ts2\nTF1\t1\t2\nG1\t2\t3\nG2\t3\t4\nG3\t4\t5\n")
	projectUploadBytes(t, mux, id, "tf_target", "tf_target_relations.db", dbBytes)
	snap := session.p.Snapshot()
	draft := map[string]json.RawMessage{"filter": json.RawMessage(`{}`), "soft_threshold": json.RawMessage(`{}`), "network": json.RawMessage(`{"power":6}`), "module_trait": json.RawMessage(`{}`)}
	if _, err := session.p.Save(snap.Revision, draft, json.RawMessage(`{}`), snap.Question); err != nil {
		t.Fatal(err)
	}
	worker, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"filter", "soft_threshold", "network", "module_trait"} {
		if err := session.p.Run(context.Background(), step, worker, t.TempDir(), 1); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	return id, session
}

func postModulePrior(t *testing.T, mux *http.ServeMux, id string, body map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", "/api/projects/"+id+"/tf-target/upstream", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

func TestModulePriorFinalLayerHTTPAcceptance(t *testing.T) {
	fixtureDir := t.TempDir()
	for name, body := range map[string]string{
		"default.json":  fakeDefaultPriorJSON,
		"extended.json": fakeExtendedPriorJSON,
		"legacy.json":   fakeLegacyPriorJSON,
	} {
		if err := os.WriteFile(filepath.Join(fixtureDir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	bin := buildFakePriorCLI(t)
	t.Setenv("WGCNA_REGUTRACE", bin)
	t.Setenv("WGCNA_MODULE_PRIOR_FAKE_DIR", fixtureDir)
	t.Setenv("PROJECT_MODULE_PRIOR_FIXTURE", "1")
	worker, _ := os.Executable()
	h, mux := projectHarness(t, worker, t.TempDir())

	finalDB := append([]byte("SQLite format 3\x00FINAL_RELATIONS_DB"), make([]byte, 100)...)
	id, _ := setupPriorModuleProject(t, mux, h, finalDB, "final prior acceptance")

	// ---- Default layer: final default table, 260 TFs / 237,311 pairs. ----
	w := postModulePrior(t, mux, id, map[string]any{"module": "blue", "genes": []string{"ALIEN"}})
	if w.Code != http.StatusOK {
		t.Fatalf("default prior: %d %s", w.Code, w.Body.String())
	}
	var def modulePriorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &def); err != nil {
		t.Fatal(err)
	}
	if def.PriorLayer != "default" || def.IncludeExtended {
		t.Fatalf("default layer = %q include_extended=%v", def.PriorLayer, def.IncludeExtended)
	}
	if def.Layer == nil || def.Layer.TFCount != 260 || def.Layer.PairCount != 237311 {
		t.Fatalf("default layer counts = %+v", def.Layer)
	}
	if def.Layer.PromoterUpstream == nil || *def.Layer.PromoterUpstream != 500 || def.Layer.PromoterDownstream == nil || *def.Layer.PromoterDownstream != 100 {
		t.Fatalf("default window = %+v", def.Layer)
	}
	if def.Layer.Alpha == nil || *def.Layer.Alpha != 0.05 || def.Layer.MaxTargetFraction == nil || *def.Layer.MaxTargetFraction != 0.02 || def.Layer.TargetCap == nil || *def.Layer.TargetCap != 2000 {
		t.Fatalf("default rules = %+v", def.Layer)
	}
	if def.LayerCounts["default"].TFCount != 260 || def.LayerCounts["default"].PairCount != 237311 {
		t.Fatalf("default layer_counts = %+v", def.LayerCounts)
	}
	if def.LayerCounts["extended"].TFCount != 365 || def.LayerCounts["extended"].PairCount != 447311 {
		t.Fatalf("extended layer_counts = %+v", def.LayerCounts)
	}
	if !def.CatalogueAvailable || def.CatalogueTFCount != 6028 || def.Excluded == nil {
		t.Fatalf("catalogue = available %v count %d excluded %v", def.CatalogueAvailable, def.CatalogueTFCount, def.Excluded)
	}
	for key, want := range map[string]int{"overbroad": 21, "broad": 105, "cluster_nonrepresentative": 25, "no_target": 56, "no_motif": 5301, "ambiguous": 191, "tied": 69, "in_default": 260, "in_extended": 365} {
		if def.Excluded[key] != want {
			t.Fatalf("excluded[%s] = %d, want %d (all=%v)", key, def.Excluded[key], want, def.Excluded)
		}
	}
	if !def.EnrichmentAvailable || def.GeneCount != 3 || def.RequestedGeneCount != 3 || def.UniverseSize != 4 || def.RequestedUniverseSize != 4 || def.TestedTFs != 2 {
		t.Fatalf("coverage counts = %+v", def)
	}
	if def.ModuleCoverage == nil || def.ModuleCoverage.ModuleGenes != 3 || def.ModuleCoverage.CoveredGenes != 2 || def.ModuleCoverage.ScannedModuleGenes != 3 {
		t.Fatalf("module coverage = %+v", def.ModuleCoverage)
	}
	if len(def.Rows) != 2 {
		t.Fatalf("default rows = %d, want 2 (extended TF3 must not leak)", len(def.Rows))
	}
	// Default layer invariants: no broad/overbroad/non-representative/exploratory/low.
	for _, row := range def.Rows {
		if row.TFID == "TF3" {
			t.Fatal("extended-only TF3 leaked into the default rows")
		}
		if row.Broad == nil || *row.Broad {
			t.Fatalf("%s: broad flag missing/true in default: %+v", row.TFID, row.Broad)
		}
		if row.IsRepresentative == nil || !*row.IsRepresentative {
			t.Fatalf("%s: non-representative in default", row.TFID)
		}
		if row.ConfidenceLabel != "high" && row.ConfidenceLabel != "medium" {
			t.Fatalf("%s: default confidence_label = %q", row.TFID, row.ConfidenceLabel)
		}
		if row.MappingStatus != "strict_rbh" {
			t.Fatalf("%s: default mapping_status = %q", row.TFID, row.MappingStatus)
		}
		if row.TargetFraction == nil || *row.TargetFraction > 0.02 {
			t.Fatalf("%s: target_fraction = %v exceeds default 2%%", row.TFID, row.TargetFraction)
		}
		if row.ConfidenceLabel == "" || row.StatWeight == nil || row.MotifID == "" || row.MotifName == "" || row.MotifThresholdT == nil || row.SiteTier == "" || row.MappingTier == "" || row.NTargetsBeforeCap == nil || row.Truncated == nil || row.NSupportingMotifs == nil {
			t.Fatalf("%s: new default row fields missing: %+v", row.TFID, row)
		}
	}
	tf1 := def.Rows[0]
	if tf1.TFID != "TF1" || tf1.ConfidenceLabel != "high" || tf1.StatWeight == nil || *tf1.StatWeight != 2.5 || tf1.NSites != 4 ||
		tf1.TargetFraction == nil || *tf1.TargetFraction != 0.001 || tf1.Truncated == nil || *tf1.Truncated || tf1.Broad == nil || *tf1.Broad ||
		tf1.IsRepresentative == nil || !*tf1.IsRepresentative || tf1.Family != "MYB" || tf1.MotifID != "MA1" || tf1.MotifName != "MYB motif" ||
		tf1.BestScore == nil || *tf1.BestScore != 9.5 || tf1.MotifThresholdT == nil || *tf1.MotifThresholdT != 1e-4 ||
		tf1.MappingTier != "high" || tf1.SiteTier != "high" || tf1.NSupportingMotifs == nil || *tf1.NSupportingMotifs != 1 ||
		tf1.NTargetsBeforeCap == nil || *tf1.NTargetsBeforeCap != 3 || tf1.ExcludedReason != nil {
		t.Fatalf("TF1 row fields = %+v", tf1)
	}
	if !tf1.TFInNetwork || tf1.ModuleCorrelation == nil || *tf1.ModuleCorrelation != 0.8 {
		t.Fatalf("TF1 network/expression evidence = in_network %v corr %v", tf1.TFInNetwork, tf1.ModuleCorrelation)
	}
	if def.Rows[1].ConfidenceLabel != "medium" || def.Rows[1].SiteTier != "medium" || def.Rows[1].MappingTier != "high" {
		t.Fatalf("TF2 tiers = %+v", def.Rows[1])
	}
	if def.Edges == nil || len(*def.Edges) != 3 {
		t.Fatalf("default edges = %v", def.Edges)
	}
	moduleTargets := map[string]bool{"TF1": true, "G1": true, "G2": true}
	for _, edge := range *def.Edges {
		if edge.TFID == "TF3" {
			t.Fatal("extended-only TF3 edge leaked into default")
		}
		if !moduleTargets[edge.TargetID] {
			t.Fatalf("edge target %q is not in the module", edge.TargetID)
		}
		if edge.ConfidenceLabel != "high" && edge.ConfidenceLabel != "medium" {
			t.Fatalf("edge confidence_label = %q", edge.ConfidenceLabel)
		}
		if edge.TargetFraction == nil || *edge.TargetFraction > 0.02 {
			t.Fatalf("edge target_fraction = %v exceeds default 2%%", edge.TargetFraction)
		}
		if edge.MotifID == "" || edge.EvidenceLevel != "D" || edge.MappingStatus != "strict_rbh" || edge.BestP == nil || edge.MotifThresholdT == nil || edge.TargetRank == nil {
			t.Fatalf("edge fields missing: %+v", edge)
		}
	}
	first := (*def.Edges)[0]
	if first.TFID != "TF1" || first.TargetID != "G1" || first.TargetSymbol != "GENE1" || first.ConfidenceLabel != "high" || first.StatWeight != 2.5 || first.NSites != 4 || first.TargetFraction == nil || *first.TargetFraction != 0.001 || first.Truncated || first.EvidenceLevel != "D" {
		t.Fatalf("first edge = %+v", first)
	}
	for _, warning := range def.Warnings {
		if strings.Contains(warning, "EXTENDED") {
			t.Fatalf("extended warning leaked into default warnings: %v", def.Warnings)
		}
	}
	if def.Provenance["prior_layer"] != "default" || def.Provenance["include_extended"] != "false" || def.Provenance["promoter_window"] != "TSS -500/+100" || def.Provenance["prior_sha256"] == "" || def.Provenance["module"] != "blue" {
		t.Fatalf("default provenance = %v", def.Provenance)
	}

	// ---- Explicit extended layer: switches to tf_target_relations_extended. ----
	w = postModulePrior(t, mux, id, map[string]any{"module": "blue", "genes": []string{"ALIEN"}, "include_extended": true})
	if w.Code != http.StatusOK {
		t.Fatalf("extended prior: %d %s", w.Code, w.Body.String())
	}
	var ext modulePriorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &ext); err != nil {
		t.Fatal(err)
	}
	if ext.PriorLayer != "extended" || !ext.IncludeExtended {
		t.Fatalf("extended layer = %q include_extended=%v", ext.PriorLayer, ext.IncludeExtended)
	}
	if ext.Layer == nil || ext.Layer.TFCount != 365 || ext.Layer.PairCount != 447311 || ext.Layer.MaxTargetFraction == nil || *ext.Layer.MaxTargetFraction != 0.1 {
		t.Fatalf("extended layer info = %+v", ext.Layer)
	}
	if len(ext.Rows) != 3 || len(*ext.Edges) != 4 {
		t.Fatalf("extended rows/edges = %d/%d, want 3/4", len(ext.Rows), len(*ext.Edges))
	}
	var tf3 *tfTargetUpstreamRow
	for i := range ext.Rows {
		if ext.Rows[i].TFID == "TF3" {
			tf3 = &ext.Rows[i]
		}
	}
	if tf3 == nil || tf3.Broad == nil || !*tf3.Broad || tf3.TargetFraction == nil || *tf3.TargetFraction != 0.05 || tf3.ConfidenceLabel != "medium" {
		t.Fatalf("extended broad row TF3 = %+v", tf3)
	}
	foundLow, foundBroad := false, false
	for _, edge := range *ext.Edges {
		if edge.ConfidenceLabel == "low" {
			foundLow = true
		}
		if edge.TargetFraction != nil && *edge.TargetFraction == 0.05 {
			foundBroad = true
		}
	}
	if !foundLow || !foundBroad {
		t.Fatalf("extended fixture edges missing low/broad: low=%v broad=%v", foundLow, foundBroad)
	}
	warningText := strings.Join(ext.Warnings, " ")
	if !strings.Contains(warningText, "EXTENDED") || !strings.Contains(warningText, "include_extended") {
		t.Fatalf("extended warning missing: %v", ext.Warnings)
	}
	// Extended counts never rewrite the default layer counts or catalogue stats.
	if ext.LayerCounts["default"].TFCount != 260 || ext.LayerCounts["default"].PairCount != 237311 {
		t.Fatalf("extended response layer_counts = %+v", ext.LayerCounts)
	}
	if ext.Excluded["broad"] != 105 || ext.Excluded["overbroad"] != 21 {
		t.Fatalf("extended excluded = %v", ext.Excluded)
	}
	if ext.Provenance["prior_layer"] != "extended" || ext.Provenance["include_extended"] != "true" {
		t.Fatalf("extended provenance = %v", ext.Provenance)
	}
	if ext.ModuleCoverage == nil || ext.ModuleCoverage.CoveredGenes != 2 || ext.ModuleCoverage.ModuleGenes != 3 {
		t.Fatalf("extended coverage = %+v", ext.ModuleCoverage)
	}

	// Switching back to default must never retain extended rows/edges.
	w = postModulePrior(t, mux, id, map[string]any{"module": "blue", "genes": []string{"ALIEN"}, "include_extended": false})
	if w.Code != http.StatusOK {
		t.Fatalf("default after extended: %d %s", w.Code, w.Body.String())
	}
	var def2 modulePriorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &def2); err != nil {
		t.Fatal(err)
	}
	if len(def2.Rows) != 2 || len(*def2.Edges) != 3 || def2.PriorLayer != "default" {
		t.Fatalf("default after extended leaked: layer=%q rows=%d edges=%d", def2.PriorLayer, len(def2.Rows), len(*def2.Edges))
	}
	for _, row := range def2.Rows {
		if row.TFID == "TF3" || (row.Broad != nil && *row.Broad) {
			t.Fatalf("broad/extended row retained after switching back: %+v", row)
		}
	}

	// ---- Legacy raw-pairs DB: rejected by default, explicit opt-in only. ----
	legacyDB := append([]byte("SQLite format 3\x00LEGACY_DB"), make([]byte, 100)...)
	legacyID, _ := setupPriorModuleProject(t, mux, h, legacyDB, "legacy prior audit")
	w = postModulePrior(t, mux, legacyID, map[string]any{"module": "blue", "genes": []string{"ALIEN"}})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("legacy default query: %d %s", w.Code, w.Body.String())
	}
	if body := w.Body.String(); !strings.Contains(body, "tf_target_relations.db") || !strings.Contains(body, "raw pairs") {
		t.Fatalf("legacy rejection is not actionable: %s", body)
	}
	// Even if a legacy layer was returned despite the default request, the
	// contract rejects it (defence in depth; covered by unit test too).
	w = postModulePrior(t, mux, legacyID, map[string]any{"module": "blue", "genes": []string{"ALIEN"}, "include_extended": true})
	if w.Code != http.StatusBadRequest {
		t.Fatalf("legacy extended request accepted: %d %s", w.Code, w.Body.String())
	}
	w = postModulePrior(t, mux, legacyID, map[string]any{"module": "blue", "genes": []string{"ALIEN"}, "allow_legacy_prior": true})
	if w.Code != http.StatusOK {
		t.Fatalf("explicit legacy opt-in: %d %s", w.Code, w.Body.String())
	}
	var legacy modulePriorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &legacy); err != nil {
		t.Fatal(err)
	}
	if legacy.PriorLayer != "legacy" || legacy.IncludeExtended || legacy.Edges != nil || legacy.Excluded != nil || legacy.CatalogueAvailable || legacy.ModuleCoverage != nil || legacy.Layer != nil {
		t.Fatalf("legacy response fabricated final-layer fields: layer=%q edges=%v excluded=%v catalogue=%v coverage=%v", legacy.PriorLayer, legacy.Edges, legacy.Excluded, legacy.CatalogueAvailable, legacy.ModuleCoverage)
	}
	if len(legacy.Rows) != 2 || legacy.Rows[0].ConfidenceLabel != "" || legacy.Rows[0].StatWeight != nil || legacy.Rows[0].TargetFraction != nil {
		t.Fatalf("legacy rows = %+v", legacy.Rows)
	}
	if !strings.Contains(strings.Join(legacy.Warnings, " "), "tf_catalogue") {
		t.Fatalf("legacy warnings lack catalogue-unavailable note: %v", legacy.Warnings)
	}
}
