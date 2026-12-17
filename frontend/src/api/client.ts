// API client for the wgcna-dashboard backend.
export interface Progress {
  step: string
  status: string
  progress: number
  message: string
}

export interface Dendrogram {
  merge: [number, number][]
  height: number[]
  order: number[]
}

export interface FilterResult {
  n_genes_before: number
  n_genes_after_low: number
  n_genes_final: number
  n_samples_before: number
  n_samples: number
  samples: string[]
  sample_tree: Dendrogram
}

export interface ModulesResult {
  genes: string[]
  colors: string[]
  module_sizes: Record<string, number>
  dendrogram: Dendrogram
}

export interface JobStatus {
  id: string
  status: 'idle' | 'running' | 'done' | 'error' | 'cancelled'
  current_step: string
  done_steps: string[]
  progress?: Progress
  error?: string
  result?: ModulesResult
}

const BASE = '/api'

export async function createJob(expr: File, params: unknown, threads?: number): Promise<{ id: string }> {
  const fd = new FormData()
  fd.append('expr', expr)
  fd.append('params', JSON.stringify(params))
  if (threads) fd.append('threads', String(threads))
  const res = await fetch(`${BASE}/jobs`, { method: 'POST', body: fd })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function getJob(id: string): Promise<JobStatus> {
  const res = await fetch(`${BASE}/jobs/${id}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function runStep(id: string, step: string, params?: unknown, threads?: number): Promise<void> {
  const fd = new FormData()
  if (params !== undefined) fd.append('params', JSON.stringify(params))
  if (threads) fd.append('threads', String(threads))
  const res = await fetch(`${BASE}/jobs/${id}/steps/${step}/run`, { method: 'POST', body: fd })
  if (!res.ok) throw new Error(await res.text())
}

export async function uploadTrait(id: string, trait: File): Promise<void> {
  const fd = new FormData()
  fd.append('trait', trait)
  const res = await fetch(`${BASE}/jobs/${id}/trait`, { method: 'POST', body: fd })
  if (!res.ok) throw new Error(await res.text())
}

export async function uploadMeta(id: string, files: Record<string, File | null>): Promise<void> {
  const fd = new FormData()
  for (const [name, file] of Object.entries(files)) {
    if (file) fd.append(name, file)
  }
  if ([...fd.entries()].length === 0) return
  const res = await fetch(`${BASE}/jobs/${id}/meta`, { method: 'POST', body: fd })
  if (!res.ok) throw new Error(await res.text())
}

export async function cancelJob(id: string): Promise<void> {
  await fetch(`${BASE}/jobs/${id}/cancel`, { method: 'POST' })
}

export interface MtaitResult {
  modules: string[]
  traits: string[]
  cor: number[][]
  p: number[][]
  eigengenes: number[][]
  genes: string[]
  kme: number[][]
}

export interface DetailResult {
  module: string
  trait_name: string
  genes: string[]
  gs: number[]
  mm: number[]
  expression: number[][]
  eigengene: number[]
  samples: string[]
}

export interface FitIndex {
  power: number
  rsq: number
  slope: number
  truncated_rsq: number
  mean_k: number
  median_k: number
  max_k: number
}

export interface SftResult {
  power_estimate: number | null
  power_source?: string // "estimate"（R² 达标）| "experience"（经验兜底）
  network_type: string
  fit_indices: FitIndex[]
  scale_free_check?: ScaleFreeCheck
}

export interface ScaleFreeCheck {
  power: number
  hist_mids: number[]
  hist_counts: number[]
  log_k: number[]
  log_p: number[]
  intercept: number
  slope: number
  adj_r2: number
}

export interface HubGene {
  gene: string
  kme: number
  gs: number
  // Standard kWithin (sum of adjacency over the full module); absent on older results.
  module_kwithin?: number
}

export interface NetNode {
  id: string
  color: string
  kme: number
  gs: number
  degree: number
  // Sum of non-diagonal TOM weights in the extracted node set (absent on older
  // results). NOT the standard full-module kWithin.
  extracted_tom_strength?: number
  // Legacy alias (pre-rename); prefer extracted_tom_strength.
  kwithin?: number
  // Standard kWithin (sum of adjacency over the full module); absent on older results.
  module_kwithin?: number
  // Scientific hub (passes the |kME| / conditional |GS| 判定).
  is_hub: boolean
  // Network seed (top max_hubs); the drawn network is built around these.
  is_seed?: boolean
  // Hub overlay: this node is a TF from the imported TF-target prior.
  is_tf?: boolean
  // Focused-features network node (local subnetwork); do not show module kME/GS.
  is_focused?: boolean
  // Hub/focused TF-target overlay metadata (only set on TF nodes).
  tf_family?: string
  tf_in_network?: boolean
  tf_in_module?: boolean
}

export interface NetEdge {
  source: string
  target: string
  weight: number
  // R-EAN edge_stability (absent when R-EAN has not run).
  stability?: number
  // Hub TF-target overlay (optional): coexpression edges leave these undefined.
  kind?: 'coexpression' | 'tf_target' | string
  confidence_label?: string
  evidence_type?: string
  stat_weight?: number
  motif_id?: string
  motif_name?: string
  n_sites?: number
  best_p?: number | null
  evidence_level?: string
}

export interface FocusedFeatureNode {
  id: string
  color: string
  degree: number
  extracted_tom_strength: number
  is_seed: boolean
  is_focused: boolean
}

export interface FocusedFeatureResult {
  input_genes: string[]
  matched_genes: string[]
  excluded_genes: string[]
  warnings: string[]
  modules: string[]
  cross_module: boolean
  network: { nodes: FocusedFeatureNode[]; edges: NetEdge[] }
  network_type: string
  power: number
  tom_type: string
  tom_denom: string
  weight_threshold: number
  top_neighbors: number
  max_nodes: number
  candidate_pool_size: number
  matched_count: number
  excluded_count: number
  tom_scope: string
  method_version: string
  n_nodes: number
  n_edges: number
}

export interface NetworkResult {
  nodes: NetNode[]
  edges: NetEdge[]
}

export interface HubResult {
  module: string
  trait_name: string
  hub_genes: HubGene[]
  network: NetworkResult
  // Worker-emitted metadata (absent on older result files).
  raw_edge_count?: number
  node_count?: number
  used_threshold?: number
  tom_scope?: string
  tom_pool_size?: number
  weight_type?: string
  network_type?: string
  power?: number
  edge_set_completeness?: string
}

export interface ReanEdge {
  source: string
  target: string
  pass_count?: number
  // null when there are no valid network replicates (denominator = valid).
  stability: number | null
}

export interface ReanResult {
  module: string
  n_bootstraps: number
  attempted?: number
  valid?: number
  invalid?: number
  seed: number
  threshold: number
  power: number
  network_type?: string
  tom_type?: string
  tom_denom?: string
  scope: string
  edges: ReanEdge[]
}

export interface HubPriorityGene {
  gene: string
  kwithin: number
  kme_signed: number
  kme_abs: number
  rank_lower: number
  rank_upper: number
  midrank_median: number | null
  midrank_p05: number | null
  midrank_p95: number | null
  mean_top_k: number | null
}

export interface HubPriorityInvalidReason {
  reason: string
  count: number
}

export interface HubPriorityResult {
  module: string
  method_version: string
  scope: string
  n_bootstraps: number
  attempted: number
  valid: number
  invalid: number
  invalid_reasons: HubPriorityInvalidReason[]
  seed: number
  top_k: number
  resampling: string
  tie_tol: number
  design_confirmed: boolean
  trait_source: string
  power: number
  network_type: string
  gene_count: number
  sample_count: number
  limited: boolean
  direction_undetermined: number
  strata_column: string
  stratum_count: number
  strata_counts: number[]
  strata_fingerprint: string
  gene_fingerprint: string
  sample_fingerprint: string
  resource_note: string
  genes: HubPriorityGene[]
}

// Report envelope returned by the candidate-priority report endpoint. It carries the
// report's OWN provenance (project/execution/upstream/inputs/params) so the frontend
// can verify it belongs to the captured execution instead of guessing from live state.
export interface CandidateReportEnvelope {
  project_id: string
  step: string
  execution_id: string
  engine: string
  params: Record<string, unknown>
  inputs: Record<string, string>
  upstream: Record<string, string>
  validity: string
  result: HubPriorityResult
}

export interface EvidenceSuggestion {
  project_id: string
  execution_id: string
  provenance: string
  gene_ids: string[]
  fact_ids: string[]
  explanations: string[]
  limitations: string[]
  plan_preview: string[]
  claims?: Record<string, unknown>
}

// Server-rebuilt evidence bundle summary + deterministic offline suggestion.
// The backend rebuilds from the current atomic report envelope; this response
// never contains a client-supplied bundle or a Diagnostic string.
export interface HubPriorityEvidence {
  project_id: string
  execution_id: string
  engine: string
  provenance: string
  valid: number
  invalid: number
  gene_count: number
  full_coverage: boolean
  candidate_count: number
  fact_count: number
  summary: string
  limitations: string[]
  offline: boolean
  suggestion: EvidenceSuggestion
  rendered: string
}

export async function getResult<T>(id: string, step: string): Promise<T> {
  const res = await fetch(`${BASE}/jobs/${id}/results/${step}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface AnnotationRow {
  gene_id: string
  gene_name: string
  symbol: string
  description: string
}

export interface EnrichResult {
  id: string
  description: string
  ontology: string
  gene_ratio: string
  bg_ratio: string
  pvalue: number
  'p.adjust': number
  qvalue: number
  gene_id: string[]
  count: number
}

export async function getAnnotation(id: string, module: string): Promise<AnnotationRow[]> {
  const res = await fetch(`${BASE}/jobs/${id}/annotation?module=${encodeURIComponent(module)}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function getEnrich(
  id: string,
  module: string,
  type: 'go' | 'kegg',
  fdr = 0.05,
  top = 0,
  maxCount = 500,
): Promise<EnrichResult[]> {
  const res = await fetch(
    `${BASE}/jobs/${id}/enrich?module=${encodeURIComponent(module)}&type=${type}&fdr=${fdr}&top=${top}&max_count=${maxCount}`,
  )
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface ExpressionRow {
  gene: string
  values: number[]
  symbol: string
  gene_name: string
  description: string
  mean: number
}

export interface ExpressionResult {
  samples: string[]
  rows: ExpressionRow[]
}

export async function getExpression(id: string, genes: string[]): Promise<ExpressionResult> {
  const res = await fetch(`${BASE}/jobs/${id}/expression?genes=${encodeURIComponent(genes.join(','))}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface SampleInfo {
  sample_id: string
  attrs: Record<string, string>
}

export async function getSampleInfo(id: string): Promise<SampleInfo[]> {
  const res = await fetch(`${BASE}/jobs/${id}/sample-info`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function loadDemoApi(threads?: number): Promise<{ id: string }> {
  const q = threads ? `?threads=${threads}` : ''
  const res = await fetch(`${BASE}/demo/load${q}`, { method: 'POST' })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface GOVersionInfo {
  current: string
  latest: string
  update_available: boolean
  error?: string
}

export async function getGOVersion(): Promise<GOVersionInfo> {
  const res = await fetch(`${BASE}/meta/go-version`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function updateGO(): Promise<{ version: string }> {
  const res = await fetch(`${BASE}/meta/go-update`, { method: 'POST' })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

// ---- AI navigator ----

export interface AIConfig {
  provider: string
  base_url: string
  model: string
  configured: boolean
}

export async function getAIConfig(): Promise<AIConfig> {
  const res = await fetch(`${BASE}/ai/config`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function saveAIConfig(cfg: {
  provider: string
  base_url?: string
  model?: string
  api_key?: string
}): Promise<void> {
  const res = await fetch(`${BASE}/ai/config`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(cfg),
  })
  if (!res.ok) throw new Error(await res.text())
}

export async function chatStream(
  question: string,
  errorCtx: string,
  onDelta: (delta: string) => void,
  ctx?: { jobId?: string; module?: string },
): Promise<void> {
  const res = await fetch(`${BASE}/ai/chat`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ question, error: errorCtx, job_id: ctx?.jobId ?? '', module: ctx?.module ?? '' }),
  })
  if (!res.ok) throw new Error(await res.text())
  const reader = res.body!.getReader()
  const decoder = new TextDecoder()
  let buf = ''
  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    buf += decoder.decode(value, { stream: true })
    const parts = buf.split('\n\n')
    buf = parts.pop() ?? ''
    for (const part of parts) {
      if (!part.startsWith('data: ')) continue
      const msg = JSON.parse(part.slice(6))
      if (msg.delta) onDelta(msg.delta)
      if (msg.error) throw new Error(msg.error)
    }
  }
}

// plotUrl builds a backend-rendered plot URL.
// kind: 'sft' | 'dendrogram'; params: e.g. { mode:'pdf', size:2.4, ... }.
export function plotUrl(id: string, kind: string, params: Record<string, string | number> = {}): string {
  const q = new URLSearchParams()
  for (const [k, v] of Object.entries(params)) q.set(k, String(v))
  return `${BASE}/jobs/${id}/plots/${kind}?${q}`
}

// ---- module overview ----

export interface OverviewData {
  genes: string[]
  samples: string[]
  z: number[][]
  modules: string[]
  module_order: string[]
  eigengenes: Record<string, number[]>
  kme: Record<string, number>
  enrich: Record<string, { term: string; padj: number }[]>
  module_sizes: Record<string, number>
  enrich_type: string
  enrich_ok: boolean
}

export interface OverviewNetwork {
  nodes: { id: string; symbol: string; color: string; degree: number; kme: number; k_within: number; k_cross: number; cross_degree: number }[]
  edges: { source: string; target: string; weight: number; type: 'intra' | 'inter' }[]
  mode: string
  weight_type: string
}

export interface ClusterResult {
  genes: string[]
  samples: string[]
  clusters: string[]
  cluster_order: string[]
  centers: Record<string, number[]>
  score: number[]
  method: string
  k: number
  degenerate?: boolean
  metrics?: { ks: number[]; wss: number[]; xb: number[]; pc: number[] }
}

export async function getOverview(id: string, type: 'go' | 'kegg' = 'go', onto = '', fdr = 0.05, top = 5): Promise<OverviewData> {
  const res = await fetch(`${BASE}/jobs/${id}/overview?type=${type}&onto=${onto}&fdr=${fdr}&top=${top}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function getOverviewNetwork(
  id: string,
  mode: 'intra' | 'inter' | 'combined' = 'intra',
  maxNodes = 2000,
  minPerModule = 20,
  intraPerGene = 8,
  interPerPair = 20,
  interBudget = 300,
  hideGrey = true,
): Promise<OverviewNetwork> {
  const res = await fetch(`${BASE}/jobs/${id}/overview/network?mode=${mode}&max_nodes=${maxNodes}&min_per_module=${minPerModule}&intra_per_gene=${intraPerGene}&inter_per_pair=${interPerPair}&inter_budget=${interBudget}&hide_grey=${hideGrey}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function runOverviewNetwork(id: string, percentile = 10): Promise<void> {
  const res = await fetch(`${BASE}/jobs/${id}/overview/network?percentile=${percentile}`, { method: 'POST' })
  if (!res.ok) throw new Error(await res.text())
}

export async function runCluster(id: string, method: 'kmeans' | 'cmeans', k = 0, seed = 42, kmax = 12): Promise<void> {
  const res = await fetch(`${BASE}/jobs/${id}/overview/cluster?method=${method}&k=${k}&seed=${seed}&kmax=${kmax}`, { method: 'POST' })
  if (!res.ok) throw new Error(await res.text())
}

export async function getCluster(id: string): Promise<ClusterResult> {
  const res = await fetch(`${BASE}/jobs/${id}/overview/cluster`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface ClusterElbow {
  method: string
  ks: number[]
  wss: number[]
  xb: number[]
  pc: number[]
  suggested_k: number
}

export async function runClusterElbow(id: string, method: 'kmeans' | 'cmeans', seed = 42, kmax = 12): Promise<void> {
  const res = await fetch(`${BASE}/jobs/${id}/overview/elbow?method=${method}&seed=${seed}&kmax=${kmax}`, { method: 'POST' })
  if (!res.ok) throw new Error(await res.text())
}

export async function getClusterElbow(id: string): Promise<ClusterElbow> {
  const res = await fetch(`${BASE}/jobs/${id}/overview/elbow`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export function overviewExportUrl(id: string, mode: 'modules' | 'clusters'): string {
  return `${BASE}/jobs/${id}/overview/export.xlsx?mode=${mode}`
}

export interface ReportStatus {
  state: 'running' | 'done' | 'error'
  message: string
  dir: string
  done: string[]
  warnings?: string[]
  total?: number
  preview_url?: string
}

export async function exportReport(id: string, dir: string, name: string, type: 'go' | 'kegg' = 'go', lang = 'zh'): Promise<{ dir: string }> {
  const fd = new FormData()
  fd.append('dir', dir)
  if (name) fd.append('name', name)
  fd.append('type', type)
  fd.append('lang', lang)
  const res = await fetch(`${BASE}/jobs/${id}/report/export`, { method: 'POST', body: fd })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function getReportStatus(id: string): Promise<ReportStatus> {
  const res = await fetch(`${BASE}/jobs/${id}/report/status`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function pickFolder(): Promise<string> {
  const res = await fetch(`${BASE}/folder-picker`)
  if (!res.ok) throw new Error(await res.text())
  const d = await res.json()
  return d.dir
}

// ---- toolkits ----

export interface EggnogConvertResult {
  kingdom: string
  stats: { genes: number; go_count: number; ko_count: number; ko_filtered: number; go_terms: number; ko_terms: number }
  annotation: string
  gene2go: string
  gene2kegg: string
}

export async function convertEggnog(file: File, kingdom: string): Promise<EggnogConvertResult> {
  const fd = new FormData()
  fd.append('file', file)
  fd.append('kingdom', kingdom)
  const res = await fetch(`${BASE}/toolkits/eggnog`, { method: 'POST', body: fd })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface BlastMergeResult {
  stats: { genes: number; from_blast: number; from_base: number; blast_hits: number }
  annotation: string
}

export async function blastMerge(blast: File, reference: File, base: File | null, maxEvalue: number, minPident: number): Promise<BlastMergeResult> {
  const fd = new FormData()
  fd.append('blast', blast)
  fd.append('reference', reference)
  if (base) fd.append('base', base)
  fd.append('max_evalue', String(maxEvalue))
  fd.append('min_pident', String(minPident))
  const res = await fetch(`${BASE}/toolkits/blast-merge`, { method: 'POST', body: fd })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

// ---- ReguTrace toolkit ----

export interface RegutraceLibraryInfo {
  key: string
  name: string
  count: number
}

export interface RegutraceReferencePackInfo {
  key: string
  version: string
  species?: string
  assembly?: string
  motif_scope?: string
  tools?: Record<string, string>
  promoter_len?: number
  downstream?: number
  pvalue?: number
  gene_biotype?: string
}

export interface RegutraceToolStatus {
  name: string
  version?: string
  license?: string
  status: 'ok' | 'missing' | 'checksum_mismatch' | 'error'
  error?: string
}

export interface RegutraceInfo {
  motif_library: string
  motif_count: number
  libraries: RegutraceLibraryInfo[]
  packs: RegutraceReferencePackInfo[]
  tools?: RegutraceToolStatus[]
}

export interface RegutraceParams {
  promoter_len: number
  downstream: number
  pvalue: number
  background: [number, number, number, number]
  background_mode?: 'uniform' | 'empirical'
  threads: number
  include_single_domain_fallback?: boolean
  reuse_exact_pwm?: boolean
  phase3_artifacts?: boolean
  use_scan_cache?: boolean
  sites_only?: boolean
  mapping_mode?: 'strict' | 'balanced' | 'exploratory'
}

export interface RegutraceInputs {
  genome: string
  gff: string
  motifs: string
  motif_library_key?: string
  tf_map?: string
  tf_genes?: string
  proteins?: string
  cds?: string
  hmm?: string
  family_map?: string
  trace?: string
  reference_pack?: string
  annotation?: string
  annotation_source: string
  genome_bytes: number
  gff_bytes: number
}

export interface RegutraceDiagnostic {
  severity: 'error' | 'warning' | 'info'
  code: string
  message: string
  file?: string
  line?: number
  context?: Record<string, string>
  suggestion?: string
}

export interface RegutraceReport {
  tool: string
  version: string
  command: string
  inputs: Record<string, string>
  summary: { errors: number; warnings: number; infos: number }
  diagnostics: RegutraceDiagnostic[]
}

export interface RegutraceCountItem {
  id: string
  name: string
  targets: number
  hits: number
  edges: number
}

export interface RegutraceTFCatalogueItem {
  id: string
  name: string
  family: string
  status: string
  description?: string
  motifs: string[]
  mapping_status: string
  mapping_method?: string
  reference_tf_id?: string
  motif_count: number
  target_count: number
  testable_motifs?: number
  unattainable_motifs?: number
  domain_architecture?: string
  protein_length?: number
  diagnostic_reason?: string
}

export interface RegutraceSummary {
  tf_catalogue?: RegutraceTFCatalogueItem[]
  tf_identified?: number
  tf_mapped?: number
  motifs_scanned?: number
  genes: number
  promoters: number
  motif_library_size: number
  motifs_with_hits: number
  motif_hits: number
  tf_target_pairs: number
  tf_target_edges: number
  unique_tfs: number
  unique_targets: number
  unique_motifs: number
  evidence_level_d: number
  threads?: number
  annotation_source: string
  top_tfs: RegutraceCountItem[]
  top_motifs: RegutraceCountItem[]
  motif_target_pairs: number
  tf_ambiguous?: number
  tf_families?: number
  unmapped_tfs?: number
  tfs_with_targets?: number
  tfs_with_testable_motifs?: number
  actual_target_coverage?: number
  mapping_status_counts?: Record<string, number>
  unique_pwms?: number
  pwm_groups?: number
  testable_motifs?: number
  unattainable_motifs?: number
  not_scanned_motifs?: number
  candidate_sites?: number
  background_mode?: string
  background_frequencies?: number[]
  reference_pack?: string
  scan_runtime_seconds?: number
  cache_hits?: number
  cache_misses?: number
  testability_available: boolean
  site_table_available: boolean
  scan_manifest_available: boolean
  site_only?: boolean
  metadata_warnings?: string[]
}

export interface RegutraceJob {
  id: string
  status: 'uploaded' | 'validating' | 'validated' | 'running' | 'succeeded' | 'failed' | 'cancelled'
  stage: string
  message: string
  progress: number
  error?: string
  created_at: string
  updated_at: string
  params: RegutraceParams
  inputs: RegutraceInputs
  diagnostics?: RegutraceReport
  summary?: RegutraceSummary
}

export interface RegutraceQueryRow {
  tf_id: string
  tf_symbol: string
  tf_name?: string
  tf_description?: string
  tf_family?: string
  target_id: string
  target_symbol: string
  target_description?: string
  annotation_source: string
  evidence_type?: string
  evidence_level?: string
  method?: string
  source?: string
  pmid?: string
  condition?: string
  promoter_start?: number
  promoter_end?: number
  motif_id?: string
  motif_name?: string
  consensus?: string
  hit_start?: number
  hit_end?: number
  strand?: string
  score?: number
  p_value?: number
  notes?: string
  mapping_status: string
  testability_status: string
  shared_motif_tfs: number
  shared_motif_tf_ids?: string[]
}

export interface RegutraceQueryResult {
  total: number
  limit: number
  offset: number
  rows: RegutraceQueryRow[]
}

export interface RegutraceDonorInfo {
  tf_id: string
  tf_symbol?: string
  tf_family?: string
}

export interface RegutraceTFInfo {
  id: string
  symbol: string
  name?: string
  family?: string
  donors?: RegutraceDonorInfo[]
}

export interface RegutraceGFFSegment {
  start: number
  end: number
  phase?: number
}

export interface RegutraceDomainInfo {
  protein_id?: string
  model_name?: string
  model_accession?: string
  family?: string
  subfamily?: string
  protein_start: number
  protein_end: number
  model_start?: number
  model_end?: number
  model_length?: number
  full_evalue?: number
  conditional_evalue?: number
  independent_evalue?: number
  domain_score?: number
  genomic?: RegutraceGFFSegment[]
}

export interface RegutraceTranscriptModel {
  id: string
  name?: string
  chrom?: string
  start: number
  end: number
  strand: string
  biotype?: string
  protein_id?: string
  exons: RegutraceGFFSegment[]
  cds: RegutraceGFFSegment[]
  five_utr?: RegutraceGFFSegment[]
  three_utr?: RegutraceGFFSegment[]
  projected_domains?: RegutraceDomainInfo[]
  projection_note?: string
}

export interface RegutraceGeneModel {
  gene_id: string
  name?: string
  chrom: string
  start: number
  end: number
  strand: string
  biotype?: string
  transcripts: RegutraceTranscriptModel[]
}

export interface RegutraceTFProtein {
  protein_id: string
  length: number
  sequence?: string
  domains: RegutraceDomainInfo[]
}

export interface RegutraceTFMotifMapping {
  motif_id: string
  motif_name?: string
  reference_tf_id?: string
  mapping_method?: string
  mapping_status: string
  mapping_confidence?: string
  domain_mode?: string
  extraction_family?: string
  pwm_hash?: string
  matrix_length?: number
  information_content?: number
  matrix?: number[][]
  testability_status: string
  min_pvalue?: number
  requested_pvalue?: number
  attainable?: boolean
  shared_pwm_tf_count?: number
}

export interface RegutraceTargetGeneView {
  target_id: string
  target_name: string
  default_transcript?: string
  gene?: RegutraceGeneModel
}

export interface RegutraceTFView {
  available: boolean
  reason?: string
  tf_id: string
  tf_name: string
  tf_symbol?: string
  tf_family?: string
  tf_status?: string
  tf_source?: string
  default_transcript?: string
  gene?: RegutraceGeneModel
  proteins?: RegutraceTFProtein[]
  motif_mappings?: RegutraceTFMotifMapping[]
  mapping_status: string
  mapping_method?: string
  mapping_confidence?: string
  reference_tf_id?: string
  target_count: number
  shared_pwm_tf_count: number
  diagnostic_reason?: string
  target_gene?: RegutraceTargetGeneView
}

export async function getRegutraceTFView(id: string, tf: string, target?: string): Promise<RegutraceTFView> {
  const params = new URLSearchParams({ tf })
  if (target) params.set('target', target)
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/tf?${params}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface RegutracePromoterHit {
  motif_id: string
  motif_name?: string
  consensus?: string
  start: number
  end: number
  promoter_start?: number
  promoter_end?: number
  genomic_start?: number
  genomic_end?: number
  strand: string
  score?: number
  p_value?: number
  site: string
  matched_site: string
  tfs: RegutraceTFInfo[]
}

export interface RegutracePromoterView {
  target_id: string
  target_symbol: string
  target_description?: string
  annotation_source: string
  chrom?: string
  start?: number
  end?: number
  strand?: string
  length: number
  sequence: string
  tss_position: number
  hits: RegutracePromoterHit[]
}

export async function getRegutraceInfo(): Promise<RegutraceInfo> {
  const res = await fetch(`${BASE}/toolkits/regutrace/info`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export function createRegutraceJob(
  files: { genome: File; gff: File; motifs?: File | null; motifLibrary?: string; tfMap?: File | null; tfGenes?: File | null; proteins?: File | null; cds?: File | null; hmm?: File | null; familyMap?: File | null; trace?: File | null; referencePack?: string; customPack?: File | null; annotation?: File | null },
  onProgress?: (fraction: number) => void,
): Promise<RegutraceJob> {
  return new Promise((resolve, reject) => {
    const fd = new FormData()
    fd.append('genome', files.genome)
    fd.append('gff', files.gff)
    if (files.motifs) fd.append('motifs', files.motifs)
    if (files.motifLibrary) fd.append('motif_library', files.motifLibrary)
    if (files.tfMap) fd.append('tf_map', files.tfMap)
    if (files.tfGenes) fd.append('tf_genes', files.tfGenes)
    if (files.proteins) fd.append('proteins', files.proteins)
    if (files.cds) fd.append('cds', files.cds)
    if (files.hmm) fd.append('hmm', files.hmm)
    if (files.familyMap) fd.append('family_map', files.familyMap)
    if (files.trace) fd.append('trace', files.trace)
    if (files.referencePack) fd.append('reference_pack', files.referencePack)
    if (files.customPack) fd.append('custom_pack', files.customPack)
    if (files.annotation) fd.append('annotation', files.annotation)
    const xhr = new XMLHttpRequest()
    xhr.open('POST', `${BASE}/toolkits/regutrace/jobs`)
    xhr.upload.onprogress = (e) => {
      if (e.lengthComputable && onProgress) onProgress(e.loaded / e.total)
    }
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        try { resolve(JSON.parse(xhr.responseText)) } catch (e) { reject(e) }
      } else {
        reject(new Error(xhr.responseText || `HTTP ${xhr.status}`))
      }
    }
    xhr.onerror = () => reject(new Error('upload failed'))
    xhr.send(fd)
  })
}

export interface RegutraceIDMapPreview {
  rows: number
  unique_sources: number
  source_found: number
  target_found: number
  conflicts: number
  duplicate_rows: number
  mapped_targets: number
  total_genes: number
  coverage: number
  annotation_entries: number
  applied_sources?: number
  overwritten?: number
  repaired_rows?: number
  unmatched_sources?: string[]
  missing_targets?: string[]
  conflict_examples?: string[]
}

async function regutraceIDMapRequest(id: string, action: 'preview' | 'apply', file: File): Promise<RegutraceIDMapPreview> {
  const fd = new FormData()
  fd.append('file', file)
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/id-map/${action}`, { method: 'POST', body: fd })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export function previewRegutraceIDMap(id: string, file: File): Promise<RegutraceIDMapPreview> {
  return regutraceIDMapRequest(id, 'preview', file)
}

export function applyRegutraceIDMap(id: string, file: File): Promise<RegutraceIDMapPreview> {
  return regutraceIDMapRequest(id, 'apply', file)
}

export async function startRegutraceJob(id: string, mode: 'validate' | 'run', params: RegutraceParams): Promise<RegutraceJob> {
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/${mode}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(params),
  })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function getRegutraceJob(id: string): Promise<RegutraceJob> {
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function cancelRegutraceJob(id: string): Promise<void> {
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/cancel`, { method: 'POST' })
  if (!res.ok) throw new Error(await res.text())
}

export async function queryRegutrace(
  id: string,
  opts: { direction: 'tf' | 'target'; q: string; motif?: string; maxP?: number; limit?: number; offset?: number },
): Promise<RegutraceQueryResult> {
  const p = new URLSearchParams()
  p.set('direction', opts.direction)
  p.set('q', opts.q)
  if (opts.motif) p.set('motif', opts.motif)
  if (opts.maxP !== undefined) p.set('max_p', String(opts.maxP))
  if (opts.limit !== undefined) p.set('limit', String(opts.limit))
  if (opts.offset !== undefined) p.set('offset', String(opts.offset))
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/query?${p}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function getRegutracePromoter(id: string, target: string): Promise<RegutracePromoterView> {
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/promoter?target=${encodeURIComponent(target)}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface RegutraceSiteEvidenceResult {
  total: number
  rows: RegutraceQueryRow[]
}

export interface RegutraceSiteQuery {
  target: string
  motif: string
  promoter_start?: number
  promoter_end?: number
  hit_start?: number
  hit_end?: number
  strand?: string
  tf?: string
}

export async function getRegutraceSiteEvidence(
  id: string,
  q: RegutraceSiteQuery,
): Promise<RegutraceSiteEvidenceResult> {
  const p = new URLSearchParams({ target: q.target, motif: q.motif })
  if (q.promoter_start !== undefined) p.set('promoter_start', String(q.promoter_start))
  if (q.promoter_end !== undefined) p.set('promoter_end', String(q.promoter_end))
  if (q.hit_start !== undefined) p.set('hit_start', String(q.hit_start))
  if (q.hit_end !== undefined) p.set('hit_end', String(q.hit_end))
  if (q.strand) p.set('strand', q.strand)
  if (q.tf) p.set('tf', q.tf)
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/site?${p}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export type RegutraceExportFormat = 'sqlite' | 'tsv' | 'csv' | 'tsv.gz' | 'csv.gz' | 'jsonl.gz'

export interface RegutraceMotifSummary {
  id: string
  name: string
  consensus: string
  length: number
  pwm_hash?: string
  information_content: number
  family?: string
  donor_species?: string[]
  source?: string
  method?: string
  license?: string
  qc_status?: string
  mapped_tfs?: string[]
  mapped_tf_families?: string[]
  shared_pwm_tf_count: number
  testability_status: string
  min_pvalue?: number
  requested_pvalue?: number
  attainable?: boolean
  evidence_rows: number
  family_resource: boolean
}

export interface RegutraceMotifListResult {
  total: number
  limit: number
  offset: number
  rows: RegutraceMotifSummary[]
}

export interface RegutraceMotifDetail extends RegutraceMotifSummary {
  matrix?: number[][]
  tfs: Array<{
    tf_id: string
    tf_symbol?: string
    tf_family?: string
    mapping_status: string
    mapping_method?: string
    reference_tf_id?: string
    domain_mode?: string
  }>
  registry?: Array<Record<string, string>>
  specificity_groups?: string[]
  background_mode?: string
  background?: number[]
  target_count: number
  testability_known: boolean
  note?: string
}

export async function getRegutraceMotifs(
  id: string,
  opts: { q?: string; family?: string; species?: string; status?: string; limit?: number; offset?: number } = {},
): Promise<RegutraceMotifListResult> {
  const p = new URLSearchParams()
  for (const [key, value] of Object.entries(opts)) {
    if (value !== undefined && value !== '') p.set(key, String(value))
  }
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/motifs?${p}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function getRegutraceMotif(id: string, motif: string): Promise<RegutraceMotifDetail> {
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/motifs/${encodeURIComponent(motif)}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface RegutraceTFTargetRow {
  target_id: string
  target_symbol: string
  target_description?: string
  best_p_value?: number
  best_score?: number
  site_count: number
  max_motif_sites?: number
  motif_ids: string[]
  motif_names?: string[]
  mapping_statuses: string[]
  evidence_level: string
  shared_motif_tfs: number
  promoter_start?: number
  promoter_end?: number
  hit_start?: number
  hit_end?: number
  strand?: string
}

export type RegutraceMotifPolicy = 'all' | 'best' | 'reps'

export interface RegutracePolicyInfo {
  policy: RegutraceMotifPolicy
  selected_motifs: number
  fixed_mappings: number
  exploratory_selected: number
  coordinate_available: boolean
  specificity_available: boolean
  uncoordinated_motifs?: number
  fallback: boolean
  note?: string
}

export interface RegutraceTFTargetResult {
  total: number
  limit: number
  offset: number
  tf_id: string
  motif_policy?: RegutracePolicyInfo
  rows: RegutraceTFTargetRow[]
}

export async function getRegutraceTFTargets(
  id: string,
  tf: string,
  opts: { limit?: number; offset?: number; motif?: string; mapping_status?: string; motif_policy?: RegutraceMotifPolicy; max_p?: number; min_sites?: number } = {},
): Promise<RegutraceTFTargetResult> {
  const p = new URLSearchParams({ tf })
  for (const [key, value] of Object.entries(opts)) {
    if (value !== undefined && value !== '') p.set(key, String(value))
  }
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/targets?${p}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface RegutraceRegulatorRow {
  tf_id: string
  tf_symbol: string
  tf_family?: string
  best_p_value?: number
  best_score?: number
  site_count: number
  motif_ids: string[]
  mapping_statuses: string[]
  evidence_level: string
  shared_motif_tfs: number
}

export interface RegutraceRegulatorResult {
  total: number
  limit: number
  offset: number
  target_id: string
  motif_policy?: RegutraceMotifPolicy
  rows: RegutraceRegulatorRow[]
}

export async function getRegutraceRegulators(
  id: string,
  target: string,
  opts: { limit?: number; offset?: number; motif?: string; mapping_status?: string; motif_policy?: RegutraceMotifPolicy; max_p?: number } = {},
): Promise<RegutraceRegulatorResult> {
  const p = new URLSearchParams({ target })
  for (const [key, value] of Object.entries(opts)) {
    if (value !== undefined && value !== '') p.set(key, String(value))
  }
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/regulators?${p}`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface RegutraceEnrichmentRow {
  motif_id: string
  motif_name?: string
  testability_status: string
  gene_set_size: number
  background_size: number
  observed_motif_genes: number
  background_motif_genes: number
  expected_overlap: number
  enrichment_ratio: number
  odds_ratio: number
  p_value: number
  bh_q_value: number
  contributing_genes: string[]
  contributing_genes_truncated: boolean
}

export interface RegutraceEnrichmentResult {
  gene_set_size: number
  background_size: number
  background_source: string
  motif_count: number
  multiple_testing_scope: string
  rows: RegutraceEnrichmentRow[]
  caveats: string[]
}

export async function enrichRegutrace(
  id: string,
  body: { gene_set: string[]; background?: string[]; motif_ids: string[]; max_p_value?: number },
): Promise<RegutraceEnrichmentResult> {
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/enrich`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export interface RegutraceProvenance {
  job_id: string
  tool?: string
  tool_version?: string
  command?: string
  inputs: Array<{ role: string; name: string; size?: number; sha256?: string }>
  reference_pack?: { key?: string; version?: string; species?: string; assembly?: string; checksums?: Record<string, string> }
  analysis: Record<string, unknown>
  scan_manifest?: unknown
  testability?: Record<string, number>
  warnings?: string[]
  limitations: string[]
}

export async function getRegutraceProvenance(id: string): Promise<RegutraceProvenance> {
  const res = await fetch(`${BASE}/toolkits/regutrace/jobs/${id}/provenance`)
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export function regutracePriorUrl(
  id: string,
  policy: 'strict' | 'strict_calibrated' | 'extended' | 'selected',
  opts: { tfs?: string[]; includeExploratory?: boolean } = {},
): string {
  const p = new URLSearchParams({ kind: 'prior', policy })
  if (opts.tfs?.length) p.set('tfs', opts.tfs.join(','))
  if (opts.includeExploratory) p.set('include_exploratory', 'true')
  return `${BASE}/toolkits/regutrace/jobs/${id}/export?${p.toString()}`
}

export function regutraceBackgroundUrl(
  id: string,
  kind: 'tf_catalogue' | 'tf_motif' | 'manifest' | 'sites',
  mode: 'strict' | 'balanced' | 'exploratory',
): string {
  const p = new URLSearchParams({ kind, mode })
  return `${BASE}/toolkits/regutrace/jobs/${id}/export?${p.toString()}`
}

export function regutraceRegulatoryBackgroundDbUrl(id: string): string {
  // Only the filtered, admission-controlled background can be exported (the
  // unfiltered "all" option was removed).
  return `${BASE}/toolkits/regutrace/jobs/${id}/export?kind=background&scope=filtered`
}

export function regutraceExportUrl(
  id: string,
  kind: 'evidence' | 'report' | 'promoters' | 'log',
  format?: RegutraceExportFormat,
): string {
  const p = new URLSearchParams({ kind })
  if (format) p.set('format', format)
  return `${BASE}/toolkits/regutrace/jobs/${id}/export?${p.toString()}`
}

export interface TfTargetUpstreamRow {
  tf_id: string
  tf_symbol: string
  family?: string
  module_targets: number
  n_sites: number
  best_p?: number | null
  evidence_levels?: string
  evidence_level?: string
  background_targets?: number
  expected_targets?: number | null
  fold_enrichment?: number | null
  enrichment_p?: number | null
  fdr?: number | null
  mapping_statuses?: string[]
  motif_group?: string
  shared_group_tfs?: number
  tf_in_network?: boolean
  module_correlation?: number | null
  // Final ReguTrace default/extended relations fields (DEFAULT-SCHEME §3).
  motif_id?: string
  motif_name?: string
  best_score?: number | null
  motif_threshold_t?: number | null
  mapping_status?: string
  mapping_tier?: string
  site_tier?: string
  confidence_label?: 'high' | 'medium' | 'low' | string
  stat_weight?: number | null
  n_supporting_motifs?: number | null
  target_fraction?: number | null
  truncated?: boolean | null
  n_targets_before_cap?: number | null
  broad?: boolean | null
  cluster_id?: string | null
  is_representative?: boolean | null
  excluded_reason?: string | null
}

export interface RegulatoryEdge {
  tf_id: string
  tf_symbol?: string
  family?: string
  target_id: string
  target_symbol?: string
  motif_id?: string
  motif_name?: string
  evidence_level?: string
  mapping_status?: string
  mapping_tier?: string
  site_tier?: string
  confidence_label?: 'high' | 'medium' | 'low' | string
  stat_weight?: number | null
  n_sites?: number | null
  n_supporting_motifs?: number | null
  best_p?: number | null
  best_score?: number | null
  motif_threshold_t?: number | null
  target_fraction?: number | null
  truncated?: boolean | null
  n_targets_before_cap?: number | null
  target_rank?: number | null
}

export interface ModulePriorLayerInfo {
  key?: string
  tf_count?: number
  pair_count?: number
  promoter_upstream?: number | null
  promoter_downstream?: number | null
  alpha?: number | null
  max_target_fraction?: number | null
  target_cap?: number | null
  min_sites?: number | null
  mapping_policy?: string
  rules_version?: string
  method_version?: string
  confidence_policy?: string
  target_fraction_denominator?: number | null
}

export interface ModulePriorLayerCounts {
  tf_count: number
  pair_count: number
}

export interface ModulePriorCoverage {
  module_genes: number
  covered_genes: number
  fraction: number
  scanned_module_genes?: number
  /** True when the edge list was truncated/incomplete: covered/fraction are a lower bound. */
  partial?: boolean
}
export interface ModulePriorAnalysis {
  gene_count: number
  rows: TfTargetUpstreamRow[]
  requested_gene_count?: number
  universe_size?: number
  requested_universe_size?: number
  tested_tfs?: number
  enrichment_available?: boolean
  correlation_available?: boolean
  provenance?: Record<string, string>
  warnings?: string[]
  prior_layer?: 'default' | 'extended' | 'legacy' | string
  include_extended?: boolean
  layer?: ModulePriorLayerInfo | null
  layer_counts?: Record<string, ModulePriorLayerCounts>
  excluded?: Record<string, number> | null
  catalogue_available?: boolean
  catalogue_tf_count?: number
  module_coverage?: ModulePriorCoverage | null
  edges?: RegulatoryEdge[] | null
  edges_truncated?: boolean
}

export async function getTfTargetUpstream(
  id: string,
  genes: string[],
  module?: string,
  opts: { includeExtended?: boolean } = {},
): Promise<ModulePriorAnalysis> {
  const res = await fetch(`${BASE}/projects/${id}/tf-target/upstream`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ genes, module, include_extended: !!opts.includeExtended }),
  })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}

export async function getTfTargetGeneSet(
  id: string,
  genes: string[],
  opts: { includeExtended?: boolean } = {},
): Promise<ModulePriorAnalysis> {
  const res = await fetch(`${BASE}/projects/${id}/tf-target/genes`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ genes, include_extended: !!opts.includeExtended }),
  })
  if (!res.ok) throw new Error(await res.text())
  return res.json()
}
