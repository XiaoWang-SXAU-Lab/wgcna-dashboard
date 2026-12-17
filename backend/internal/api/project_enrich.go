package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/internal/enrich"
)

// materializeEnrichDir writes the files the enrich package needs (step3_modules.json,
// annotation.tsv, gene2go.tsv, gene2kegg.tsv) into a temp dir so the existing
// enrich.GOEnrich / KEGGEnrich / Annotate functions can run unchanged.
func materializeEnrichDir(s *projectSession) (string, error) {
	dir, err := os.MkdirTemp("", "project-enrich-*")
	if err != nil {
		return "", err
	}
	write := func(name string, data []byte) {
		if data == nil {
			return
		}
		_ = os.WriteFile(filepath.Join(dir, name), data, 0o600)
	}
	if data, err := s.p.Result("network"); err == nil {
		write("step3_modules.json", data)
	}
	for role, name := range map[string]string{"annotation": "annotation.tsv", "gene2go": "gene2go.tsv", "gene2kegg": "gene2kegg.tsv"} {
		if data, err := s.p.Input(role); err == nil {
			write(name, data)
		}
	}
	return dir, nil
}

func (h *ProjectHandler) projectAnnotation(w http.ResponseWriter, r *http.Request) {
	s := h.session(w, r)
	if s == nil {
		return
	}
	module := r.URL.Query().Get("module")
	if module == "" {
		http.Error(w, "module required", http.StatusBadRequest)
		return
	}
	dir, err := materializeEnrichDir(s)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(dir)
	genes, err := enrich.ModuleGenes(dir, module)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	rows, err := enrich.Annotate(dir, genes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

// projectAnnotationGenes returns annotation rows for an arbitrary gene set
// (Focused features nodes / overlay TFs); unlike projectAnnotation it needs no
// module assignment. Missing annotation entries come back with empty fields.
func (h *ProjectHandler) projectAnnotationGenes(w http.ResponseWriter, r *http.Request) {
	s := h.session(w, r)
	if s == nil {
		return
	}
	var q struct {
		Genes []string `json:"genes"`
	}
	if !decodeProject(w, r, &q) {
		return
	}
	genes := make([]string, 0, len(q.Genes))
	seen := map[string]struct{}{}
	for _, gene := range q.Genes {
		gene = strings.TrimSpace(gene)
		if gene == "" {
			continue
		}
		if strings.ContainsAny(gene, "\r\n") {
			http.Error(w, "gene IDs must not contain line breaks", http.StatusBadRequest)
			return
		}
		if _, ok := seen[gene]; ok {
			continue
		}
		seen[gene] = struct{}{}
		genes = append(genes, gene)
	}
	if len(genes) == 0 || len(genes) > 10000 {
		http.Error(w, "gene set must contain 1–10000 unique genes", http.StatusBadRequest)
		return
	}
	dir, err := materializeEnrichDir(s)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(dir)
	rows, err := enrich.Annotate(dir, genes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, rows)
}

func (h *ProjectHandler) projectEnrich(w http.ResponseWriter, r *http.Request) {
	s := h.session(w, r)
	if s == nil {
		return
	}
	module := r.URL.Query().Get("module")
	kind := r.URL.Query().Get("type")
	if module == "" {
		http.Error(w, "module required", http.StatusBadRequest)
		return
	}
	if kind != "go" && kind != "kegg" {
		kind = "go"
	}
	fdr := qfloat(r, "fdr")
	if fdr <= 0 || fdr > 1 {
		fdr = 0.05
	}
	top := int(qfloat(r, "top"))
	dir, err := materializeEnrichDir(s)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(dir)
	genes, err := enrich.ModuleGenes(dir, module)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var results []enrich.Result
	if kind == "go" {
		results, err = enrich.GOEnrich(dir, genes, fdr, top)
	} else {
		results, err = enrich.KEGGEnrich(dir, genes, fdr, top)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	maxCount := int(qfloat(r, "max_count"))
	if !r.URL.Query().Has("max_count") {
		maxCount = 500
	}
	if maxCount > 0 {
		kept := results[:0]
		for _, rr := range results {
			if rr.Count <= maxCount {
				kept = append(kept, rr)
			}
		}
		results = kept
	}
	writeJSON(w, http.StatusOK, results)
}

// projectEnrichGenes runs the same GO/KEGG enrichment as projectEnrich but for
// an explicit gene set (the focused-features tab) instead of a module name.
// GO/KEGG annotations and the background come from the project's imported
// gene2go/gene2kegg inputs via materializeEnrichDir.
func (h *ProjectHandler) projectEnrichGenes(w http.ResponseWriter, r *http.Request) {
	s := h.session(w, r)
	if s == nil {
		return
	}
	var q struct {
		Genes    []string `json:"genes"`
		Type     string   `json:"type"`
		FDR      float64  `json:"fdr"`
		Top      int      `json:"top"`
		MaxCount int      `json:"max_count"`
	}
	if !decodeProject(w, r, &q) {
		return
	}
	genes := make([]string, 0, len(q.Genes))
	seen := map[string]struct{}{}
	for _, gene := range q.Genes {
		gene = strings.TrimSpace(gene)
		if gene == "" {
			continue
		}
		if strings.ContainsAny(gene, "\r\n") {
			http.Error(w, "gene IDs must not contain line breaks", http.StatusBadRequest)
			return
		}
		if _, ok := seen[gene]; ok {
			continue
		}
		seen[gene] = struct{}{}
		genes = append(genes, gene)
	}
	if len(genes) == 0 || len(genes) > 10000 {
		http.Error(w, "gene set must contain 1–10000 unique genes", http.StatusBadRequest)
		return
	}
	kind := q.Type
	if kind != "go" && kind != "kegg" {
		kind = "go"
	}
	fdr := q.FDR
	if fdr <= 0 || fdr > 1 {
		fdr = 0.05
	}
	top := q.Top
	if top < 0 {
		top = 0
	}
	dir, err := materializeEnrichDir(s)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(dir)
	var results []enrich.Result
	if kind == "go" {
		results, err = enrich.GOEnrich(dir, genes, fdr, top)
	} else {
		results, err = enrich.KEGGEnrich(dir, genes, fdr, top)
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if q.MaxCount > 0 {
		kept := results[:0]
		for _, result := range results {
			if result.Count <= q.MaxCount {
				kept = append(kept, result)
			}
		}
		results = kept
	}
	writeJSON(w, http.StatusOK, results)
}

// projectExpression returns expression values for the requested genes across all
// samples, reading the filtered matrix and annotation from the project.
func (h *ProjectHandler) projectExpression(w http.ResponseWriter, r *http.Request) {
	s := h.session(w, r)
	if s == nil {
		return
	}
	genesParam := r.URL.Query().Get("genes")
	if genesParam == "" {
		http.Error(w, "genes required", http.StatusBadRequest)
		return
	}
	genes := strings.Split(genesParam, ",")
	dir, err := os.MkdirTemp("", "project-expr-*")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	defer os.RemoveAll(dir)
	if data, err := s.p.Output("filter", "step1_filtered.tsv"); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "step1_filtered.tsv"), data, 0o600)
	} else if data, err := s.p.Input("expr"); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "expr.tsv"), data, 0o600)
	}
	if data, err := s.p.Input("annotation"); err == nil {
		_ = os.WriteFile(filepath.Join(dir, "annotation.tsv"), data, 0o600)
	}
	res, err := enrich.Expression(dir, genes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
