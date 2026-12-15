package enrich

import (
	"sort"
	"strings"
)

// isPathwayID reports whether s looks like a KEGG pathway map ID (koNNNNN),
// as opposed to a KO orthology number (KNNNNN).
func isPathwayID(s string) bool {
	if len(s) != 7 || !strings.HasPrefix(s, "ko") {
		return false
	}
	for _, c := range s[2:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// pathwayBackground reads a gene -> pathway table (gene_id, ko_id holding
// koNNNNN pathway IDs, optional pathway name column). Its universe is the set of
// genes in the table, so no external KO background is needed. ok is false when
// the table does not use pathway IDs.
func pathwayBackground(data []byte) (Background, bool, error) {
	hdr, rows, err := readTable(data, true)
	if err != nil {
		return Background{}, false, err
	}
	gene := colIndex(hdr, "gene_id", "geneid", "gene")
	pw := colIndex(hdr, "ko_id", "koid", "ko", "kegg_id", "keg_id")
	name := colIndex(hdr, "pathway_name", "pathway", "kegg_pathway", "pathway_desc")
	if gene < 0 || pw < 0 {
		return Background{}, false, nil
	}
	total, pathwayLike := 0, 0
	for _, r := range rows {
		id := strings.TrimSpace(cell(r, pw))
		if id == "" {
			continue
		}
		total++
		if isPathwayID(id) {
			pathwayLike++
		}
	}
	if total == 0 || pathwayLike*2 < total {
		return Background{}, false, nil
	}
	bg := Background{Gene2Term: map[string][]string{}, TermName: map[string]string{}}
	uni := map[string]bool{}
	seen := map[string]map[string]bool{}
	for _, r := range rows {
		g := strings.TrimSpace(cell(r, gene))
		id := strings.TrimSpace(cell(r, pw))
		if g == "" || !isPathwayID(id) {
			continue
		}
		uni[g] = true
		if seen[g] == nil {
			seen[g] = map[string]bool{}
		}
		if !seen[g][id] {
			seen[g][id] = true
			bg.Gene2Term[g] = append(bg.Gene2Term[g], id)
		}
		if bg.TermName[id] == "" {
			if n := strings.TrimSpace(cell(r, name)); name >= 0 && n != "" {
				bg.TermName[id] = n
			} else {
				bg.TermName[id] = id
			}
		}
	}
	for g := range uni {
		bg.Universe = append(bg.Universe, g)
	}
	sort.Strings(bg.Universe)
	return bg, true, nil
}
