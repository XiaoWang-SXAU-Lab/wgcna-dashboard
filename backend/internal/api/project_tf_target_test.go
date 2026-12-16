package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestTFTargetPriorUploadAndModuleQuery(t *testing.T) {
	bin := os.Getenv("WGCNA_REGUTRACE")
	if bin == "" {
		t.Skip("set WGCNA_REGUTRACE to run the prior integration test")
	}
	t.Setenv("WGCNA_REGUTRACE", bin)
	worker, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	_, mux := projectHarness(t, worker, t.TempDir())
	created := projectJSON(t, mux, "POST", "/api/projects", map[string]string{"parent": t.TempDir(), "name": "prior test"}, 201)
	id := created.State.ID
	tsv := "tf_id\ttf_symbol\ttarget_id\ttarget_symbol\tevidence_type\tevidence_level\tmethod\tsource\tpmid\tcondition\tpromoter_start\tpromoter_end\tmotif_id\thit_start\thit_end\tstrand\tscore\tp_value\tnotes\n" +
		"TF1\tTF1\tG1\tGENE1\tprediction_motif\tD\tJASPAR\t\t\theat\t101\t1100\tMA1\t10\t16\t+\t8.5\t1e-6\ta\n" +
		"TF2\tTF2\tG2\tGENE2\tprediction_motif\tD\tJASPAR\t\t\theat\t201\t1200\tMA1\t15\t21\t+\t6.0\t3e-4\tb\n"
	state := projectUpload(t, mux, id, "tf_target", tsv)
	if !strings.HasSuffix(state.State.Inputs["tf_target"].Path, "tf_target.db") {
		t.Fatalf("tf_target input path = %q", state.State.Inputs["tf_target"].Path)
	}

	// The genes-only (no module) branch reads the legacy raw `pairs` table. It
	// must be rejected by default just like the module path.
	var rawBody bytes.Buffer
	_ = json.NewEncoder(&rawBody).Encode(map[string]any{"genes": []string{"G1", "G2"}})
	r := httptest.NewRequest("POST", "/api/projects/"+id+"/tf-target/upstream", &rawBody)
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "tf_target_relations.db") {
		t.Fatalf("genes-only legacy raw pairs on default path: %d %s", w.Code, w.Body.String())
	}

	var body bytes.Buffer
	_ = json.NewEncoder(&body).Encode(map[string]any{"genes": []string{"G1", "G2"}, "allow_legacy_prior": true})
	r = httptest.NewRequest("POST", "/api/projects/"+id+"/tf-target/upstream", &body)
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("upstream: %d %s", w.Code, w.Body.String())
	}
	var out struct {
		GeneCount int                   `json:"gene_count"`
		Rows      []tfTargetUpstreamRow `json:"rows"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.GeneCount != 2 || len(out.Rows) != 2 {
		t.Fatalf("upstream = %+v", out)
	}
	if out.Rows[0].ModuleTargets != 1 {
		t.Fatalf("module targets = %+v", out.Rows[0])
	}

	var embedded bytes.Buffer
	_ = json.NewEncoder(&embedded).Encode(map[string]any{"genes": []string{"G1\nG2"}, "allow_legacy_prior": true})
	r = httptest.NewRequest("POST", "/api/projects/"+id+"/tf-target/upstream", &embedded)
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("embedded newline: %d %s", w.Code, w.Body.String())
	}

	r = httptest.NewRequest("POST", "/api/projects/"+id+"/tf-target/upstream", strings.NewReader(`{"genes":["G1"],"allow_legacy_prior":true}garbage`))
	r.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("trailing JSON: %d %s", w.Code, w.Body.String())
	}
}

func TestParsePriorNumbers(t *testing.T) {
	if _, err := parsePriorCount("not-a-count", "n_sites", 2); err == nil {
		t.Fatal("malformed count accepted")
	}
	if _, err := parsePriorCount("-1", "n_sites", 2); err == nil {
		t.Fatal("negative count accepted")
	}
	p, err := parsePriorProbability("0", 2)
	if err != nil || p == nil || *p != 0 {
		t.Fatalf("zero p-value = %v, %v", p, err)
	}
	if _, err := parsePriorProbability("NaN", 2); err == nil {
		t.Fatal("NaN p-value accepted")
	}
	if p, err := parsePriorProbability("", 2); err != nil || p != nil {
		t.Fatalf("empty p-value = %v, %v", p, err)
	}
}

func TestValidateSQLitePrior(t *testing.T) {
	bin := os.Getenv("WGCNA_REGUTRACE")
	if bin == "" {
		t.Skip("set WGCNA_REGUTRACE to run the prior validation test")
	}
	dir := t.TempDir()
	tsv := filepath.Join(dir, "evidence.tsv")
	db := filepath.Join(dir, "evidence.db")
	data := "tf_id\ttf_symbol\ttarget_id\ttarget_symbol\tevidence_type\tevidence_level\tmethod\tsource\tpmid\tcondition\tpromoter_start\tpromoter_end\tmotif_id\thit_start\thit_end\tstrand\tscore\tp_value\tnotes\n" +
		"TF1\tTF1\tG1\tGENE1\tprediction_motif\tD\tJASPAR\t\t\theat\t101\t1100\tMA1\t10\t16\t+\t8.5\t1e-6\ta\n"
	if err := os.WriteFile(tsv, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bin, "convert", "--input", tsv, "--out", db, "--format", "sqlite").CombinedOutput(); err != nil {
		t.Fatalf("convert: %v\n%s", err, out)
	}
	if err := validateSQLitePrior(context.Background(), bin, db); err != nil {
		t.Fatalf("valid prior rejected: %v", err)
	}
	bad := filepath.Join(dir, "bad.db")
	if err := os.WriteFile(bad, []byte("SQLite format 3\x00"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := validateSQLitePrior(context.Background(), bin, bad); err == nil {
		t.Fatal("truncated SQLite accepted as prior")
	}
}

func TestModulePriorServerUniverseAndExpressionEvidence(t *testing.T) {
	bin := os.Getenv("WGCNA_REGUTRACE")
	if bin == "" {
		t.Skip("set WGCNA_REGUTRACE for real module analysis")
	}
	t.Setenv("WGCNA_REGUTRACE", bin)
	t.Setenv("PROJECT_MODULE_PRIOR_FIXTURE", "1")
	// This test's fixture worker always serves the fixed TF1/G1/G2/G3 network.
	// Ignore a real-DB acceptance gene list if it leaked into the environment.
	t.Setenv("PROJECT_MODULE_PRIOR_GENES_FILE", "")
	t.Setenv("PROJECT_MODULE_PRIOR_BLUE", "")
	worker, _ := os.Executable()
	h, mux := projectHarness(t, worker, t.TempDir())
	created := projectJSON(t, mux, "POST", "/api/projects", map[string]string{"parent": t.TempDir(), "name": "module candidate integration"}, 201)
	id := created.State.ID
	session := h.sessions[id]
	projectUpload(t, mux, id, "expr", "gene\ts1\ts2\nTF1\t1\t2\nG1\t2\t3\nG2\t3\t4\nG3\t4\t5\n")
	tsv := "tf_id\ttf_symbol\ttarget_id\ttarget_symbol\tevidence_type\tevidence_level\tmethod\tsource\tpmid\tcondition\tpromoter_start\tpromoter_end\tmotif_id\thit_start\thit_end\tstrand\tscore\tp_value\tnotes\n" +
		"TF1\tTF1\tG1\tG1\tprediction_motif\tD\tPWM\t\t\t\t1\t1000\tM1\t10\t20\t+\t9\t1e-5\t\n" +
		"TF2\tTF2\tG2\tG2\tprediction_motif\tD\tPWM\t\t\t\t1\t1000\tM2\t30\t40\t+\t8\t2e-5\t\n"
	projectUpload(t, mux, id, "tf_target", tsv)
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
	// The TSV above was converted to a legacy raw `pairs` prior. The default
	// path must refuse it and say which DB to import instead.
	raw, _ := json.Marshal(map[string]any{"module": "blue", "genes": []string{"ALIEN"}})
	req := httptest.NewRequest("POST", "/api/projects/"+id+"/tf-target/upstream", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("legacy raw prior on default path: %d %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "tf_target_relations.db") {
		t.Fatalf("legacy rejection lacks import guidance: %s", w.Body.String())
	}
	// Explicit audit/test opt-in keeps the legacy raw-pairs fixture usable.
	query := func(module string) *httptest.ResponseRecorder {
		b, _ := json.Marshal(map[string]any{"module": module, "genes": []string{"ALIEN"}, "allow_legacy_prior": true})
		req := httptest.NewRequest("POST", "/api/projects/"+id+"/tf-target/upstream", bytes.NewReader(b))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, req)
		return w
	}
	out := query("blue")
	if out.Code != 200 {
		t.Fatalf("query %d %s", out.Code, out.Body.String())
	}
	var result modulePriorResponse
	if err := json.Unmarshal(out.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.RequestedGeneCount != 3 || result.RequestedUniverseSize != 4 || !result.CorrelationAvailable {
		t.Fatalf("wrong universe/expression %+v", result)
	}
	if result.EnrichmentAvailable {
		t.Fatal("legacy prior claimed a scanned universe")
	}
	if len(result.Rows) != 2 {
		t.Fatalf("rows %+v", result.Rows)
	}
	for _, row := range result.Rows {
		if row.TFID == "TF1" && (!row.TFInNetwork || row.ModuleCorrelation == nil || *row.ModuleCorrelation != 0.8) {
			t.Fatalf("TF1 %+v", row)
		}
		if row.TFID == "TF2" && (row.TFInNetwork || row.ModuleCorrelation != nil) {
			t.Fatalf("TF2 %+v", row)
		}
	}
	if query("absent").Code != 400 {
		t.Fatal("unknown module accepted")
	}
	// Changing a network parameter must reject the saved network, not analyze it.
	snap = session.p.Snapshot()
	draft["network"] = json.RawMessage(`{"power":9}`)
	if _, err := session.p.Save(snap.Revision, draft, json.RawMessage(`{}`), snap.Question); err != nil {
		t.Fatal(err)
	}
	if query("blue").Code != 409 {
		t.Fatal("stale network accepted")
	}
}
