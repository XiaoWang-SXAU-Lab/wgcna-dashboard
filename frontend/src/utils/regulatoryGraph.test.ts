// Node-native unit tests for the ReguTrace regulatory subgraph encodings.
// Run with: node --test src/utils/regulatoryGraph.test.ts  (from frontend/)
import { test } from 'node:test'
import assert from 'node:assert/strict'
import {
  CONFIDENCE_COLORS,
  DEFAULT_MAX_EDGES,
  EDGE_WIDTH_MAX,
  EDGE_WIDTH_MIN,
  buildRegulatoryGraph,
  confidenceColor,
  confidenceDash,
  confidenceText,
  countToRadius,
  edgeTooltipFields,
  familyColor,
  formatFraction,
  formatP,
  graphEdgeTableRows,
  statWeightToWidth,
  truncatedText,
  type RegulatoryEdgeInput,
} from './regulatoryGraph.ts'

function edge(partial: Partial<RegulatoryEdgeInput> & Pick<RegulatoryEdgeInput, 'tf_id' | 'target_id'>): RegulatoryEdgeInput {
  return {
    tf_symbol: partial.tf_id,
    family: 'MYB',
    target_symbol: partial.target_id,
    motif_id: 'MA1',
    motif_name: 'MYB motif',
    evidence_level: 'D',
    mapping_status: 'strict_rbh',
    mapping_tier: 'high',
    site_tier: 'high',
    confidence_label: 'high',
    stat_weight: 2,
    n_sites: 4,
    n_supporting_motifs: 1,
    best_p: 1e-6,
    motif_threshold_t: 1e-4,
    target_fraction: 0.001,
    truncated: false,
    n_targets_before_cap: 10,
    ...partial,
  }
}

test('confidence labels map to a colour-blind-safe palette and low is dashed too', () => {
  const high = confidenceColor('high')
  const medium = confidenceColor('medium')
  const low = confidenceColor('low')
  assert.equal(high, CONFIDENCE_COLORS.high)
  assert.equal(medium, CONFIDENCE_COLORS.medium)
  assert.equal(low, CONFIDENCE_COLORS.low)
  assert.equal(new Set([high, medium, low]).size, 3, 'confidence colours must be distinct')
  assert.equal(confidenceColor('bogus'), '#6c757d')
  assert.equal(confidenceColor(null), '#6c757d')
  assert.equal(confidenceDash('high'), undefined)
  assert.equal(confidenceDash('medium'), undefined)
  assert.equal(confidenceDash('low'), '5 3')
  assert.equal(confidenceText('LOW'), 'low')
  assert.equal(confidenceText(''), 'unknown')
})

test('edge width is stat_weight clamped to 0–4 and mapped linearly to 1–5 px', () => {
  assert.equal(statWeightToWidth(0), EDGE_WIDTH_MIN)
  assert.equal(statWeightToWidth(4), EDGE_WIDTH_MAX)
  assert.equal(statWeightToWidth(2), 3)
  assert.equal(statWeightToWidth(1.2), 2.2)
  assert.equal(statWeightToWidth(99), EDGE_WIDTH_MAX)
  assert.equal(statWeightToWidth(-5), EDGE_WIDTH_MIN)
  assert.equal(statWeightToWidth(undefined), EDGE_WIDTH_MIN)
  assert.equal(statWeightToWidth(Number.NaN), EDGE_WIDTH_MIN)
})

test('node radius grows monotonically with count and is bounded', () => {
  assert.equal(countToRadius(0, 10), 5)
  assert.ok(countToRadius(1, 10, 5, 18) < countToRadius(5, 10, 5, 18))
  assert.ok(countToRadius(5, 10, 5, 18) < countToRadius(10, 10, 5, 18))
  assert.equal(countToRadius(10, 10, 5, 18), 18)
  assert.equal(countToRadius(100, 10, 5, 18), 18)
})

test('graph edges use stat_weight for width and confidence_label for colour, same as the table', () => {
  const edges: RegulatoryEdgeInput[] = [
    edge({ tf_id: 'TF1', tf_symbol: 'MYB1', family: 'MYB', target_id: 'G1', target_symbol: 'GENE1', confidence_label: 'high', stat_weight: 3.8 }),
    edge({ tf_id: 'TF1', tf_symbol: 'MYB1', family: 'MYB', target_id: 'G2', target_symbol: 'GENE2', confidence_label: 'medium', stat_weight: 1.2, n_sites: 2, best_p: 5e-5 }),
    edge({ tf_id: 'TF2', tf_symbol: 'BHLH1', family: 'bHLH', target_id: 'G1', target_symbol: 'GENE1', confidence_label: 'medium', stat_weight: 0.7, n_sites: 3 }),
  ]
  const model = buildRegulatoryGraph(edges, { moduleColor: '#3182bd', tfTargetCounts: { TF1: 2, TF2: 1 } })
  assert.equal(model.hasData, true)
  assert.equal(model.renderedEdges, 3)
  assert.deepEqual(model.edges.map((e) => e.id), ['TF1->G1', 'TF1->G2', 'TF2->G1'], 'sorted by stat_weight desc')
  const byId = new Map(model.edges.map((e) => [e.id, e]))
  const high = byId.get('TF1->G1')!
  const medium = byId.get('TF1->G2')!
  assert.equal(high.width, statWeightToWidth(3.8))
  assert.equal(high.color, CONFIDENCE_COLORS.high)
  assert.equal(high.dash, undefined)
  assert.equal(medium.width, statWeightToWidth(1.2))
  assert.equal(medium.color, CONFIDENCE_COLORS.medium)

  const node = (key: string, kind: 'tf' | 'target') => model.nodes.find((n) => n.key === key && n.kind === kind)!
  // TF node colour = family; target node colour = current module.
  assert.equal(node('TF1', 'tf').color, familyColor('MYB', ['bHLH', 'MYB']))
  assert.notEqual(node('TF1', 'tf').color, '#6c757d', 'known family must not use the unknown colour')
  assert.notEqual(node('TF1', 'tf').color, node('TF2', 'tf').color, 'different families get different colours')
  assert.equal(node('G1', 'target').color, '#3182bd')
  // TF size = TF target count from the table (2 vs 1); target size = degree (G1=2 vs G2=1).
  assert.equal(node('TF1', 'tf').count, 2)
  assert.equal(node('TF2', 'tf').count, 1)
  assert.ok(node('TF1', 'tf').radius > node('TF2', 'tf').radius)
  assert.equal(node('G1', 'target').count, 2)
  assert.equal(node('G2', 'target').count, 1)
  assert.ok(node('G1', 'target').radius > node('G2', 'target').radius)
  assert.equal(node('TF1', 'tf').degree, 2)
  // Family legend comes from rendered TF families.
  assert.deepEqual(model.families.map((f) => f.family), ['bHLH', 'MYB'])
  assert.equal(model.families.reduce((n, f) => n + f.count, 0), 2)
  // Every edge path connects its TF and target node.
  for (const e of model.edges) {
    const src = model.nodes.find((n) => n.id === e.source)!
    const dst = model.nodes.find((n) => n.id === e.target)!
    assert.equal(src.kind, 'tf')
    assert.equal(dst.kind, 'target')
    assert.ok(e.path.startsWith('M '))
    assert.ok(e.path.includes(' C '))
  }
})

test('tooltip fields expose motif, p, t, n_sites, target_fraction, truncated, evidence_level (same as table)', () => {
  const row = edge({
    tf_id: 'TF1', target_id: 'G1', motif_id: 'MA1234.1', motif_name: 'MYB motif',
    best_p: 1.25e-7, motif_threshold_t: 2.5e-4, n_sites: 5, target_fraction: 0.0199,
    truncated: true, n_targets_before_cap: 2020, evidence_level: 'D',
    confidence_label: 'high', stat_weight: 3.3, n_supporting_motifs: 2,
  })
  const fields = Object.fromEntries(edgeTooltipFields(row).map((f) => [f.key, f.value]))
  assert.equal(fields.motif, 'MA1234.1 · MYB motif')
  assert.equal(fields.p, '1.25e-7')
  assert.equal(fields.t, '2.50e-4')
  assert.equal(fields.n_sites, '5')
  assert.equal(fields.target_fraction, '1.99%')
  assert.equal(fields.truncated, 'yes (top 2,000 of 2,020)')
  assert.equal(fields.evidence_level, 'D')
  assert.equal(fields.confidence_label, 'high')
  assert.equal(fields.stat_weight, '3.30')
  assert.equal(fields.n_supporting_motifs, '2')
  assert.equal(formatFraction(null), '—')
  assert.equal(formatP(undefined), '—')
  assert.equal(truncatedText({ truncated: false, n_targets_before_cap: 20 }), 'no')
  assert.equal(truncatedText({ truncated: true, n_targets_before_cap: 2020 }), 'yes (top 2,000 of 2,020)')
  assert.equal(truncatedText({ truncated: true, n_targets_before_cap: null }), 'yes (capped)')

  const model = buildRegulatoryGraph([row], { moduleColor: '#3182bd' })
  const table = graphEdgeTableRows(model)[0]
  // The table row, tooltip and drawn edge all derive from the same edge record.
  assert.equal(table.confidence_label, 'high')
  assert.equal(table.stat_weight, '3.30')
  assert.equal(table.edge_width_px, statWeightToWidth(3.3))
  assert.equal(table.n_sites, 5)
  assert.equal(table.motif, 'MA1234.1 · MYB motif')
  assert.equal(table.best_p, '1.25e-7')
  assert.equal(table.motif_threshold_t, '2.50e-4')
  assert.equal(table.target_fraction, '1.99%')
  assert.equal(table.truncated, 'yes (top 2,000 of 2,020)')
  assert.equal(table.evidence_level, 'D')
  assert.equal(model.edges[0].width, table.edge_width_px)
  assert.equal(model.edges[0].color, CONFIDENCE_COLORS.high)
})

test('large edge sets are capped by stat_weight and report the hidden count', () => {
  const many: RegulatoryEdgeInput[] = []
  for (let i = 0; i < 400; i++) {
    many.push(edge({
      tf_id: 'TF1', target_id: `G${String(i).padStart(3, '0')}`, target_symbol: `GENE${i}`,
      stat_weight: (i % 41) / 10, // 0.0 .. 4.0, many ties
      n_sites: 2, confidence_label: i % 3 === 0 ? 'high' : 'medium',
    }))
  }
  const model = buildRegulatoryGraph(many, { maxEdges: DEFAULT_MAX_EDGES, tfTargetCounts: { TF1: 400 } })
  assert.equal(model.inputEdges, 400)
  assert.equal(model.candidateEdges, 400)
  assert.equal(model.renderedEdges, DEFAULT_MAX_EDGES)
  assert.equal(model.hiddenEdges, 400 - DEFAULT_MAX_EDGES)
  assert.equal(model.truncated, true)
  assert.equal(model.nodes.length, 1 + DEFAULT_MAX_EDGES)
  // All rendered edges are the highest weights (>= every dropped edge weight).
  const renderedMin = Math.min(...model.edges.map((e) => Number(e.row.stat_weight)))
  const dropped = many.filter((e) => !model.edges.some((g) => g.row.target_id === e.target_id))
  assert.equal(dropped.length, 400 - DEFAULT_MAX_EDGES)
  assert.ok(dropped.every((e) => Number(e.stat_weight) <= renderedMin + 1e-9))
  // Hard cap is respected even if a caller asks for more.
  const capped = buildRegulatoryGraph(many, { maxEdges: 10_000 })
  assert.equal(capped.renderedEdges, 300)
})

test('rendering is deterministic regardless of input order and cap is clamped', () => {
  const base: RegulatoryEdgeInput[] = []
  for (let i = 0; i < 30; i++) {
    base.push(edge({ tf_id: `TF${i % 3}`, target_id: `G${i}`, stat_weight: (i % 7) / 2, n_sites: (i % 5) + 1 }))
  }
  const a = buildRegulatoryGraph(base, { maxEdges: 12 })
  const b = buildRegulatoryGraph([...base].reverse(), { maxEdges: 12 })
  assert.deepEqual(a.edges.map((e) => e.id), b.edges.map((e) => e.id))
  assert.deepEqual(a.nodes.map((n) => n.id), b.nodes.map((n) => n.id))
  assert.equal(a.renderedEdges, 12)
  assert.equal(buildRegulatoryGraph(base, { maxEdges: 0 }).renderedEdges, 1, 'cap is clamped to at least 1')
})

test('visible table TFs and focus TF restrict the graph without rerendering everything', () => {
  const edges: RegulatoryEdgeInput[] = [
    edge({ tf_id: 'TF1', target_id: 'G1', stat_weight: 3 }),
    edge({ tf_id: 'TF1', target_id: 'G2', stat_weight: 2 }),
    edge({ tf_id: 'TF2', target_id: 'G3', stat_weight: 1.5 }),
    edge({ tf_id: 'TF2', target_id: 'G4', stat_weight: 1 }),
    edge({ tf_id: 'TF3', target_id: 'G5', stat_weight: 0.5 }),
  ]
  const visible = buildRegulatoryGraph(edges, { visibleTfIds: ['TF1', 'TF2'], tfTargetCounts: { TF1: 2, TF2: 2 } })
  assert.equal(visible.renderedEdges, 4)
  assert.deepEqual(visible.tfOptions.map((t) => t.id), ['TF1', 'TF2'])
  assert.equal(visible.excludedByTableFilter, 1)
  assert.equal(visible.excludedByFocus, 0)
  assert.ok(!visible.edges.some((e) => e.row.tf_id === 'TF3'))

  const focused = buildRegulatoryGraph(edges, { visibleTfIds: ['TF1', 'TF2'], focusTf: 'TF2' })
  assert.equal(focused.focusTf, 'TF2')
  assert.equal(focused.renderedEdges, 2)
  assert.ok(focused.edges.every((e) => e.row.tf_id === 'TF2'))
  assert.equal(focused.excludedByTableFilter, 1)
  assert.equal(focused.excludedByFocus, 2)
  assert.deepEqual(focused.tfOptions.map((t) => t.id), ['TF1', 'TF2'], 'dropdown still lists every visible TF')

  // A focus TF hidden by the current table filter falls back to all visible TFs.
  const stale = buildRegulatoryGraph(edges, { visibleTfIds: ['TF1'], focusTf: 'TF3' })
  assert.equal(stale.focusTf, '')
  assert.equal(stale.renderedEdges, 2)

  // An empty visible set means the table has no rows: draw nothing.
  const none = buildRegulatoryGraph(edges, { visibleTfIds: [] })
  assert.equal(none.hasData, false)
  assert.equal(none.renderedEdges, 0)
  assert.equal(none.height, 0)
  assert.equal(none.excludedByTableFilter, 5)
})

test('empty and malformed inputs are handled without throwing', () => {
  const empty = buildRegulatoryGraph([])
  assert.equal(empty.hasData, false)
  assert.deepEqual(empty.nodes, [])
  assert.deepEqual(empty.edges, [])
  assert.equal(empty.tfOptions.length, 0)
  assert.equal(empty.height, 0)
  const malformed = buildRegulatoryGraph([
    { tf_id: '', target_id: 'G1' },
    { tf_id: 'TF1', target_id: '' },
    { tf_id: 'TF1', target_id: 'G1', stat_weight: null, confidence_label: 'weird' },
  ] as RegulatoryEdgeInput[])
  assert.equal(malformed.renderedEdges, 1)
  assert.equal(malformed.edges[0].width, EDGE_WIDTH_MIN)
  assert.equal(malformed.edges[0].color, '#6c757d')
  assert.equal(malformed.edges[0].confidence, null)
})
