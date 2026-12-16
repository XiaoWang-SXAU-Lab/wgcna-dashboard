package api

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// Real final-DB acceptance (opt-in, not run in the default `go test`):
//
//	WGCNA_REGUTRACE=<regutrace.exe built by Phase 1, with --require-relations>
//	WGCNA_REGUTRACE_FINAL_DB=<path to tf_target_relations.db>
//	PROJECT_MODULE_PRIOR_GENES_FILE=<path to JSON array of real target gene IDs>
//
// It uploads the real final DB through the project HTTP import (real
// `validate-db`), derives a module from those real genes, and checks the
// default 260 TF / 237,311-pair layer, 365 / 447,311 extended layer, catalogue
// excluded counts and module edges from the actual data.
func TestModulePriorRealFinalDB(t *testing.T) {
	bin := os.Getenv("WGCNA_REGUTRACE")
	dbPath := os.Getenv("WGCNA_REGUTRACE_FINAL_DB")
	genesFile := os.Getenv("PROJECT_MODULE_PRIOR_GENES_FILE")
	if bin == "" || dbPath == "" || genesFile == "" {
		t.Skip("set WGCNA_REGUTRACE, WGCNA_REGUTRACE_FINAL_DB and PROJECT_MODULE_PRIOR_GENES_FILE for real final-DB acceptance")
	}
	rawGenes, err := os.ReadFile(genesFile)
	if err != nil {
		t.Fatalf("read genes file: %v", err)
	}
	var genes []string
	if err := json.Unmarshal(rawGenes, &genes); err != nil || len(genes) < 4 {
		t.Fatalf("genes file must be a JSON array of at least 4 gene IDs: %v", err)
	}
	nBlue := 120
	if len(genes) <= nBlue+4 {
		nBlue = len(genes) / 2
	}
	blue := map[string]bool{}
	for i := 0; i < nBlue; i++ {
		blue[strings.TrimSpace(genes[i])] = true
	}
	t.Setenv("WGCNA_REGUTRACE", bin)
	t.Setenv("PROJECT_MODULE_PRIOR_FIXTURE", "1")
	t.Setenv("PROJECT_MODULE_PRIOR_BLUE", strconv.Itoa(nBlue))
	t.Setenv("PROJECT_MODULE_PRIOR_GENES_FILE", genesFile)

	dbBytes, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read final DB: %v", err)
	}
	worker, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	h, mux := projectHarness(t, worker, t.TempDir())

	created := projectJSON(t, mux, "POST", "/api/projects", map[string]string{"parent": t.TempDir(), "name": "real final prior acceptance"}, 201)
	id := created.State.ID
	session := h.sessions[id]
	var expr strings.Builder
	expr.WriteString("gene\ts1\ts2\n")
	for i, gene := range genes {
		fmt.Fprintf(&expr, "%s\t%d\t%d\n", gene, 1+i%17, 2+i%13)
	}
	projectUpload(t, mux, id, "expr", expr.String())
	projectUploadBytes(t, mux, id, "tf_target", "tf_target_relations.db", dbBytes)

	snap := session.p.Snapshot()
	draft := map[string]json.RawMessage{"filter": json.RawMessage(`{}`), "soft_threshold": json.RawMessage(`{}`), "network": json.RawMessage(`{"power":6}`), "module_trait": json.RawMessage(`{}`)}
	if _, err := session.p.Save(snap.Revision, draft, json.RawMessage(`{}`), snap.Question); err != nil {
		t.Fatal(err)
	}
	for _, step := range []string{"filter", "soft_threshold", "network", "module_trait"} {
		if err := session.p.Run(context.Background(), step, worker, t.TempDir(), 1); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}

	// ---- Default layer ----
	w := postModulePrior(t, mux, id, map[string]any{"module": "blue", "genes": []string{"ALIEN"}})
	if w.Code != http.StatusOK {
		t.Fatalf("default query on real final DB: %d %s", w.Code, w.Body.String())
	}
	var def modulePriorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &def); err != nil {
		t.Fatal(err)
	}
	if def.PriorLayer != "default" || def.IncludeExtended {
		t.Fatalf("prior_layer=%q include_extended=%v", def.PriorLayer, def.IncludeExtended)
	}
	if def.Layer == nil || def.Layer.TFCount != 260 || def.Layer.PairCount != 237311 {
		t.Fatalf("real default layer counts = %+v, want 260 TF / 237,311 pairs", def.Layer)
	}
	if def.Layer.PromoterUpstream == nil || *def.Layer.PromoterUpstream != 500 || def.Layer.PromoterDownstream == nil || *def.Layer.PromoterDownstream != 100 {
		t.Fatalf("real default window = %+v, want 500/100", def.Layer)
	}
	if def.Layer.Alpha == nil || math.Abs(*def.Layer.Alpha-0.05) > 1e-12 || def.Layer.MaxTargetFraction == nil || *def.Layer.MaxTargetFraction != 0.02 || def.Layer.TargetCap == nil || *def.Layer.TargetCap != 2000 {
		t.Fatalf("real default rules = %+v", def.Layer)
	}
	if def.LayerCounts["default"].TFCount != 260 || def.LayerCounts["default"].PairCount != 237311 || def.LayerCounts["extended"].TFCount != 365 || def.LayerCounts["extended"].PairCount != 447311 {
		t.Fatalf("real layer_counts = %+v", def.LayerCounts)
	}
	if !def.CatalogueAvailable || def.CatalogueTFCount != 6028 {
		t.Fatalf("real catalogue availability/count = %v/%d", def.CatalogueAvailable, def.CatalogueTFCount)
	}
	for key, want := range map[string]int{"overbroad": 21, "broad": 105, "cluster_nonrepresentative": 25, "no_target": 56, "no_motif": 5301, "ambiguous": 191, "tied": 69} {
		if def.Excluded == nil || def.Excluded[key] != want {
			t.Fatalf("real excluded[%s] = %d, want %d (all=%v)", key, def.Excluded[key], want, def.Excluded)
		}
	}
	if def.Excluded["in_default"] != 260 || def.Excluded["in_extended"] != 365 {
		t.Fatalf("real membership counts = in_default %d in_extended %d", def.Excluded["in_default"], def.Excluded["in_extended"])
	}
	if !def.EnrichmentAvailable {
		t.Fatalf("real final DB should keep enrichment_available=true via promoter table: %+v", def)
	}
	if def.GeneCount == 0 || def.GeneCount > nBlue || def.UniverseSize == 0 || def.UniverseSize > len(genes) {
		t.Fatalf("real coverage counts gene_count=%d universe_size=%d (blue=%d genes=%d)", def.GeneCount, def.UniverseSize, nBlue, len(genes))
	}
	if def.RequestedGeneCount != nBlue || def.RequestedUniverseSize != len(genes) {
		t.Fatalf("real requested counts = %d/%d, want %d/%d", def.RequestedGeneCount, def.RequestedUniverseSize, nBlue, len(genes))
	}
	if def.ModuleCoverage == nil || def.ModuleCoverage.ModuleGenes != nBlue || def.ModuleCoverage.CoveredGenes == 0 || def.ModuleCoverage.ScannedModuleGenes != def.GeneCount {
		t.Fatalf("real module coverage = %+v (blue=%d gene_count=%d)", def.ModuleCoverage, nBlue, def.GeneCount)
	}
	if def.Edges == nil || len(*def.Edges) == 0 {
		t.Fatalf("real default edges missing/empty: %v", def.Edges)
	}
	if def.EdgesTruncated {
		t.Fatalf("real default edges unexpectedly truncated (cap 50k) for a %d-gene module", nBlue)
	}
	if len(def.Rows) == 0 {
		t.Fatal("real default rows empty for a module built from prior targets")
	}
	truncatedTFs := 0
	for _, row := range def.Rows {
		if row.ConfidenceLabel != "high" && row.ConfidenceLabel != "medium" {
			t.Fatalf("real default row %s confidence_label=%q (must be high/medium)", row.TFID, row.ConfidenceLabel)
		}
		if row.Broad == nil || *row.Broad {
			t.Fatalf("real default row %s broad=%v (must be false)", row.TFID, row.Broad)
		}
		if row.IsRepresentative == nil || !*row.IsRepresentative {
			t.Fatalf("real default row %s is_representative=%v (must be true)", row.TFID, row.IsRepresentative)
		}
		if row.MappingStatus == "" || strings.Contains(strings.ToLower(row.MappingStatus), "exploratory") || strings.Contains(strings.ToLower(row.MappingStatus), "calibrated") {
			t.Fatalf("real default row %s mapping_status=%q (must be strict)", row.TFID, row.MappingStatus)
		}
		if row.TargetFraction == nil || *row.TargetFraction < 0 || *row.TargetFraction > 0.02+1e-6 {
			t.Fatalf("real default row %s target_fraction=%v exceeds 2%%", row.TFID, row.TargetFraction)
		}
		if row.StatWeight == nil || *row.StatWeight < 0 || *row.StatWeight > 4+1e-6 {
			t.Fatalf("real default row %s stat_weight=%v outside [0,4]", row.TFID, row.StatWeight)
		}
		if row.MotifID == "" || row.MotifThresholdT == nil || *row.MotifThresholdT <= 0 || row.BestP == nil || *row.BestP <= 0 || *row.BestP > *row.MotifThresholdT {
			t.Fatalf("real default row %s motif/p/t fields invalid: motif=%q p=%v t=%v", row.TFID, row.MotifID, row.BestP, row.MotifThresholdT)
		}
		if row.NSites < 2 {
			t.Fatalf("real default row %s n_sites=%d (<2 independent sites)", row.TFID, row.NSites)
		}
		if row.Truncated == nil || row.NTargetsBeforeCap == nil || row.NSupportingMotifs == nil || row.SiteTier == "" || row.MappingTier == "" {
			t.Fatalf("real default row %s missing new fields: truncated=%v before=%v supporting=%v site_tier=%q mapping_tier=%q", row.TFID, row.Truncated, row.NTargetsBeforeCap, row.NSupportingMotifs, row.SiteTier, row.MappingTier)
		}
		if *row.Truncated {
			truncatedTFs++
			if *row.NTargetsBeforeCap <= 2000 {
				t.Fatalf("real default row %s truncated=true but n_targets_before_cap=%d", row.TFID, *row.NTargetsBeforeCap)
			}
		}
		if row.ExcludedReason != nil && strings.TrimSpace(*row.ExcludedReason) != "" {
			t.Fatalf("real default row %s carries excluded_reason=%q", row.TFID, *row.ExcludedReason)
		}
		if row.TFInNetwork != blue[row.TFID] {
			// tf_in_network is derived from committed network genes; TF IDs may or may not be in the target gene list.
			if def.GeneCount > 0 && blue[row.TFID] {
				t.Fatalf("real default row %s TFInNetwork=%v but TF is in blue module", row.TFID, row.TFInNetwork)
			}
		}
	}
	if truncatedTFs > 2 {
		t.Fatalf("real default has %d truncated TFs; scheme says only 2 TFs hit the 2,000 cap", truncatedTFs)
	}
	for _, edge := range *def.Edges {
		if !blue[edge.TargetID] {
			t.Fatalf("real default edge target %q is outside the blue module", edge.TargetID)
		}
		if edge.ConfidenceLabel != "high" && edge.ConfidenceLabel != "medium" {
			t.Fatalf("real default edge %s->%s confidence_label=%q", edge.TFID, edge.TargetID, edge.ConfidenceLabel)
		}
		if edge.TargetFraction == nil || *edge.TargetFraction > 0.02+1e-6 {
			t.Fatalf("real default edge %s->%s target_fraction=%v", edge.TFID, edge.TargetID, edge.TargetFraction)
		}
		if edge.StatWeight < 0 || edge.StatWeight > 4+1e-6 {
			t.Fatalf("real default edge %s->%s stat_weight=%v", edge.TFID, edge.TargetID, edge.StatWeight)
		}
		if edge.MotifID == "" || edge.MotifName == "" || edge.EvidenceLevel != "D" || edge.BestP == nil || edge.MotifThresholdT == nil || edge.NSites < 2 || edge.MappingStatus == "" || edge.MappingTier == "" || edge.SiteTier == "" {
			t.Fatalf("real default edge %s->%s missing fields: %+v", edge.TFID, edge.TargetID, edge)
		}
	}
	for _, warning := range def.Warnings {
		if strings.Contains(warning, "EXTENDED") {
			t.Fatalf("extended warning leaked into real default warnings: %v", def.Warnings)
		}
	}
	if def.Provenance["prior_layer"] != "default" || def.Provenance["include_extended"] != "false" || def.Provenance["promoter_window"] != "TSS -500/+100" || def.Provenance["prior_sha256"] == "" || def.Provenance["module"] != "blue" {
		t.Fatalf("real default provenance = %v", def.Provenance)
	}

	// ---- Extended layer (explicit) ----
	w = postModulePrior(t, mux, id, map[string]any{"module": "blue", "genes": []string{"ALIEN"}, "include_extended": true})
	if w.Code != http.StatusOK {
		t.Fatalf("extended query on real final DB: %d %s", w.Code, w.Body.String())
	}
	var ext modulePriorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &ext); err != nil {
		t.Fatal(err)
	}
	if ext.PriorLayer != "extended" || !ext.IncludeExtended {
		t.Fatalf("real extended prior_layer=%q include_extended=%v", ext.PriorLayer, ext.IncludeExtended)
	}
	if ext.Layer == nil || ext.Layer.TFCount != 365 || ext.Layer.PairCount != 447311 || ext.Layer.MaxTargetFraction == nil || *ext.Layer.MaxTargetFraction != 0.1 {
		t.Fatalf("real extended layer = %+v, want 365 TF / 447,311 pairs / max 10%%", ext.Layer)
	}
	warningText := strings.Join(ext.Warnings, " ")
	if !strings.Contains(warningText, "EXTENDED") || !strings.Contains(warningText, "include_extended") {
		t.Fatalf("real extended warning missing: %v", ext.Warnings)
	}
	if ext.LayerCounts["default"].TFCount != 260 || ext.LayerCounts["default"].PairCount != 237311 {
		t.Fatalf("real extended layer_counts = %+v", ext.LayerCounts)
	}
	if ext.Excluded == nil || ext.Excluded["broad"] != 105 || ext.Excluded["overbroad"] != 21 {
		t.Fatalf("real extended excluded = %v", ext.Excluded)
	}
	if ext.Edges == nil || len(*ext.Edges) < len(*def.Edges) {
		t.Fatalf("real extended edges (%d) should be a superset of default edges (%d)", len(*ext.Edges), len(*def.Edges))
	}
	if len(ext.Rows) < len(def.Rows) {
		t.Fatalf("real extended rows (%d) should not shrink below default rows (%d)", len(ext.Rows), len(def.Rows))
	}
	broadRows := 0
	for _, row := range ext.Rows {
		if row.IsRepresentative == nil || !*row.IsRepresentative {
			t.Fatalf("real extended row %s is non-representative", row.TFID)
		}
		if row.TargetFraction == nil || *row.TargetFraction > 0.10+1e-6 {
			t.Fatalf("real extended row %s target_fraction=%v exceeds 10%%", row.TFID, row.TargetFraction)
		}
		if row.Broad != nil && *row.Broad {
			broadRows++
			if row.TargetFraction != nil && *row.TargetFraction <= 0.02 {
				t.Fatalf("real extended row %s broad=true but target_fraction=%v <= 2%%", row.TFID, *row.TargetFraction)
			}
		}
	}
	for _, edge := range *ext.Edges {
		if !blue[edge.TargetID] {
			t.Fatalf("real extended edge target %q outside blue module", edge.TargetID)
		}
		if edge.TargetFraction == nil || *edge.TargetFraction > 0.10+1e-6 {
			t.Fatalf("real extended edge %s->%s target_fraction=%v exceeds 10%%", edge.TFID, edge.TargetID, edge.TargetFraction)
		}
		if edge.ConfidenceLabel != "high" && edge.ConfidenceLabel != "medium" && edge.ConfidenceLabel != "low" {
			t.Fatalf("real extended edge %s->%s confidence_label=%q", edge.TFID, edge.TargetID, edge.ConfidenceLabel)
		}
	}
	if ext.ModuleCoverage == nil || ext.ModuleCoverage.CoveredGenes < def.ModuleCoverage.CoveredGenes {
		t.Fatalf("real extended coverage %+v is below default %+v", ext.ModuleCoverage, def.ModuleCoverage)
	}
	t.Logf("real final DB acceptance: default %d TFs / %d pairs; extended %d / %d; module blue: %d rows, %d default edges, %d extended edges, coverage %d/%d (default) vs %d/%d (extended); extended broad rows=%d; truncated TFs=%d; catalogue=%d; excluded=%v",
		def.Layer.TFCount, def.Layer.PairCount, ext.Layer.TFCount, ext.Layer.PairCount, len(def.Rows), len(*def.Edges), len(*ext.Edges),
		def.ModuleCoverage.CoveredGenes, def.ModuleCoverage.ModuleGenes, ext.ModuleCoverage.CoveredGenes, ext.ModuleCoverage.ModuleGenes, broadRows, truncatedTFs, def.CatalogueTFCount, def.Excluded)

	// Switching back to default must not keep extended rows/edges (defence in depth).
	w = postModulePrior(t, mux, id, map[string]any{"module": "blue", "genes": []string{"ALIEN"}, "include_extended": false})
	if w.Code != http.StatusOK {
		t.Fatalf("default after extended: %d %s", w.Code, w.Body.String())
	}
	var def2 modulePriorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &def2); err != nil {
		t.Fatal(err)
	}
	if def2.PriorLayer != "default" || len(def2.Rows) != len(def.Rows) || len(*def2.Edges) != len(*def.Edges) {
		t.Fatalf("default after extended changed: layer=%q rows=%d->%d edges=%d->%d", def2.PriorLayer, len(def.Rows), len(def2.Rows), len(*def.Edges), len(*def2.Edges))
	}
	for _, row := range def2.Rows {
		if row.Broad != nil && *row.Broad {
			t.Fatalf("broad row retained in default after switching back: %+v", row)
		}
	}
}

// Real raw background DB must be refused by default: `module-prior
// --require-relations` has to fail, not silently read raw `pairs`.
// Opt-in env: WGCNA_REGUTRACE, WGCNA_REGUTRACE_RAW_DB, PROJECT_MODULE_PRIOR_GENES_FILE.
func TestModulePriorRealRawDBRejectedByDefault(t *testing.T) {
	bin := os.Getenv("WGCNA_REGUTRACE")
	rawDB := os.Getenv("WGCNA_REGUTRACE_RAW_DB")
	genesFile := os.Getenv("PROJECT_MODULE_PRIOR_GENES_FILE")
	if bin == "" || rawDB == "" || genesFile == "" {
		t.Skip("set WGCNA_REGUTRACE, WGCNA_REGUTRACE_RAW_DB and PROJECT_MODULE_PRIOR_GENES_FILE to check raw-DB rejection")
	}
	rawGenes, err := os.ReadFile(genesFile)
	if err != nil {
		t.Fatal(err)
	}
	var genes []string
	if err := json.Unmarshal(rawGenes, &genes); err != nil || len(genes) == 0 {
		t.Fatalf("genes file: %v", err)
	}
	dir := t.TempDir()
	targets := filepath.Join(dir, "targets.txt")
	universe := filepath.Join(dir, "universe.txt")
	if err := os.WriteFile(targets, []byte(strings.Join(genes, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(universe, []byte(strings.Join(genes, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out.json")
	cmd := exec.Command(bin, "module-prior", "--db", rawDB, "--targets", targets, "--universe", universe, "--out", out, "--require-relations")
	combined, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("raw background DB was accepted with --require-relations; output written to %s", out)
	}
	text := strings.Join(strings.Fields(string(combined)), " ")
	lower := strings.ToLower(text)
	if !strings.Contains(lower, "tf_target_relations") && !strings.Contains(lower, "relations") && !strings.Contains(lower, "pairs") {
		t.Fatalf("raw DB rejection lacks actionable message: %s", text)
	}
	if _, statErr := os.Stat(out); statErr == nil {
		t.Fatalf("raw DB rejection still wrote output %s", out)
	}
	t.Logf("raw background DB rejected with --require-relations: %s", text)
}
