package regutrace

import (
	"bufio"
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
)

type priorThreshold struct {
	T float64
	K int
}

// loadPriorThresholds reads motif_thresholds.tsv (motif_id, t, k, ...).
// Returns nil when the file does not exist or has no usable rows.
func loadPriorThresholds(path string) map[string]priorThreshold {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 16<<20)
	if !sc.Scan() {
		return nil
	}
	hdr := strings.Split(strings.TrimRight(sc.Text(), "\r"), "\t")
	idx := map[string]int{}
	for i, h := range hdr {
		idx[strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))] = i
	}
	mi, ok1 := idx["motif_id"]
	ti, ok2 := idx["t"]
	ki, ok3 := idx["k"]
	if !ok1 || !ok2 || !ok3 {
		return nil
	}
	out := map[string]priorThreshold{}
	maxIdx := mi
	if ti > maxIdx {
		maxIdx = ti
	}
	if ki > maxIdx {
		maxIdx = ki
	}
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" {
			continue
		}
		fs := strings.Split(line, "\t")
		if len(fs) <= maxIdx {
			continue
		}
		motif := strings.TrimSpace(fs[mi])
		t, e1 := strconv.ParseFloat(strings.TrimSpace(fs[ti]), 64)
		k, e2 := strconv.Atoi(strings.TrimSpace(fs[ki]))
		if motif == "" || e1 != nil || e2 != nil || !isFinite(t) || t <= 0 || k < 1 {
			continue
		}
		out[motif] = priorThreshold{T: t, K: k}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func isFinite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// countPromoterSummaryRows returns the number of data rows (participating
// genes) in promoter-summary.tsv; 0 when unavailable.
func countPromoterSummaryRows(path string) int {
	if strings.TrimSpace(path) == "" {
		return 0
	}
	f, err := os.Open(path)
	if err != nil {
		return 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 32<<20)
	n := -1
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) != "" {
			n++
		}
	}
	if n < 0 {
		return 0
	}
	return n
}

type priorFilterSpec struct {
	allowed          func(string) bool
	testable         func(string) bool
	thresholds       map[string]priorThreshold
	totalGenes       int
	jaccard          float64
	nonspecificRatio float64
}

type priorSiteBag struct {
	intervals [][2]int64
	unplaced  int
}

func (b *priorSiteBag) count() int {
	v := b.intervals
	sort.Slice(v, func(i, j int) bool {
		if v[i][1] != v[j][1] {
			return v[i][1] < v[j][1]
		}
		return v[i][0] < v[j][0]
	})
	n := 0
	lastEnd := int64(math.MinInt64)
	for _, iv := range v {
		if n == 0 || iv[0] > lastEnd {
			n++
			lastEnd = iv[1]
		}
	}
	return n + b.unplaced
}

func priorJaccard(a, b map[string]bool) float64 {
	inter := 0
	for k := range a {
		if b[k] {
			inter++
		}
	}
	union := len(a) + len(b) - inter
	if union == 0 {
		return 1
	}
	return float64(inter) / float64(union)
}

// applyPriorUnifiedFilter streams the evidence table and writes the rows that
// pass the unified prior filters: policy/testability, per-motif thresholds
// (site p <= t and >= k independent sites per motif-target), TF cluster
// merging (Jaccard >= 0.95, representative only) and the nonspecific safety
// net (target fraction > 10%). Returns the number of data rows written.
func applyPriorUnifiedFilter(input string, out io.Writer, spec priorFilterSpec) (int, error) {
	if spec.jaccard <= 0 {
		spec.jaccard = 0.95
	}
	if spec.nonspecificRatio <= 0 {
		spec.nonspecificRatio = 0.10
	}
	type cols struct {
		tf, target, motif, p, hs, he int
	}
	findCols := func(header []string) cols {
		c := cols{tf: -1, target: -1, motif: -1, p: -1, hs: -1, he: -1}
		for i, h := range header {
			switch strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")) {
			case "tf_id":
				c.tf = i
			case "target_id":
				c.target = i
			case "motif_id":
				c.motif = i
			case "p_value":
				c.p = i
			case "hit_start":
				c.hs = i
			case "hit_end":
				c.he = i
			}
		}
		return c
	}
	readPass := func(visit func(c cols, f []string, header []string) error) ([]string, error) {
		f, err := os.Open(input)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 0, 1<<20), 32<<20)
		var header []string
		var c cols
		for sc.Scan() {
			line := strings.TrimRight(sc.Text(), "\r")
			f := strings.Split(line, "\t")
			if header == nil {
				header = f
				c = findCols(header)
				if c.tf < 0 || c.target < 0 || c.motif < 0 {
					return nil, fmt.Errorf("evidence table lacks tf_id/target_id/motif_id")
				}
				if len(spec.thresholds) > 0 && c.p < 0 {
					return nil, fmt.Errorf("evidence table lacks p_value for threshold filtering")
				}
				if err := visit(c, nil, header); err != nil {
					return nil, err
				}
				continue
			}
			if err := visit(c, f, header); err != nil {
				return nil, err
			}
		}
		if err := sc.Err(); err != nil {
			return nil, err
		}
		if header == nil {
			return nil, fmt.Errorf("evidence table is empty")
		}
		return header, nil
	}
	passRow := func(c cols, f []string) (tf, target, motif string, pOk bool, p float64, start, end int64, coords bool) {
		get := func(i int) string {
			if i < 0 || i >= len(f) {
				return ""
			}
			return strings.TrimSpace(f[i])
		}
		tf, target, motif = get(c.tf), get(c.target), get(c.motif)
		if c.p >= 0 {
			if v, err := strconv.ParseFloat(get(c.p), 64); err == nil && isFinite(v) {
				p, pOk = v, true
			}
		}
		if c.hs >= 0 && c.he >= 0 {
			s, e1 := strconv.ParseInt(get(c.hs), 10, 64)
			e, e2 := strconv.ParseInt(get(c.he), 10, 64)
			if e1 == nil && e2 == nil {
				start, end, coords = s, e, true
			}
		}
		return
	}
	passes := func(tf, motif string, hasTh bool, pOk bool, p float64, th priorThreshold) bool {
		if !spec.allowed(tf) || !spec.testable(motif) {
			return false
		}
		if hasTh && (!pOk || p > th.T) {
			return false
		}
		return true
	}

	// Pass 1: collect intervals per motif|target and the distinct target set.
	bags := map[string]*priorSiteBag{}
	allTargets := map[string]bool{}
	_, err := readPass(func(c cols, f []string, _ []string) error {
		if f == nil {
			return nil
		}
		tf, target, motif, pOk, p, start, end, coords := passRow(c, f)
		if target != "" {
			allTargets[target] = true
		}
		if target == "" || motif == "" || tf == "" {
			return nil
		}
		th, hasTh := spec.thresholds[motif]
		if !passes(tf, motif, hasTh, pOk, p, th) {
			return nil
		}
		key := motif + "\x00" + target
		bag := bags[key]
		if bag == nil {
			bag = &priorSiteBag{}
			bags[key] = bag
		}
		if coords {
			bag.intervals = append(bag.intervals, [2]int64{start, end})
		} else {
			bag.unplaced++
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	keepKey := map[string]bool{}
	for key, bag := range bags {
		motif := strings.SplitN(key, "\x00", 2)[0]
		if th, ok := spec.thresholds[motif]; ok && bag.count() < th.K {
			continue
		}
		keepKey[key] = true
	}

	// Pass 2: TF target sets from rows passing policy/testability/threshold/keep.
	tfTargets := map[string]map[string]bool{}
	_, err = readPass(func(c cols, f []string, _ []string) error {
		if f == nil {
			return nil
		}
		tf, target, motif, pOk, p, _, _, _ := passRow(c, f)
		if target == "" || motif == "" || tf == "" {
			return nil
		}
		th, hasTh := spec.thresholds[motif]
		if !passes(tf, motif, hasTh, pOk, p, th) || !keepKey[motif+"\x00"+target] {
			return nil
		}
		set := tfTargets[tf]
		if set == nil {
			set = map[string]bool{}
			tfTargets[tf] = set
		}
		set[target] = true
		return nil
	})
	if err != nil {
		return 0, err
	}

	totalGenes := spec.totalGenes
	if totalGenes <= 0 {
		totalGenes = len(allTargets)
	}
	nonspecific := map[string]bool{}
	for tf, targets := range tfTargets {
		if totalGenes > 0 && float64(len(targets))/float64(totalGenes) > spec.nonspecificRatio {
			nonspecific[tf] = true
		}
	}
	// TF clusters among specific TFs (sorted deterministic order).
	tfs := make([]string, 0, len(tfTargets))
	for tf := range tfTargets {
		if !nonspecific[tf] {
			tfs = append(tfs, tf)
		}
	}
	sort.Strings(tfs)
	type cluster struct {
		rep     string
		targets map[string]bool
	}
	var clusters []cluster
	repOf := map[string]string{}
	for _, tf := range tfs {
		targets := tfTargets[tf]
		joined := false
		for i := range clusters {
			if priorJaccard(clusters[i].targets, targets) >= spec.jaccard {
				repOf[tf] = clusters[i].rep
				for g := range targets {
					clusters[i].targets[g] = true
				}
				joined = true
				break
			}
		}
		if !joined {
			union := map[string]bool{}
			for g := range targets {
				union[g] = true
			}
			clusters = append(clusters, cluster{rep: tf, targets: union})
			repOf[tf] = tf
		}
	}

	// Pass 3: write header + rows passing every filter.
	writer := bufio.NewWriterSize(out, 1<<20)
	defer writer.Flush()
	kept := 0
	headerWritten := false
	_, err = readPass(func(c cols, f []string, header []string) error {
		if f == nil {
			_, e := writer.WriteString(strings.Join(header, "\t") + "\n")
			headerWritten = true
			return e
		}
		tf, target, motif, pOk, p, _, _, _ := passRow(c, f)
		if target == "" || motif == "" || tf == "" {
			return nil
		}
		th, hasTh := spec.thresholds[motif]
		if !passes(tf, motif, hasTh, pOk, p, th) || !keepKey[motif+"\x00"+target] {
			return nil
		}
		if nonspecific[tf] {
			return nil
		}
		if rep, ok := repOf[tf]; !ok || rep != tf {
			return nil
		}
		if _, e := writer.WriteString(strings.Join(f, "\t") + "\n"); e != nil {
			return e
		}
		kept++
		return nil
	})
	if err != nil {
		return 0, err
	}
	if !headerWritten {
		return 0, fmt.Errorf("evidence table is empty")
	}
	return kept, writer.Flush()
}
