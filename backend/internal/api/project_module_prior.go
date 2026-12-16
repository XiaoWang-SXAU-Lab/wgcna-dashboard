package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/regutrace"
	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/subproc"
)

type modulePriorResponse struct {
	Rows                  []tfTargetUpstreamRow `json:"rows"`
	GeneCount             int                   `json:"gene_count"`
	RequestedGeneCount    int                   `json:"requested_gene_count"`
	UniverseSize          int                   `json:"universe_size"`
	RequestedUniverseSize int                   `json:"requested_universe_size"`
	TestedTFs             int                   `json:"tested_tfs"`
	EnrichmentAvailable   bool                  `json:"enrichment_available"`
	CorrelationAvailable  bool                  `json:"correlation_available"`
	Provenance            map[string]string     `json:"provenance"`
	Warnings              []string              `json:"warnings"`
	// Final relations layer contract (see module_prior_contract.go). Default
	// queries read tf_target_relations; extended is explicit and never merged.
	PriorLayer         string                            `json:"prior_layer"`
	IncludeExtended    bool                              `json:"include_extended"`
	Layer              *modulePriorLayer                 `json:"layer,omitempty"`
	LayerCounts        map[string]modulePriorLayerCounts `json:"layer_counts,omitempty"`
	Excluded           map[string]int                    `json:"excluded"`
	CatalogueAvailable bool                              `json:"catalogue_available"`
	CatalogueTFCount   int                               `json:"catalogue_tf_count,omitempty"`
	ModuleCoverage     *modulePriorCoverage              `json:"module_coverage,omitempty"`
	Edges              *[]regulatoryEdge                 `json:"edges,omitempty"`
	EdgesTruncated     bool                              `json:"edges_truncated,omitempty"`
}

// The module and test universe are derived from the committed, current network,
// never accepted as arbitrary client gene lists. Expression evidence is the
// existing signed kME to this module, only when module_trait is current.
func (h *ProjectHandler) modulePriorAnalysis(w http.ResponseWriter, r *http.Request, s *projectSession, module string, opts modulePriorOptions) {
	s.mu.Lock()
	before := s.p.Snapshot()
	validity := s.p.Validity(h.engine)
	if s.busy || validity["network"] != "" {
		s.mu.Unlock()
		http.Error(w, "network is busy or stale; rerun before querying module candidates", http.StatusConflict)
		return
	}
	raw, err := s.p.Result("network")
	var network struct {
		Genes  []string `json:"genes"`
		Colors []string `json:"colors"`
	}
	if err != nil || json.Unmarshal(raw, &network) != nil || len(network.Genes) == 0 || len(network.Genes) != len(network.Colors) {
		s.mu.Unlock()
		http.Error(w, "current network gene assignments unavailable", http.StatusConflict)
		return
	}
	var genes []string
	retained := map[string]bool{}
	for i, id := range network.Genes {
		if strings.ContainsAny(id, "\r\n") || strings.TrimSpace(id) == "" {
			s.mu.Unlock()
			http.Error(w, "invalid network gene identifiers", http.StatusConflict)
			return
		}
		retained[id] = true
		if network.Colors[i] == module {
			genes = append(genes, id)
		}
	}
	if len(genes) == 0 {
		s.mu.Unlock()
		http.Error(w, "module has no current network genes", http.StatusBadRequest)
		return
	}
	db, err := s.p.InputPath("tf_target")
	if err != nil {
		s.mu.Unlock()
		http.Error(w, "TF-target prior not imported", http.StatusNotFound)
		return
	}
	var mt struct {
		Genes   []string    `json:"genes"`
		Modules []string    `json:"modules"`
		Kme     [][]float64 `json:"kme"`
	}
	correlationAvailable := false
	if validity["module_trait"] == "" {
		if data, e := s.p.Result("module_trait"); e == nil && json.Unmarshal(data, &mt) == nil {
			correlationAvailable = true
		}
	}
	s.mu.Unlock()
	correlations := map[string]float64{}
	moduleIndex := -1
	for i, name := range mt.Modules {
		if name == module {
			moduleIndex = i
			break
		}
	}
	if moduleIndex < 0 {
		correlationAvailable = false
	}
	if correlationAvailable {
		for i, id := range mt.Genes {
			if i < len(mt.Kme) && moduleIndex < len(mt.Kme[i]) {
				value := mt.Kme[i][moduleIndex]
				if !math.IsNaN(value) && !math.IsInf(value, 0) {
					correlations[id] = value
				}
			}
		}
	}
	bin, err := regutrace.Resolve()
	if err != nil {
		http.Error(w, "ReguTrace binary unavailable", http.StatusServiceUnavailable)
		return
	}
	tmp, err := os.MkdirTemp("", "rswgcna-module-prior-*")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(tmp)
	targets := filepath.Join(tmp, "targets.txt")
	universe := filepath.Join(tmp, "universe.txt")
	out := filepath.Join(tmp, "module.json")
	for path, ids := range map[string][]string{targets: genes, universe: network.Genes} {
		if err := os.WriteFile(path, []byte(strings.Join(ids, "\n")+"\n"), 0600); err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
	}
	args := modulePriorCLIArgs(db, targets, universe, out, opts)
	cmd := exec.CommandContext(r.Context(), bin, args...)
	subproc.HideWindow(cmd)
	if output, err := cmd.CombinedOutput(); err != nil {
		msg := modulePriorFailureMessage(string(output), opts)
		if msg == "" {
			msg = err.Error()
		}
		http.Error(w, fmt.Sprintf("module candidate analysis: %s", msg), http.StatusBadRequest)
		return
	}
	data, err := os.ReadFile(out)
	var response modulePriorResponse
	if err != nil || json.Unmarshal(data, &response) != nil {
		http.Error(w, "invalid module candidate response", 502)
		return
	}
	if err := applyModulePriorContract(&response, opts, genes); err != nil {
		if errors.Is(err, errLegacyPriorUnsupported) {
			http.Error(w, err.Error(), http.StatusBadRequest)
		} else {
			http.Error(w, "invalid module prior layer: "+err.Error(), http.StatusBadGateway)
		}
		return
	}
	s.mu.Lock()
	after := s.p.Snapshot()
	currentValidity := s.p.Validity(h.engine)
	changed := s.busy || (correlationAvailable && currentValidity["module_trait"] != "") || currentValidity["network"] != "" || after.Inputs["tf_target"].SHA256 != before.Inputs["tf_target"].SHA256 || after.Steps["network"].ExecutionID != before.Steps["network"].ExecutionID || after.Steps["module_trait"].ExecutionID != before.Steps["module_trait"].ExecutionID
	s.mu.Unlock()
	if changed {
		http.Error(w, "project results or prior changed; query again", http.StatusConflict)
		return
	}
	response.CorrelationAvailable = correlationAvailable
	for i := range response.Rows {
		row := &response.Rows[i]
		row.TFInNetwork = retained[row.TFID]
		if value, ok := correlations[row.TFID]; ok {
			v := value
			row.ModuleCorrelation = &v
		}
	}
	if response.Provenance == nil {
		response.Provenance = map[string]string{}
	}
	response.Provenance["prior_sha256"] = before.Inputs["tf_target"].SHA256
	response.Provenance["network_execution_id"] = before.Steps["network"].ExecutionID
	response.Provenance["module"] = module
	response.Provenance["prior_layer"] = response.PriorLayer
	response.Provenance["include_extended"] = strconv.FormatBool(response.IncludeExtended)
	if response.Layer != nil {
		if response.Layer.PromoterUpstream != nil || response.Layer.PromoterDownstream != nil {
			upstream, downstream := 0, 0
			if response.Layer.PromoterUpstream != nil {
				upstream = *response.Layer.PromoterUpstream
			}
			if response.Layer.PromoterDownstream != nil {
				downstream = *response.Layer.PromoterDownstream
			}
			response.Provenance["promoter_window"] = fmt.Sprintf("TSS -%d/+%d", upstream, downstream)
			response.Provenance["promoter_upstream"] = strconv.Itoa(upstream)
			response.Provenance["promoter_downstream"] = strconv.Itoa(downstream)
		}
		if response.Layer.Alpha != nil {
			response.Provenance["threshold_alpha"] = strconv.FormatFloat(*response.Layer.Alpha, 'g', -1, 64)
		}
		if response.Layer.MaxTargetFraction != nil {
			response.Provenance["max_target_fraction"] = strconv.FormatFloat(*response.Layer.MaxTargetFraction, 'g', -1, 64)
		}
		if response.Layer.TargetCap != nil {
			response.Provenance["target_cap"] = strconv.Itoa(*response.Layer.TargetCap)
		}
		if response.Layer.RulesVersion != "" {
			response.Provenance["rules_version"] = response.Layer.RulesVersion
		}
	}
	writeJSON(w, 200, response)
}
