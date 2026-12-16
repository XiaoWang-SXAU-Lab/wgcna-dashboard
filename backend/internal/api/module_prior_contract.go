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
	case "default", "extended":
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
		return fmt.Errorf("sidecar returned layer %q for an include_extended request; refusing to present default relations as extended", layer)
	}
	if !opts.IncludeExtended && layer == "extended" {
		return errors.New("sidecar returned the extended layer without include_extended; refusing to mix extended relations into the default prior")
	}
	resp.PriorLayer = layer
	resp.IncludeExtended = opts.IncludeExtended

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
		if err := validateModulePriorLayer(resp, layer); err != nil {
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

	if resp.Edges != nil && len(moduleGenes) > 0 {
		members := make(map[string]bool, len(moduleGenes))
		for _, gene := range moduleGenes {
			if gene = strings.TrimSpace(gene); gene != "" {
				members[gene] = true
			}
		}
		covered := make(map[string]bool)
		for _, edge := range *resp.Edges {
			if members[edge.TargetID] {
				covered[edge.TargetID] = true
			}
		}
		resp.ModuleCoverage = &modulePriorCoverage{
			ModuleGenes:        len(moduleGenes),
			CoveredGenes:       len(covered),
			Fraction:           float64(len(covered)) / float64(len(moduleGenes)),
			ScannedModuleGenes: resp.GeneCount,
		}
	}
	return nil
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
func validateModulePriorLayer(resp *modulePriorResponse, layer string) error {
	maxFraction := 0.02
	if layer == "extended" {
		maxFraction = 0.10
	}
	const eps = 1e-6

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
			return nil
		}
		v := *weight
		if math.IsNaN(v) || math.IsInf(v, 0) || v < -eps || v > 4+4*eps {
			return fmt.Errorf("%s %s: stat_weight %v is outside [0, 4]", scope, id, v)
		}
		return nil
	}
	checkMapping := func(scope, id, status string) error {
		if layer != "default" {
			return nil
		}
		s := strings.ToLower(status)
		if strings.Contains(s, "exploratory") || strings.Contains(s, "calibrated") {
			return fmt.Errorf("%s %s: mapping_status %q is not strict and is not allowed in the default layer", scope, id, status)
		}
		return nil
	}
	checkRepresentative := func(scope, id string, representative *bool) error {
		if representative != nil && !*representative {
			return fmt.Errorf("%s %s: non-representative cluster member is not allowed in the %s layer", scope, id, layer)
		}
		return nil
	}

	for i := range resp.Rows {
		row := &resp.Rows[i]
		scope := "row"
		id := row.TFID
		if id == "" {
			return fmt.Errorf("row %d: missing tf_id", i+1)
		}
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
		if layer == "default" && row.Broad != nil && *row.Broad {
			return fmt.Errorf("%s %s: broad TF is not allowed in the default layer", scope, id)
		}
		if err := checkRepresentative(scope, id, row.IsRepresentative); err != nil {
			return err
		}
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
			if layer == "default" {
				// Edges do not carry the broad flag in the 26-column contract;
				// the 2% cap is enforced by target_fraction above.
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
			const guidance = "The default module prior needs the ReguTrace final tf_target_relations.db (default table tf_target_relations); raw background pairs DBs are not read by default. 默认 prior 需要 final tf_target_relations.db（默认表），不会读取 raw pairs 库。"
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
