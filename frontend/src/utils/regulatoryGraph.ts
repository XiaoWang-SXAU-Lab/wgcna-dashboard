// Pure model/encoding helpers for the ReguTrace TF–target regulatory subgraph.
//
// ReguTrace prior semantics are intentionally separate from the WGCNA
// NetworkGraph: here edge width = stat_weight, edge colour = confidence_label,
// node size = degree / TF target count, node colour = family (TF) or module
// (target). Nothing in this module interprets stat_weight as a WGCNA TOM/weight.
//
// Kept dependency-free so it can be unit-tested with Node's native TypeScript
// runner (node --test src/utils/regulatoryGraph.test.ts) without a DOM.

export type ConfidenceLabel = 'high' | 'medium' | 'low'

export const CONFIDENCE_LEVELS: ConfidenceLabel[] = ['high', 'medium', 'low']

// Okabe–Ito colour-blind-safe palette. Confidence is double-encoded: `low`
// edges are also dashed and every tooltip/table shows the label text.
export const CONFIDENCE_COLORS: Record<ConfidenceLabel, string> = {
  high: '#0072B2', // blue
  medium: '#E69F00', // orange
  low: '#CC79A7', // reddish purple
}
export const UNKNOWN_CONFIDENCE_COLOR = '#6c757d'
export const CONFIDENCE_DASH: Record<ConfidenceLabel, string | undefined> = {
  high: undefined,
  medium: undefined,
  low: '5 3',
}

// Colour-blind-friendly categorical palette for TF families.
export const FAMILY_PALETTE = [
  '#0072B2', '#D55E00', '#009E73', '#CC79A7', '#E69F00',
  '#56B4E9', '#8C564B', '#7F7F7F', '#BCBD22', '#17BECF',
]

export const STAT_WEIGHT_MIN = 0
export const STAT_WEIGHT_MAX = 4
export const EDGE_WIDTH_MIN = 1
export const EDGE_WIDTH_MAX = 5
export const NODE_RADIUS_MIN = 5
export const NODE_RADIUS_MAX = 18
export const DEFAULT_MAX_EDGES = 120
export const MAX_EDGE_LIMIT = 300

export function normalizeConfidence(value: unknown): ConfidenceLabel | null {
  const v = String(value ?? '').trim().toLowerCase()
  return v === 'high' || v === 'medium' || v === 'low' ? v : null
}

export function confidenceColor(value: unknown): string {
  const label = normalizeConfidence(value)
  return label ? CONFIDENCE_COLORS[label] : UNKNOWN_CONFIDENCE_COLOR
}

export function confidenceDash(value: unknown): string | undefined {
  const label = normalizeConfidence(value)
  return label ? CONFIDENCE_DASH[label] : undefined
}

export function confidenceText(value: unknown): string {
  return normalizeConfidence(value) ?? 'unknown'
}

export function clampStatWeight(value: unknown): number {
  const n = typeof value === 'number' ? value : Number(value)
  if (!Number.isFinite(n)) return STAT_WEIGHT_MIN
  return Math.min(STAT_WEIGHT_MAX, Math.max(STAT_WEIGHT_MIN, n))
}

/** Linear mapping stat_weight 0–4 → stroke width 1–5 px. */
export function statWeightToWidth(value: unknown): number {
  const w = clampStatWeight(value)
  const width = EDGE_WIDTH_MIN + ((EDGE_WIDTH_MAX - EDGE_WIDTH_MIN) * (w - STAT_WEIGHT_MIN)) / (STAT_WEIGHT_MAX - STAT_WEIGHT_MIN)
  return Math.round(width * 100) / 100
}

/** Square-root area-ish scaling of a count into [minRadius, maxRadius]. */
export function countToRadius(count: number, maxCount: number, minRadius = NODE_RADIUS_MIN, maxRadius = NODE_RADIUS_MAX): number {
  if (!Number.isFinite(count) || count <= 0) return minRadius
  if (!Number.isFinite(maxCount) || maxCount <= 0) return minRadius
  const t = Math.sqrt(Math.min(1, count / maxCount))
  return Math.round((minRadius + (maxRadius - minRadius) * t) * 100) / 100
}

export function familyColor(family: string, orderedFamilies: string[]): string {
  if (!family || family === 'unknown') return UNKNOWN_CONFIDENCE_COLOR
  const index = orderedFamilies.indexOf(family)
  if (index < 0) return UNKNOWN_CONFIDENCE_COLOR
  return FAMILY_PALETTE[index % FAMILY_PALETTE.length]
}

export interface RegulatoryEdgeInput {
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
  confidence_label?: string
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

export interface TooltipField {
  key: string
  label: string
  value: string
}

export function formatP(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return Number(value).toExponential(2)
}

export function formatFraction(value: number | null | undefined): string {
  if (value == null || !Number.isFinite(Number(value))) return '—'
  return `${(Number(value) * 100).toFixed(2)}%`
}

export function truncatedText(edge: Pick<RegulatoryEdgeInput, 'truncated' | 'n_targets_before_cap'>, targetCap = 2000): string {
  if (edge.truncated == null) return '—'
  if (!edge.truncated) return 'no'
  if (edge.n_targets_before_cap != null && Number.isFinite(Number(edge.n_targets_before_cap))) {
    return `yes (top ${Number(targetCap).toLocaleString('en-US')} of ${Number(edge.n_targets_before_cap).toLocaleString('en-US')})`
  }
  return 'yes (capped)'
}

/**
 * Tooltip / accessible-label fields for one edge. The same edge record (and
 * the same formatting helpers) is used by the edge table below the graph, so
 * legend, tooltip and table cannot drift apart.
 */
export function edgeTooltipFields(edge: RegulatoryEdgeInput, targetCap = 2000): TooltipField[] {
  const motif = edge.motif_id ? `${edge.motif_id}${edge.motif_name ? ` · ${edge.motif_name}` : ''}` : '—'
  return [
    { key: 'motif', label: 'Motif', value: motif },
    { key: 'p', label: 'p (best_p)', value: formatP(edge.best_p) },
    { key: 't', label: 't (motif_threshold_t)', value: formatP(edge.motif_threshold_t) },
    { key: 'n_sites', label: 'n_sites', value: edge.n_sites == null ? '—' : String(edge.n_sites) },
    { key: 'target_fraction', label: 'target_fraction', value: formatFraction(edge.target_fraction) },
    { key: 'truncated', label: 'truncated', value: truncatedText(edge, targetCap) },
    { key: 'evidence_level', label: 'evidence_level', value: edge.evidence_level || '—' },
    { key: 'confidence_label', label: 'confidence_label', value: confidenceText(edge.confidence_label) },
    { key: 'stat_weight', label: 'stat_weight (edge width)', value: edge.stat_weight == null ? '—' : Number(edge.stat_weight).toFixed(2) },
    { key: 'n_supporting_motifs', label: 'n_supporting_motifs', value: edge.n_supporting_motifs == null ? '—' : String(edge.n_supporting_motifs) },
    { key: 'mapping', label: 'mapping', value: [edge.mapping_status, edge.mapping_tier, edge.site_tier].filter(Boolean).join(' / ') || '—' },
  ]
}

export interface GraphNode {
  id: string
  kind: 'tf' | 'target'
  key: string
  label: string
  title: string
  family?: string
  color: string
  radius: number
  /** TF: module target count (or displayed degree fallback); target: displayed degree. */
  count: number
  /** Rendered degree in this subgraph. */
  degree: number
  x: number
  y: number
  ariaLabel: string
}

export interface GraphEdge {
  id: string
  source: string
  target: string
  row: RegulatoryEdgeInput
  confidence: ConfidenceLabel | null
  color: string
  width: number
  dash?: string
  path: string
  ariaLabel: string
}

export interface TfOption {
  id: string
  label: string
  count: number
}

export interface FamilyLegendItem {
  family: string
  color: string
  count: number
}

export interface BuildGraphOptions {
  /** TFs visible in the table; `null`/`undefined` = no table filter. */
  visibleTfIds?: Iterable<string> | null
  focusTf?: string | null
  maxEdges?: number
  /** CSS colour of the current WGCNA module for target nodes. */
  moduleColor?: string
  /** Module target count per TF (from the prior table rows). */
  tfTargetCounts?: Record<string, number> | null
  targetCap?: number
}

export interface RegulatoryGraphModel {
  nodes: GraphNode[]
  edges: GraphEdge[]
  families: FamilyLegendItem[]
  tfOptions: TfOption[]
  focusTf: string
  inputEdges: number
  visibleEdges: number
  candidateEdges: number
  renderedEdges: number
  hiddenEdges: number
  excludedByTableFilter: number
  excludedByFocus: number
  maxEdges: number
  truncated: boolean
  targetCap: number
  width: number
  height: number
  tfX: number
  targetX: number
  /** Y positions are computed in a fixed viewBox; empty model has height 0. */
  hasData: boolean
}

export const GRAPH_WIDTH = 860
export const GRAPH_TF_X = 170
export const GRAPH_TARGET_X = 690
export const GRAPH_ROW_HEIGHT = 22
export const GRAPH_PAD_TOP = 26
export const GRAPH_PAD_BOTTOM = 18

function edgeSort(a: RegulatoryEdgeInput, b: RegulatoryEdgeInput): number {
  // `Number(null)` is 0, which would sort missing weights above real 0 weights;
  // only an actual finite number represents a stat_weight.
  const wa = typeof a.stat_weight === 'number' && Number.isFinite(a.stat_weight) ? a.stat_weight : -1
  const wb = typeof b.stat_weight === 'number' && Number.isFinite(b.stat_weight) ? b.stat_weight : -1
  if (wb !== wa) return wb - wa
  const sa = typeof a.n_sites === 'number' && Number.isFinite(a.n_sites) ? a.n_sites : -1
  const sb = typeof b.n_sites === 'number' && Number.isFinite(b.n_sites) ? b.n_sites : -1
  if (sb !== sa) return sb - sa
  const tf = String(a.tf_id).localeCompare(String(b.tf_id))
  if (tf !== 0) return tf
  return String(a.target_id).localeCompare(String(b.target_id))
}

function shortLabel(value: string, max = 22): string {
  const s = String(value ?? '')
  return s.length > max ? `${s.slice(0, max - 1)}…` : s
}

/**
 * Build the capped, deterministic bipartite TF→target drawing model.
 * Only the returned edges/nodes are rendered: the caller never mounts one SVG
 * element per prior pair (1M raw pairs are never sent here in the first place;
 * even within a module the rendering cap protects the DOM).
 */
export function buildRegulatoryGraph(edges: RegulatoryEdgeInput[], options: BuildGraphOptions = {}): RegulatoryGraphModel {
  const maxEdgesRaw = Number(options.maxEdges ?? DEFAULT_MAX_EDGES)
  const maxEdges = Math.max(1, Math.min(MAX_EDGE_LIMIT, Number.isFinite(maxEdgesRaw) ? Math.trunc(maxEdgesRaw) : DEFAULT_MAX_EDGES))
  const targetCap = options.targetCap && options.targetCap > 0 ? options.targetCap : 2000
  const moduleColorValue = options.moduleColor || '#3182bd'
  const all = Array.isArray(edges) ? edges.filter((e) => e && e.tf_id && e.target_id) : []
  const visibleSet = options.visibleTfIds == null ? null : new Set(Array.from(options.visibleTfIds, (v) => String(v)))
  const visible = all.filter((e) => visibleSet == null || visibleSet.has(String(e.tf_id)))

  const countsById = new Map<string, number>()
  for (const e of visible) countsById.set(String(e.tf_id), (countsById.get(String(e.tf_id)) ?? 0) + 1)
  const tfOptions: TfOption[] = [...countsById.keys()]
    .map((id) => {
      const fromTable = options.tfTargetCounts?.[id]
      const count = typeof fromTable === 'number' && Number.isFinite(fromTable) ? fromTable : (countsById.get(id) ?? 0)
      const sample = visible.find((e) => String(e.tf_id) === id)
      return { id, label: sample?.tf_symbol ? `${sample.tf_symbol} (${id})` : id, count }
    })
    .sort((a, b) => b.count - a.count || a.id.localeCompare(b.id))

  const requestedFocus = options.focusTf ? String(options.focusTf) : ''
  const focusTf = requestedFocus && countsById.has(requestedFocus) ? requestedFocus : ''
  const candidates = focusTf ? visible.filter((e) => String(e.tf_id) === focusTf) : visible
  const sorted = [...candidates].sort(edgeSort)
  const renderedRows = sorted.slice(0, maxEdges)
  const hiddenEdges = candidates.length - renderedRows.length
  const excludedByTableFilter = all.length - visible.length
  const excludedByFocus = visible.length - candidates.length

  // Deterministic node ordering: higher degree first, stable id tiebreak.
  const tfDegree = new Map<string, number>()
  const targetDegree = new Map<string, number>()
  for (const e of renderedRows) {
    const tf = String(e.tf_id)
    const tg = String(e.target_id)
    tfDegree.set(tf, (tfDegree.get(tf) ?? 0) + 1)
    targetDegree.set(tg, (targetDegree.get(tg) ?? 0) + 1)
  }
  const tfKeys = [...tfDegree.keys()].sort((a, b) => (tfDegree.get(b) ?? 0) - (tfDegree.get(a) ?? 0) || a.localeCompare(b))
  const targetKeys = [...targetDegree.keys()].sort((a, b) => (targetDegree.get(b) ?? 0) - (targetDegree.get(a) ?? 0) || a.localeCompare(b))

  const familyOf = new Map<string, string>()
  for (const e of renderedRows) {
    const tf = String(e.tf_id)
    if (!familyOf.has(tf)) familyOf.set(tf, (e.family || '').trim() || 'unknown')
  }
  const orderedFamilies = [...new Set(familyOf.values())].filter((f) => f !== 'unknown').sort((a, b) => a.localeCompare(b))
  const familyCount = new Map<string, number>()
  for (const family of familyOf.values()) familyCount.set(family, (familyCount.get(family) ?? 0) + 1)
  const families: FamilyLegendItem[] = [...familyCount.keys()]
    .sort((a, b) => (a === 'unknown' ? 1 : 0) - (b === 'unknown' ? 1 : 0) || a.localeCompare(b))
    .map((family) => ({ family, color: familyColor(family, orderedFamilies), count: familyCount.get(family) ?? 0 }))

  const rows = Math.max(tfKeys.length, targetKeys.length, 1)
  const height = renderedRows.length ? GRAPH_PAD_TOP + rows * GRAPH_ROW_HEIGHT + GRAPH_PAD_BOTTOM : 0
  const tfMaxCount = Math.max(1, ...tfKeys.map((tf) => options.tfTargetCounts?.[tf] ?? tfDegree.get(tf) ?? 1))
  const targetMaxDegree = Math.max(1, ...targetKeys.map((tg) => targetDegree.get(tg) ?? 1))

  const nodes: GraphNode[] = []
  const nodeByKey = new Map<string, GraphNode>()
  tfKeys.forEach((tf, index) => {
    const sample = renderedRows.find((e) => String(e.tf_id) === tf)
    const family = familyOf.get(tf) ?? 'unknown'
    const count = options.tfTargetCounts?.[tf] ?? tfDegree.get(tf) ?? 0
    const radius = countToRadius(count, tfMaxCount, 6, NODE_RADIUS_MAX)
    const symbol = sample?.tf_symbol || tf
    const y = GRAPH_PAD_TOP + ((index + 0.5) * (rows * GRAPH_ROW_HEIGHT)) / tfKeys.length
    const node: GraphNode = {
      id: `tf:${tf}`, kind: 'tf', key: tf, label: shortLabel(symbol, 20), title: `${symbol} (${tf})`, family,
      color: familyColor(family, orderedFamilies), radius, count: count || 0, degree: tfDegree.get(tf) ?? 0,
      x: GRAPH_TF_X, y,
      ariaLabel: `TF ${symbol} (${tf}), family ${family}, module targets ${count}, shown edges ${tfDegree.get(tf) ?? 0}`,
    }
    nodes.push(node)
    nodeByKey.set(node.id, node)
  })
  targetKeys.forEach((target, index) => {
    const sample = renderedRows.find((e) => String(e.target_id) === target)
    const degree = targetDegree.get(target) ?? 0
    const radius = countToRadius(degree, targetMaxDegree, 5, 13)
    const symbol = sample?.target_symbol || target
    const y = GRAPH_PAD_TOP + ((index + 0.5) * (rows * GRAPH_ROW_HEIGHT)) / targetKeys.length
    const node: GraphNode = {
      id: `target:${target}`, kind: 'target', key: target, label: shortLabel(symbol, 18), title: `${symbol} (${target})`,
      color: moduleColorValue, radius, count: degree, degree,
      x: GRAPH_TARGET_X, y,
      ariaLabel: `Target ${symbol} (${target}), current module, degree ${degree}`,
    }
    nodes.push(node)
    nodeByKey.set(node.id, node)
  })

  const graphEdges: GraphEdge[] = renderedRows.map((row) => {
    const tf = String(row.tf_id)
    const target = String(row.target_id)
    const source = nodeByKey.get(`tf:${tf}`)!
    const dest = nodeByKey.get(`target:${target}`)!
    const confidence = normalizeConfidence(row.confidence_label)
    const width = statWeightToWidth(row.stat_weight)
    const x1 = source.x + source.radius
    const y1 = source.y
    const x2 = dest.x - dest.radius
    const y2 = dest.y
    const midX = (x1 + x2) / 2
    const symbol = row.tf_symbol || tf
    const targetSymbol = row.target_symbol || target
    const ariaLabel = `Edge ${symbol} to ${targetSymbol}: confidence ${confidenceText(row.confidence_label)}, stat_weight ${row.stat_weight == null ? '—' : Number(row.stat_weight).toFixed(2)}, motif ${row.motif_id || '—'}, n_sites ${row.n_sites ?? '—'}, target_fraction ${formatFraction(row.target_fraction)}, truncated ${truncatedText(row, targetCap)}, evidence_level ${row.evidence_level || '—'}`
    return {
      id: `${tf}->${target}`, source: source.id, target: dest.id, row, confidence,
      color: confidenceColor(row.confidence_label), width, dash: confidenceDash(row.confidence_label),
      path: `M ${x1.toFixed(2)} ${y1.toFixed(2)} C ${midX.toFixed(2)} ${y1.toFixed(2)}, ${midX.toFixed(2)} ${y2.toFixed(2)}, ${x2.toFixed(2)} ${y2.toFixed(2)}`,
      ariaLabel,
    }
  })

  return {
    nodes, edges: graphEdges, families, tfOptions, focusTf,
    inputEdges: all.length, visibleEdges: visible.length, candidateEdges: candidates.length,
    renderedEdges: graphEdges.length, hiddenEdges, excludedByTableFilter, excludedByFocus, maxEdges,
    truncated: hiddenEdges > 0, targetCap,
    width: GRAPH_WIDTH, height, tfX: GRAPH_TF_X, targetX: GRAPH_TARGET_X,
    hasData: graphEdges.length > 0,
  }
}

/** Edge rows for the accessible data table (same records the SVG draws). */
export function graphEdgeTableRows(model: RegulatoryGraphModel): Array<Record<string, any>> {
  return model.edges.map((e) => {
    const row = e.row
    return {
      tf: row.tf_symbol ? `${row.tf_symbol} (${row.tf_id})` : row.tf_id,
      target: row.target_symbol ? `${row.target_symbol} (${row.target_id})` : row.target_id,
      family: row.family || '—',
      confidence_label: confidenceText(row.confidence_label),
      stat_weight: row.stat_weight == null ? '—' : Number(row.stat_weight).toFixed(2),
      edge_width_px: e.width,
      n_sites: row.n_sites ?? '—',
      n_supporting_motifs: row.n_supporting_motifs ?? '—',
      motif: row.motif_id ? `${row.motif_id}${row.motif_name ? ` · ${row.motif_name}` : ''}` : '—',
      best_p: formatP(row.best_p),
      motif_threshold_t: formatP(row.motif_threshold_t),
      target_fraction: formatFraction(row.target_fraction),
      truncated: truncatedText(row, model.targetCap),
      evidence_level: row.evidence_level || '—',
      mapping: [row.mapping_status, row.mapping_tier, row.site_tier].filter(Boolean).join(' / ') || '—',
    }
  })
}
