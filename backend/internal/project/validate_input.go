package project

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const maxInputProblems = 6

// validateInput checks a freshly written input file before it is committed to
// the project. It rejects files the analysis worker cannot use and reports the
// first few problems in plain language, so the UI can show them to the user.
func validateInput(root, role, name string, inputs map[string]Artifact, crossCheck bool) error {
	if role == "tf_target" {
		return nil
	}
	info, err := os.Stat(name)
	if err != nil {
		return err
	}
	if info.Size() == 0 {
		return fmt.Errorf("文件为空 / The file is empty")
	}
	head, err := readHead(name, 4096)
	if err != nil {
		return err
	}
	if len(head) >= 2 && head[0] == 0x1f && head[1] == 0x8b {
		return fmt.Errorf("文件是 gzip 压缩格式，请先解压再导入 / The file is gzip-compressed; decompress it before importing")
	}
	if bytes.IndexByte(head, 0) >= 0 {
		return fmt.Errorf("文件不是文本表格（含二进制内容）；请导出为 TSV 文本 / Not a text table (binary content); export as plain TSV")
	}
	switch role {
	case "expr":
		return validateExpr(name, root, inputs, crossCheck)
	case "trait":
		return validateTrait(name, root, inputs, crossCheck)
	case "sample_info":
		return validateSampleInfo(name, root, inputs, crossCheck)
	case "annotation":
		return validateKeyed(name, []string{"gene_id", "geneid", "gene", "id"}, nil)
	case "gene2go":
		return validateKeyed(name, []string{"gene_id", "geneid", "gene"}, []string{"go_id"})
	case "gene2kegg":
		return validateKeyed(name, []string{"gene_id", "geneid", "gene"}, nil)
	}
	return nil
}

func readHead(name string, n int) ([]byte, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, n)
	m, err := io.ReadFull(f, buf)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return nil, err
	}
	return buf[:m], nil
}

// forEachRow streams a TSV file, calling fn with the 1-based line number and
// the fields of every record after the header. It returns the header.
func forEachRow(name string, fn func(line int, rec []string) []string) ([]string, []string, error) {
	f, err := os.Open(name)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	r := csv.NewReader(bufio.NewReaderSize(f, 1<<20))
	r.Comma = '\t'
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	header, err := r.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("无法读取表头 / cannot read header: %v", err)
	}
	for i := range header {
		header[i] = strings.TrimSpace(strings.TrimPrefix(header[i], "\ufeff"))
	}
	var problems []string
	line := 1
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		line++
		if err != nil {
			problems = append(problems, fmt.Sprintf("第 %d 行格式错误 / line %d malformed: %v", line, line, err))
			if len(problems) >= maxInputProblems {
				break
			}
			continue
		}
		if fn != nil {
			problems = append(problems, fn(line, rec)...)
		}
		if len(problems) >= maxInputProblems {
			break
		}
	}
	return header, problems, nil
}

func joinProblems(title string, problems []string) error {
	if len(problems) == 0 {
		return nil
	}
	return fmt.Errorf("%s\n%s", title, strings.Join(problems, "\n"))
}

func indexOf(header []string, names ...string) int {
	for i, h := range header {
		for _, n := range names {
			if strings.EqualFold(h, n) {
				return i
			}
		}
	}
	return -1
}

func isMissing(v string) bool {
	t := strings.TrimSpace(v)
	return t == "" || strings.EqualFold(t, "NA") || strings.EqualFold(t, "NaN") || t == "-"
}

func sampleSet(header []string, from int) map[string]bool {
	out := map[string]bool{}
	for i := from; i < len(header); i++ {
		out[header[i]] = true
	}
	return out
}

func existingSamples(root string, inputs map[string]Artifact, role string) (map[string]bool, bool) {
	a, ok := inputs[role]
	if !ok || a.Path == "" {
		return nil, false
	}
	path := filepath.Join(root, filepath.FromSlash(a.Path))
	ids := map[string]bool{}
	switch role {
	case "expr":
		h, err := readHeaderOnly(path)
		if err != nil || len(h) < 2 {
			return nil, false
		}
		return sampleSet(h, 1), true
	default:
		_, _, err := forEachRow(path, func(line int, rec []string) []string {
			if len(rec) > 0 {
				ids[strings.TrimSpace(rec[0])] = true
			}
			return nil
		})
		if err != nil {
			return nil, false
		}
		return ids, true
	}
}

func readHeaderOnly(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(bufio.NewReaderSize(f, 1<<20))
	r.Comma = '\t'
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	return r.Read()
}

// compareSamples reports samples that appear in only one side of a sample
// comparison. An empty result means the two sets match.
func compareSamples(what string, got, want map[string]bool) []string {
	var extra, missing []string
	for s := range got {
		if !want[s] {
			extra = append(extra, s)
		}
	}
	for s := range want {
		if !got[s] {
			missing = append(missing, s)
		}
	}
	var out []string
	if len(extra) > 0 {
		out = append(out, fmt.Sprintf("%s 中有 %d 个样本不在表达矩阵里（如 %s）/ %d %s not in the expression matrix (e.g. %s)", what, len(extra), sample3(extra), len(extra), what, sample3(extra)))
	}
	if len(missing) > 0 {
		out = append(out, fmt.Sprintf("表达矩阵中有 %d 个样本在 %s 中缺失（如 %s）/ %d expression samples missing from %s (e.g. %s)", len(missing), what, sample3(missing), len(missing), what, sample3(missing)))
	}
	return out
}

func sample3(xs []string) string {
	if len(xs) > 3 {
		xs = xs[:3]
	}
	return strings.Join(xs, ", ")
}

func validateExpr(name, root string, inputs map[string]Artifact, crossCheck bool) error {
	header, problems, err := forEachRow(name, nil)
	if err != nil {
		return err
	}
	if len(header) < 3 {
		return fmt.Errorf("表达矩阵至少需要 1 列基因 ID 和 2 个样本列 / expression matrix needs a gene ID column and at least 2 sample columns")
	}
	seen := map[string]bool{}
	for i, h := range header {
		if h == "" {
			return fmt.Errorf("表头第 %d 列为空 / header column %d is empty", i+1, i+1)
		}
		if i > 0 && seen[h] {
			return fmt.Errorf("样本名重复：%s / duplicate sample name: %s", h, h)
		}
		seen[h] = true
	}
	genes := map[string]bool{}
	header, problems, err = forEachRow(name, func(line int, rec []string) []string {
		var out []string
		if len(rec) != len(header) {
			return append(out, fmt.Sprintf("第 %d 行有 %d 列，表头有 %d 列 / line %d has %d fields, header has %d", line, len(rec), len(header), line, len(rec), len(header)))
		}
		id := strings.TrimSpace(rec[0])
		if id == "" {
			out = append(out, fmt.Sprintf("第 %d 行基因 ID 为空 / line %d has an empty gene ID", line, line))
		} else if genes[id] {
			out = append(out, fmt.Sprintf("基因 ID 重复：%s（第 %d 行）/ duplicate gene ID %s (line %d)", id, line, id, line))
		}
		genes[id] = true
		for j := 1; j < len(rec); j++ {
			v := strings.TrimSpace(rec[j])
			if isMissing(v) {
				out = append(out, fmt.Sprintf("基因 %s 样本 %s 的值为空或 NA / gene %s sample %s is empty or NA", id, header[j], id, header[j]))
			} else if _, e := strconv.ParseFloat(v, 64); e != nil {
				out = append(out, fmt.Sprintf("基因 %s 样本 %s 的值不是数字：%s / gene %s sample %s is not numeric: %s", id, header[j], v, id, header[j], v))
			}
			if len(out) >= maxInputProblems {
				break
			}
		}
		return out
	})
	if err != nil {
		return err
	}
	if err := joinProblems("表达矩阵格式有问题 / expression matrix has problems:", problems); err != nil {
		return err
	}
	if len(genes) < 2 {
		return fmt.Errorf("表达矩阵至少需要 2 个基因 / expression matrix needs at least 2 genes")
	}
	if !crossCheck {
		return nil
	}
	for _, role := range []string{"trait", "sample_info"} {
		if other, ok := existingSamples(root, inputs, role); ok {
			if msgs := compareSamples(role, sampleSet(header, 1), other); len(msgs) > 0 {
				return fmt.Errorf("表达矩阵与已导入的 %s 样本不一致：\n%s\n/ expression matrix and imported %s disagree", role, strings.Join(msgs, "\n"), role)
			}
		}
	}
	return nil
}

func validateTrait(name, root string, inputs map[string]Artifact, crossCheck bool) error {
	header, _, err := forEachRow(name, nil)
	if err != nil {
		return err
	}
	if len(header) < 2 {
		return fmt.Errorf("性状表至少需要样本 ID 列和 1 个性状列 / trait table needs a sample ID column and at least 1 trait")
	}
	missing := make([]int, len(header))
	first := make([]string, len(header))
	samples := map[string]bool{}
	header, problems, err := forEachRow(name, func(line int, rec []string) []string {
		var out []string
		if len(rec) != len(header) {
			return append(out, fmt.Sprintf("第 %d 行有 %d 列，表头有 %d 列 / line %d has %d fields, header has %d", line, len(rec), len(header), line, len(rec), len(header)))
		}
		id := strings.TrimSpace(rec[0])
		if id == "" {
			out = append(out, fmt.Sprintf("第 %d 行样本 ID 为空 / line %d has an empty sample ID", line, line))
		}
		samples[id] = true
		for j := 1; j < len(rec); j++ {
			v := strings.TrimSpace(rec[j])
			if isMissing(v) {
				missing[j]++
				if first[j] == "" {
					first[j] = id
				}
			} else if _, e := strconv.ParseFloat(v, 64); e != nil {
				out = append(out, fmt.Sprintf("样本 %s 的性状 %s 不是数字：%s / sample %s trait %s is not numeric: %s", id, header[j], v, id, header[j], v))
			}
			if len(out) >= maxInputProblems {
				break
			}
		}
		return out
	})
	if err != nil {
		return err
	}
	if err := joinProblems("性状表格式有问题 / trait table has problems:", problems); err != nil {
		return err
	}
	var miss []string
	for j := 1; j < len(header); j++ {
		if missing[j] > 0 {
			miss = append(miss, fmt.Sprintf("%s（%d 个缺失，如样本 %s）/ %s (%d missing, e.g. %s)", header[j], missing[j], first[j], header[j], missing[j], first[j]))
		}
	}
	if len(miss) > 0 {
		if len(miss) > maxInputProblems {
			miss = append(miss[:maxInputProblems], fmt.Sprintf("……另外 %d 个性状 / and %d more traits", len(miss)-maxInputProblems, len(miss)-maxInputProblems))
		}
		return fmt.Errorf("以下性状有缺失值（分析要求每个性状对所有样本都有数值，请删除该样本或该性状）/ traits with missing values (analysis needs every trait for every sample; drop the sample or the trait):\n%s", strings.Join(miss, "\n"))
	}
	if !crossCheck {
		return nil
	}
	if other, ok := existingSamples(root, inputs, "expr"); ok {
		if msgs := compareSamples("trait", samples, other); len(msgs) > 0 {
			return fmt.Errorf("性状表与表达矩阵样本不一致：\n%s\n/ trait table and expression matrix disagree", strings.Join(msgs, "\n"))
		}
	}
	return nil
}

func validateSampleInfo(name, root string, inputs map[string]Artifact, crossCheck bool) error {
	header, _, err := forEachRow(name, nil)
	if err != nil {
		return err
	}
	idCol := indexOf(header, "sample_id", "sampleid", "sample", "id")
	if idCol < 0 {
		return fmt.Errorf("样本信息表需要 sample_id 列 / sample info table needs a sample_id column")
	}
	samples := map[string]bool{}
	_, problems, err := forEachRow(name, func(line int, rec []string) []string {
		if idCol >= len(rec) {
			return []string{fmt.Sprintf("第 %d 行缺少 sample_id / line %d has no sample_id", line, line)}
		}
		id := strings.TrimSpace(rec[idCol])
		if id == "" {
			return []string{fmt.Sprintf("第 %d 行 sample_id 为空 / line %d has an empty sample_id", line, line)}
		}
		if samples[id] {
			return []string{fmt.Sprintf("sample_id 重复：%s（第 %d 行）/ duplicate sample_id %s (line %d)", id, line, id, line)}
		}
		samples[id] = true
		return nil
	})
	if err != nil {
		return err
	}
	if err := joinProblems("样本信息表格式有问题 / sample info table has problems:", problems); err != nil {
		return err
	}
	if !crossCheck {
		return nil
	}
	if other, ok := existingSamples(root, inputs, "expr"); ok {
		if msgs := compareSamples("sample_info", samples, other); len(msgs) > 0 {
			return fmt.Errorf("样本信息表与表达矩阵样本不一致：\n%s\n/ sample info and expression matrix disagree", strings.Join(msgs, "\n"))
		}
	}
	return nil
}

func validateKeyed(name string, keyNames, required []string) error {
	header, _, err := forEachRow(name, nil)
	if err != nil {
		return err
	}
	if indexOf(header, keyNames...) < 0 {
		return fmt.Errorf("表中缺少基因 ID 列（应为 %s 之一）/ table needs a gene ID column (one of %s)", strings.Join(keyNames, ", "), strings.Join(keyNames, ", "))
	}
	for _, r := range required {
		if indexOf(header, r) < 0 {
			return fmt.Errorf("表中缺少 %s 列 / table is missing the %s column", r, r)
		}
	}
	return nil
}
