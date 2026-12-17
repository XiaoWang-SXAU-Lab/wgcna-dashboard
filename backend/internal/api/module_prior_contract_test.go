package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func mpInt(v int) *int           { return &v }
func mpFloat(v float64) *float64 { return &v }
func mpBool(v bool) *bool        { return &v }
func mpStr(v string) *string     { return &v }

func httptestRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest("POST", "/api/toolkits/regutrace/jobs/job1/run", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

// sampleDefaultPriorResponse models the sidecar JSON for the default final
// relations layer: 260 TFs / 237,311 pairs and the catalogue breakdown from
// REGUTRACE-DEFAULT-SCHEME §2 (overbroad 21, cluster 25, broad 105, no_target
// 56, no_motif 5,301, ambiguous 191, tied 69; catalogue 6,028).
func sampleDefaultPriorResponse() modulePriorResponse {
	rows := []tfTargetUpstreamRow{
		{
			TFID: "TF1", TFSymbol: "TF1", Family: "MYB", ModuleTargets: 2, BackgroundTargets: 3,
			NSites: 4, BestP: mpFloat(1e-6), EvidenceLevels: "D",
			MotifID: "MA1", MotifName: "MYB motif", BestScore: mpFloat(9.5), MotifThresholdT: mpFloat(1e-4),
			MappingStatus: "strict_rbh", MappingTier: "high", SiteTier: "high", ConfidenceLabel: "high",
			StatWeight: mpFloat(2.5), NSupportingMotifs: mpInt(1), TargetFraction: mpFloat(0.001),
			Truncated: mpBool(false), NTargetsBeforeCap: mpInt(3), Broad: mpBool(false),
			IsRepresentative: mpBool(true), ExcludedReason: nil,
		},
		{
			TFID: "TF2", TFSymbol: "TF2", Family: "bHLH", ModuleTargets: 1, BackgroundTargets: 2,
			NSites: 3, BestP: mpFloat(2e-5), EvidenceLevels: "D",
			MotifID: "MA2", MotifName: "bHLH motif", BestScore: mpFloat(7.5), MotifThresholdT: mpFloat(1e-4),
			MappingStatus: "strict_rbh", MappingTier: "high", SiteTier: "medium", ConfidenceLabel: "medium",
			StatWeight: mpFloat(0.7), NSupportingMotifs: mpInt(2), TargetFraction: mpFloat(0.003),
			Truncated: mpBool(false), NTargetsBeforeCap: mpInt(2), Broad: mpBool(false),
			IsRepresentative: mpBool(true),
		},
	}
	edges := []regulatoryEdge{
		{
			TFID: "TF1", TFSymbol: "TF1", Family: "MYB", TargetID: "G1", TargetSymbol: "GENE1",
			MotifID: "MA1", MotifName: "MYB motif", EvidenceLevel: "D", MappingStatus: "strict_rbh",
			MappingTier: "high", SiteTier: "high", ConfidenceLabel: "high", StatWeight: 2.5, NSites: 4,
			NSupportingMotifs: 1, BestP: mpFloat(1e-6), BestScore: mpFloat(9.5), MotifThresholdT: mpFloat(1e-4),
			TargetFraction: mpFloat(0.001), Truncated: false, NTargetsBeforeCap: mpInt(3), TargetRank: mpInt(1),
		},
		{
			TFID: "TF1", TFSymbol: "TF1", Family: "MYB", TargetID: "G2", TargetSymbol: "GENE2",
			MotifID: "MA1", MotifName: "MYB motif", EvidenceLevel: "D", MappingStatus: "strict_rbh",
			MappingTier: "high", SiteTier: "medium", ConfidenceLabel: "medium", StatWeight: 1.2, NSites: 2,
			NSupportingMotifs: 1, BestP: mpFloat(5e-5), BestScore: mpFloat(8.0), MotifThresholdT: mpFloat(1e-4),
			TargetFraction: mpFloat(0.001), Truncated: false, NTargetsBeforeCap: mpInt(3), TargetRank: mpInt(2),
		},
		{
			TFID: "TF2", TFSymbol: "TF2", Family: "bHLH", TargetID: "G3", TargetSymbol: "GENE3",
			MotifID: "MA2", MotifName: "bHLH motif", EvidenceLevel: "D", MappingStatus: "strict_rbh",
			MappingTier: "high", SiteTier: "medium", ConfidenceLabel: "medium", StatWeight: 0.7, NSites: 3,
			NSupportingMotifs: 2, BestP: mpFloat(2e-5), BestScore: mpFloat(7.5), MotifThresholdT: mpFloat(1e-4),
			TargetFraction: mpFloat(0.003), Truncated: false, NTargetsBeforeCap: mpInt(2), TargetRank: mpInt(1),
		},
	}
	return modulePriorResponse{
		Rows:      rows,
		GeneCount: 3, RequestedGeneCount: 4, UniverseSize: 5, RequestedUniverseSize: 6, TestedTFs: 2,
		EnrichmentAvailable: true,
		Provenance:          map[string]string{"schema_version": "regutrace-tf-target-relations-v1"},
		Warnings:            []string{"Exploratory one-sided Fisher test with BH across all TFs having background targets, including zero module overlaps."},
		PriorLayer:          "default",
		IncludeExtended:     false,
		Layer: &modulePriorLayer{
			Key: "default", TFCount: 260, PairCount: 237311,
			PromoterUpstream: mpInt(500), PromoterDownstream: mpInt(100),
			Alpha: mpFloat(0.05), MaxTargetFraction: mpFloat(0.02), TargetCap: mpInt(2000), MinSites: mpInt(2),
			MappingPolicy: "strict_rbh", RulesVersion: "default-scheme-2026-12-17", MethodVersion: "v1",
			TargetFractionDenominator: mpInt(101040),
		},
		LayerCounts: map[string]modulePriorLayerCounts{
			"default":  {TFCount: 260, PairCount: 237311},
			"extended": {TFCount: 365, PairCount: 447311},
		},
		Excluded: map[string]int{
			"overbroad": 21, "broad": 105, "cluster_nonrepresentative": 25, "no_target": 56,
			"no_motif": 5301, "ambiguous": 191, "tied": 69, "in_default": 260, "in_extended": 365,
		},
		CatalogueAvailable: true,
		CatalogueTFCount:   6028,
		Edges:              &edges,
	}
}

func TestModulePriorContractDefaultLayer(t *testing.T) {
	resp := sampleDefaultPriorResponse()
	moduleGenes := []string{"G1", "G2", "G3", "G4"}
	if err := applyModulePriorContract(&resp, modulePriorOptions{}, moduleGenes); err != nil {
		t.Fatalf("valid default layer rejected: %v", err)
	}
	if resp.PriorLayer != "default" || resp.IncludeExtended {
		t.Fatalf("layer = %q include_extended=%v", resp.PriorLayer, resp.IncludeExtended)
	}
	if resp.Layer == nil || resp.Layer.TFCount != 260 || resp.Layer.PairCount != 237311 {
		t.Fatalf("layer counts = %+v", resp.Layer)
	}
	if got := resp.LayerCounts["default"]; got.TFCount != 260 || got.PairCount != 237311 {
		t.Fatalf("default layer_counts = %+v", got)
	}
	if got := resp.LayerCounts["extended"]; got.TFCount != 365 || got.PairCount != 447311 {
		t.Fatalf("extended layer_counts = %+v", got)
	}
	if resp.Excluded == nil || resp.Excluded["overbroad"] != 21 || resp.Excluded["broad"] != 105 ||
		resp.Excluded["cluster_nonrepresentative"] != 25 || resp.Excluded["no_target"] != 56 ||
		resp.Excluded["no_motif"] != 5301 || resp.Excluded["ambiguous"] != 191 || resp.Excluded["tied"] != 69 {
		t.Fatalf("excluded = %v", resp.Excluded)
	}
	if resp.ModuleCoverage == nil {
		t.Fatal("missing module coverage")
	}
	cov := resp.ModuleCoverage
	if cov.ModuleGenes != 4 || cov.CoveredGenes != 3 || cov.ScannedModuleGenes != 3 || cov.Fraction != 0.75 {
		t.Fatalf("coverage = %+v", cov)
	}
	if len(resp.Warnings) != 1 {
		t.Fatalf("unexpected warnings added to default layer: %v", resp.Warnings)
	}
	for _, warning := range resp.Warnings {
		if strings.Contains(warning, "EXTENDED") {
			t.Fatalf("extended warning leaked into default: %v", resp.Warnings)
		}
	}
	// The coverage denominator counts unique module members: duplicate or
	// whitespace-padded network gene IDs must not inflate it.
	dupes := sampleDefaultPriorResponse()
	if err := applyModulePriorContract(&dupes, modulePriorOptions{}, []string{"G1", "G1", "G2", "G3", "G4", " "}); err != nil {
		t.Fatal(err)
	}
	if dupes.ModuleCoverage == nil || dupes.ModuleCoverage.ModuleGenes != 4 || dupes.ModuleCoverage.CoveredGenes != 3 || dupes.ModuleCoverage.Fraction != 0.75 || dupes.ModuleCoverage.Partial {
		t.Fatalf("duplicate module genes mishandled: %+v", dupes.ModuleCoverage)
	}
	// A foreign target in a final-layer edge list is a contract violation, not
	// a coverage rounding detail: the graph must never draw outside the module.
	foreign := sampleDefaultPriorResponse()
	(*foreign.Edges)[0].TargetID = "NOT_IN_MODULE"
	(*foreign.Edges)[0].TargetSymbol = "FOREIGN"
	if err := applyModulePriorContract(&foreign, modulePriorOptions{}, moduleGenes); err == nil || !strings.Contains(err.Error(), "not in the current module") {
		t.Fatalf("foreign target edge accepted: %v", err)
	}
}

func TestModulePriorDefaultLayerRejectsLeakage(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*modulePriorResponse)
		want   string
	}{
		{"broad row", func(r *modulePriorResponse) { r.Rows[0].Broad = mpBool(true) }, "broad"},
		{"target_fraction over 2 percent", func(r *modulePriorResponse) { r.Rows[0].TargetFraction = mpFloat(0.03) }, "default 2%"},
		{"target_fraction percent units", func(r *modulePriorResponse) { r.Rows[0].TargetFraction = mpFloat(2.5) }, "0–1 fraction"},
		{"missing target_fraction", func(r *modulePriorResponse) { r.Rows[0].TargetFraction = nil }, "missing target_fraction"},
		{"non-representative row", func(r *modulePriorResponse) { r.Rows[0].IsRepresentative = mpBool(false) }, "non-representative"},
		{"missing representative flag", func(r *modulePriorResponse) { r.Rows[0].IsRepresentative = nil }, "is_representative"},
		{"missing broad flag", func(r *modulePriorResponse) { r.Rows[0].Broad = nil }, "broad"},
		{"missing mapping_status row", func(r *modulePriorResponse) { r.Rows[0].MappingStatus = "" }, "mapping_status"},
		{"unknown mapping_status row", func(r *modulePriorResponse) { r.Rows[0].MappingStatus = "something_else" }, "mapping_status"},
		{"low confidence row", func(r *modulePriorResponse) { r.Rows[0].ConfidenceLabel = "low" }, "confidence_label low"},
		{"missing confidence row", func(r *modulePriorResponse) { r.Rows[0].ConfidenceLabel = "" }, "confidence_label"},
		{"exploratory mapping row", func(r *modulePriorResponse) { r.Rows[0].MappingStatus = "dbd_exploratory" }, "mapping_status"},
		{"calibrated mapping row", func(r *modulePriorResponse) { r.Rows[0].MappingStatus = "dbd_calibrated" }, "mapping_status"},
		{"stat_weight out of range", func(r *modulePriorResponse) { r.Rows[0].StatWeight = mpFloat(4.5) }, "stat_weight"},
		{"missing stat_weight row", func(r *modulePriorResponse) { r.Rows[0].StatWeight = nil }, "stat_weight"},
		{"edge target_fraction over 2 percent", func(r *modulePriorResponse) { (*r.Edges)[0].TargetFraction = mpFloat(0.05) }, "default 2%"},
		{"edge low confidence", func(r *modulePriorResponse) { (*r.Edges)[0].ConfidenceLabel = "low" }, "confidence_label low"},
		{"edge missing target", func(r *modulePriorResponse) { (*r.Edges)[0].TargetID = "" }, "missing tf_id or target_id"},
		{"edge exploratory mapping", func(r *modulePriorResponse) { (*r.Edges)[0].MappingStatus = "dbd_exploratory" }, "mapping_status"},
		{"edge stat_weight negative", func(r *modulePriorResponse) { (*r.Edges)[0].StatWeight = -0.1 }, "stat_weight"},
		{"edge TF not in module rows", func(r *modulePriorResponse) { (*r.Edges)[0].TFID = "TF9" }, "not present in the validated"},
		{"edge target outside module", func(r *modulePriorResponse) { (*r.Edges)[0].TargetID = "NOT_IN_MODULE" }, "not in the current module"},
		{"edge missing n_targets_before_cap", func(r *modulePriorResponse) { (*r.Edges)[0].NTargetsBeforeCap = nil }, "n_targets_before_cap"},
		{"row missing truncated flag", func(r *modulePriorResponse) { r.Rows[0].Truncated = nil }, "truncated"},
		{"row missing n_targets_before_cap", func(r *modulePriorResponse) { r.Rows[0].NTargetsBeforeCap = nil }, "n_targets_before_cap"},
		{"row truncated flag inconsistent with cap", func(r *modulePriorResponse) { r.Rows[0].Truncated = mpBool(true) }, "truncated=true"},
		{"row target cap exceeded without truncated", func(r *modulePriorResponse) {
			r.Rows[0].NTargetsBeforeCap = mpInt(2001)
			r.Rows[0].IsRepresentative = mpBool(true)
		}, "exceeds target_cap"},
		{"layer metadata missing", func(r *modulePriorResponse) { r.Layer = nil }, "missing layer metadata"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := sampleDefaultPriorResponse()
			tc.mutate(&resp)
			err := applyModulePriorContract(&resp, modulePriorOptions{}, []string{"G1", "G2", "G3"})
			if err == nil {
				t.Fatalf("invalid default layer accepted: %+v", resp.Rows)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.want)
			}
		})
	}
}

func TestModulePriorCoverageIsLowerBoundWhenEdgesTruncated(t *testing.T) {
	moduleGenes := []string{"G1", "G2", "G3", "G4"}
	// Drop TF2->G3 (so G3 is no longer covered) while the module rows still
	// report 3 module targets. Even with edges_truncated unset, the row/edge
	// mismatch proves the edge list is incomplete and coverage is a lower bound.
	resp := sampleDefaultPriorResponse()
	short := (*resp.Edges)[:2]
	resp.Edges = &short
	resp.EdgesTruncated = false
	if err := applyModulePriorContract(&resp, modulePriorOptions{}, moduleGenes); err != nil {
		t.Fatalf("lower-bound coverage rejected: %v", err)
	}
	if !resp.EdgesTruncated {
		t.Fatal("incomplete edge list not detected from module_targets")
	}
	cov := resp.ModuleCoverage
	if cov == nil || !cov.Partial || cov.CoveredGenes != 2 || cov.ModuleGenes != 4 || cov.Fraction != 0.5 {
		t.Fatalf("truncated coverage = %+v", cov)
	}
	joined := strings.Join(resp.Warnings, " ")
	if !strings.Contains(joined, "LOWER BOUND") || !strings.Contains(joined, "2/4") || !strings.Contains(joined, "2 of 3") {
		t.Fatalf("lower-bound warning missing or unclear: %v", resp.Warnings)
	}

	// A sidecar that reports edges_truncated=true is trusted even when the
	// returned rows happen to account for every edge: coverage stays flagged.
	flagged := sampleDefaultPriorResponse()
	flagged.EdgesTruncated = true
	if err := applyModulePriorContract(&flagged, modulePriorOptions{}, moduleGenes); err != nil {
		t.Fatal(err)
	}
	if flagged.ModuleCoverage == nil || !flagged.ModuleCoverage.Partial {
		t.Fatalf("flagged truncation lost: %+v", flagged.ModuleCoverage)
	}

	// More edges than the module rows account for is an inconsistency.
	tooMany := sampleDefaultPriorResponse()
	dup := append([]regulatoryEdge{}, *tooMany.Edges...)
	dup = append(dup, dup[0])
	tooMany.Edges = &dup
	if err := applyModulePriorContract(&tooMany, modulePriorOptions{}, moduleGenes); err == nil || !strings.Contains(err.Error(), "exceed the 3 module targets") {
		t.Fatalf("row/edge count mismatch accepted: %v", err)
	}

	// Missing edges degrade to "coverage unavailable" instead of a fabricated
	// 0/N or N/N, with an explicit warning and no graph payload.
	missing := sampleDefaultPriorResponse()
	missing.Edges = nil
	if err := applyModulePriorContract(&missing, modulePriorOptions{}, moduleGenes); err != nil {
		t.Fatal(err)
	}
	if missing.ModuleCoverage != nil || missing.Edges != nil {
		t.Fatalf("missing edges fabricated coverage/graph: %+v %v", missing.ModuleCoverage, missing.Edges)
	}
	if !strings.Contains(strings.Join(missing.Warnings, " "), "edges are absent") {
		t.Fatalf("missing edges lack warning: %v", missing.Warnings)
	}
	empty := sampleDefaultPriorResponse()
	noEdges := []regulatoryEdge{}
	empty.Edges = &noEdges
	if err := applyModulePriorContract(&empty, modulePriorOptions{}, moduleGenes); err != nil {
		t.Fatal(err)
	}
	if empty.Edges != nil || empty.ModuleCoverage != nil || !strings.Contains(strings.Join(empty.Warnings, " "), "account for 3 module edges") {
		t.Fatalf("empty edge list with module targets mishandled: edges=%v coverage=%+v warnings=%v", empty.Edges, empty.ModuleCoverage, empty.Warnings)
	}
	// An empty edge list with zero module targets is a complete 0-coverage result.
	none := sampleDefaultPriorResponse()
	none.Rows = nil
	noEdges2 := []regulatoryEdge{}
	none.Edges = &noEdges2
	if err := applyModulePriorContract(&none, modulePriorOptions{}, moduleGenes); err != nil {
		t.Fatal(err)
	}
	if none.ModuleCoverage == nil || none.ModuleCoverage.CoveredGenes != 0 || none.ModuleCoverage.ModuleGenes != 4 || none.ModuleCoverage.Partial {
		t.Fatalf("complete zero coverage mishandled: %+v", none.ModuleCoverage)
	}
}

func TestModulePriorExtendedCapAndLegacyMetadataCleared(t *testing.T) {
	// Extended allows target_fraction up to 10%, but every TF is still capped
	// at 2,000 targets. A non-truncated extended row with 5,000 targets must
	// be rejected even though its 0.05 fraction is within the 10% limit.
	ext := sampleDefaultPriorResponse()
	ext.PriorLayer = "extended"
	ext.Layer.Key = "extended"
	ext.Layer.MaxTargetFraction = mpFloat(0.10)
	ext.Rows[0].TargetFraction = mpFloat(0.05)
	ext.Rows[0].Broad = mpBool(true)
	ext.Rows[0].ConfidenceLabel = "low"
	ext.Rows[0].NTargetsBeforeCap = mpInt(5000)
	ext.Rows[0].ModuleTargets = 5000
	if err := applyModulePriorContract(&ext, modulePriorOptions{IncludeExtended: true}, []string{"G1", "G2", "G3"}); err == nil || !strings.Contains(err.Error(), "exceeds target_cap 2000") {
		t.Fatalf("extended cap violation accepted: %v", err)
	}
	// A correctly truncated extended row (n_targets_before_cap > cap) is fine.
	ok := sampleDefaultPriorResponse()
	ok.PriorLayer = "extended"
	ok.Layer.Key = "extended"
	ok.Layer.MaxTargetFraction = mpFloat(0.10)
	ok.Rows[0].TargetFraction = mpFloat(0.05)
	ok.Rows[0].Broad = mpBool(true)
	ok.Rows[0].Truncated = mpBool(true)
	ok.Rows[0].NTargetsBeforeCap = mpInt(5000)
	ok.Rows[0].ModuleTargets = 2
	(*ok.Edges)[0].TargetFraction = mpFloat(0.05)
	if err := applyModulePriorContract(&ok, modulePriorOptions{IncludeExtended: true}, []string{"G1", "G2", "G3"}); err != nil {
		t.Fatalf("valid truncated extended row rejected: %v", err)
	}

	// A legacy/audit response may not smuggle final-layer metadata or edges
	// into the UI just because allow_legacy_prior was set.
	legacy := sampleDefaultPriorResponse()
	legacy.PriorLayer = "legacy"
	legacy.Layer = &modulePriorLayer{Key: "default", TFCount: 260, PairCount: 237311}
	legacy.LayerCounts = map[string]modulePriorLayerCounts{"default": {TFCount: 260, PairCount: 237311}}
	legacy.CatalogueAvailable = true
	legacy.Excluded = map[string]int{"broad": 105}
	if err := applyModulePriorContract(&legacy, modulePriorOptions{AllowLegacyPrior: true}, []string{"G1", "G2", "G3"}); err != nil {
		t.Fatalf("legacy audit response rejected: %v", err)
	}
	if legacy.PriorLayer != "legacy" || legacy.Layer != nil || legacy.LayerCounts != nil || legacy.Edges != nil || legacy.EdgesTruncated || legacy.Excluded != nil || legacy.CatalogueAvailable || legacy.CatalogueTFCount != 0 || legacy.ModuleCoverage != nil {
		t.Fatalf("legacy response kept final-layer metadata: layer=%v layerCounts=%v edges=%v truncated=%v excluded=%v catalogue=%v coverage=%v",
			legacy.Layer, legacy.LayerCounts, legacy.Edges, legacy.EdgesTruncated, legacy.Excluded, legacy.CatalogueAvailable, legacy.ModuleCoverage)
	}
	if !strings.Contains(strings.Join(legacy.Warnings, " "), "tf_catalogue") {
		t.Fatalf("legacy catalogue warning missing: %v", legacy.Warnings)
	}
}

func TestModulePriorExtendedLayerExplicitAndWarned(t *testing.T) {
	ext := sampleDefaultPriorResponse()
	ext.PriorLayer = "extended"
	if ext.Layer != nil {
		ext.Layer.Key = "extended"
		ext.Layer.TFCount = 365
		ext.Layer.PairCount = 447311
		ext.Layer.MaxTargetFraction = mpFloat(0.10)
	}
	ext.Rows[0].Broad = mpBool(true)
	ext.Rows[0].TargetFraction = mpFloat(0.05)
	ext.Rows[0].ConfidenceLabel = "low"
	(*ext.Edges)[0].TargetFraction = mpFloat(0.05)
	(*ext.Edges)[0].ConfidenceLabel = "low"

	if err := applyModulePriorContract(&ext, modulePriorOptions{IncludeExtended: true}, []string{"G1", "G2", "G3", "G4"}); err != nil {
		t.Fatalf("valid extended layer rejected: %v", err)
	}
	if ext.PriorLayer != "extended" || !ext.IncludeExtended {
		t.Fatalf("layer=%q include_extended=%v", ext.PriorLayer, ext.IncludeExtended)
	}
	if ext.Layer.TFCount != 365 || ext.Layer.PairCount != 447311 {
		t.Fatalf("extended layer counts = %+v", ext.Layer)
	}
	found := false
	for _, warning := range ext.Warnings {
		if strings.Contains(warning, "EXTENDED") && strings.Contains(warning, "include_extended") {
			found = true
		}
	}
	if !found {
		t.Fatalf("extended warning missing: %v", ext.Warnings)
	}
	// Extended excludes overbroad (>10%) and non-representatives.
	over := sampleDefaultPriorResponse()
	over.PriorLayer, over.Layer.Key = "extended", "extended"
	over.Rows[0].TargetFraction = mpFloat(0.11)
	if err := applyModulePriorContract(&over, modulePriorOptions{IncludeExtended: true}, []string{"G1"}); err == nil || !strings.Contains(err.Error(), "extended 10%") {
		t.Fatalf("overbroad extended accepted: %v", err)
	}
	nonrep := sampleDefaultPriorResponse()
	nonrep.PriorLayer, nonrep.Layer.Key = "extended", "extended"
	nonrep.Rows[0].IsRepresentative = mpBool(false)
	if err := applyModulePriorContract(&nonrep, modulePriorOptions{IncludeExtended: true}, []string{"G1"}); err == nil {
		t.Fatal("non-representative extended row accepted")
	}
}

func TestModulePriorExtendedIsNeverMixedIntoDefault(t *testing.T) {
	// Sidecar ignored the flag and returned extended without include_extended.
	resp := sampleDefaultPriorResponse()
	resp.PriorLayer = "extended"
	resp.Layer.Key = "extended"
	if err := applyModulePriorContract(&resp, modulePriorOptions{}, []string{"G1"}); err == nil || !strings.Contains(err.Error(), "without include_extended") {
		t.Fatalf("unrequested extended layer accepted: %v", err)
	}
	// Sidecar ignored include_extended and still returned the default layer.
	resp = sampleDefaultPriorResponse()
	if err := applyModulePriorContract(&resp, modulePriorOptions{IncludeExtended: true}, []string{"G1"}); err == nil || !strings.Contains(err.Error(), "include_extended") {
		t.Fatalf("default presented as extended: %v", err)
	}
	// Layer key contradicting prior_layer is refused.
	resp = sampleDefaultPriorResponse()
	resp.Layer.Key = "extended"
	if err := applyModulePriorContract(&resp, modulePriorOptions{}, []string{"G1"}); err == nil || !strings.Contains(err.Error(), "does not match") {
		t.Fatalf("mismatched layer key accepted: %v", err)
	}
}

func TestModulePriorDefaultDoesNotReadLegacyRawPairs(t *testing.T) {
	for _, layer := range []string{"legacy", "", "pairs"} {
		resp := modulePriorResponse{PriorLayer: layer, Rows: []tfTargetUpstreamRow{{TFID: "TF1"}}}
		err := applyModulePriorContract(&resp, modulePriorOptions{}, []string{"G1"})
		if !errors.Is(err, errLegacyPriorUnsupported) {
			t.Fatalf("layer %q: got %v, want errLegacyPriorUnsupported", layer, err)
		}
		if !strings.Contains(err.Error(), "tf_target_relations.db") {
			t.Fatalf("legacy rejection lacks import guidance: %v", err)
		}
	}
	// Explicit opt-in still works for audit/legacy tests, and is labelled.
	legacy := modulePriorResponse{PriorLayer: "legacy", Rows: []tfTargetUpstreamRow{{TFID: "TF1", TFSymbol: "TF1"}}}
	if err := applyModulePriorContract(&legacy, modulePriorOptions{AllowLegacyPrior: true}, []string{"G1"}); err != nil {
		t.Fatalf("explicit legacy rejected: %v", err)
	}
	if legacy.PriorLayer != "legacy" || legacy.IncludeExtended {
		t.Fatalf("legacy response = %+v", legacy)
	}
	if legacy.ModuleCoverage != nil {
		t.Fatal("legacy prior must not fabricate final-layer coverage")
	}
	if legacy.Excluded != nil || legacy.CatalogueAvailable {
		t.Fatalf("legacy prior must not fabricate catalogue stats: excluded=%v available=%v", legacy.Excluded, legacy.CatalogueAvailable)
	}
	found := false
	for _, warning := range legacy.Warnings {
		if strings.Contains(warning, "tf_catalogue") {
			found = true
		}
	}
	if !found {
		t.Fatalf("legacy prior lacks unavailable-catalogue warning: %v", legacy.Warnings)
	}
	// Legacy cannot be silently upgraded to extended.
	legacy2 := modulePriorResponse{PriorLayer: "legacy"}
	if err := applyModulePriorContract(&legacy2, modulePriorOptions{AllowLegacyPrior: true, IncludeExtended: true}, []string{"G1"}); err == nil {
		t.Fatal("legacy accepted as extended")
	}
	// An older sidecar with no layer label is only accepted with the explicit opt-in.
	unlabelled := modulePriorResponse{Rows: []tfTargetUpstreamRow{{TFID: "TF1"}}}
	if err := applyModulePriorContract(&unlabelled, modulePriorOptions{AllowLegacyPrior: true}, []string{"G1"}); err != nil {
		t.Fatalf("explicit legacy (unlabelled sidecar) rejected: %v", err)
	}
	if unlabelled.PriorLayer != "legacy" {
		t.Fatalf("unlabelled legacy layer = %q", unlabelled.PriorLayer)
	}
}

func TestModulePriorCatalogueUnavailableIsExplicit(t *testing.T) {
	for _, tc := range []struct {
		name      string
		available bool
		excluded  map[string]int
	}{
		{"flag false", false, map[string]int{"broad": 105}},
		{"flag true but nil map", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := sampleDefaultPriorResponse()
			resp.CatalogueAvailable = tc.available
			resp.Excluded = tc.excluded
			resp.Warnings = nil
			if err := applyModulePriorContract(&resp, modulePriorOptions{}, []string{"G1", "G2", "G3"}); err != nil {
				t.Fatal(err)
			}
			if resp.Excluded != nil {
				t.Fatalf("excluded should be null without catalogue: %v", resp.Excluded)
			}
			if resp.CatalogueAvailable {
				t.Fatal("catalogue_available should be false")
			}
			joined := strings.Join(resp.Warnings, " ")
			if !strings.Contains(joined, "tf_catalogue") || !strings.Contains(joined, "unavailable") {
				t.Fatalf("missing explicit catalogue warning: %v", resp.Warnings)
			}
			// The default layer is still served; only the breakdown is unknown.
			if resp.Layer == nil || resp.Layer.TFCount != 260 {
				t.Fatalf("default layer data lost: %+v", resp.Layer)
			}
		})
	}
	// An empty but present map is a real (zero) breakdown, not "unavailable".
	resp := sampleDefaultPriorResponse()
	resp.Excluded = map[string]int{}
	if err := applyModulePriorContract(&resp, modulePriorOptions{}, []string{"G1", "G2", "G3"}); err != nil {
		t.Fatal(err)
	}
	if !resp.CatalogueAvailable || resp.Excluded == nil || len(resp.Excluded) != 0 {
		t.Fatalf("empty catalogue aggregation mishandled: available=%v excluded=%v", resp.CatalogueAvailable, resp.Excluded)
	}
}

func TestModulePriorContractJSONFieldMapping(t *testing.T) {
	resp := sampleDefaultPriorResponse()
	raw, err := json.Marshal(resp)
	if err != nil {
		t.Fatal(err)
	}
	// Contract field names consumed by the frontend and checked against
	// DEFAULT-SCHEME §3.
	for _, key := range []string{
		`"prior_layer"`, `"include_extended"`, `"layer"`, `"layer_counts"`, `"excluded"`,
		`"catalogue_available"`, `"catalogue_tf_count"`, `"edges"`, `"promoter_upstream"`, `"promoter_downstream"`,
		`"confidence_label"`, `"stat_weight"`, `"n_sites"`, `"n_supporting_motifs"`, `"target_fraction"`,
		`"truncated"`, `"n_targets_before_cap"`, `"motif_id"`, `"motif_name"`, `"motif_threshold_t"`,
		`"best_score"`, `"site_tier"`, `"mapping_tier"`, `"mapping_status"`, `"is_representative"`, `"evidence_level"`, `"target_rank"`,
	} {
		if !strings.Contains(string(raw), key) {
			t.Fatalf("marshalled response lacks contract key %s", key)
		}
	}
	var decoded modulePriorResponse
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Edges == nil || len(*decoded.Edges) != 3 {
		t.Fatalf("edges not decoded: %+v", decoded.Edges)
	}
	e := (*decoded.Edges)[0]
	if e.TFID != "TF1" || e.TargetID != "G1" || e.ConfidenceLabel != "high" || e.StatWeight != 2.5 ||
		e.NSites != 4 || e.TargetFraction == nil || *e.TargetFraction != 0.001 || e.Truncated ||
		e.BestP == nil || *e.BestP != 1e-6 || e.MotifThresholdT == nil || *e.MotifThresholdT != 1e-4 ||
		e.EvidenceLevel != "D" || e.MotifID != "MA1" || e.MotifName != "MYB motif" {
		t.Fatalf("edge field mapping lost: %+v", e)
	}
	r := decoded.Rows[0]
	if r.TFID != "TF1" || r.MotifID != "MA1" || r.MotifName != "MYB motif" || r.ConfidenceLabel != "high" ||
		r.StatWeight == nil || *r.StatWeight != 2.5 || r.TargetFraction == nil || *r.TargetFraction != 0.001 ||
		r.NSupportingMotifs == nil || *r.NSupportingMotifs != 1 || r.Truncated == nil || *r.Truncated ||
		r.NTargetsBeforeCap == nil || *r.NTargetsBeforeCap != 3 || r.IsRepresentative == nil || !*r.IsRepresentative ||
		r.Broad == nil || *r.Broad || r.MotifThresholdT == nil || *r.MotifThresholdT != 1e-4 {
		t.Fatalf("row field mapping lost: %+v", r)
	}
	if decoded.ExcludedReasonPresent() {
		t.Fatal("default relation row should not carry excluded_reason")
	}
	if decoded.CatalogueTFCount != 6028 || decoded.Layer.TargetFractionDenominator == nil || *decoded.Layer.TargetFractionDenominator != 101040 {
		t.Fatalf("catalogue/layer mapping lost: %+v", decoded.Layer)
	}
}

// ExcludedReasonPresent is a small test helper: excluded_reason is only present
// for excluded catalogue rows, and rows returned by the relations layer must
// leave it null/absent.
func (r modulePriorResponse) ExcludedReasonPresent() bool {
	for _, row := range r.Rows {
		if row.ExcludedReason != nil && strings.TrimSpace(*row.ExcludedReason) != "" {
			return true
		}
	}
	return false
}

func TestModulePriorCLIArgs(t *testing.T) {
	args := modulePriorCLIArgs("db.sqlite", "targets.txt", "universe.txt", "out.json", modulePriorOptions{})
	joined := strings.Join(args, " ")
	for _, want := range []string{"module-prior", "--db db.sqlite", "--targets targets.txt", "--universe universe.txt", "--out out.json", "--require-relations"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("default args %q lack %q", joined, want)
		}
	}
	if strings.Contains(joined, "--include-extended") {
		t.Fatalf("default args must not request extended: %q", joined)
	}
	extended := strings.Join(modulePriorCLIArgs("db.sqlite", "t", "u", "o", modulePriorOptions{IncludeExtended: true}), " ")
	if !strings.Contains(extended, "--include-extended") || !strings.Contains(extended, "--require-relations") {
		t.Fatalf("extended args = %q", extended)
	}
	legacy := strings.Join(modulePriorCLIArgs("db.sqlite", "t", "u", "o", modulePriorOptions{AllowLegacyPrior: true}), " ")
	if strings.Contains(legacy, "--require-relations") || strings.Contains(legacy, "--include-extended") {
		t.Fatalf("explicit legacy args = %q", legacy)
	}
}

func TestModulePriorFailureMessage(t *testing.T) {
	raw := "error: database has no tf_target_relations table; raw pairs are not accepted"
	msg := modulePriorFailureMessage(raw, modulePriorOptions{})
	if !strings.Contains(msg, raw) || !strings.Contains(msg, "tf_target_relations.db") {
		t.Fatalf("default failure lacks guidance: %q", msg)
	}
	if same := modulePriorFailureMessage(raw, modulePriorOptions{AllowLegacyPrior: true}); same != strings.TrimSpace(raw) {
		t.Fatalf("explicit legacy failure was rewritten: %q", same)
	}
	unrelated := "module/network gene IDs have no overlap with scanned promoters; check assembly and identifiers"
	if same := modulePriorFailureMessage(unrelated, modulePriorOptions{}); same != unrelated {
		t.Fatalf("unrelated failure was rewritten: %q", same)
	}
	oldBinary := "error: unexpected argument '--require-relations' found"
	if msg := modulePriorFailureMessage(oldBinary, modulePriorOptions{}); !strings.Contains(msg, "tf_target_relations.db") {
		t.Fatalf("old sidecar failure lacks guidance: %q", msg)
	}
}

func TestSortedExcludedReasons(t *testing.T) {
	got := sortedExcludedReasons(map[string]int{"tied": 69, "overbroad": 21, "broad": 105, "no_motif": 5301, "ambiguous": 191, "cluster_nonrepresentative": 25, "no_target": 56, "zzz": 1})
	want := []string{"overbroad", "broad", "cluster_nonrepresentative", "no_target", "no_motif", "ambiguous", "tied", "zzz"}
	if len(got) != len(want) {
		t.Fatalf("sorted excluded = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sorted excluded = %v, want %v", got, want)
		}
	}
	if sortedExcludedReasons(nil) != nil {
		t.Fatal("nil excluded should stay nil")
	}
}

func TestDecodeRegutraceParamsDefaultsWindow(t *testing.T) {
	// The historical omission of downstream now takes the -500/+100 default ...
	req := httptestRequest(t, `{"promoter_len":500,"pvalue":0.001}`)
	p, err := decodeParams(req)
	if err != nil {
		t.Fatal(err)
	}
	if p.PromoterLen != 500 || p.Downstream != 100 {
		t.Fatalf("omitted downstream = %d, promoter_len = %d", p.Downstream, p.PromoterLen)
	}
	// ... while an explicit downstream=0 override is still respected.
	req = httptestRequest(t, `{"promoter_len":1000,"downstream":0}`)
	p, err = decodeParams(req)
	if err != nil {
		t.Fatal(err)
	}
	if p.PromoterLen != 1000 || p.Downstream != 0 {
		t.Fatalf("explicit override lost: %d/%d", p.PromoterLen, p.Downstream)
	}
	// Empty body: normalizeParams turns promoter_len 0 into 500, decode sets 100.
	req = httptestRequest(t, "")
	p, err = decodeParams(req)
	if err != nil {
		t.Fatal(err)
	}
	if p.PromoterLen != 0 || p.Downstream != 100 {
		t.Fatalf("empty body = %d/%d", p.PromoterLen, p.Downstream)
	}
	req = httptestRequest(t, `not json`)
	if _, err := decodeParams(req); err == nil {
		t.Fatal("malformed params accepted")
	}
}

func samplePlantRegMapPriorResponse() modulePriorResponse {
	edges := []regulatoryEdge{{TFID: "TF1", TargetID: "G1", ConfidenceLabel: "high", StatWeight: 1}}
	return modulePriorResponse{
		Rows: []tfTargetUpstreamRow{{
			TFID: "TF1", ModuleTargets: 2, BackgroundTargets: 4, NSites: 0,
			EvidenceLevels: "FunTFBS,motif,motif_CE", ExpectedTargets: mpFloat(1.6),
			FoldEnrichment: mpFloat(2.5), EnrichmentP: mpFloat(1e-6), FDR: mpFloat(2e-5),
			TFInNetwork: true, SharedGroupTFs: 1,
		}},
		GeneCount: 4, RequestedGeneCount: 4, UniverseSize: 10, RequestedUniverseSize: 10, TestedTFs: 1,
		EnrichmentAvailable: true,
		Provenance:          map[string]string{"source": "PlantRegMap", "species": "Brassica napus"},
		Warnings:            []string{"Exploratory one-sided Fisher test with BH."},
		PriorLayer:          "plantregmap",
		IncludeExtended:     false,
		Layer: &modulePriorLayer{
			Key: "plantregmap", TFCount: 4, PairCount: 11,
			MethodVersion: "PlantRegMap regulation_merged (external source)",
			RulesVersion:  "plantregmap-regulation-merged-v1",
		},
		LayerCounts:        map[string]modulePriorLayerCounts{"default": {TFCount: 266, PairCount: 242509}},
		Excluded:           map[string]int{"broad": 103},
		CatalogueAvailable: true,
		CatalogueTFCount:   5510,
		ModuleCoverage:     &modulePriorCoverage{ModuleGenes: 4, CoveredGenes: 4, Fraction: 1, ScannedModuleGenes: 4},
		Edges:              &edges,
	}
}

func TestModulePriorPlantRegMapLayer(t *testing.T) {
	resp := samplePlantRegMapPriorResponse()
	if err := applyModulePriorContract(&resp, modulePriorOptions{}, []string{"G1", "G2", "G3", "G4"}); err != nil {
		t.Fatalf("valid PlantRegMap prior rejected: %v", err)
	}
	if resp.PriorLayer != "plantregmap" || resp.IncludeExtended {
		t.Fatalf("layer = %q include_extended=%v", resp.PriorLayer, resp.IncludeExtended)
	}
	if resp.Layer == nil || resp.Layer.Key != "plantregmap" || resp.Layer.TFCount != 4 {
		t.Fatalf("layer summary = %+v", resp.Layer)
	}
	// An external prior may carry evidence-level edges for the hub overlay but
	// must never claim final-layer catalogue/excluded/layer-count fields.
	if resp.Edges == nil || len(*resp.Edges) != 1 || resp.EdgesTruncated || resp.LayerCounts != nil || resp.Excluded != nil {
		t.Fatalf("final-layer metadata leaked into PlantRegMap response")
	}
	if resp.CatalogueAvailable || resp.CatalogueTFCount != 0 {
		t.Fatalf("catalogue metadata leaked into PlantRegMap response")
	}
	if resp.ModuleCoverage == nil || resp.ModuleCoverage.CoveredGenes != 4 {
		t.Fatalf("module coverage lost: %+v", resp.ModuleCoverage)
	}
	joined := strings.Join(resp.Warnings, "\n")
	if !strings.Contains(joined, "PLANTREGMAP external prior") {
		t.Fatalf("PlantRegMap warning missing: %s", joined)
	}

	// Extended is a ReguTrace final-relations layer feature only.
	ext := samplePlantRegMapPriorResponse()
	err := applyModulePriorContract(&ext, modulePriorOptions{IncludeExtended: true}, []string{"G1"})
	if err == nil || !strings.Contains(err.Error(), "no extended layer") {
		t.Fatalf("include_extended on PlantRegMap: %v", err)
	}

	// A PlantRegMap response without its layer summary is not accepted.
	broken := samplePlantRegMapPriorResponse()
	broken.Layer = nil
	if err := applyModulePriorContract(&broken, modulePriorOptions{}, []string{"G1"}); err == nil {
		t.Fatal("PlantRegMap response without layer summary accepted")
	}
}
