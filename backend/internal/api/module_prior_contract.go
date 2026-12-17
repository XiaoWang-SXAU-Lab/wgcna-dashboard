package api

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
)

// modulePriorOptions controls which layer of a ReguTrace final relations
// database the module prior query reads.
//
// The default layer is the final, filtered `tf_target_relations` table. Extended
// (`tf_target_relations_extended`, target_fraction up to 10%) is only read when
// explicitly requested and is never merged into default results. Legacy raw
// `pairs` databases are rejected by default; AllowLegacyPrior is an explicit
// opt-in kept for tests and audit only.
type modulePriorOptions struct {
	IncludeExtended  bool
	AllowLegacyPrior bool
}

// errLegacyPriorUnsupported is returned when a raw background (`pairs`) prior is
// queried through the default path. The message tells the user what to import.
var errLegacyPriorUnsupported = errors.New(
	"legacy raw pairs prior is not accepted as the default module prior. " +
		"Import the ReguTrace final tf_target_relations.db (default table tf_target_relations) " +
		"instead of a raw background pairs DB. " +
		"旧 raw pairs 库不再作为默认 prior；请导入 final tf_target_relations.db（默认表 tf_target_relations）。",
)

// modulePriorLayer describes the selected relations layer (rules, window, counts).
type modulePriorLayer struct {
	Key                       string   `json:"key"`
	TFCount                   int      `json:"tf_count"`
	PairCount                 int      `json:"pair_count"`
	PromoterUpstream          *int     `json:"promoter_upstream,omitempty"`
	PromoterDownstream        *int     `json:"promoter_downstream,omitempty"`
	Alpha                     *float64 `json:"alpha,omitempty"`
	MaxTargetFraction         *float64 `json:"max_target_fraction,omitempty"`
	TargetCap                 *int     `json:"target_cap,omitempty"`
	MinSites                  *int     `json:"min_sites,omitempty"`
	MappingPolicy             string   `json:"mapping_policy,omitempty"`
	RulesVersion              string   `json:"rules_version,omitempty"`
	MethodVersion             string   `json:"method_version,omitempty"`
	ConfidencePolicy          string   `json:"confidence_policy,omitempty"`
	TargetFractionDenominator *int     `json:"target_fraction_denominator,omitempty"`
}

// modulePriorLayerCounts holds the fixed TF/pair counts of one layer so the UI
// can state "default 260 TFs / 237,311 pairs" without recomputing filtering.
type modulePriorLayerCounts struct {
	TFCount   int `json:"tf_count"`
	PairCount int `json:"pair_count"`
}

// modulePriorCoverage summarises how many genes of the current module are
// covered by the selected prior layer. It is derived from the returned module
// edges (never from a client-supplied target list).
type modulePriorCoverage struct {
	ModuleGenes        int     `json:"module_genes"`
	CoveredGenes       int     `json:"covered_genes"`
	Fraction           float64 `json:"fraction"`
	ScannedModuleGenes int     `json:"scanned_module_genes"`
	// Partial is true when the edge list was truncated/incomplete, so
	// CoveredGenes/Fraction are only a lower bound: genes covered exclusively
	// by edges that were not returned are not counted.
	Partial bool `json:"partial,omitempty"`
}

// regulatoryEdge is one TF-target relation restricted to the current module.
// It exists so RegulatoryGraph.vue renders default prior semantics (edge width =
// stat_weight, edge colour = confidence_label) without reusing the WGCNA
// NetworkGraph edge weights/colours.
type regulatoryEdge struct {
	TFID              string   `json:"tf_id"`
	TFSymbol          string   `json:"tf_symbol"`
	Family            string   `json:"family,omitempty"`
	TargetID          string   `json:"target_id"`
	TargetSymbol      string   `json:"target_symbol,omitempty"`
	MotifID           string   `json:"motif_id,omitempty"`
	MotifName         string   `json:"motif_name,omitempty"`
	EvidenceLevel     string   `json:"evidence_level,omitempty"`
	MappingStatus     string   `json:"mapping_status,omitempty"`
	MappingTier       string   `json:"mapping_tier,omitempty"`
	SiteTier          string   `json:"site_tier,omitempty"`
	ConfidenceLabel   string   `json:"confidence_label"`
	StatWeight        float64  `json:"stat_weight"`
	NSites            int      `json:"n_sites"`
	NSupportingMotifs int      `json:"n_supporting_motifs,omitempty"`
	BestP             *float64 `json:"best_p,omitempty"`
	BestScore         *float64 `json:"best_score,omitempty"`
	MotifThresholdT   *float64 `json:"motif_threshold_t,omitempty"`
	TargetFraction    *float64 `json:"target_fraction,omitempty"`
	Truncated         bool     `json:"truncated"`
	NTargetsBeforeCap *int     `json:"n_targets_before_cap,omitempty"`
	TargetRank        *int     `json:"target_rank,omitempty"`
}

// applyModulePriorContract validates and normalises the sidecar's module-prior
// response for the requested layer. It is deliberately pure so the default-layer
// guarantees (no raw pairs, no extended leakage, excluded aggregation warnings,
// coverage) can be unit-tested without a ReguTrace binary.
func applyModulePriorContract(resp *modulePriorResponse, opts modulePriorOptions, moduleGenes []string) error {
	if resp == nil {
		return errors.New("empty module prior response")
	}
	layer := strings.ToLower(strings.TrimSpace(resp.PriorLayer))
	if layer == "" && opts.AllowLegacyPrior {
		// An older sidecar does not label its output; only honour it when the
		// caller explicitly opted into legacy audit behaviour.
		layer = "legacy"
	}
	switch layer {
	case "default", "extended", "plantregmap":
	case "legacy":
		if !opts.AllowLegacyPrior {
			return errLegacyPriorUnsupported
		}
	default:
		if opts.AllowLegacyPrior {
			layer = "legacy"
		} else {
			return errLegacyPriorUnsupported
		}
	}
	if opts.IncludeExtended && layer != "extended" {
		if layer == "legacy" {
			return fmt.Errorf("%w: extended prior layer requires the final relations database; a legacy raw pairs prior has no extended layer", errLegacyPriorUnsupported)
		}
		if layer == "plantregmap" {
			return errors.New("PlantRegMap prior has no extended layer; extended is only available for the ReguTrace final relations database")
		}
		return fmt.Errorf("sidecar returned layer %q for an include_extended request; refusing to present default relations as extended", layer)
	}
	if !opts.IncludeExtended && layer == "extended" {
		return errors.New("sidecar returned the extended layer without include_extended; refusing to mix extended relations into the default prior")
	}
	resp.PriorLayer = layer
	resp.IncludeExtended = opts.IncludeExtended
	if layer == "plantregmap" {
		// An external PlantRegMap predicted TF-target prior is not a ReguTrace
		// final relations layer. It carries rows, enrichment, module coverage
		// and evidence-level TF-target edges for the hub overlay (no confidence
		// label/stat_weight/calibrated fields); never let it claim the final-layer
		// catalogue/excluded/layer-counts fields.
		if resp.Layer == nil {
			return errors.New("PlantRegMap prior response is missing its layer summary")
		}
		if !resp.EnrichmentAvailable {
			return errors.New("PlantRegMap prior response must report enrichment_available=true")
		}
		resp.LayerCounts = nil
		resp.Excluded = nil
		resp.CatalogueAvailable = false
		resp.CatalogueTFCount = 0
		resp.Warnings = appendUniqueWarning(resp.Warnings, "PLANTREGMAP external prior: PlantRegMap predicted TF-target relations, not the ReguTrace final default layer. No confidence_label/stat_weight/motif thresholds; enrichment is exploratory against the network gene universe.")
	}

	if layer == "legacy" {
		// A legacy raw-pairs prior has no final-layer metadata. Never let a
		// legacy response carry graph edges, catalogue statistics or coverage
		// that a caller could mistake for a final relations layer.
		resp.Layer = nil
		resp.LayerCounts = nil
		resp.Edges = nil
		resp.EdgesTruncated = false
		resp.Excluded = nil
		resp.CatalogueAvailable = false
		resp.CatalogueTFCount = 0
		resp.ModuleCoverage = nil
	}

	if resp.Layer != nil {
		if key := strings.ToLower(strings.TrimSpace(resp.Layer.Key)); key != "" && key != layer {
			return fmt.Errorf("sidecar layer key %q does not match prior_layer %q", key, layer)
		}
		resp.Layer.Key = layer
	}
	if resp.LayerCounts != nil {
		clean := make(map[string]modulePriorLayerCounts, 2)
		for key, value := range resp.LayerCounts {
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "default":
				clean["default"] = value
			case "extended":
				clean["extended"] = value
			}
		}
		resp.LayerCounts = clean
	}

	if layer == "default" || layer == "extended" {
		if err := validateModulePriorLayer(resp, layer, moduleGenes); err != nil {
			return err
		}
	}

	// Excluded-reason aggregation is owned by tf_catalogue. If it is missing we
	// say so explicitly instead of inventing a zero-filled breakdown.
	if resp.Excluded != nil {
		clean := make(map[string]int, len(resp.Excluded))
		for key, value := range resp.Excluded {
			key = strings.TrimSpace(key)
			if key == "" {
				continue
			}
			if value < 0 {
				value = 0
			}
			clean[key] = value
		}
		resp.Excluded = clean
	}
	if !resp.CatalogueAvailable || resp.Excluded == nil {
		resp.CatalogueAvailable = false
		resp.Excluded = nil
		resp.Warnings = appendUniqueWarning(resp.Warnings, "tf_catalogue coverage is unavailable in this prior: excluded-reason counts cannot be aggregated (null).")
	}

	if layer == "extended" {
		resp.Warnings = appendUniqueWarning(resp.Warnings,
			"EXTENDED prior layer (explicit include_extended): target_fraction up to 10%, includes broad TFs. This is NOT the default prior and must not be mixed into default results.")
	}

	if resp.Warnings == nil {
		resp.Warnings = []string{}
	}

	if layer == "default" || layer == "extended" {
		if err := finalizeModulePriorEdges(resp, moduleGenes); err != nil {
			return err
		}
	}
	return nil
}

func moduleMembers(moduleGenes []string) map[string]bool {
	members := make(map[string]bool, len(moduleGenes))
	for _, gene := range moduleGenes {
		if gene = strings.TrimSpace(gene); gene != "" {
			members[gene] = true
		}
	}
	return members
}

// finalizeModulePriorEdges derives module coverage from the full set of edges
// that are actually returned. The sidecar caps the edge list (50,000 rows), so
// a coverage computed from a truncated list can only be a lower bound. Module
// rows carry the complete per-TF module target count, which lets us detect an
// incomplete edge list even when the sidecar did not set edges_truncated.
func finalizeModulePriorEdges(resp *modulePriorResponse, moduleGenes []string) error {
	expectedEdges := 0
	for i := range resp.Rows {
		expectedEdges += resp.Rows[i].ModuleTargets
	}
	members := moduleMembers(moduleGenes)
	if resp.Edges == nil {
		if resp.EdgesTruncated {
			return errors.New("edges_truncated is set but the module relation edges are missing")
		}
		resp.ModuleCoverage = nil
		resp.Warnings = appendUniqueWarning(resp.Warnings,
			"module relation edges are absent from this final-layer response; the regulatory graph and module coverage are unavailable.")
		return nil
	}
	edges := *resp.Edges
	if len(edges) == 0 {
		if expectedEdges > 0 {
			// Rows account for module edges but none were returned: treat this
			// as missing edges rather than as a complete 0-coverage result.
			resp.Edges = nil
			resp.EdgesTruncated = false
			resp.ModuleCoverage = nil
			resp.Warnings = appendUniqueWarning(resp.Warnings,
				fmt.Sprintf("module relation edges are absent although the module rows account for %d module edges; the regulatory graph and module coverage are unavailable.", expectedEdges))
			return nil
		}
		if len(members) > 0 {
			partial := resp.EdgesTruncated
			resp.ModuleCoverage = &modulePriorCoverage{
				ModuleGenes:        len(members),
				CoveredGenes:       0,
				Fraction:           0,
				ScannedModuleGenes: resp.GeneCount,
				Partial:            partial,
			}
			if partial {
				resp.Warnings = appendUniqueWarning(resp.Warnings, moduleCoveragePartialWarning(resp.ModuleCoverage, len(edges), expectedEdges))
			}
		}
		return nil
	}
	if len(edges) > expectedEdges {
		return fmt.Errorf("relation edges (%d) exceed the %d module targets reported by the module rows", len(edges), expectedEdges)
	}
	if len(edges) < expectedEdges {
		// The sidecar omitted or understated edges_truncated; the rows prove
		// that some module edges are not in the response.
		resp.EdgesTruncated = true
	}
	if len(members) == 0 {
		resp.ModuleCoverage = nil
		return nil
	}
	covered := make(map[string]bool)
	for i := range edges {
		if members[edges[i].TargetID] {
			covered[edges[i].TargetID] = true
		}
	}
	resp.ModuleCoverage = &modulePriorCoverage{
		ModuleGenes:        len(members),
		CoveredGenes:       len(covered),
		Fraction:           float64(len(covered)) / float64(len(members)),
		ScannedModuleGenes: resp.GeneCount,
		Partial:            resp.EdgesTruncated,
	}
	if resp.ModuleCoverage.Partial {
		resp.Warnings = appendUniqueWarning(resp.Warnings, moduleCoveragePartialWarning(resp.ModuleCoverage, len(edges), expectedEdges))
	}
	return nil
}

func moduleCoveragePartialWarning(cov *modulePriorCoverage, returnedEdges, expectedEdges int) string {
	return fmt.Sprintf(
		"module coverage is a LOWER BOUND (%d/%d): relation edges were truncated or incomplete (%d of %d module edges returned), so module genes covered only by omitted edges are not counted. 模块 coverage 为下界：关系边被截断，未返回的边可能覆盖更多模块基因。",
		cov.CoveredGenes, cov.ModuleGenes, returnedEdges, expectedEdges)
}

func appendUniqueWarning(warnings []string, warning string) []string {
	for _, existing := range warnings {
		if strings.TrimSpace(existing) == warning {
			return warnings
		}
	}
	return append(warnings, warning)
}

// validateModulePriorLayer enforces the default/extended invariants from
// REGUTRACE-DEFAULT-SCHEME §1–§2. A sidecar that violates them is rejected
// rather than silently shown: broad/overbroad/non-representative/exploratory
// relations must never leak into the default layer, and extended must never
// exceed 10%.
func validateModulePriorLayer(resp *modulePriorResponse, layer string, moduleGenes []string) error {
	maxFraction := 0.02
	if layer == "extended" {
		maxFraction = 0.10
	}
	const eps = 1e-6

	if resp.Layer == nil {
		return fmt.Errorf("%s prior response is missing layer metadata", layer)
	}
	targetCap := 2000
	if resp.Layer.TargetCap != nil {
		if *resp.Layer.TargetCap <= 0 {
			return fmt.Errorf("invalid layer target_cap %d", *resp.Layer.TargetCap)
		}
		targetCap = *resp.Layer.TargetCap
	}
	if resp.Layer.MaxTargetFraction != nil {
		v := *resp.Layer.MaxTargetFraction
		if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 || v > maxFraction+eps {
			return fmt.Errorf("layer max_target_fraction %v is inconsistent with the %s limit %.2g", v, layer, maxFraction)
		}
	}

	checkLabel := func(scope, id, label string) error {
		label = strings.ToLower(strings.TrimSpace(label))
		switch label {
		case "high", "medium":
			return nil
		case "low":
			if layer == "default" {
				return fmt.Errorf("%s %s: confidence_label low is not allowed in the default layer (strict high/medium only)", scope, id)
			}
			return nil
		default:
			return fmt.Errorf("%s %s: missing or invalid confidence_label %q", scope, id, label)
		}
	}
	checkFraction := func(scope, id string, fraction *float64) error {
		if fraction == nil {
			return fmt.Errorf("%s %s: missing target_fraction", scope, id)
		}
		v := *fraction
		if math.IsNaN(v) || math.IsInf(v, 0) || v < -eps {
			return fmt.Errorf("%s %s: invalid target_fraction %v", scope, id, v)
		}
		if v > 1+eps {
			return fmt.Errorf("%s %s: target_fraction %v is not a 0–1 fraction", scope, id, v)
		}
		if v > maxFraction+eps {
			if layer == "default" {
				return fmt.Errorf("%s %s: target_fraction %.6g exceeds the default 2%% limit", scope, id, v)
			}
			return fmt.Errorf("%s %s: target_fraction %.6g exceeds the extended 10%% limit (overbroad)", scope, id, v)
		}
		return nil
	}
	checkWeight := func(scope, id string, weight *float64) error {
		if weight == nil {
			return fmt.Errorf("%s %s: missing stat_weight", scope, id)
		}
		v := *weight
		if math.IsNaN(v) || math.IsInf(v, 0) || v < -eps || v > 4+4*eps {
			return fmt.Errorf("%s %s: stat_weight %v is outside [0, 4]", scope, id, v)
		}
		return nil
	}
	checkMapping := func(scope, id, status string) error {
		s := strings.ToLower(strings.TrimSpace(status))
		if s == "" {
			return fmt.Errorf("%s %s: missing mapping_status in the %s layer", scope, id, layer)
		}
		if layer == "default" {
			if strings.Contains(s, "exploratory") || strings.Contains(s, "calibrated") || !strings.HasPrefix(s, "strict") {
				return fmt.Errorf("%s %s: mapping_status %q is not strict and is not allowed in the default layer", scope, id, status)
			}
		}
		return nil
	}
	checkRepresentative := func(scope, id string, representative *bool) error {
		if representative == nil {
			return fmt.Errorf("%s %s: missing is_representative flag in the %s layer", scope, id, layer)
		}
		if !*representative {
			return fmt.Errorf("%s %s: non-representative cluster member is not allowed in the %s layer", scope, id, layer)
		}
		return nil
	}

	rowTF := make(map[string]bool, len(resp.Rows))
	for i := range resp.Rows {
		row := &resp.Rows[i]
		scope := "row"
		id := row.TFID
		if id == "" {
			return fmt.Errorf("row %d: missing tf_id", i+1)
		}
		if rowTF[id] {
			return fmt.Errorf("row %s: duplicate tf_id in the %s layer", id, layer)
		}
		rowTF[id] = true
		if err := checkLabel(scope, id, row.ConfidenceLabel); err != nil {
			return err
		}
		if err := checkMapping(scope, id, row.MappingStatus); err != nil {
			return err
		}
		if err := checkWeight(scope, id, row.StatWeight); err != nil {
			return err
		}
		if err := checkFraction(scope, id, row.TargetFraction); err != nil {
			return err
		}
		if row.Broad == nil {
			return fmt.Errorf("%s %s: missing broad flag in the %s layer", scope, id, layer)
		}
		if layer == "default" && *row.Broad {
			return fmt.Errorf("%s %s: broad TF is not allowed in the default layer", scope, id)
		}
		if err := checkRepresentative(scope, id, row.IsRepresentative); err != nil {
			return err
		}
		if row.Truncated == nil {
			return fmt.Errorf("%s %s: missing truncated flag", scope, id)
		}
		if row.NTargetsBeforeCap == nil {
			return fmt.Errorf("%s %s: missing n_targets_before_cap", scope, id)
		}
		before := *row.NTargetsBeforeCap
		if before < 0 {
			return fmt.Errorf("%s %s: invalid n_targets_before_cap %d", scope, id, before)
		}
		if row.ModuleTargets < 0 {
			return fmt.Errorf("%s %s: invalid module_targets %d", scope, id, row.ModuleTargets)
		}
		if *row.Truncated {
			if before <= targetCap {
				return fmt.Errorf("%s %s: truncated=true but n_targets_before_cap %d does not exceed target_cap %d", scope, id, before, targetCap)
			}
			if row.ModuleTargets > targetCap {
				return fmt.Errorf("%s %s: module_targets %d exceeds target_cap %d", scope, id, row.ModuleTargets, targetCap)
			}
		} else {
			if before > targetCap {
				return fmt.Errorf("%s %s: n_targets_before_cap %d exceeds target_cap %d without truncated=true", scope, id, before, targetCap)
			}
			if row.ModuleTargets > before {
				return fmt.Errorf("%s %s: module_targets %d exceeds n_targets_before_cap %d", scope, id, row.ModuleTargets, before)
			}
		}
	}
	var members map[string]bool
	if len(moduleGenes) > 0 {
		members = moduleMembers(moduleGenes)
	}
	if resp.Edges != nil {
		for i := range *resp.Edges {
			edge := &(*resp.Edges)[i]
			scope := "edge"
			id := edge.TFID + "->" + edge.TargetID
			if edge.TFID == "" || edge.TargetID == "" {
				return fmt.Errorf("edge %d: missing tf_id or target_id", i+1)
			}
			if err := checkLabel(scope, id, edge.ConfidenceLabel); err != nil {
				return err
			}
			if err := checkMapping(scope, id, edge.MappingStatus); err != nil {
				return err
			}
			weight := edge.StatWeight
			if err := checkWeight(scope, id, &weight); err != nil {
				return err
			}
			if err := checkFraction(scope, id, edge.TargetFraction); err != nil {
				return err
			}
			// Edges do not carry broad/is_representative flags, so they must
			// match a TF row that already passed the layer validation. This
			// stops a broad, extended-only or non-representative TF from
			// leaking into the default graph through the edge list.
			if !rowTF[edge.TFID] {
				return fmt.Errorf("edge %s: tf_id is not present in the validated %s module rows", id, layer)
			}
			if members != nil && !members[edge.TargetID] {
				return fmt.Errorf("edge %s: target_id is not in the current module", id)
			}
			if edge.NTargetsBeforeCap == nil {
				return fmt.Errorf("edge %s: missing n_targets_before_cap", id)
			}
			before := *edge.NTargetsBeforeCap
			if before < 0 {
				return fmt.Errorf("edge %s: invalid n_targets_before_cap %d", id, before)
			}
			if edge.Truncated {
				if before <= targetCap {
					return fmt.Errorf("edge %s: truncated=true but n_targets_before_cap %d does not exceed target_cap %d", id, before, targetCap)
				}
			} else if before > targetCap {
				return fmt.Errorf("edge %s: n_targets_before_cap %d exceeds target_cap %d without truncated=true", id, before, targetCap)
			}
		}
	}
	return nil
}

// modulePriorCLIArgs builds the sidecar command line. Default queries always
// pass --require-relations so an old raw `pairs` DB is rejected by the sidecar
// (and would also be rejected by applyModulePriorContract's layer check).
func modulePriorCLIArgs(db, targetPath, universePath, out string, opts modulePriorOptions) []string {
	args := []string{"module-prior", "--db", db, "--targets", targetPath, "--universe", universePath, "--out", out}
	if opts.IncludeExtended {
		args = append(args, "--include-extended")
	}
	if !opts.AllowLegacyPrior {
		args = append(args, "--require-relations")
	}
	return args
}

// modulePriorFailureMessage adds import guidance to sidecar failures that look
// like a legacy/missing-relations database or an outdated sidecar.
func modulePriorFailureMessage(output string, opts modulePriorOptions) string {
	msg := strings.TrimSpace(output)
	if strings.Contains(msg, "PlantRegMap prior has no extended layer") {
		return msg
	}
	if !opts.AllowLegacyPrior {
		lower := strings.ToLower(msg)
		hint := false
		for _, needle := range []string{"pairs", "relations", "require-relations", "tf_target_relations", "no such table", "unexpected argument", "unknown option", "unrecognized"} {
			if strings.Contains(lower, needle) {
				hint = true
				break
			}
		}
		if hint {
			const guidance = "The default module prior needs a ReguTrace final tf_target_relations.db (default table tf_target_relations) or a PlantRegMap regulation_merged file imported via Data Import; raw background pairs DBs are not read by default. 默认 prior 需要 final tf_target_relations.db（默认表）或 PlantRegMap regulation_merged 文件；不会读取 raw pairs 库。"
			if msg == "" {
				msg = guidance
			} else if !strings.Contains(msg, "tf_target_relations.db") {
				msg += "\n" + guidance
			}
		}
	}
	return msg
}

// sortedExcludedReasons returns excluded keys in a stable display order:
// known canonical reasons first, then any extra keys alphabetically.
func sortedExcludedReasons(excluded map[string]int) []string {
	if excluded == nil {
		return nil
	}
	order := []string{"overbroad", "broad", "cluster_nonrepresentative", "cluster", "no_target", "no_targets", "no_motif", "ambiguous", "unmapped", "tied", "exploratory", "in_default", "in_extended", "other"}
	seen := map[string]bool{}
	out := make([]string, 0, len(excluded))
	for _, key := range order {
		if _, ok := excluded[key]; ok {
			out = append(out, key)
			seen[key] = true
		}
	}
	rest := make([]string, 0)
	for key := range excluded {
		if !seen[key] {
			rest = append(rest, key)
		}
	}
	sort.Strings(rest)
	return append(out, rest...)
}
