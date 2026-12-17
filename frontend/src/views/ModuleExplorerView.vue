<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { EChartsOption } from 'echarts'
import { useProjectStore } from '../stores/project'
import type { AnnotationRow, DetailResult, EnrichResult, ExpressionResult, FocusedFeatureResult, HubPriorityResult, HubResult, ModulePriorAnalysis, MtaitResult, ModulesResult, NetEdge, NetNode, NetworkResult, ReanResult, SampleInfo, TfTargetUpstreamRow } from '../api/client'
import { getTfTargetGeneSet, getTfTargetUpstream } from '../api/client'
import { getAnnotation, getAnnotationGenes, getEnrich, getEnrichGenes, getExpression, getSampleInfo, projectOutputUrl } from '../api/projects'
import { locale } from '../utils/i18n'
import { moduleColor } from '../utils/colors'
import GsMmScatter from '../components/GsMmScatter.vue'
import ModuleGeneHeatmap from '../components/ModuleGeneHeatmap.vue'
import NetworkGraph from '../components/NetworkGraph.vue'
import RegulatoryGraph from '../components/RegulatoryGraph.vue'
import SimpleTable from '../components/SimpleTable.vue'
import HubPriorityPlainSummary from '../components/HubPriorityPlainSummary.vue'
import SidebarDrawer from '../components/SidebarDrawer.vue'
import PlotDownloadWidget from '../components/PlotDownloadWidget.vue'
import ResizableChart from '../components/ResizableChart.vue'
import HelpTip from '../components/HelpTip.vue'
import type { NetLayout, SizeBasis, LabelMode, NodeColorMode } from '../components/NetworkGraph.vue'
import { makePoints, optionFromPoints } from '../utils/enrichmentChart'
import { hclustAverage } from '../utils/hclust'

type Tab = 'detail' | 'network' | 'priority' | 'annotation' | 'go' | 'kegg' | 'focused' | 'prior'

const store = useProjectStore()
const text = (zh: string, en: string) => locale.value === 'zh' ? zh : en
const tab = ref<Tab>('detail')
const showExportGsmm = ref(false)
const showExportHeatmap = ref(false)

const detail = computed(() => store.results.module_detail as DetailResult | undefined)
const hub = computed(() => store.results.hub as HubResult | undefined)
const hasTomStrength = computed(() => (hub.value?.network.nodes ?? []).some((n) => n.extracted_tom_strength !== undefined || n.kwithin !== undefined))
const hasKwithin = computed(() => (hub.value?.network.nodes ?? []).some((n) => n.module_kwithin !== undefined))
const mtrait = computed(() => store.results.module_trait as MtaitResult | undefined)
const network = computed(() => store.results.network as ModulesResult | undefined)
const rean = computed(() => store.results.rean as ReanResult | undefined)
const canRunRean = computed(() => store.currentResult('hub') && !!hub.value && !store.busy)
const reanStale = computed(() => !!rean.value && !store.currentResult('rean'))
const showEdgeStability = ref(false)
watch([tab, () => store.id], () => { showEdgeStability.value = false })

const traitOptions = computed(() => mtrait.value?.traits ?? [])
const moduleOptions = computed(() => {
  const sizes = network.value?.module_sizes ?? {}
  return Object.keys(sizes).sort((a, b) => (sizes[b] ?? 0) - (sizes[a] ?? 0))
})

const canRunDetail = computed(() =>
  store.current?.validity.filter === '' && store.current?.validity.network === '' && store.current?.validity.module_trait === ''
  && !!store.draft.module_detail.select_module && !!store.draft.module_detail.select_trait && !store.busy)
const invalidReasons = computed(() => {
  const v = (store.current?.validity ?? {}) as Record<string, string>
  // Only the steps that actually gate "module detail" / "hub" here. hub / rean
  // are downstream and are surfaced separately next to their own buttons.
  return ['filter', 'network', 'module_trait'].filter((s) => v[s]).map((s) => ({ step: s, reason: v[s] }))
})
// The hub step itself may be stale (engine/params/draft changed) even when its
// upstream is valid. Use the unified currentResult selector, which also covers
// local (unflushed) draft changes, not just backend validity.
const hubModuleMismatch = computed(() => !!hub.value && !!selectedModuleId.value && hub.value.module !== selectedModuleId.value)
const hubStale = computed(() => !!hub.value && (!store.currentResult('hub') || hubModuleMismatch.value))

// --- network visualization params (local, no backend) ---
const layout = ref<NetLayout>('fcose')
const ringTopN = ref(25)
const ringInnerN = ref(10)
const sizeBasis = ref<SizeBasis>('degree')
const nodeSizeMin = ref(5)
const nodeSizeMax = ref(30)
const edgeLowColor = ref('#cbd5e1')
const edgeHighColor = ref('#e11d48')
const edgeWidth = ref(6)
const labelSize = ref(10)
const labelMode = ref<LabelMode>('hub')
const colorMode = ref<NodeColorMode>('hub')
const nodeLowColor = ref('#dbeafe')
const nodeHighColor = ref('#1d4ed8')
const hubNodeColor = ref('#e11d48')
const hubBorderColor = ref('#0f172a')
const nodeBorderColor = ref('#ffffff')
const nodeBorderWidth = ref(1.5)
const tfBorderColor = ref('#7c3aed')
const tfBorderWidth = ref(1.5)

// Module Explorer -> Intra-module: optional TF-target overlay from the imported
// tf_target prior (same module query as the candidate-TF tab; only the edges
// whose target is in the currently displayed coexpression network are drawn).
const tfOverlayAvailable = computed(() => !!store.current?.state.inputs?.tf_target?.sha256)
const tfOverlayEnabled = ref(true)
const tfOverlayLayer = ref<'default' | 'extended'>('default')
const tfOverlayConfidence = ref<'all' | 'high' | 'medium'>('all')
// Default hub overlay: only TF→target edges whose target is a hub gene.
// Show all TF relations: no external TF nodes; mark TF nodes already visible in
// the current coexpression network and draw only visible-to-visible TF edges.
const tfOverlayShowAllRelations = ref(false)
const tfOverlayAnalysis = ref<ModulePriorAnalysis | null>(null)
const tfOverlayLoading = ref(false)
const tfOverlayError = ref('')
let tfOverlayRequest = 0

// If the loaded result lacks a metric (old result), fall the selected size/color
// basis back to kME instead of mapping unknown to zero.
watch([hasTomStrength, hasKwithin], () => {
  if (!hasTomStrength.value) {
    if (sizeBasis.value === 'tomStrength') sizeBasis.value = 'kme'
    if (colorMode.value === 'tomStrength') colorMode.value = 'kme'
  }
  if (!hasKwithin.value) {
    if (sizeBasis.value === 'kwithin') sizeBasis.value = 'kme'
    if (colorMode.value === 'kwithin') colorMode.value = 'kme'
  }
})

const gradientColor = computed(() => ['kme', 'gs', 'degree'].includes(colorMode.value))
const netNodeCount = computed(() => hub.value?.network.nodes.length ?? 0)
const netEdgeCount = computed(() => hub.value?.network.edges.length ?? 0)

// Display-only network sparsification: the worker always returns the full induced
// subgraph; these controls only decide what is drawn (no re-run).
const displayMode = ref<'sparse' | 'hub' | 'full'>('hub')
const maxEdges = ref(500)
const minEdgeWeight = ref(0)
const hideIsolated = ref(true)
const selectedElement = ref<{ kind: 'node' | 'edge'; data: Record<string, any> } | null>(null)
function onSelect(payload: { kind: 'node' | 'edge'; data: Record<string, any> }) {
  selectedElement.value = payload
}
function onClear() {
  selectedElement.value = null
}
watch([() => store.current?.state.steps.hub?.execution_id, () => store.currentResult('hub')], onClear)

// Sparse mode: keep hub-incident edges first (they carry the hub structure),
// then spend the remaining budget on the strongest non-hub edges so
// neighbor--neighbor topology still shows. Never invent edges, and never exceed
// the weight floor or the edge budget.
function pickSparseEdges(edges: NetEdge[], hubIds: Set<string>, budget: number, minW: number): NetEdge[] {
  const elig = edges.filter((e) => e.weight > minW)
  const hubE: NetEdge[] = []
  const otherE: NetEdge[] = []
  for (const e of elig) (hubIds.has(e.source) || hubIds.has(e.target) ? hubE : otherE).push(e)
  hubE.sort((a, b) => b.weight - a.weight)
  otherE.sort((a, b) => b.weight - a.weight)
  // Reserve up to 30% of the budget for non-hub edges (when any exist) so the
  // graph does not collapse back into a hub star when hub edges are numerous.
  const otherReserve = Math.min(otherE.length, Math.max(0, Math.floor(budget * 0.3)))
  const hubTake = Math.min(hubE.length, Math.max(0, budget - otherReserve))
  const otherTake = Math.min(otherE.length, budget - hubTake)
  const picked: NetEdge[] = []
  const seen = new Set<string>()
  const push = (e: NetEdge) => {
    const key = e.source < e.target ? e.source + '|' + e.target : e.target + '|' + e.source
    if (seen.has(key)) return
    seen.add(key)
    picked.push(e)
  }
  hubE.slice(0, hubTake).forEach(push)
  otherE.slice(0, otherTake).forEach(push)
  return picked
}

const reanRows = computed(() =>
  [...(rean.value?.edges ?? [])]
    .sort((a, b) => (a.stability ?? Infinity) - (b.stability ?? Infinity))
    .map((e) => ({ source: e.source, target: e.target, stability: e.stability?.toFixed(3) ?? '—' })))

const displayNetwork = computed<NetworkResult | undefined>(() => {
  const net = hub.value?.network
  if (!net) return undefined
  const hubIds = new Set(net.nodes.filter((n) => n.is_seed).map((n) => n.id))
  let edges = net.edges
  if (displayMode.value === 'hub') {
    // Hub-centric = a clean hub-and-spoke: keep each hub's top-K edges (by weight)
    // instead of every hub-incident edge, which in a dense module would connect
    // every hub to every node (degree ≈ N-1 for hubs, ≈ #hubs for non-hubs).
    const k = Math.max(1, Number(store.draft.hub.top_n_neighbors) || 20)
    const perHub = new Map<string, NetEdge[]>()
    for (const e of net.edges) {
      if (e.weight <= minEdgeWeight.value) continue
      if (hubIds.has(e.source)) { const a = perHub.get(e.source) ?? []; a.push(e); perHub.set(e.source, a) }
      if (hubIds.has(e.target)) { const a = perHub.get(e.target) ?? []; a.push(e); perHub.set(e.target, a) }
    }
    const seen = new Set<string>()
    edges = []
    for (const es of perHub.values()) {
      es.sort((a, b) => b.weight - a.weight)
      for (const e of es.slice(0, k)) {
        const key = e.source < e.target ? e.source + '::' + e.target : e.target + '::' + e.source
        if (seen.has(key)) continue
        seen.add(key)
        edges.push(e)
      }
    }
  } else if (displayMode.value === 'sparse') {
    edges = pickSparseEdges(edges, hubIds, Math.max(1, maxEdges.value), minEdgeWeight.value)
  } else {
    edges = edges.filter((e) => e.weight > minEdgeWeight.value)
  }
  const used = new Set<string>()
  edges.forEach((e) => { used.add(e.source); used.add(e.target) })
  const nodes = hideIsolated.value ? net.nodes.filter((n) => used.has(n.id)) : net.nodes
  return { ...net, nodes, edges }
})

const retention = computed(() => {
  const full = hub.value?.network
  const shown = displayNetwork.value
  if (!full || !shown) return { nodePct: 0, edgePct: 0 }
  return {
    nodePct: full.nodes.length ? Math.round((shown.nodes.length / full.nodes.length) * 100) : 0,
    edgePct: full.edges.length ? Math.round((shown.edges.length / full.edges.length) * 100) : 0,
  }
})

const largeNetwork = computed(() => (displayNetwork.value?.edges.length ?? 0) > 3000)

const hubRows = computed(() => (hub.value?.hub_genes ?? []).map((h) => ({
  gene: h.gene, kme: h.kme.toFixed(4), gs: h.gs.toFixed(4),
})))

function syncHub() {
  store.draft.hub.select_module = store.draft.module_detail.select_module
  store.draft.hub.select_trait = store.draft.module_detail.select_trait
}

// --- candidate priority (hub_priority) ---
const hubPriority = computed(() => store.results.hub_priority as HubPriorityResult | undefined)
const hubPriorityCurrent = computed(() => store.currentResult('hub_priority'))
const hubPriorityStale = computed(() => !!hubPriority.value && !hubPriorityCurrent.value)
const hubPriorityModuleSize = computed(() => network.value?.module_sizes?.[store.draft.hub_priority.select_module as string] ?? 0)
// Engineering budget g²×B (not a scientific threshold); shown as guidance only.
const hubPriorityCost = computed(() => hubPriorityModuleSize.value * hubPriorityModuleSize.value * (store.draft.hub_priority.n_bootstraps as number))
const hubPriorityOverBudget = computed(() => hubPriorityCost.value > 1_000_000_000)
const hubPriorityMaxBootstraps = computed(() => {
  const g = hubPriorityModuleSize.value
  return g > 0 ? Math.floor(1_000_000_000 / (g * g)) : 0
})
const hubPrioritySuggestedB = computed(() => Math.min(100, hubPriorityMaxBootstraps.value))
// Gate: only filter/network valid + module selected + design explicitly confirmed
// + the worker's g²×B engineering budget. module_trait / hub / trait are NOT required.
const canRunHubPriority = computed(() =>
  store.current?.validity.filter === '' && store.current?.validity.network === ''
  && !!store.draft.hub_priority.select_module
  && !!store.draft.hub_priority.design_confirmed
  && !hubPriorityOverBudget.value
  && !store.busy)
const priorityAnnotationRows = ref<AnnotationRow[]>([])
const priorityAnnotationLoading = ref(false)
const priorityAnnotationMap = computed(() => new Map(priorityAnnotationRows.value.map((a) => [a.gene_id, a])))
const hubPriorityRows = computed(() => {
  const genes = hubPriority.value?.genes ?? []
  return [...genes]
    .sort((a, b) => {
      const am = a.midrank_median, bm = b.midrank_median
      if (am == null && bm == null) return a.gene.localeCompare(b.gene)
      if (am == null) return 1
      if (bm == null) return -1
      return am - bm
    })
    .map((g) => {
      const a = priorityAnnotationMap.value.get(g.gene)
      return {
        gene: g.gene,
        symbol: a?.symbol || a?.gene_name || '—',
        description: a?.description || '—',
        kwithin: g.kwithin.toFixed(4),
        kme_signed: g.kme_signed.toFixed(4),
        kme_abs: g.kme_abs.toFixed(4),
        rank: `${g.rank_lower}-${g.rank_upper}`,
        midrank_median: g.midrank_median != null ? g.midrank_median.toFixed(2) : '—',
        midrank_p05: g.midrank_p05 != null ? g.midrank_p05.toFixed(2) : '—',
        midrank_p95: g.midrank_p95 != null ? g.midrank_p95.toFixed(2) : '—',
        mean_top_k: g.mean_top_k != null ? g.mean_top_k.toFixed(3) : '—',
      }
    })
})
const priorityPage = ref(0)
const priorityPageSize = ref(50)
const priorityPagedRows = computed(() => {
  const start = priorityPage.value * priorityPageSize.value
  return hubPriorityRows.value.slice(start, start + priorityPageSize.value)
})
const priorityPageCount = computed(() => Math.max(1, Math.ceil(hubPriorityRows.value.length / priorityPageSize.value)))
const priorityAllInvalid = computed(() => !!hubPriority.value && (hubPriority.value.valid ?? 0) === 0)
watch(() => store.draft.hub_priority.select_module, () => { priorityPage.value = 0 })

const annotationRows = ref<AnnotationRow[]>([])
const annotationLoading = ref(false)
const enrichResults = ref<EnrichResult[]>([])
const enrichLoading = ref(false)
const enrichFdr = ref(0.05)
const enrichTop = ref(0)
const maxCountOn = ref(true)
const goOntology = ref<'ALL' | 'MF' | 'BP' | 'CC'>('ALL')
const showExportEnrich = ref(false)
const enrichType = computed<'go' | 'kegg'>(() => (tab.value === 'kegg' ? 'kegg' : 'go'))
const selectedModuleId = computed(() => store.draft.module_detail.select_module as string)
const tfOverlayModeLabel = computed(() => tfOverlayShowAllRelations.value
  ? text('当前可见网络中的全部 TF 关系', 'all TF relations in visible network')
  : text('hub 相关 TF', 'hub-related TFs'))
const tfOverlayHubGeneSet = computed(() => new Set((hub.value?.hub_genes ?? []).map((h) => h.gene)))
const hubStaleMessage = computed(() => hubModuleMismatch.value
  ? text(`Module 选择已变（当前 hub: ${hub.value?.module || ''}）；请点击 Run hub 重新运行。`, `Module selection changed (current hub: ${hub.value?.module || ''}); click Run hub.`)
  : text('Hub 参数或引擎已变，请重新运行 hub。', 'Hub parameters or engine changed; run hub again.'))

const priorAnalysis = ref<import('../api/client').ModulePriorAnalysis | null>(null)
const priorSignificantOnly = ref(true)
const priorRetainedOnly = ref(false)
const priorMappingFilter = ref('')
const priorGroupFilter = ref('')
// Default prior = final `tf_target_relations` table. Extended (≤10%) is only
// requested when the user explicitly turns it on; it is never merged into the
// default layer and is always shown with a warning.
const priorIncludeExtended = ref(false)
const priorFocusTf = ref('')
const priorRows = ref<TfTargetUpstreamRow[]>([])
const priorGroupOptions = computed(() => [...new Set(priorRows.value.filter(r => (r.shared_group_tfs ?? 1) > 1).map(r => r.motif_group).filter((v): v is string => !!v))])
const priorGeneCount = ref(0)
const priorLoading = ref(false)
const priorError = ref('')
const priorModuleGenes = computed(() => {
  const net = network.value
  const moduleId = selectedModuleId.value
  if (!net || !moduleId) return []
  const genes: string[] = []
  net.genes.forEach((gene, i) => { if (net.colors[i] === moduleId) genes.push(gene) })
  return genes
})
const priorChecksum = computed(() => store.current?.state.inputs?.tf_target?.sha256 ?? '')
let priorRequest = 0

const hubModule = computed(() => hub.value?.module ?? '')
const tfOverlayGenes = computed(() => {
  const net = network.value
  if (!net || !hubModule.value) return []
  return net.genes.filter((g, i) => net.colors[i] === hubModule.value)
})
async function loadTfOverlay() {
  const request = ++tfOverlayRequest
  tfOverlayError.value = ''
  const moduleId = hubModule.value
  if (tab.value !== 'network' || !tfOverlayEnabled.value || !tfOverlayAvailable.value || !moduleId || !store.id || !store.currentResult('network') || !store.currentResult('hub') || hubModuleMismatch.value) {
    tfOverlayAnalysis.value = null
    tfOverlayLoading.value = false
    return
  }
  tfOverlayLoading.value = true
  try {
    const result = await getTfTargetUpstream(store.id, [...tfOverlayGenes.value], moduleId, {
      includeExtended: tfOverlayLayer.value === 'extended',
    })
    if (request === tfOverlayRequest) tfOverlayAnalysis.value = result
  } catch (e) {
    if (request === tfOverlayRequest) {
      if (tfOverlayLayer.value === 'extended' && String(e).includes('PlantRegMap prior has no extended layer')) {
        tfOverlayLayer.value = 'default'
        return
      }
      tfOverlayAnalysis.value = null
      tfOverlayError.value = String(e)
    }
  } finally {
    if (request === tfOverlayRequest) tfOverlayLoading.value = false
  }
}
watch([tab, hubModule, tfOverlayGenes, () => store.id, priorChecksum, tfOverlayEnabled, tfOverlayLayer, () => store.currentResult('network'), () => store.currentResult('hub'), hubModuleMismatch], () => {
  void loadTfOverlay()
})

// --- Focused features (gene / gene set -> local coexpression subnetwork) ---
const focusedResult = computed(() => store.results.focused_features as FocusedFeatureResult | undefined)
const focusedCurrent = computed(() => store.currentResult('focused_features'))
const focusedStale = computed(() => !!focusedResult.value && !focusedCurrent.value)
const focusedGenesText = computed({
  get: () => String(store.draft.focused_features.genes ?? ''),
  set: (v: string) => { store.draft.focused_features.genes = v },
})
const focusedTopNeighbors = computed<number>({
  get: () => Number(store.draft.focused_features.top_neighbors ?? 20),
  set: (v: number) => { store.draft.focused_features.top_neighbors = v },
})
const focusedWeightThreshold = computed<number>({
  get: () => Number(store.draft.focused_features.weight_threshold ?? 0.02),
  set: (v: number) => { store.draft.focused_features.weight_threshold = v },
})
const focusedMaxNodes = computed<number>({
  get: () => Number(store.draft.focused_features.max_nodes ?? 400),
  set: (v: number) => { store.draft.focused_features.max_nodes = v },
})
const focusedCanRun = computed(() => !!focusedGenesText.value.trim() && store.current?.validity.filter === '' && store.current?.validity.network === '' && !store.busy)
const focusedSizeBasis = ref<SizeBasis>('degree')
const focusedLabelMode = ref<LabelMode>('hub')
const focusedSelected = ref<{ kind: 'node' | 'edge'; data: Record<string, any> } | null>(null)
const focusedEnrichType = ref<'go' | 'kegg'>('go')
const focusedEnrichResults = ref<EnrichResult[]>([])
const focusedEnrichLoading = ref(false)
const focusedGoOntology = ref<'ALL' | 'MF' | 'BP' | 'CC'>('ALL')
let focusedEnrichRequest = 0
const focusedEnrichLoaded = ref(false)
const focusedNetwork = computed<NetworkResult | undefined>(() => {
  const r = focusedResult.value
  if (!r) return undefined
  return {
    nodes: r.network.nodes.map((n: any) => ({
      id: n.id, color: n.color, kme: 0, gs: 0, degree: n.degree,
      extracted_tom_strength: n.extracted_tom_strength, module_kwithin: 0,
      is_hub: false, is_seed: n.is_seed, is_focused: true,
    } as NetNode)),
    edges: r.network.edges,
  }
})
const focusedTfOverlayAnalysis = ref<ModulePriorAnalysis | null>(null)
const focusedTfOverlayLoading = ref(false)
const focusedTfOverlayError = ref('')
let focusedTfOverlayRequest = 0
// Target scope for the focused TF-target query: whole focused network, or only
// the matched input gene set. No phenotype/trait is involved in either case.
const focusedTfOverlayTargetScope = ref<'network' | 'matched'>('network')
const focusedTfOverlayTargetGenes = computed(() => {
  const r = focusedResult.value
  if (!r) return []
  if (focusedTfOverlayTargetScope.value === 'matched') return [...r.matched_genes]
  return r.network.nodes.map((n) => n.id)
})
const focusedTfOverlayIsPlantRegmap = computed(() => focusedTfOverlayAnalysis.value?.prior_layer === 'plantregmap')
const focusedTfOverlayEdges = computed(() => {
  const a = focusedTfOverlayAnalysis.value
  const net = focusedNetwork.value
  if (!a || !net || !tfOverlayEnabled.value) return []
  const visible = new Set(net.nodes.map((n) => n.id))
  const edges = Array.isArray(a.edges) ? a.edges : []
  return edges.filter((e) => visible.has(e.target_id) && (focusedTfOverlayIsPlantRegmap.value || tfOverlayConfidence.value === 'all' || e.confidence_label === tfOverlayConfidence.value))
})
const focusedTfOverlayStats = computed(() => ({
  edges: focusedTfOverlayEdges.value.length,
  tfs: new Set(focusedTfOverlayEdges.value.map((e) => e.tf_id)).size,
}))
const focusedTfOverlayHasEdges = computed(() => Array.isArray(focusedTfOverlayAnalysis.value?.edges) && (focusedTfOverlayAnalysis.value?.edges?.length ?? 0) > 0)
const focusedTfOverlayTargetScopeLabel = computed(() => focusedTfOverlayTargetScope.value === 'matched' ? text('输入基因集', 'input gene set') : text('整个聚焦网络', 'focused network'))
const focusedTfOverlayNetwork = computed<NetworkResult | null>(() => {
  const net = focusedNetwork.value
  if (!net || !tfOverlayEnabled.value) return null
  const tfEdges = focusedTfOverlayEdges.value
  if (!tfEdges.length) return null
  const tfIds = new Set(tfEdges.map((e) => e.tf_id))
  const rows = new Map((focusedTfOverlayAnalysis.value?.rows ?? []).map((r) => [r.tf_id, r]))
  const colorMap = geneColorByName.value
  const existing = new Map(net.nodes.map((n) => [n.id, n]))
  const extra: NetNode[] = []
  for (const id of tfIds) {
    if (existing.has(id)) continue
    const row = rows.get(id)
    extra.push({
      id, color: colorMap.get(id) || 'grey', kme: 0, gs: 0, degree: 0, extracted_tom_strength: 0,
      module_kwithin: 0, is_hub: false, is_seed: false, is_focused: false, is_tf: true,
      tf_family: row?.family || '', tf_in_network: colorMap.has(id), tf_in_module: false,
    })
  }
  const nodes = net.nodes.map((n) => (tfIds.has(n.id) ? { ...n, is_tf: true, tf_family: rows.get(n.id)?.family || '', tf_in_network: colorMap.has(n.id) } : n)).concat(extra)
  const isPlant = focusedTfOverlayIsPlantRegmap.value
  const tfNetEdges: NetEdge[] = tfEdges.map((e) => ({
    source: e.tf_id, target: e.target_id, weight: e.stat_weight ?? (isPlant ? 1 : 0), kind: 'tf_target',
    confidence_label: isPlant ? '' : e.confidence_label, stat_weight: e.stat_weight ?? (isPlant ? 1 : 0),
    evidence_type: isPlant ? primaryPlantRegMapEvidence(e.evidence_level) : undefined,
    motif_id: e.motif_id, motif_name: e.motif_name, n_sites: e.n_sites ?? undefined,
    best_p: e.best_p ?? null, evidence_level: e.evidence_level,
  }))
  return { nodes, edges: [...net.edges, ...tfNetEdges] }
})
async function loadFocusedTfOverlay() {
  const request = ++focusedTfOverlayRequest
  focusedTfOverlayError.value = ''
  const genes = focusedTfOverlayTargetGenes.value
  if (tab.value !== 'focused' || !tfOverlayEnabled.value || !tfOverlayAvailable.value || !genes.length || !store.id || !focusedResult.value || !store.currentResult('focused_features') || store.current?.validity.network !== '') {
    focusedTfOverlayAnalysis.value = null
    focusedTfOverlayLoading.value = false
    return
  }
  focusedTfOverlayLoading.value = true
  try {
    const result = await getTfTargetGeneSet(store.id, genes, { includeExtended: tfOverlayLayer.value === 'extended' })
    if (request === focusedTfOverlayRequest) focusedTfOverlayAnalysis.value = result
  } catch (e) {
    if (request === focusedTfOverlayRequest) {
      if (tfOverlayLayer.value === 'extended' && String(e).includes('PlantRegMap prior has no extended layer')) {
        tfOverlayLayer.value = 'default'
        return
      }
      focusedTfOverlayAnalysis.value = null
      focusedTfOverlayError.value = String(e)
    }
  } finally {
    if (request === focusedTfOverlayRequest) focusedTfOverlayLoading.value = false
  }
}
watch([tab, focusedResult, focusedTfOverlayTargetGenes, () => store.id, priorChecksum, tfOverlayEnabled, tfOverlayLayer, () => store.currentResult('focused_features'), () => store.current?.validity.network], () => {
  void loadFocusedTfOverlay()
})
const focusedNodeRows = computed(() => (focusedResult.value?.network.nodes ?? []).map((n) => ({
  gene: n.id, module: n.color, role: n.is_seed ? text('输入基因', 'input') : text('邻居', 'neighbor'),
  degree: n.degree, tom_strength: Number(n.extracted_tom_strength ?? 0).toFixed(3),
})))
const focusedEdgeRows = computed(() => [...(focusedResult.value?.network.edges ?? [])]
  .sort((a, b) => b.weight - a.weight)
  .map((e) => ({ source: e.source, target: e.target, weight: Number(e.weight).toFixed(4) })))
const focusedAnnotationRows = ref<AnnotationRow[]>([])
const focusedAnnotationByGene = computed<Record<string, AnnotationRow>>(() => {
  const m: Record<string, AnnotationRow> = {}
  for (const row of focusedAnnotationRows.value) m[row.gene_id] = row
  return m
})
const focusedAnnotationGenes = computed(() => {
  const s = new Set<string>()
  for (const n of focusedResult.value?.network.nodes ?? []) s.add(n.id)
  for (const n of focusedTfOverlayNetwork.value?.nodes ?? []) s.add(n.id)
  return [...s].sort()
})
let focusedAnnotationRequest = 0
async function loadFocusedAnnotations() {
  const request = ++focusedAnnotationRequest
  const genes = focusedAnnotationGenes.value
  if (!store.id || !genes.length) {
    focusedAnnotationRows.value = []
    return
  }
  try {
    const rows = await getAnnotationGenes(store.id, genes)
    if (request === focusedAnnotationRequest) focusedAnnotationRows.value = rows
  } catch {
    if (request === focusedAnnotationRequest) focusedAnnotationRows.value = []
  }
}
watch([focusedAnnotationGenes, () => store.id], () => { void loadFocusedAnnotations() }, { immediate: true })
const focusedGeneMap = computed<Record<string, string>>(() => {
  const m: Record<string, string> = {}
  const nodes = focusedTfOverlayNetwork.value?.nodes ?? focusedResult.value?.network.nodes ?? []
  for (const n of nodes) {
    const a = focusedAnnotationByGene.value[n.id]
    m[n.id] = labelOverrides.value[n.id] || a?.symbol || a?.gene_name || n.id
  }
  return m
})
const focusedFilteredEnrich = computed(() => {
  if (focusedEnrichType.value !== 'go' || focusedGoOntology.value === 'ALL') return focusedEnrichResults.value
  return focusedEnrichResults.value.filter((r) => r.ontology === focusedGoOntology.value)
})
const focusedEnrichOption = computed(() => optionFromPoints(makePoints(focusedFilteredEnrich.value, focusedEnrichType.value.toUpperCase() as 'GO' | 'KEGG'), focusedEnrichType.value.toUpperCase() + ' ' + text('富集', 'Enrichment'), '460px'))
const focusedEnrichRows = computed(() => focusedFilteredEnrich.value.map((r) => ({
  id: r.id, description: r.description, gene_ratio: r.gene_ratio, bg_ratio: r.bg_ratio,
  p_adjust: r['p.adjust'].toExponential(2), count: r.count,
})))
function onFocusedSelect(payload: { kind: 'node' | 'edge'; data: Record<string, any> }) { focusedSelected.value = payload }
function onFocusedEnrichRowClick(row: Record<string, any>) {
  const r = focusedFilteredEnrich.value.find((x) => x.id === row.id)
  if (r) selectTerm(r.id, r.description, r.gene_id, focusedEnrichType.value.toUpperCase())
}
async function loadFocusedEnrich() {
  const genes = focusedResult.value?.matched_genes ?? []
  if (!store.id || !genes.length) return
  const request = ++focusedEnrichRequest
  focusedEnrichLoading.value = true
  try {
    const rows = await getEnrichGenes(store.id, genes, focusedEnrichType.value, enrichFdr.value, enrichTop.value, maxCountOn.value ? 500 : 0)
    if (request === focusedEnrichRequest) { focusedEnrichResults.value = rows; focusedEnrichLoaded.value = true }
  } catch (e) {
    if (request === focusedEnrichRequest) { focusedEnrichResults.value = []; focusedEnrichLoaded.value = true; store.error = String(e) }
  } finally {
    if (request === focusedEnrichRequest) focusedEnrichLoading.value = false
  }
}
watch(focusedResult, () => { focusedEnrichResults.value = []; focusedEnrichRequest++; focusedEnrichLoaded.value = false; selectedTerm.value = null; termExpr.value = null })
watch(focusedEnrichType, () => { focusedEnrichResults.value = []; focusedEnrichLoaded.value = false })


const tfOverlayIsPlantRegmap = computed(() => tfOverlayAnalysis.value?.prior_layer === 'plantregmap')
function primaryPlantRegMapEvidence(raw?: string): string {
  const s = String(raw || '')
  if (s.includes('FunTFBS')) return 'FunTFBS'
  if (s.includes('motif_CE')) return 'motif_CE'
  if (s.includes('motif')) return 'motif'
  return ''
}
const tfOverlayEdges = computed(() => {
  const a = tfOverlayAnalysis.value
  const net = displayNetwork.value
  if (!a || !net || !tfOverlayEnabled.value) return []
  const edges = Array.isArray(a.edges) ? a.edges : []
  const visible = new Set(net.nodes.map((n) => n.id))
  const base = edges.filter((e) => visible.has(e.target_id) && (tfOverlayIsPlantRegmap.value || tfOverlayConfidence.value === 'all' || e.confidence_label === tfOverlayConfidence.value))
  if (tfOverlayShowAllRelations.value) return base.filter((e) => visible.has(e.tf_id))
  const hubs = tfOverlayHubGeneSet.value
  return base.filter((e) => hubs.has(e.target_id))
})
const tfOverlayTfIds = computed(() => {
  const ids = new Set<string>()
  for (const e of tfOverlayEdges.value) ids.add(e.tf_id)
  if (tfOverlayShowAllRelations.value && displayNetwork.value) {
    const visible = new Set(displayNetwork.value.nodes.map((n) => n.id))
    for (const row of tfOverlayAnalysis.value?.rows ?? []) if (visible.has(row.tf_id)) ids.add(row.tf_id)
  }
  return ids
})
const tfOverlayStats = computed(() => ({
  edges: tfOverlayEdges.value.length,
  tfs: tfOverlayTfIds.value.size,
}))
const tfOverlayPriorHasEdges = computed(() => Array.isArray(tfOverlayAnalysis.value?.edges) && (tfOverlayAnalysis.value?.edges?.length ?? 0) > 0)
const tfOverlayEmptyMessage = computed(() => {
  if (!tfOverlayAnalysis.value) return ''
  if (!tfOverlayPriorHasEdges.value) return text('此 prior 没有边级信息', 'No edge-level data in this prior')
  if (tfOverlayStats.value.edges > 0) return ''
  if (tfOverlayShowAllRelations.value) {
    return tfOverlayStats.value.tfs > 0
      ? text(`当前可见网络已标记 ${tfOverlayStats.value.tfs} 个 TF 节点，但没有可见的 TF→target 边。`, `Marked ${tfOverlayStats.value.tfs} TF node(s) in the visible network, but no visible TF→target edge.`)
      : text('当前可见网络内没有 TF 节点或 TF→target 边。', 'No TF node or TF→target edge in the visible network.')
  }
  return text('没有指向 hub 基因的 TF→target 边。勾选 Show all TF relations 可查看当前可见网络里的 TF 关系。', 'No TF→target edge targets a hub gene. Tick Show all TF relations to inspect TFs already in the visible network.')
})
const tfOverlayNetwork = computed<NetworkResult | null>(() => {
  const net = displayNetwork.value
  if (!net || !tfOverlayEnabled.value) return null
  const tfEdges = tfOverlayEdges.value
  const tfIds = tfOverlayTfIds.value
  if (!tfEdges.length && tfIds.size === 0) return null
  const rows = new Map((tfOverlayAnalysis.value?.rows ?? []).map((r) => [r.tf_id, r]))
  const existing = new Map(net.nodes.map((n) => [n.id, n]))
  const colorMap = geneColorByName.value
  const membership = (id: string) => ({ tf_in_network: colorMap.has(id), tf_in_module: colorMap.get(id) === hubModule.value })
  const extra: NetNode[] = []
  for (const id of tfIds) {
    if (existing.has(id)) continue
    const row = rows.get(id)
    extra.push({
      id, color: colorMap.get(id) || 'grey', kme: row?.module_correlation ?? 0, gs: 0,
      degree: 0, extracted_tom_strength: 0, module_kwithin: 0, is_hub: false, is_seed: false, is_tf: true,
      tf_family: row?.family || '', ...membership(id),
    })
  }
  const nodes = net.nodes.map((n) => (tfIds.has(n.id) ? { ...n, is_tf: true, tf_family: rows.get(n.id)?.family || '', ...membership(n.id) } : n)).concat(extra)
  const isPlant = tfOverlayIsPlantRegmap.value
  const tfNetEdges: NetEdge[] = tfEdges.map((e) => ({
    source: e.tf_id, target: e.target_id, weight: e.stat_weight ?? (isPlant ? 1 : 0), kind: 'tf_target',
    confidence_label: isPlant ? '' : e.confidence_label, stat_weight: e.stat_weight ?? (isPlant ? 1 : 0),
    evidence_type: isPlant ? primaryPlantRegMapEvidence(e.evidence_level) : undefined,
    motif_id: e.motif_id, motif_name: e.motif_name, n_sites: e.n_sites ?? undefined,
    best_p: e.best_p ?? null, evidence_level: e.evidence_level,
  }))
  return { nodes, edges: [...net.edges, ...tfNetEdges] }
})
const geneColorByName = computed(() => {
  const m = new Map<string, string>()
  const n = network.value
  if (n) for (let i = 0; i < n.genes.length; i++) m.set(n.genes[i], n.colors[i] || 'grey')
  return m
})

function priorMappingLabel(status: string): string {
  return ({
    strict_rbh: 'Strict RBH',
    strict: 'Strict RBH',
    dbd_calibrated: 'Calibrated DBD',
    dbd_exploratory: 'Exploratory DBD',
    dbd_ambiguous: 'Ambiguous DBD',
  } as Record<string, string>)[status] || status
}

function priorExcludedLabel(key: string): { zh: string; en: string } {
  const labels: Record<string, { zh: string; en: string }> = {
    overbroad: { zh: 'overbroad（>10% 或 >10,000 target）', en: 'overbroad (>10% or >10,000 targets)' },
    broad: { zh: 'broad（2%–10%，进 extended）', en: 'broad (2%–10%, in extended)' },
    cluster_nonrepresentative: { zh: 'cluster 非代表', en: 'cluster non-representative' },
    no_target: { zh: 'selected 但无 target', en: 'selected, no target' },
    no_motif: { zh: '无 motif', en: 'no motif' },
    ambiguous: { zh: 'identification ambiguous', en: 'identification ambiguous' },
    tied: { zh: 'tied 候选（未选中）', en: 'tied candidate (not selected)' },
    in_default: { zh: '进入 default', en: 'in default' },
    in_extended: { zh: '进入 extended', en: 'in extended' },
    exploratory: { zh: 'exploratory', en: 'exploratory' },
  }
  return labels[key] ?? { zh: key, en: key }
}

function priorPercent(value: number | null | undefined, fallback: string): string {
  if (value == null || !Number.isFinite(Number(value))) return fallback
  const pct = Number(value) * 100
  return `${Number.isInteger(pct) ? pct : Number(pct.toFixed(1))}%`
}

function priorCoveragePct(cov: { fraction: number; partial?: boolean }): string {
  const raw = Number(cov.fraction) * 100
  if (!Number.isFinite(raw)) return '—'
  // A lower-bound coverage must never be rounded up: 2/3 is 66.6%, not 66.7%.
  const pct = cov.partial ? Math.floor(raw * 10) / 10 : raw
  return pct.toFixed(1)
}

const priorActiveLayer = computed(() => priorAnalysis.value?.prior_layer ?? '')
const priorActiveLayerIsDefault = computed(() => priorActiveLayer.value === 'default')
const priorActiveLayerIsExtended = computed(() => priorActiveLayer.value === 'extended')
const priorActiveLayerIsPlantRegmap = computed(() => priorActiveLayer.value === 'plantregmap')
const priorLayer = computed(() => priorAnalysis.value?.layer ?? null)
const priorDefaultCounts = computed(() => priorAnalysis.value?.layer_counts?.default ?? null)
const priorExtendedCounts = computed(() => priorAnalysis.value?.layer_counts?.extended ?? null)
const priorShowExtendedWarning = computed(() => priorIncludeExtended.value || priorActiveLayerIsExtended.value)
const priorWindowText = computed(() => {
  const layer = priorLayer.value
  if (!layer || layer.promoter_upstream == null || layer.promoter_downstream == null) return ''
  return `TSS -${layer.promoter_upstream}/+${layer.promoter_downstream}`
})
const priorRulesText = computed(() => {
  const layer = priorLayer.value
  if (!layer) return ''
  const parts: string[] = []
  if (layer.promoter_upstream != null || layer.promoter_downstream != null) parts.push(`TSS -${layer.promoter_upstream ?? 0}/+${layer.promoter_downstream ?? 0}`)
  if (layer.mapping_policy) parts.push(layer.mapping_policy)
  if (layer.alpha != null) parts.push(`α=${layer.alpha}`)
  if (layer.min_sites != null) parts.push(`≥${layer.min_sites} sites`)
  parts.push(`target_fraction ≤${priorPercent(layer.max_target_fraction, priorActiveLayerIsExtended.value ? '10%' : '2%')}`)
  parts.push(`cap ${(layer.target_cap ?? 2000).toLocaleString()}`)
  if (layer.rules_version) parts.push(layer.rules_version)
  return parts.join(' · ')
})
const priorExcludedEntries = computed(() => {
  const excluded = priorAnalysis.value?.excluded
  if (!excluded) return []
  const order = ['overbroad', 'broad', 'cluster_nonrepresentative', 'no_target', 'no_motif', 'ambiguous', 'tied', 'in_default', 'in_extended']
  const keys = [...order.filter(key => key in excluded), ...Object.keys(excluded).filter(key => !order.includes(key)).sort()]
  return keys.map(key => {
    const label = priorExcludedLabel(key)
    return { key, count: Number(excluded[key]) || 0, label: locale.value === 'zh' ? label.zh : label.en, title: label.en }
  })
})
const priorEdgesAvailable = computed(() => !!priorAnalysis.value && Array.isArray(priorAnalysis.value.edges) && !priorActiveLayerIsPlantRegmap.value)
const priorVisibleTfIds = computed(() => [...new Set(priorDisplayRows.value.map(r => r.tf_id))])
const priorTfTargetCounts = computed<Record<string, number>>(() => {
  const counts: Record<string, number> = {}
  for (const row of priorDisplayRows.value) counts[row.tf_id] = Number(row.module_targets) || 0
  return counts
})
const priorGraphModuleColor = computed(() => moduleColor(selectedModuleId.value || 'grey'))

function onPriorRowClick(row: Record<string, any>) {
  const tf = String(row.tf_id ?? '')
  if (tf) priorFocusTf.value = tf
}

function priorRowPassesFilter(r: TfTargetUpstreamRow): boolean {
  const statuses = r.mapping_statuses?.length ? r.mapping_statuses : (r.mapping_status ? [r.mapping_status] : [])
  return (!priorSignificantOnly.value || !priorAnalysis.value?.enrichment_available || ((r.fdr ?? 1) <= 0.05 && (r.fold_enrichment ?? 0) > 1)) &&
    (!priorRetainedOnly.value || !!r.tf_in_network) &&
    (!priorMappingFilter.value || statuses.includes(priorMappingFilter.value)) &&
    (!priorGroupFilter.value || r.motif_group === priorGroupFilter.value)
}
const priorDisplayRows = computed(() => priorRows.value.filter(priorRowPassesFilter).map(r => {
  const statuses = r.mapping_statuses?.length ? r.mapping_statuses : (r.mapping_status ? [r.mapping_status] : [])
  const cap = priorAnalysis.value?.layer?.target_cap ?? 2000
  const truncatedLabel = r.truncated == null ? '—'
    : r.truncated ? `top ${cap.toLocaleString()} of ${(r.n_targets_before_cap ?? 0).toLocaleString()}` : 'no'
  return {
    ...r,
    best_p: r.best_p == null ? '—' : r.best_p.toExponential(2),
    fdr: r.fdr == null ? '—' : r.fdr.toExponential(2),
    enrichment_p: r.enrichment_p == null ? '—' : r.enrichment_p.toExponential(2),
    fold_enrichment: r.fold_enrichment == null ? '—' : Number(r.fold_enrichment.toFixed(2)),
    expected_targets: r.expected_targets == null ? '—' : Number(r.expected_targets.toFixed(2)),
    mapping: statuses.map(priorMappingLabel).join(' / ') || (priorActiveLayerIsPlantRegmap.value ? text('PlantRegMap', 'PlantRegMap') : text('未知（旧库）', 'Unknown (legacy)')),
    n_sites: priorActiveLayerIsPlantRegmap.value ? '—' : r.n_sites,
    tf_retained: r.tf_in_network ? text('建网保留', 'Retained in network') : text('未在建网基因中', 'Outside network genes'),
    module_correlation: r.module_correlation == null ? '—' : Number(r.module_correlation.toFixed(3)),
    shared_group_tfs: r.shared_group_tfs ?? '—',
    evidence_levels: r.evidence_levels || r.evidence_level || '—',
    family: r.family || '—',
    motif: r.motif_id ? `${r.motif_id}${r.motif_name ? ' · ' + r.motif_name : ''}` : '—',
    motif_id: r.motif_id || '—',
    motif_name: r.motif_name || '—',
    confidence_label: r.confidence_label || '—',
    confidence_display: r.confidence_label || '—',
    stat_weight: r.stat_weight == null ? null : Number(r.stat_weight.toFixed(2)),
    n_supporting_motifs: r.n_supporting_motifs ?? '—',
    best_score: r.best_score == null ? '—' : Number(r.best_score.toFixed(2)),
    motif_threshold_t: r.motif_threshold_t == null ? '—' : r.motif_threshold_t.toExponential(2),
    mapping_tier: r.mapping_tier || '—',
    site_tier: r.site_tier || '—',
    target_fraction_value: r.target_fraction,
    target_fraction_pct: r.target_fraction == null ? '—' : `${(r.target_fraction * 100).toFixed(2)}%`,
    truncated_label: truncatedLabel,
    n_targets_before_cap: r.n_targets_before_cap ?? '—',
    broad_label: r.broad == null ? '—' : r.broad ? 'yes' : 'no',
    cluster_id: r.cluster_id ?? '—',
    is_representative_label: r.is_representative == null ? '—' : r.is_representative ? 'yes' : 'no',
    excluded_reason: r.excluded_reason ?? '—',
  }
}))

async function loadPriorData() {
  const request = ++priorRequest
  priorError.value = ''
  priorRows.value = []
  priorAnalysis.value = null
  priorGeneCount.value = 0
  priorGroupFilter.value = ''
  priorFocusTf.value = ''
  if (!store.id || !selectedModuleId.value) {
    priorLoading.value = false
    return
  }
  if (!store.currentResult('network')) {
    priorLoading.value = store.saving || store.draftDirty
    if (!priorLoading.value) priorError.value = text('网络结果未计算或已过期，请重新运行网络分析。', 'Network results are missing or stale; rerun network analysis.')
    return
  }
  if (!priorModuleGenes.value.length) {
    priorLoading.value = false
    priorError.value = text('当前模块没有可查询的基因列表；请先运行网络分析。', 'No gene list for this module; run the network step first.')
    return
  }
  const projectId = store.id
  const genes = [...priorModuleGenes.value]
  priorLoading.value = true
  try {
    const result = await getTfTargetUpstream(projectId, genes, selectedModuleId.value, { includeExtended: priorIncludeExtended.value })
    if (request !== priorRequest) return
    if (!store.currentResult('module_trait')) {
      result.correlation_available = false
      result.rows.forEach(row => { row.module_correlation = null })
    }
    priorAnalysis.value = result
    priorRows.value = result.rows
    priorGeneCount.value = result.gene_count
  } catch (e) {
    if (request === priorRequest) priorError.value = String(e)
  } finally {
    if (request === priorRequest) priorLoading.value = false
  }
}
watch([tab, priorModuleGenes, () => store.id, priorChecksum, () => store.currentResult('network'), () => store.currentResult('module_trait'), () => store.saving, () => store.draftDirty], ([t]) => {
  if (t === 'prior') void loadPriorData()
  else {
    priorRequest++
    priorLoading.value = false
  }
})
watch(priorIncludeExtended, () => {
  if (tab.value === 'prior') void loadPriorData()
})

// User-editable per-node labels (overrides the auto symbol/gene_name/id).
const labelOverrides = ref<Record<string, string>>({})
const nodeInfoOpen = ref(false)

// gene_id -> label: user override > symbol > gene_name > gene_id.
const geneMap = computed<Record<string, string>>(() => {
  const m: Record<string, string> = {}
  const anno = new Map(annotationRows.value.map((r) => [r.gene_id, r]))
  for (const n of hub.value?.network.nodes ?? []) {
    const a = anno.get(n.id)
    m[n.id] = labelOverrides.value[n.id] || a?.symbol || a?.gene_name || n.id
  }
  return m
})

const annotationMap = computed<Record<string, AnnotationRow>>(() => {
  const m: Record<string, AnnotationRow> = {}
  for (const row of annotationRows.value) m[row.gene_id] = row
  return m
})

const nodeInfoRows = computed(() => {
  const anno = new Map(annotationRows.value.map((r) => [r.gene_id, r]))
  return (displayNetwork.value?.nodes ?? []).map((n) => {
    const a = anno.get(n.id)
    return { gene_id: n.id, symbol: a?.symbol || '', is_hub: n.is_hub, autoLabel: a?.symbol || a?.gene_name || n.id }
  })
})
function onLabelInput(geneId: string, e: Event) {
  labelOverrides.value[geneId] = (e.target as HTMLInputElement).value
}
function clearLabels() { labelOverrides.value = {} }

const filteredEnrich = computed(() => {
  if (enrichType.value !== 'go' || goOntology.value === 'ALL') return enrichResults.value
  return enrichResults.value.filter((r) => r.ontology === goOntology.value)
})
const enrichOption = computed(() => optionFromPoints(makePoints(filteredEnrich.value, enrichType.value.toUpperCase() as 'GO' | 'KEGG'), enrichType.value.toUpperCase() + ' ' + text('富集', 'Enrichment'), '460px'))
const enrichRows = computed(() => filteredEnrich.value.map((r) => ({
  id: r.id, description: r.description, gene_ratio: r.gene_ratio, bg_ratio: r.bg_ratio,
  p_adjust: r['p.adjust'].toExponential(2), count: r.count,
})))

let annotationRequest = 0
let priorityAnnotationRequest = 0
let enrichRequest = 0
let termRequest = 0

async function loadAnnotation() {
  const request = ++annotationRequest
  const projectId = store.id
  const m = selectedModuleId.value
  if (!projectId || !m) {
    annotationRows.value = []
    annotationLoading.value = false
    return
  }
  annotationLoading.value = true
  try {
    const rows = await getAnnotation(projectId, m)
    if (request === annotationRequest && store.id === projectId && selectedModuleId.value === m) annotationRows.value = rows
  } catch {
    if (request === annotationRequest && store.id === projectId && selectedModuleId.value === m) annotationRows.value = []
  } finally {
    if (request === annotationRequest) annotationLoading.value = false
  }
}
async function loadPriorityAnnotation(module?: string) {
  const request = ++priorityAnnotationRequest
  const projectId = store.id
  const m = module || (store.draft.hub_priority.select_module as string)
  if (!projectId || !m) {
    priorityAnnotationRows.value = []
    priorityAnnotationLoading.value = false
    return
  }
  priorityAnnotationLoading.value = true
  try {
    const rows = await getAnnotation(projectId, m)
    if (request === priorityAnnotationRequest && store.id === projectId && (store.draft.hub_priority.select_module as string) === m) {
      priorityAnnotationRows.value = rows
    }
  } catch {
    if (request === priorityAnnotationRequest && store.id === projectId && (store.draft.hub_priority.select_module as string) === m) {
      priorityAnnotationRows.value = []
    }
  } finally {
    if (request === priorityAnnotationRequest) priorityAnnotationLoading.value = false
  }
}
function enrichSelectionCurrent(request: number, projectId: string, m: string, type: 'go' | 'kegg', fdr: number, top: number, maxCount: number) {
  return request === enrichRequest && store.id === projectId && selectedModuleId.value === m &&
    enrichType.value === type && enrichFdr.value === fdr && enrichTop.value === top &&
    (maxCountOn.value ? 500 : 0) === maxCount
}
async function loadEnrich() {
  const request = ++enrichRequest
  const projectId = store.id
  const m = selectedModuleId.value
  const type = enrichType.value
  const fdr = enrichFdr.value
  const top = enrichTop.value
  const maxCount = maxCountOn.value ? 500 : 0
  if (!projectId || !m) {
    enrichLoading.value = false
    return
  }
  enrichLoading.value = true
  try {
    const rows = await getEnrich(projectId, m, type, fdr, top, maxCount)
    if (enrichSelectionCurrent(request, projectId, m, type, fdr, top, maxCount)) enrichResults.value = rows
  } catch (e) {
    if (enrichSelectionCurrent(request, projectId, m, type, fdr, top, maxCount)) {
      store.error = String(e)
      enrichResults.value = []
    }
  } finally {
    if (request === enrichRequest) enrichLoading.value = false
  }
}
watch(selectedModuleId, (m) => { if (m) { void loadAnnotation(); enrichResults.value = [] } }, { immediate: true })
watch(() => tab.value, (t) => {
  if (t === 'annotation') void loadAnnotation()
  if (t === 'go' || t === 'kegg') { enrichResults.value = []; void loadEnrich() }
})
// Candidate priority may target a different module than Module Explorer's
// annotation tab; load the annotation for the priority module explicitly so
// the candidate table can show gene function without a second click.
watch(
  [() => tab.value, () => store.draft.hub_priority.select_module, () => store.id],
  ([t, m]) => {
    if (t === 'priority' && m) void loadPriorityAnnotation(m as string)
    else if (!m) priorityAnnotationRows.value = []
  },
  { immediate: true },
)

const selectedTerm = ref<{ termId: string; description: string; source: string; genes: string[] } | null>(null)
const termExpr = ref<ExpressionResult | null>(null)
const termExprLoading = ref(false)
watch([selectedModuleId, () => store.id], () => {
  termRequest++
  selectedTerm.value = null
  termExpr.value = null
  termExprLoading.value = false
})

async function selectTerm(termId: string, description: string, genes: string[], source: string) {
  if (!genes?.length || !store.id) return
  const request = ++termRequest
  const projectId = store.id
  selectedTerm.value = { termId, description, source, genes }
  termExprLoading.value = true
  try {
    const result = await getExpression(projectId, genes)
    if (request === termRequest && store.id === projectId) termExpr.value = result
  } catch (e) {
    if (request === termRequest && store.id === projectId) {
      store.error = String(e)
      termExpr.value = null
    }
  } finally {
    if (request === termRequest) termExprLoading.value = false
  }
}
function onChartClick(params: any) {
  const d = params.data
  if (d && d.genes?.length) selectTerm(d.termId, d.description, d.genes, d.source)
}
function onEnrichRowClick(row: Record<string, any>) {
  const r = filteredEnrich.value.find((x) => x.id === row.id)
  if (!r) return
  selectTerm(r.id, r.description, r.gene_id, enrichType.value.toUpperCase())
}

const termGeneRows = computed(() => (termExpr.value?.rows ?? []).map((r) => ({
  gene: r.gene, symbol: r.symbol || '', gene_name: r.gene_name || '', mean: r.mean.toFixed(1),
})))

const sampleInfos = ref<SampleInfo[]>([])
let sampleInfoRequest = 0
watch([() => store.current?.state.inputs?.sample_info?.sha256, () => store.session], async () => {
  const request = ++sampleInfoRequest
  const session = store.session
  const projectId = store.id
  const checksum = store.current?.state.inputs?.sample_info?.sha256 ?? ''
  if (!projectId || !checksum) { sampleInfos.value = []; return }
  try {
    const rows = await getSampleInfo(projectId)
    if (request === sampleInfoRequest && store.session === session && store.id === projectId && (store.current?.state.inputs?.sample_info?.sha256 ?? '') === checksum) sampleInfos.value = rows
  } catch {
    if (request === sampleInfoRequest && store.session === session && store.id === projectId && (store.current?.state.inputs?.sample_info?.sha256 ?? '') === checksum) sampleInfos.value = []
  }
}, { immediate: true })
const sampleColumns = computed(() => {
  if (!sampleInfos.value.length) return []
  return Object.keys(sampleInfos.value[0].attrs).filter((c) => !['sample_id', 'sample_name', 'species'].includes(c))
})
const ANNOT_PALETTE = ['#1f77b4', '#ff7f0e', '#2ca02c', '#d62728', '#9467bd', '#8c564b', '#e377c2', '#7f7f7f', '#bcbd22', '#17becf', '#aec7e8', '#ffbb78']
function colorFor(v: string): string {
  if (!v) return '#e5e7eb'
  let h = 0
  for (let i = 0; i < v.length; i++) h = (h * 31 + v.charCodeAt(i)) >>> 0
  return ANNOT_PALETTE[h % ANNOT_PALETTE.length]
}

const termHeatOption = computed<EChartsOption>(() => {
  if (!termExpr.value?.rows.length) return {}
  const rows = termExpr.value.rows
  const samples = termExpr.value.samples
  const nSamples = samples.length
  const z = rows.map((r) => {
    const n = r.values.length || 1
    const mean = r.values.reduce((a, b) => a + b, 0) / n
    const ss = r.values.reduce((s, v) => s + (v - mean) * (v - mean), 0)
    const sd = Math.sqrt(ss / (n - 1 || 1))
    return r.values.map((v) => (sd === 0 ? 0 : (v - mean) / sd))
  })
  // cluster columns (samples) via average-linkage hclust on the z-scored matrix
  let sampleOrder = samples.map((_, i) => i)
  if (nSamples > 1) {
    const dissim = Array.from({ length: nSamples }, (_, i) => Array.from({ length: nSamples }, (_, j) => {
      if (i === j) return 0
      let s = 0
      for (let g = 0; g < z.length; g++) s += (z[g][i] - z[g][j]) ** 2
      return Math.sqrt(s)
    }))
    sampleOrder = hclustAverage(dissim).order
  }
  const orderedSamples = sampleOrder.map((i) => samples[i])
  const geneOrder = rows.map((_, i) => i).sort((a, b) => rows[b].mean - rows[a].mean)
  const labels = geneOrder.map((i) => rows[i].symbol || rows[i].gene)
  const heat: [number, number, number][] = []
  geneOrder.forEach((gi, newGi) => sampleOrder.forEach((si, newSi) => heat.push([newSi, newGi, +z[gi][si].toFixed(3)])))
  let maxAbs = 1
  z.forEach((row) => row.forEach((v) => (maxAbs = Math.max(maxAbs, Math.abs(v)))))

  const sampleMap = new Map(sampleInfos.value.map((s) => [s.sample_id, s.attrs]))
  const bands = sampleColumns.value
  const nBands = bands.length
  const bandHeight = 18
  const grids: any[] = [
    { left: 160, right: 40, top: 48 + nBands * bandHeight, bottom: 90 },
    ...bands.map((_, i) => ({ left: 160, right: 40, top: 48 + i * bandHeight, height: bandHeight })),
  ]
  const xAxes: any[] = [
    { type: 'category', data: orderedSamples, gridIndex: 0, axisLabel: { rotate: 90, fontSize: 9 } },
    ...bands.map((_, i) => ({ type: 'category', data: orderedSamples, gridIndex: i + 1, axisLabel: { show: false }, axisTick: { show: false } })),
  ]
  const yAxes: any[] = [
    { type: 'category', data: labels, gridIndex: 0, axisLabel: { fontSize: 9 } },
    ...bands.map((b, i) => ({ type: 'category', data: [b], gridIndex: i + 1, axisLabel: { fontSize: 9 } })),
  ]
  const series: any[] = [
    { type: 'heatmap', xAxisIndex: 0, yAxisIndex: 0, data: heat, itemStyle: { borderColor: 'rgba(255,255,255,0.25)', borderWidth: 0.4 } },
  ]
  bands.forEach((b, bi) => {
    series.push({
      type: 'custom', xAxisIndex: bi + 1, yAxisIndex: bi + 1, data: [0], z: 5,
      renderItem: (_params: any, api: any) => {
        const children: any[] = []
        for (let si = 0; si < nSamples; si++) {
          const val = sampleMap.get(orderedSamples[si])?.[b] ?? ''
          const color = colorFor(val)
          const x0 = api.coord([si - 0.5, 0])[0]
          const x1 = api.coord([si + 0.5, 0])[0]
          const yTop = api.coord([si, 0.5])[1]
          const yBot = api.coord([si, -0.5])[1]
          children.push({ type: 'rect', shape: { x: x0, y: yTop, width: x1 - x0, height: yBot - yTop }, style: { fill: color } })
        }
        return { type: 'group', children }
      },
    })
  })

  return {
    title: { text: (selectedTerm.value?.description ?? '') + ' (' + rows.length + ' genes)', left: 'center', top: 2, textStyle: { fontSize: 13 } },
    tooltip: { formatter: (p: any) => p.seriesType === 'heatmap' ? labels[p.value[1]] + ' × ' + orderedSamples[p.value[0]] + '<br/>z = ' + p.value[2] : '' },
    grid: grids,
    xAxis: xAxes,
    yAxis: yAxes,
    visualMap: { min: -maxAbs, max: maxAbs, calculable: true, orient: 'horizontal', left: 'center', bottom: 8, inRange: { color: ['#2166ac', '#ffffff', '#b2182b'] }, seriesIndex: 0 },
    series,
  }
})
</script>

<template>
  <div v-if="!store.current" class="text-center py-5">
    <i class="bi bi-folder2-open fs-1 text-muted"></i>
    <h4 class="mt-3">{{ text('尚未打开项目', 'No project open') }}</h4>
    <p class="text-muted">{{ text('请先新建或打开项目并完成前面的步骤，再深入单个模块。', 'Open or create a project and finish earlier steps before exploring a module.') }}</p>
    <router-link to="/projects" class="btn btn-primary mt-2">{{ text('前往项目', 'Go to projects') }}</router-link>
  </div>
  <SidebarDrawer v-else>
    <template #sidebar>
      <div class="d-flex flex-column gap-2">
        <div class="nav nav-pills flex-column gap-1 mb-1">
          <button v-for="tk in (['detail', 'network', 'priority', 'annotation', 'go', 'kegg', 'focused', 'prior'] as Tab[])" :key="tk"
            class="nav-link text-start" :class="{ active: tab === tk }" @click="tab = tk">
            <i class="bi me-1" :class="{ detail: 'bi-grid-1x2', network: 'bi-diagram-3', priority: 'bi-trophy', annotation: 'bi-tags', go: 'bi-circle', kegg: 'bi-diagram-2', focused: 'bi-crosshair', prior: 'bi-arrow-up-right-circle' }[tk]"></i>
            {{ text({ detail: '模块详情', network: '模块内网络（Hub）', priority: '候选优先级', annotation: '基因注释', go: 'GO 富集', kegg: 'KEGG 富集', focused: '聚焦特征', prior: '候选 TF（ReguTrace）' }[tk]!, { detail: 'Module detail', network: 'Intra-module (hub)', priority: 'Candidate priority', annotation: 'Annotation', go: 'GO', kegg: 'KEGG', focused: 'Focused features', prior: 'Candidate TFs (ReguTrace)' }[tk]!) }}
          </button>
        </div>
        <hr class="my-1" />
        <template v-if="tab !== 'focused'">
        <label class="form-label small mb-0">{{ text('性状', 'Trait') }}</label>
        <select v-model="store.draft.module_detail.select_trait" class="form-select form-select-sm">
          <option value="">{{ text('选择性状', 'Select trait') }}</option>
          <option v-for="tr in traitOptions" :key="tr" :value="tr">{{ tr }}</option>
        </select>
        <label class="form-label small mb-0">{{ text('模块', 'Module') }}</label>
        <select v-model="store.draft.module_detail.select_module" class="form-select form-select-sm">
          <option value="">{{ text('选择模块', 'Select module') }}</option>
          <option v-for="m in moduleOptions" :key="m" :value="m">{{ m }}</option>
        </select>
        <button class="btn btn-primary w-100" :disabled="!canRunDetail" @click="store.run('module_detail')">{{ text('运行模块详情', 'Run module detail') }}</button>
        <div v-if="invalidReasons.length" class="alert alert-warning py-1 px-2 small mb-0 mt-1">
          <i class="bi bi-exclamation-triangle-fill me-1"></i>{{ text('上游步骤需重跑：', 'Upstream steps need a re-run:') }}
          <span v-for="r in invalidReasons" :key="r.step" class="me-1">{{ r.step }}（{{ r.reason }}）</span>
        </div>
        </template>

        <template v-if="tab === 'network'">
          <hr class="my-1" />
          <span class="text-muted small fw-semibold">{{ text('候选基因筛选', 'Hub gene filter') }}</span>
          <label class="form-label small mb-0">|kME| ≥ <b>{{ store.draft.hub.kme_cutoff }}</b></label>
          <input type="range" class="form-range" min="0" max="1" step="0.01" v-model.number="store.draft.hub.kme_cutoff" />
          <label class="form-label small mb-0">|GS| ≥ <b>{{ store.draft.hub.gs_cutoff }}</b></label>
          <input type="range" class="form-range" min="0" max="1" step="0.01" v-model.number="store.draft.hub.gs_cutoff" />
          <label class="form-label small mb-0">{{ text('边权重阈值', 'Weight threshold') }}: <b>{{ store.draft.hub.weight_threshold }}</b></label>
          <input type="range" class="form-range" min="0" max="0.5" step="0.005" v-model.number="store.draft.hub.weight_threshold" />
          <label class="form-label small mb-0">{{ text('最大候选基因数', 'Max hubs') }}<input type="number" class="form-control form-control-sm" min="1" max="200" v-model.number="store.draft.hub.max_hubs" /></label>
          <label class="form-label small mb-0">{{ text('布局', 'Layout') }}
            <select v-model="layout" class="form-select form-select-sm">
              <option value="fcose">ForceAtlas2 (Gephi)</option>
              <option value="cose">Fruchterman-Reingold</option>
              <option value="radial">Hub-and-spoke radial</option>
              <option value="circle">Circular</option>
              <option value="concentric">Concentric</option>
              <option value="breadthfirst">Hierarchy</option>
              <option value="ring">{{ text('环状（Hub 内圈）', 'Ring (hub inner)') }}</option>
              <option value="ringTopN">{{ text('环状 top-N（hdWGCNA）', 'Ring top-N (hdWGCNA)') }}</option>
            </select>
          </label>
          <template v-if="layout === 'ringTopN'">
            <label class="form-label small mb-0">{{ text('top-N 数量', 'Top-N genes') }}<input type="number" class="form-control form-control-sm" min="1" max="500" v-model.number="ringTopN" /></label>
            <label class="form-label small mb-0">{{ text('内圈数量', 'Inner count') }}<input type="number" class="form-control form-control-sm" min="1" max="100" v-model.number="ringInnerN" /></label>
            <div class="small text-muted mt-1">
              {{ text('灵感来自', 'Inspired by') }}
              <a href="https://smorabit.github.io/hdWGCNA/articles/network_visualizations.html" target="_blank" rel="noopener noreferrer">hdWGCNA</a>
              {{ text('（Morabito et al., Cell Reports Methods 2023）', '(Morabito et al., Cell Reports Methods 2023)') }}
            </div>
          </template>
          <label class="form-label small mb-0">{{ text('节点大小依据', 'Size by') }}
            <select v-model="sizeBasis" class="form-select form-select-sm">
              <option value="kme">kME</option><option value="degree">degree</option><option value="tomStrength" :disabled="!hasTomStrength">TOM strength</option><option value="kwithin" :disabled="!hasKwithin">kWithin</option><option value="gs">GS</option><option value="fixed">fixed</option>
            </select>
          </label>
          <label class="form-label small mb-0">{{ text('标签', 'Labels') }}
            <select v-model="labelMode" class="form-select form-select-sm">
              <option value="hub">{{ text('仅 hub', 'Hub only') }}</option><option value="all">{{ text('全部', 'All') }}</option><option value="none">{{ text('无', 'None') }}</option>
            </select>
          </label>
          <label class="form-label small mb-0">{{ text('节点着色', 'Node color') }}
            <select v-model="colorMode" class="form-select form-select-sm">
              <option value="kme">kME</option><option value="gs">GS</option><option value="degree">degree</option><option value="tomStrength" :disabled="!hasTomStrength">TOM strength</option><option value="kwithin" :disabled="!hasKwithin">kWithin</option><option value="hub">hub</option><option value="module">module</option>
            </select>
          </label>
          <details class="mt-1" open>
            <summary class="small fw-semibold">{{ text('节点样式（Node）', 'Node style') }}</summary>
            <div class="d-flex flex-column gap-1 mt-2">
              <div class="d-flex gap-2">
                <label class="small mb-0 flex-fill d-flex align-items-center gap-1">{{ text('节点低色', 'Node low') }}<input type="color" v-model="nodeLowColor" class="form-control form-control-color form-control-sm" /></label>
                <label class="small mb-0 flex-fill d-flex align-items-center gap-1">{{ text('节点高色', 'Node high') }}<input type="color" v-model="nodeHighColor" class="form-control form-control-color form-control-sm" /></label>
              </div>
              <div class="d-flex gap-2">
                <label class="small mb-0 flex-fill d-flex align-items-center gap-1">{{ text('Hub 填充色', 'Hub fill') }}<input type="color" v-model="hubNodeColor" class="form-control form-control-color form-control-sm" /></label>
                <label class="small mb-0 flex-fill d-flex align-items-center gap-1">{{ text('Hub 边框色', 'Hub border color') }}<input type="color" v-model="hubBorderColor" class="form-control form-control-color form-control-sm" /></label>
              </div>
              <label class="small mb-0">{{ text('节点大小范围', 'Node size range') }}: <b>{{ nodeSizeMin }}–{{ nodeSizeMax }}</b>
                <input type="range" class="form-range" min="1" max="40" v-model.number="nodeSizeMin" />
                <input type="range" class="form-range" min="4" max="80" v-model.number="nodeSizeMax" />
              </label>
              <label class="small mb-0 flex-fill d-flex align-items-center gap-1">{{ text('节点边框色', 'Node border color') }}<input type="color" v-model="nodeBorderColor" class="form-control form-control-color form-control-sm" /></label>
              <label class="small mb-0">{{ text('节点边框粗细', 'Node border width') }}: <b>{{ nodeBorderWidth }}</b>
                <input type="range" class="form-range" min="0" max="10" step="0.5" v-model.number="nodeBorderWidth" />
              </label>
              <label class="small mb-0">{{ text('标签字号', 'Label size') }}: <b>{{ labelSize }}</b>
                <input type="range" class="form-range" min="6" max="18" v-model.number="labelSize" />
              </label>
            </div>
          </details>

          <details class="mt-1" open>
            <summary class="small fw-semibold">{{ text('边样式（Edge）', 'Edge style') }}</summary>
            <div class="d-flex flex-column gap-1 mt-2">
              <div class="d-flex gap-2">
                <label class="small mb-0 flex-fill d-flex align-items-center gap-1">{{ text('边低色', 'Edge low') }}<input type="color" v-model="edgeLowColor" class="form-control form-control-color form-control-sm" /></label>
                <label class="small mb-0 flex-fill d-flex align-items-center gap-1">{{ text('边高色', 'Edge high') }}<input type="color" v-model="edgeHighColor" class="form-control form-control-color form-control-sm" /></label>
              </div>
              <label class="small mb-0">{{ text('边宽（最大）', 'Edge width (max)') }}: <b>{{ edgeWidth }}</b>
                <input type="range" class="form-range" min="0.5" max="12" step="0.5" v-model.number="edgeWidth" />
              </label>
            </div>
          </details>

          <button class="btn btn-primary w-100" :disabled="!canRunDetail" @click="syncHub(); store.run('hub')">{{ text('运行候选基因', 'Run hub') }}</button>
          <div v-if="hubStale" class="small text-warning mt-1"><i class="bi bi-exclamation-triangle-fill me-1"></i>{{ hubStaleMessage }}</div>
          <template v-if="tfOverlayAvailable">
            <hr class="my-1" />
            <div class="d-flex align-items-center gap-1">
              <span class="text-muted small fw-semibold">{{ text('TF→target 叠加', 'TF→target overlay') }}</span>
              <HelpTip :label="text('TF→target overlay 说明', 'TF→target overlay help')">
                <h6 class="mb-2">{{ text('TF→target 叠加', 'TF→target overlay') }}</h6>
                <div class="d-flex flex-wrap gap-3 mb-2 small align-items-center">
                  <span class="d-inline-flex align-items-center gap-1"><span class="d-inline-block rounded-circle" style="width:14px;height:14px;border:3px solid #7c3aed;background:#fff"></span>{{ text('TF 节点', 'TF node') }}</span>
                  <span><span class="d-inline-block" style="width:16px;height:3px;background:#0072B2"></span> high</span>
                  <span><span class="d-inline-block" style="width:16px;height:3px;background:#E69F00"></span> medium</span>
                  <span><span class="d-inline-block" style="width:16px;height:3px;background:#CC79A7"></span> low</span>
                </div>
                <div class="d-flex flex-wrap gap-3 mb-2 small align-items-center">
                  <span class="text-muted">{{ text('PlantRegMap evidence:', 'PlantRegMap evidence:') }}</span>
                  <span><span class="d-inline-block" style="width:16px;height:3px;background:#009E73"></span> FunTFBS</span>
                  <span><span class="d-inline-block" style="width:16px;height:3px;background:#E69F00"></span> motif_CE</span>
                  <span><span class="d-inline-block" style="width:16px;height:3px;background:#CC79A7"></span> motif</span>
                </div>
                <ul class="small mb-0 ps-3">
                  <li>{{ text('TF→target 边来自 Data Import 的 tf_target prior（default/extended 可选），只画 target 在当前共表达网络里的边。', 'TF→target edges come from the tf_target prior imported in Data Import (default/extended selectable); only targets in the current coexpression network are drawn.') }}</li>
                  <li>{{ text('默认只画 target 为 hub gene 的 TF→target 边（hub 相关 TF）。勾选 Show all TF relations 后不新增外部 TF：只标记当前可见共表达网络里属于 TF 的节点，并画这些 TF 与其它可见网络节点之间的 TF→target 边。hover 显示 family（ReguTrace 如 MYB / bHLH；PlantRegMap 无 family 字段则 n/a）与成员关系。TF 节点只用边框区别（默认 1.5px），大小仍按同一 degree 规则；TF→target 边不计入 degree。', 'Default: only TF→target edges whose target is a hub gene (hub-related TFs). With Show all TF relations, no external TFs are added: only nodes already in the visible coexpression network that are TFs are marked, and TF→target edges between visible network nodes are drawn. Hover shows family (ReguTrace: MYB / bHLH; PlantRegMap n/a) and membership. TF styling is only a border (default 1.5px); size follows the same degree rule and TF→target edges do not count toward degree.') }}</li>
                  <li>{{ text('ReguTrace 边色 = confidence_label、边宽 = stat_weight；PlantRegMap 边色 = evidence 类型（多 tag 时取 FunTFBS > motif_CE > motif）、宽度统一。箭头 TF→target。', 'ReguTrace edge colour = confidence_label, width = stat_weight; PlantRegMap edge colour = evidence type (FunTFBS > motif_CE > motif when multiple), uniform width. Arrow TF→target.') }}</li>
                  <li>{{ text('TF 节点用紫色边框；默认 Node color=hub 时，hub gene 与普通节点填充色不同。', 'TF nodes use a purple border; with the default Node color=hub, hub genes and other nodes have different fills.') }}</li>
                  <li>{{ text('只绘制 target 在当前共表达网络里的边；共表达边仍按 weight 着色。', 'Only edges whose target is in the current coexpression network are drawn; coexpression edges still colour by weight.') }}</li>
                </ul>
              </HelpTip>
            </div>
            <label class="small mb-0 d-flex align-items-center gap-1"><input type="checkbox" class="form-check-input" v-model="tfOverlayEnabled" />{{ text('显示 TF→target', 'Show TF→target') }}</label>
            <template v-if="tfOverlayEnabled">
              <div class="d-flex gap-2">
                <label class="small mb-0 flex-fill">{{ text('层', 'Layer') }}
                  <select v-model="tfOverlayLayer" class="form-select form-select-sm"><option value="default">default</option><option value="extended" :disabled="tfOverlayIsPlantRegmap">extended</option></select>
                </label>
                <label v-if="!tfOverlayIsPlantRegmap" class="small mb-0 flex-fill">confidence
                  <select v-model="tfOverlayConfidence" class="form-select form-select-sm"><option value="all">all</option><option value="high">high</option><option value="medium">medium</option></select>
                </label>
              </div>
              <label class="small mb-0 d-flex align-items-center gap-1"><input type="checkbox" class="form-check-input" v-model="tfOverlayShowAllRelations" />{{ text('Show all TF relations（仅当前可见网络）', 'Show all TF relations (visible network only)') }}</label>
              <div class="d-flex gap-2 align-items-center">
                <label class="small mb-0 flex-fill d-flex align-items-center gap-1">{{ text('TF 边框色', 'TF border') }}<input type="color" v-model="tfBorderColor" class="form-control form-control-color form-control-sm" /></label>
                <label class="small mb-0 flex-fill">{{ text('粗细', 'Width') }} <b>{{ tfBorderWidth }}</b><input type="range" class="form-range" min="0.5" max="8" step="0.5" v-model.number="tfBorderWidth" /></label>
              </div>
              <div v-if="tfOverlayLoading" class="small text-muted">{{ text('加载中…', 'Loading…') }}</div>
              <div v-else-if="tfOverlayError" class="small text-warning">{{ tfOverlayError }}</div>
              <template v-else-if="tfOverlayAnalysis">
                <div v-if="tfOverlayEmptyMessage" class="small text-muted">{{ tfOverlayEmptyMessage }}</div>
                <div v-else class="small text-muted">{{ tfOverlayStats.tfs }} TF · {{ tfOverlayStats.edges }} {{ text('条边', 'edges') }}</div>
              </template>
            </template>
          </template>
        </template>
        <template v-if="tab === 'focused'">
          <hr class="my-1" />
          <div class="d-flex align-items-center gap-1">
            <span class="text-muted small fw-semibold">{{ text('基因 / 基因集', 'Gene / gene set') }}</span>
            <HelpTip :label="text('聚焦特征说明', 'Focused features help')">
              <h6 class="mb-2">{{ text('聚焦特征网络', 'Focused features network') }}</h6>
              <ol class="small mb-0 ps-3">
                <li>{{ text('输入一个或多个基因 ID（逗号、空格或换行分隔）。', 'Enter one or more gene IDs (comma, space or newline separated).') }}</li>
                <li>{{ text('自动在当前过滤后的表达与共表达网络中匹配；不在网络中的输入会列在 warning。', 'Matched automatically against the current filtered expression/coexpression network; inputs outside it are listed in a warning.') }}</li>
                <li>{{ text('种子 + top-N TOM 邻居组成局部网络；跨模块时节点按模块颜色着色。', 'Seeds + top-N TOM neighbours form the local network; node fill is the module colour, including cross-module sets.') }}</li>
                <li>{{ text('GO / KEGG 富集使用匹配到的输入基因集。', 'GO / KEGG enrichment uses the matched input gene set.') }}</li>
                <li>{{ text('TF→target 叠加：只用基因集查询 prior（不使用 trait）；可看整个聚焦网络或输入基因集。', 'TF→target overlay queries the prior from the gene set only (no trait); can target the whole focused network or the input gene set.') }}</li>
              </ol>
            </HelpTip>
          </div>
          <textarea v-model="focusedGenesText" rows="4" class="form-control form-control-sm font-monospace" :placeholder="text('BnaA01g... 每行一个或逗号分隔', 'BnaA01g... one per line or comma separated')"></textarea>
          <div class="d-flex gap-2">
            <label class="small mb-0 flex-fill">{{ text('邻居数', 'Neighbours') }}<input type="number" min="1" max="200" v-model.number="focusedTopNeighbors" class="form-control form-control-sm" /></label>
            <label class="small mb-0 flex-fill">{{ text('阈值', 'Threshold') }}<input type="number" min="0" max="1" step="0.001" v-model.number="focusedWeightThreshold" class="form-control form-control-sm" /></label>
          </div>
          <div class="d-flex gap-2">
            <label class="small mb-0 flex-fill">{{ text('最大节点', 'Max nodes') }}<input type="number" min="1" max="2000" v-model.number="focusedMaxNodes" class="form-control form-control-sm" /></label>
            <label class="small mb-0 flex-fill">{{ text('节点大小', 'Size by') }}<select v-model="focusedSizeBasis" class="form-select form-select-sm"><option value="degree">degree</option><option value="fixed">fixed</option></select></label>
          </div>
          <label class="small mb-0">{{ text('标签', 'Labels') }}<select v-model="focusedLabelMode" class="form-select form-select-sm"><option value="all">{{ text('全部', 'All') }}</option><option value="hub">{{ text('仅输入基因', 'Input genes only') }}</option><option value="none">{{ text('无', 'None') }}</option></select></label>
          <button class="btn btn-primary w-100" :disabled="!focusedCanRun" @click="store.run('focused_features')"><i class="bi bi-crosshair me-1"></i>{{ text('构建聚焦网络', 'Build focused network') }}</button>
          <template v-if="tfOverlayAvailable">
            <hr class="my-1" />
            <div class="d-flex align-items-center gap-1">
              <span class="text-muted small fw-semibold">{{ text('TF→target 叠加', 'TF→target overlay') }}</span>
              <HelpTip :label="text('聚焦网络 TF→target 说明', 'Focused TF→target overlay help')">
                <h6 class="mb-2">{{ text('聚焦网络的 TF→target', 'TF→target on the focused network') }}</h6>
                <ul class="small mb-0 ps-3">
                  <li>{{ text('只按基因集查询，不使用 trait / 表型。', 'Queried from the gene set only — no trait/phenotype is used.') }}</li>
                  <li>{{ text('目标可选「整个聚焦网络」（seed + 邻居）或「输入基因集」；TF 是候选上游 TF，可不在聚焦网络里。', 'Targets can be the whole focused network (seeds + neighbours) or only the input gene set; TFs are upstream candidates and may be outside it.') }}</li>
                  <li>{{ text('ReguTrace 边色=confidence_label、宽=stat_weight；PlantRegMap 边色=evidence 类型（FunTFBS > motif_CE > motif）。', 'ReguTrace edge colour=confidence_label, width=stat_weight; PlantRegMap colour=evidence type (FunTFBS > motif_CE > motif).') }}</li>
                  <li>{{ text('hover TF 节点显示 family（如 MYB / bHLH）与成员关系。', 'Hover a TF node to see its family (e.g. MYB / bHLH) and membership.') }}</li>
                </ul>
              </HelpTip>
            </div>
            <label class="small mb-0 d-flex align-items-center gap-1"><input type="checkbox" class="form-check-input" v-model="tfOverlayEnabled" />{{ text('显示 TF→target', 'Show TF→target') }}</label>
            <template v-if="tfOverlayEnabled">
              <div class="d-flex gap-2">
                <label class="small mb-0 flex-fill">{{ text('TF 目标', 'TF target') }}
                  <select v-model="focusedTfOverlayTargetScope" class="form-select form-select-sm"><option value="network">{{ text('整个聚焦网络', 'focused network') }}</option><option value="matched">{{ text('输入基因集', 'input gene set') }}</option></select>
                </label>
                <label class="small mb-0 flex-fill">{{ text('层', 'Layer') }}
                  <select v-model="tfOverlayLayer" class="form-select form-select-sm"><option value="default">default</option><option value="extended" :disabled="focusedTfOverlayIsPlantRegmap">extended</option></select>
                </label>
              </div>
              <label v-if="!focusedTfOverlayIsPlantRegmap" class="small mb-0">confidence
                <select v-model="tfOverlayConfidence" class="form-select form-select-sm"><option value="all">all</option><option value="high">high</option><option value="medium">medium</option></select>
              </label>
              <div v-if="focusedTfOverlayLoading" class="small text-muted">{{ text('加载中…', 'Loading…') }}</div>
              <div v-else-if="focusedTfOverlayError" class="small text-warning">{{ focusedTfOverlayError }}</div>
              <div v-else-if="focusedTfOverlayAnalysis && !focusedTfOverlayHasEdges" class="small text-muted">{{ text('此 prior 没有边级信息', 'No edge-level data in this prior') }}</div>
              <div v-else-if="focusedTfOverlayAnalysis" class="small text-muted">{{ focusedTfOverlayStats.tfs }} TF · {{ focusedTfOverlayStats.edges }} {{ text('条边', 'edges') }}</div>
            </template>
          </template>
          <div v-if="focusedStale" class="small text-warning">{{ text('参数或网络已变更，需要重新运行。', 'Settings or network changed; run again.') }}</div>
        </template>

      </div>
    </template>

    <div class="mb-3"><h4 class="mb-1">{{ text('模块解析', 'Module explorer') }}</h4><p class="text-muted small mb-0">{{ text('深入单个模块：GS/MM 散点、候选基因网络、注释与富集。', 'Explore one module: GS/MM scatter, hub network, annotation and enrichment.') }}</p></div>
    <div v-if="store.error" class="alert alert-danger">{{ store.error }}</div>

    <template v-if="tab === 'detail'">
      <div v-if="detail">
        <div class="d-flex gap-2 mb-2">
          <button class="btn btn-sm btn-outline-primary" @click="showExportGsmm = true"><i class="bi bi-download me-1"></i>{{ text('导出 GS/MM 图', 'Export GS/MM') }}</button>
          <button class="btn btn-sm btn-outline-primary" @click="showExportHeatmap = true"><i class="bi bi-download me-1"></i>{{ text('导出表达热图', 'Export heatmap') }}</button>
        </div>
        <div class="row g-3">
          <div class="col-lg-6"><GsMmScatter :data="detail" /></div>
          <div class="col-lg-6"><ModuleGeneHeatmap :data="detail" /></div>
        </div>
      </div>
      <p v-else class="text-muted">{{ text('选择模块与性状并运行模块详情，这里会显示 GS/MM 散点与表达热图。', 'Select a module and trait, then run module detail to see the GS/MM scatter and expression heatmap.') }}</p>
    </template>

    <template v-else-if="tab === 'network'">
      <div v-if="hub">
        <p class="text-muted small mb-1">{{ hub.module }} × {{ hub.trait_name }} · {{ hub.hub_genes.length }} {{ text('个候选基因', 'hub genes') }} · {{ text('模块内网络', 'intra-module') }}</p>
        <div v-if="hubModuleMismatch" class="alert alert-warning py-1 small mb-2"><i class="bi bi-exclamation-triangle-fill me-1"></i>{{ text('当前显示的 Hub 网络属于', 'Current hub network belongs to') }} <b>{{ hub.module }}</b>；{{ text('Module 选择是', 'module selection is') }} <b>{{ selectedModuleId }}</b>。{{ text('TF→target 叠加已停用；请点击左侧 Run hub 重算后再看。', 'TF→target overlay is withheld; click Run hub on the left to refresh.') }}</div>
        <p class="text-muted small mb-1">
          {{ text('显示', 'Shown') }}：{{ displayNetwork?.nodes.length ?? 0 }} / {{ hub.network.nodes.length }} {{ text('节点', 'nodes') }}（{{ retention.nodePct }}%）
          · {{ displayNetwork?.edges.length ?? 0 }} / {{ hub.network.edges.length }} {{ text('边', 'edges') }}（{{ retention.edgePct }}%）
        </p>
        <p v-if="hub.raw_edge_count !== undefined" class="text-muted small mb-2">
          {{ text('Worker', 'Worker') }}：{{ hub.raw_edge_count }} {{ text('边', 'edges') }} / {{ hub.node_count ?? hub.network.nodes.length }} {{ text('节点', 'nodes') }}
          · {{ text('权重阈值', 'weight threshold') }} {{ hub.used_threshold ?? 0 }}
          · {{ hub.weight_type ?? 'TOM' }} ({{ hub.network_type ?? 'unsigned' }} · power {{ hub.power ?? '?' }})
          · TOM {{ hub.tom_scope ?? 'candidate_pool' }}（{{ hub.tom_pool_size ?? '?' }} {{ text('基因', 'genes') }}）
          · {{ hub.edge_set_completeness ?? 'thresholded' }}
        </p>
        <div class="d-flex align-items-center gap-2 flex-wrap mb-2">
          <label class="small mb-0 d-flex align-items-center gap-1">{{ text('显示模式', 'Display mode') }}
            <select v-model="displayMode" class="form-select form-select-sm" style="width:auto">
              <option value="sparse">{{ text('稀疏（默认）', 'Sparse (default)') }}</option>
              <option value="hub">{{ text('仅 Hub 边', 'Hub-centric') }}</option>
              <option value="full">{{ text('完整诱导子图', 'Full induced') }}</option>
            </select>
          </label>
          <label v-if="displayMode !== 'full'" class="small mb-0 d-flex align-items-center gap-1">{{ text('最多边数', 'Max edges') }}
            <input type="number" class="form-control form-control-sm" style="width:96px" v-model.number="maxEdges" min="10" max="20000" step="10" />
          </label>
          <label class="small mb-0 d-flex align-items-center gap-1">{{ text('最低边权', 'Min weight') }}
            <input type="number" class="form-control form-control-sm" style="width:96px" v-model.number="minEdgeWeight" min="0" max="1" step="0.01" />
          </label>
          <label class="small mb-0 d-flex align-items-center gap-1"><input type="checkbox" class="form-check-input" v-model="hideIsolated" />{{ text('隐藏孤立节点', 'Hide isolated') }}</label>
          <span class="text-muted small">{{ text('仅影响显示，不重算网络', 'Display only, no re-run') }}</span>
          <button class="btn btn-sm btn-outline-secondary ms-auto" @click="nodeInfoOpen = true"><i class="bi bi-table me-1"></i>{{ text('节点信息 / 标签', 'Node info & labels') }}</button>
        </div>
        <div v-if="displayMode === 'full' && (displayNetwork?.edges.length ?? 0) > 2000" class="alert alert-warning py-2 small"><i class="bi bi-exclamation-triangle-fill me-1"></i>{{ text('完整诱导子图边数较多，渲染可能较慢（不会静默截断）。', 'Full induced graph has many edges and may render slowly (no silent truncation).') }}</div>
        <div v-else-if="largeNetwork" class="alert alert-warning py-2 small"><i class="bi bi-exclamation-triangle-fill me-1"></i>{{ text('网络较大，可能较慢', 'Large network, may be slow') }}（{{ netNodeCount }} / {{ netEdgeCount }}）</div>
        <div v-if="tfOverlayAnalysis && tfOverlayPriorHasEdges" class="small text-muted mb-1">TF→target（{{ tfOverlayModeLabel }}）：{{ tfOverlayStats.tfs }} TF · {{ tfOverlayStats.edges }} {{ text('条边', 'edges') }}<span v-if="tfOverlayStats.edges === 0"> · {{ tfOverlayEmptyMessage }}</span></div>
        <NetworkGraph
          :network="tfOverlayNetwork ?? displayNetwork ?? hub.network"
          :layout="layout"
          :size-basis="sizeBasis"
          :node-size-min="nodeSizeMin"
          :node-size-max="nodeSizeMax"
          :edge-low-color="edgeLowColor"
          :edge-high-color="edgeHighColor"
          :edge-width="edgeWidth"
          @select="onSelect"
          @clear="onClear"
          :label-size="labelSize"
          :label-mode="labelMode"
          :gene-map="geneMap"
          :annotations="annotationMap"
          :color-mode="colorMode"
          :node-low-color="nodeLowColor"
          :node-high-color="nodeHighColor"
          :hub-node-color="hubNodeColor"
          :hub-border-color="hubBorderColor"
          :node-border-color="nodeBorderColor"
          :node-border-width="nodeBorderWidth"
          :ring-top-n="ringTopN"
          :ring-inner-n="ringInnerN"
          :tf-border-color="tfBorderColor"
          :tf-border-width="tfBorderWidth"
        />
        <div v-if="selectedElement" class="card p-3 mt-3 border-start border-4" :class="selectedElement.kind === 'edge' ? 'border-primary' : 'border-success'">
          <div class="d-flex align-items-center justify-content-between mb-1">
            <h6 class="mb-0">{{ selectedElement.kind === 'edge' ? text('连接信息', 'Edge details') : text('基因证据', 'Gene evidence') }}</h6>
            <button class="btn-close" @click="onClear"></button>
          </div>
          <template v-if="selectedElement.kind === 'node'">
            <div class="small">{{ text('基因', 'Gene') }}：<b>{{ selectedElement.data.label }}</b>（{{ selectedElement.data.id }}）</div>
            <div class="small">{{ text('模块', 'Module') }}：{{ selectedElement.data.color }}</div>
            <table class="table table-sm small mb-0 mt-1">
              <tbody>
                <tr><td>kME</td><td>{{ selectedElement.data.kme.toFixed(3) }}</td></tr>
                <tr><td>GS</td><td>{{ selectedElement.data.gs.toFixed(3) }}</td></tr>
                <tr><td>degree</td><td>{{ selectedElement.data.degree }}</td></tr>
                <tr v-if="selectedElement.data.tomStrength != null"><td>{{ text('TOM strength', 'TOM strength') }}</td><td>{{ selectedElement.data.tomStrength.toFixed(2) }}</td></tr>
                <tr v-if="selectedElement.data.kwithin != null"><td>{{ text('kWithin', 'kWithin') }}</td><td>{{ selectedElement.data.kwithin.toFixed(2) }}</td></tr>
                <tr><td>{{ text('科学 hub / 网络种子', 'hub / seed') }}</td><td>{{ selectedElement.data.isHubSci ? 'hub' : '—' }} / {{ selectedElement.data.isHub ? 'seed' : '—' }}</td></tr>
                <tr v-if="selectedElement.data.isTF"><td>{{ text('TF 节点', 'TF node') }}</td><td>yes</td></tr>
              </tbody>
            </table>
          </template>
          <template v-else>
            <div class="small">{{ text('连接', 'Edge') }}：<b>{{ selectedElement.data.source }}</b> ↔ <b>{{ selectedElement.data.target }}</b></div>
            <table class="table table-sm small mb-0 mt-1">
              <tbody>
                <tr v-if="selectedElement.data.kind === 'tf_target'"><td>confidence_label</td><td>{{ selectedElement.data.confidence || '—' }}</td></tr>
                <tr v-if="selectedElement.data.kind === 'tf_target'"><td>stat_weight</td><td>{{ Number(selectedElement.data.statWeight ?? 0).toFixed(2) }}</td></tr>
                <tr v-if="selectedElement.data.kind === 'tf_target'"><td>motif</td><td>{{ selectedElement.data.motifName || selectedElement.data.motifId || '—' }}</td></tr>
                <tr v-if="selectedElement.data.kind === 'tf_target'"><td>n_sites</td><td>{{ selectedElement.data.nSites ?? '—' }}</td></tr>
                <tr v-if="selectedElement.data.kind !== 'tf_target'"><td>{{ text('连接强度（weight）', 'strength (weight)') }}</td><td>{{ selectedElement.data.weight.toFixed(4) }}</td></tr>
              </tbody>
            </table>
          </template>
        </div>
        <SimpleTable class="mt-3" :columns="[{ key: 'gene', label: text('基因', 'Gene') }, { key: 'kme', label: 'kME' }, { key: 'gs', label: 'GS' }]" :rows="hubRows" filename="hub_gene" />

      </div>
      <p v-else class="text-muted">{{ text('运行候选基因后，这里会显示该模块的候选基因网络。', 'Run hub to see the candidate gene network.') }}</p>
      <section v-if="hub || rean" class="mt-3">
        <button type="button" class="btn btn-link btn-sm text-secondary p-0" :aria-expanded="showEdgeStability" aria-controls="edge-stability" @click="showEdgeStability = !showEdgeStability">
          {{ text('边稳定性（可选）', 'Edge stability (optional)') }}
        </button>
        <div v-if="showEdgeStability" id="edge-stability" class="card p-3 mt-2">
          <p class="small text-muted mb-2">{{ text('对样本重采样，查看已选连接在有效重复中超过当前网络阈值的比例。', 'Resample the samples to see how often each selected edge exceeds the network threshold in valid runs.') }}</p>
          <div class="d-flex gap-2 align-items-end flex-wrap mb-2">
            <label class="form-label small mb-0">{{ text('重采样次数', 'Resamples') }}<input type="number" class="form-control form-control-sm" min="10" max="1000" v-model.number="store.draft.rean.n_bootstraps" /></label>
            <label class="form-label small mb-0">{{ text('随机种子', 'Seed') }}<input type="number" class="form-control form-control-sm" min="0" v-model.number="store.draft.rean.seed" /></label>
            <button type="button" class="btn btn-outline-secondary btn-sm" :disabled="!canRunRean" @click="store.run('rean')">{{ text('计算稳定性', 'Check stability') }}</button>
          </div>
          <p v-if="!canRunRean && !store.busy" class="small text-muted mb-2">{{ text('请先运行当前模块的候选基因网络。', 'Run the candidate gene network for this module first.') }}</p>
          <template v-if="rean">
            <p v-if="reanStale" class="small text-muted mb-1">{{ text('历史结果 · 参数或网络已变更。', 'Historical result · settings or network have changed.') }}</p>
            <p class="small text-muted mb-2">{{ rean.module }} · {{ text('TOM 阈值', 'TOM threshold') }} {{ rean.threshold }} · {{ text('有效重复', 'Valid runs') }} {{ rean.valid ?? '—' }} / {{ rean.attempted ?? '—' }}</p>
            <SimpleTable :columns="[{ key: 'source', label: text('基因 A', 'Gene A') }, { key: 'target', label: text('基因 B', 'Gene B') }, { key: 'stability', label: text('稳定性', 'Stability') }]" :rows="reanRows" filename="rean_edge_stability" scroll-height="360px" />
          </template>
        </div>
      </section>
    </template>

    <template v-else-if="tab === 'priority'">
      <p class="text-muted small mb-2">{{ text('对固定完整模块做 bootstrap 重采样，按 kWithin 排名稳定性给候选基因排序；不依赖性状或 hub。', 'Rank genes by kWithin ranking stability across bootstrap resamples of the fixed full module; does not require a trait or hub.') }}</p>
      <div class="card p-3 mb-3">
        <div class="row g-2">
          <div class="col-md-4">
            <label class="form-label small mb-0">{{ text('模块', 'Module') }}
              <select v-model="store.draft.hub_priority.select_module" class="form-select form-select-sm">
                <option value="">{{ text('选择模块', 'Select module') }}</option>
                <option v-for="m in moduleOptions" :key="m" :value="m">{{ m }}</option>
              </select>
            </label>
          </div>
          <div class="col-md-4">
            <label class="form-label small mb-0">{{ text('Bootstrap 次数', 'Bootstraps') }}<input type="number" class="form-control form-control-sm" min="10" max="1000" v-model.number="store.draft.hub_priority.n_bootstraps" /></label>
          </div>
          <div class="col-md-4">
            <label class="form-label small mb-0">{{ text('前 K 名', 'Top K') }}<input type="number" class="form-control form-control-sm" min="1" v-model.number="store.draft.hub_priority.top_k" /></label>
          </div>
          <div class="col-md-4">
            <label class="form-label small mb-0">{{ text('随机种子', 'Seed') }}<input type="number" class="form-control form-control-sm" min="0" v-model.number="store.draft.hub_priority.seed" /></label>
          </div>
          <div class="col-md-4">
            <label class="form-label small mb-0">{{ text('重采样方式', 'Resampling') }}
              <select v-model="store.draft.hub_priority.resampling" class="form-select form-select-sm">
                <option value="iid">iid</option>
                <option value="stratified">{{ text('分层', 'stratified') }}</option>
              </select>
            </label>
          </div>
          <div class="col-md-4" v-if="store.draft.hub_priority.resampling === 'stratified'">
            <label class="form-label small mb-0">{{ text('分层列', 'Strata column') }}
              <select v-model="store.draft.hub_priority.strata_column" class="form-select form-select-sm">
                <option value="">{{ text('选择样本信息列', 'Select sample-info column') }}</option>
                <option v-for="c in sampleColumns" :key="c" :value="c">{{ c }}</option>
              </select>
            </label>
          </div>
        </div>
        <div class="form-check mt-2">
          <input type="checkbox" class="form-check-input" id="hp-design-confirmed" v-model="store.draft.hub_priority.design_confirmed" />
          <label class="form-check-label small" for="hp-design-confirmed">{{ text('我确认样本相互独立（重复测量/配对设计尚未支持）', 'I confirm samples are independent (repeated-measures/paired designs not yet supported)') }}</label>
        </div>
        <div class="small text-muted mt-1">
          {{ text('工程预算', 'Engineering budget') }}：g²×B ≈ {{ hubPriorityCost.toLocaleString() }}（{{ text('模块', 'module') }} {{ hubPriorityModuleSize }} × B {{ store.draft.hub_priority.n_bootstraps }}）
          <span v-if="hubPriorityOverBudget" class="text-warning"><i class="bi bi-exclamation-triangle-fill me-1"></i>{{ text(`超过 1e9 预算，worker 会拒绝；请把 B 降到 ≤ ${hubPriorityMaxBootstraps}（推荐 ≤100）或选择更小模块（不会自动截断基因）`, `Exceeds the 1e9 budget and will be rejected; reduce B to ≤ ${hubPriorityMaxBootstraps} (100 or less recommended) or choose a smaller module (genes are never silently truncated)`) }}</span>
          <button v-if="hubPriorityOverBudget && hubPrioritySuggestedB >= 10" class="btn btn-sm btn-outline-warning mt-1" @click="store.draft.hub_priority.n_bootstraps = hubPrioritySuggestedB">{{ text(`设为 B=${hubPrioritySuggestedB}`, `Set B=${hubPrioritySuggestedB}`) }}</button>
        </div>
        <button class="btn btn-primary mt-2" :disabled="!canRunHubPriority" @click="store.run('hub_priority')">{{ hubPriority ? text('重新计算优先级', 'Re-run priority') : text('计算候选优先级', 'Compute priority') }}</button>
        <div v-if="!store.draft.hub_priority.design_confirmed" class="small text-muted mt-1">{{ text('需先勾选独立性确认才能运行。', 'Tick the independence confirmation to run.') }}</div>
      </div>

      <div v-if="hubPriorityStale" class="alert alert-warning py-2 small"><i class="bi bi-exclamation-triangle-fill me-1"></i>{{ text('候选优先级结果已过期（参数/上游/引擎变化），请重新计算。', 'Priority result is stale (params/upstream/engine changed); re-run.') }}</div>
      <template v-else-if="hubPriority">
        <HubPriorityPlainSummary :result="hubPriority" :annotations="priorityAnnotationRows" />
        <details class="card p-3 mt-3">
          <summary class="fw-semibold">{{ text('技术明细（原始指标）', 'Technical details (raw metrics)') }}</summary>
          <div class="mt-3">
            <div v-if="priorityAllInvalid" class="alert alert-warning py-2 small"><i class="bi bi-exclamation-triangle-fill me-1"></i>{{ text('所有 bootstrap 轮均无效（网络退化），无可用排名；原始 kWithin/kME 仍可查看。', 'All bootstrap rounds were invalid (degenerate network); no usable ranking. Original kWithin/kME are still shown.') }}</div>
            <div v-else-if="(hubPriority.invalid ?? 0) > 0" class="alert alert-warning py-2 small"><i class="bi bi-exclamation-triangle-fill me-1"></i>{{ hubPriority.invalid }}/{{ hubPriority.attempted }} {{ text('轮无效，结果条件于可计算重复，不宣称可靠候选。', 'rounds invalid; results conditioned on computable replicates, not reliable candidates.') }}</div>
            <div v-if="(hubPriority.direction_undetermined ?? 0) > 0" class="alert alert-info py-2 small"><i class="bi bi-info-circle me-1"></i>{{ hubPriority.direction_undetermined }} {{ text('轮 eigengene 方向无法确定（仅描述性，不影响 kWithin 排名）。', 'rounds had undetermined eigengene direction (descriptive only; does not affect kWithin ranking).') }}</div>
            <p class="text-muted small mb-1">{{ hubPriority.module }} · {{ hubPriority.scope }} · {{ hubPriority.resampling }} · seed {{ hubPriority.seed }} · K {{ hubPriority.top_k }} · power {{ hubPriority.power }}（{{ hubPriority.network_type }}）</p>
            <p class="text-muted small mb-1">
              {{ text('有效', 'valid') }} {{ hubPriority.valid }}/{{ hubPriority.attempted }} · {{ text('无效', 'invalid') }} {{ hubPriority.invalid }}
              <template v-if="hubPriority.invalid_reasons?.length"> · {{ hubPriority.invalid_reasons.map((r) => `${r.reason}×${r.count}`).join('、') }}</template>
            </p>
            <p class="text-muted small mb-2">{{ text('定义：midrank = 并列组平均排名；top-K 频率 = 跨前 K 边界的并列按分数计入。是 bootstrap 采样频率，不是概率或显著性。', 'Definition: midrank = tie-group average rank; top-K frequency = fractional top-K membership across resamples. A bootstrap frequency, not a probability or significance.') }}</p>
            <div class="d-flex align-items-center gap-2 flex-wrap mb-2">
              <span class="small text-muted">{{ hubPriorityRows.length }} {{ text('个基因', 'genes') }}</span>
              <button class="btn btn-sm btn-outline-secondary" :disabled="priorityPage <= 0" @click="priorityPage--"><i class="bi bi-chevron-left"></i></button>
              <span class="small">{{ priorityPage + 1 }} / {{ priorityPageCount }}</span>
              <button class="btn btn-sm btn-outline-secondary" :disabled="priorityPage + 1 >= priorityPageCount" @click="priorityPage++"><i class="bi bi-chevron-right"></i></button>
              <label class="small mb-0 ms-auto d-flex align-items-center gap-1">{{ text('每页', 'Per page') }}
                <select v-model.number="priorityPageSize" class="form-select form-select-sm" style="width:auto"><option :value="25">25</option><option :value="50">50</option><option :value="100">100</option><option :value="500">500</option></select>
              </label>
              <a class="btn btn-sm btn-outline-primary" :href="projectOutputUrl(store.id, 'hub_priority', 'step8_hub_priority.tsv')" :title="text('原始 worker 指标，不含基因注释；带注释请用表格上方的下载按钮', 'Raw worker metrics without gene annotation; use the table download button for annotated CSV')"><i class="bi bi-download me-1"></i>{{ text('原始指标 TSV（无注释）', 'Raw metrics TSV (no annotation)') }}</a>
            </div>
            <p v-if="priorityAnnotationLoading" class="small text-muted mb-1">{{ text('正在加载基因注释…', 'Loading gene annotation…') }}</p>
            <p v-else-if="priorityAnnotationRows.length === 0" class="small text-muted mb-1">{{ text('未找到该模块的注释；Symbol/Description 显示为 —。', 'No annotation found for this module; Symbol/Description show —.') }}</p>
            <SimpleTable :columns="[
              { key: 'gene', label: 'Gene' },
              { key: 'symbol', label: text('符号/名称', 'Symbol / name') },
              { key: 'description', label: text('功能描述', 'Description') },
              { key: 'kwithin', label: 'kWithin' },
              { key: 'kme_signed', label: 'kME (signed)' },
              { key: 'kme_abs', label: '|kME|' },
              { key: 'rank', label: text('原始排名', 'Orig rank') },
              { key: 'midrank_median', label: 'midrank 中位数' },
              { key: 'midrank_p05', label: 'P05' },
              { key: 'midrank_p95', label: 'P95' },
              { key: 'mean_top_k', label: 'top-K 频率' },
            ]" :rows="priorityPagedRows" scroll-height="520px" />
          </div>
        </details>
      </template>
      <p v-else class="text-muted">{{ text('尚未运行：选择模块、勾选独立性确认并运行后，这里显示候选优先级表。', 'Not run: select a module, confirm independence, and run to see the candidate priority table.') }}</p>
    </template>

    <template v-else-if="tab === 'annotation'">
      <div v-if="annotationLoading" class="text-muted small">{{ text('加载中…', 'Loading…') }}</div>
      <SimpleTable v-else :columns="[
        { key: 'gene_id', label: 'Gene ID' },
        { key: 'symbol', label: 'Symbol' },
        { key: 'gene_name', label: 'Gene name' },
        { key: 'description', label: 'Description' },
      ]" :rows="annotationRows" scroll-height="560px" filename="module_annotation" />
    </template>

    <template v-else-if="tab === 'prior'">
      <div class="d-flex align-items-center flex-wrap gap-2 mb-2">
        <div>
          <h6 class="mb-1">{{ text('模块候选 TF（motif 支持与富集）', 'Module candidate TFs (motif support and enrichment)') }}</h6>
          <div class="small text-muted">
            {{ text('只查询当前模块基因；prior 来自 Data Import，独立于 WGCNA worker。', 'Queries only the current module genes; the prior comes from Data Import and is independent of the WGCNA worker.') }}
            <span v-if="selectedModuleId">· {{ selectedModuleId }} · {{ priorGeneCount.toLocaleString() }} {{ text('个基因', 'genes') }}</span>
          </div>
        </div>
        <span v-if="priorLoading" class="spinner-border spinner-border-sm ms-auto"></span>
      </div>
      <div v-if="!priorAnalysis || priorActiveLayerIsDefault || priorActiveLayerIsExtended" class="d-flex flex-wrap align-items-center gap-2 mb-2">
        <label class="small mb-0 d-flex align-items-center gap-1" for="prior-include-extended">
          <input id="prior-include-extended" v-model="priorIncludeExtended" type="checkbox" class="form-check-input mt-0" :disabled="priorLoading" />
          <span>{{ text('Include broad/extended（显式放宽，≤10%）', 'Include broad/extended (explicit, ≤10%)') }}</span>
        </label>
        <HelpTip :label="text('default / extended 说明', 'default / extended help')">
          <h6 class="mb-2">{{ text('default 与 extended', 'default and extended') }}</h6>
          <ul class="small mb-0 ps-3">
            <li>{{ text('默认：tf_target_relations（final default；≤2%）。', 'Default: tf_target_relations (final default; ≤2%).') }}</li>
            <li>{{ text('打开开关：tf_target_relations_extended（≤10%，含 broad TF）；会显示警告，绝不与默认层混合。', 'Switch on: tf_target_relations_extended (≤10%, includes broad TFs); warned and never merged with the default layer.') }}</li>
            <li>{{ text('层计数以实际 layer_counts 为准。', 'Actual layer_counts from the response are authoritative.') }}</li>
          </ul>
        </HelpTip>
      </div>
      <div v-if="priorShowExtendedWarning" class="alert alert-warning small py-2 mb-2" role="alert">
        <i class="bi bi-exclamation-triangle-fill me-1"></i>
        {{ text('extended 视图：≤10% · broad TF · 非默认 prior', 'Extended view: ≤10% · broad TFs · not the default prior') }}
      </div>
      <div v-if="priorAnalysis" class="small text-muted mb-2">
        <div v-if="priorActiveLayerIsDefault" class="alert alert-success py-2 small mb-2 text-body" role="status">
          <div class="d-flex flex-wrap gap-2 align-items-center">
            <span class="badge text-bg-success">DEFAULT prior</span>
            <span><b>{{ text('默认 prior（final default 表）', 'Default prior (final default table)') }}</b><template v-if="priorRulesText"> · {{ priorRulesText }}</template></span>
            <span v-if="priorLayer" class="ms-auto fw-semibold">{{ (priorLayer.tf_count ?? 0).toLocaleString() }} TF / {{ (priorLayer.pair_count ?? 0).toLocaleString() }} pairs</span>
          </div>
        </div>
        <div v-else-if="priorActiveLayerIsExtended" class="alert alert-warning py-2 small mb-2 text-body" role="alert">
          <div class="d-flex flex-wrap gap-2 align-items-center">
            <span class="badge text-bg-warning">EXTENDED</span>
            <span><b>{{ text('显式 extended 层（tf_target_relations_extended）', 'Explicit extended layer (tf_target_relations_extended)') }}</b><template v-if="priorRulesText"> · {{ priorRulesText }}</template></span>
            <span v-if="priorLayer" class="ms-auto fw-semibold">{{ (priorLayer.tf_count ?? 0).toLocaleString() }} TF / {{ (priorLayer.pair_count ?? 0).toLocaleString() }} pairs</span>
          </div>
          <div class="mt-1">{{ text('extended · ≤10% · broad TF — 非默认 prior，不得与默认结果混用。', 'extended · ≤10% · broad TF — not the default prior; do not mix with default results.') }}</div>
        </div>
        <div v-else-if="priorActiveLayerIsPlantRegmap" class="alert alert-info py-2 small mb-2 text-body" role="status">
          <div class="d-flex flex-wrap gap-2 align-items-center">
            <span class="badge text-bg-info">PLANTREGMAP</span>
            <span><b>{{ text('外部预测 prior', 'External predicted prior') }}</b><template v-if="priorLayer"> · {{ (priorLayer.tf_count ?? 0).toLocaleString() }} TF / {{ (priorLayer.pair_count ?? 0).toLocaleString() }} pairs</template></span>
            <HelpTip :label="text('PlantRegMap 外部 prior 说明', 'PlantRegMap external prior help')">
              <h6 class="mb-2">{{ text('PlantRegMap 外部 prior', 'PlantRegMap external prior') }}</h6>
              <ul class="small mb-0 ps-3">
                <li>{{ text('来自 regulation_merged 文件（证据类别：motif / motif_CE / FunTFBS）。', 'From the regulation_merged file (evidence categories: motif / motif_CE / FunTFBS).') }}</li>
                <li>{{ text('不是 ReguTrace final relations 默认层：没有 motif 阈值、位点数、confidence_label 或 stat_weight。', 'Not the ReguTrace final relations default layer: no motif threshold, site count, confidence_label or stat_weight.') }}</li>
                <li>{{ text('富集用当前建网基因 universe 的探索性单侧 Fisher + BH（PlantRegMap 无 scanned-promoter 表）。', 'Exploratory one-sided Fisher + BH against the current network gene universe (PlantRegMap has no scanned-promoter table).') }}</li>
                <li>{{ text('evidence 标签是来源类别，不是校准置信度。', 'Evidence tags are source categories, not calibrated confidence.') }}</li>
              </ul>
            </HelpTip>
          </div>
        </div>
        <div v-else class="alert alert-secondary py-2 small mb-2 text-body">
          <span class="badge text-bg-secondary me-1">LEGACY prior</span>
          {{ text('该 prior 不是 final relations 层（仅显式审计/测试的旧 raw pairs）：无 confidence_label/stat_weight/target_fraction，也不提供 final default 表口径或 excluded 统计。请导入 final tf_target_relations.db。', 'This prior is not a final relations layer (legacy raw pairs, explicit audit/test only): no confidence_label/stat_weight/target_fraction, no final default-layer semantics or excluded counts. Import the final tf_target_relations.db.') }}
        </div>
        {{ text('有效模块基因 / 模块全部基因', 'Covered / requested module genes') }}: {{ priorAnalysis.gene_count }} / {{ priorAnalysis.requested_gene_count }} ·
        {{ priorActiveLayerIsPlantRegmap ? text('背景 universe / 建网基因', 'Background universe / network genes') : text('已扫描启动子 / 建网基因', 'Scanned promoters / network genes') }}: {{ priorAnalysis.universe_size }} / {{ priorAnalysis.requested_universe_size }} ·
        {{ priorAnalysis.enrichment_available ? text('BH 检验 TF 数（含模块零命中）', 'TF tests for BH (including zero overlaps)') : text('具有背景命中的 TF 数', 'TFs with background targets') }}: {{ priorAnalysis.tested_tfs }}
        <div v-if="priorDefaultCounts || priorExtendedCounts || priorLayer" class="mt-1">
          <b>{{ priorActiveLayerIsPlantRegmap ? text('PlantRegMap 外部 prior 计数', 'PlantRegMap external prior counts') : text('层计数（final relations）', 'Layer counts (final relations)') }}</b>:
          <span v-if="priorDefaultCounts">default {{ priorDefaultCounts.tf_count.toLocaleString() }} TF / {{ priorDefaultCounts.pair_count.toLocaleString() }} pairs</span>
          <template v-if="priorExtendedCounts"> · extended {{ priorExtendedCounts.tf_count.toLocaleString() }} TF / {{ priorExtendedCounts.pair_count.toLocaleString() }} pairs</template>
          <template v-if="priorLayer"> · {{ text('当前层', 'current') }}: {{ priorAnalysis.prior_layer }} ({{ (priorLayer.tf_count ?? 0).toLocaleString() }} TF / {{ (priorLayer.pair_count ?? 0).toLocaleString() }} pairs)</template>
        </div>
        <div v-if="priorAnalysis.module_coverage" class="mt-1">
          <b>{{ text('当前模块 coverage（本层）', 'Module coverage (this layer)') }}</b>:
          <template v-if="priorAnalysis.module_coverage.partial">≥ </template>{{ priorAnalysis.module_coverage.covered_genes.toLocaleString() }} / {{ priorAnalysis.module_coverage.module_genes.toLocaleString() }}
          (<template v-if="priorAnalysis.module_coverage.partial">≥</template>{{ priorCoveragePct(priorAnalysis.module_coverage) }}%)
          {{ priorActiveLayerIsPlantRegmap ? text('个模块基因至少有一条 PlantRegMap TF–target 关系', 'module genes have at least one PlantRegMap TF-target relation') : text('个模块基因至少有一条本层 prior 边', 'module genes have at least one edge in this layer') }}
          <span v-if="priorAnalysis.module_coverage.scanned_module_genes != null"> · {{ priorActiveLayerIsPlantRegmap ? text('模块内已评估基因', 'module genes assessed') : text('已扫描启动子', 'scanned promoters') }}: {{ priorAnalysis.module_coverage.scanned_module_genes.toLocaleString() }}</span>
          <span v-if="priorAnalysis.module_coverage.partial" class="text-warning-emphasis">
            · {{ text('下界（非精确覆盖率）：关系边被截断，只统计了已返回的边；未返回的边可能覆盖更多模块基因。', 'lower bound (not an exact coverage): only returned edges were counted; omitted edges may cover more module genes.') }}
          </span>
        </div>
        <div v-if="priorWindowText || priorAnalysis.layer?.target_fraction_denominator != null" class="mt-1">
          <template v-if="priorWindowText"><b>{{ text('Promoter window', 'Promoter window') }}</b>: {{ priorWindowText }} ({{ text('TSS 上游/下游', 'upstream/downstream of TSS') }})</template>
          <template v-if="priorAnalysis.layer?.target_fraction_denominator != null"> · {{ text('target_fraction 分母（已扫描启动子）', 'target_fraction denominator (scanned promoters)') }}: {{ priorAnalysis.layer.target_fraction_denominator.toLocaleString() }}</template>
        </div>
        <div v-if="priorAnalysis.edges_truncated && !priorActiveLayerIsPlantRegmap" class="mt-1 text-warning-emphasis"><i class="bi bi-exclamation-triangle me-1"></i>{{ text('后端返回的关系边已截断（edges_truncated=true，上限 50,000 条）：图、tooltip 与 coverage 仅基于已返回的边，coverage 为下界（≥）。聚焦单个 TF 只能查看已返回的边；完整关系请使用当前层的导出。', 'The returned relation edges were truncated (edges_truncated=true, 50,000 cap): the graph, tooltip and coverage only use the returned edges and coverage is a lower bound (≥). Focusing a TF only shows returned edges; use the current-layer export for the complete relations.') }}</div>
        <div v-else-if="priorAnalysis.edges_truncated" class="mt-1 text-warning-emphasis"><i class="bi bi-exclamation-triangle me-1"></i>{{ text('PlantRegMap 模块边在 50,000 条上限处截断：hub overlay 仅基于已返回的边（可能不完整）；module coverage 按完整 DB 计算。', 'PlantRegMap module edges are truncated at the 50,000 cap: the hub overlay only uses the returned edges (may be incomplete); module coverage is computed from the full DB.') }}</div>
        <div>{{ priorActiveLayerIsPlantRegmap ? text('Fisher 单侧富集，背景为当前建网基因 universe（PlantRegMap 无 scanned-promoter 表）；不是因果调控检验。evidence 标签不是独立证据或校准置信度。kME 是 TF 表达与当前模块 eigengene 的相关性，不表示激活或抑制。', 'One-sided Fisher enrichment against the current network gene universe (PlantRegMap has no scanned-promoter table); not causal regulation. Evidence tags are not independent evidence or calibrated confidence. kME is TF expression correlation with this module eigengene, not activation or repression.') : text('Fisher 单侧富集，背景为建网基因与已扫描启动子的交集；不是因果调控检验。相同 PWM 组不是独立证据。kME 是 TF 表达与当前模块 eigengene 的相关性，不表示激活或抑制。', 'One-sided Fisher enrichment against network genes intersected with scanned promoters; not causal regulation. Shared PWM groups are not independent evidence. kME is TF expression correlation with this module eigengene, not activation or repression.') }}</div>
        <div v-if="!priorAnalysis.enrichment_available">{{ text('旧库缺少已扫描启动子背景：仅展示候选计数，不计算富集和 FDR。请重新导出调控背景 DB。', 'This legacy prior lacks a scanned-promoter universe: counts only, no enrichment or FDR. Re-export a regulatory background DB.') }}</div>
        <div v-if="!priorAnalysis.correlation_available">{{ text('模块性状结果未计算或已过期：kME 不可用。未保留在建网基因中不等于没有表达。', 'Current module-trait results unavailable: kME not computed. Outside the network does not mean unexpressed.') }}</div>
        <div class="mt-1">
          <template v-if="priorAnalysis.catalogue_available && priorAnalysis.excluded && priorExcludedEntries.length">
            <div class="d-flex flex-wrap align-items-center gap-1">
              <span class="small fw-semibold me-1">{{ text('Catalogue excluded 统计', 'Catalogue exclusion counts') }}<template v-if="priorAnalysis.catalogue_tf_count">（catalogue {{ priorAnalysis.catalogue_tf_count.toLocaleString() }} TF）</template>:</span>
              <span v-for="item in priorExcludedEntries" :key="item.key" class="badge text-bg-light border" :class="{ 'text-muted': item.count === 0 }" :title="item.title">
                {{ item.label }} <b>{{ item.count.toLocaleString() }}</b>
              </span>
            </div>
            <div class="small text-muted mt-1">
              {{ text('按 tf_catalogue.excluded_reason 聚合（每个 TF 一个主因；in_default/in_extended 为进入层计数，不是排除原因）。excluded 不等于没有调控；overbroad/broad 可能是真实广谱结合，只是不适合作具体调控先验；unmapped = 无 motif（no_motif）+ identification ambiguous。', 'Aggregated from tf_catalogue.excluded_reason (one primary reason per TF; in_default/in_extended are layer membership counts, not exclusion reasons). Excluded does not mean no regulation; overbroad/broad TFs may be real broad binders but are unsuitable as specific regulatory priors; unmapped = no motif (no_motif) + identification ambiguous.') }}
            </div>
          </template>
          <div v-else-if="priorAnalysis.catalogue_available === false || !priorAnalysis.excluded" class="small text-muted">
            <i class="bi bi-question-circle me-1"></i>{{ text('该 prior 无 tf_catalogue 聚合：excluded 统计不可用（null）；已在 warnings 中标注。', 'This prior has no tf_catalogue aggregation: excluded counts are unavailable (null); noted in warnings.') }}
          </div>
          <div v-else class="small text-muted">{{ text('tf_catalogue 未报告 excluded 记录。', 'tf_catalogue reported no exclusion records.') }}</div>
        </div>
        <details class="mt-1"><summary>{{ text('背景库与分析口径', 'Background provenance and limitations') }}</summary>
          <div v-for="(value,key) in priorAnalysis.provenance" :key="key">{{ key }}: {{ value }}</div>
          <div v-for="warning in priorAnalysis.warnings" :key="warning">{{ warning }}</div>
        </details>
      </div>
      <div class="d-flex flex-wrap gap-3 align-items-center mb-2" v-if="priorAnalysis">
        <label><input type="checkbox" v-model="priorSignificantOnly" :disabled="!priorAnalysis.enrichment_available" /> {{ text('仅富集 FDR ≤0.05 且倍数 >1', 'Only enriched: FDR ≤0.05 and fold >1') }}</label>
        <label><input type="checkbox" v-model="priorRetainedOnly" /> {{ text('仅建网保留的 TF', 'Only TFs retained in network') }}</label>
        <select v-if="!priorActiveLayerIsPlantRegmap" v-model="priorMappingFilter" class="form-select form-select-sm" style="width: auto" :aria-label="text('映射证据筛选', 'Mapping evidence filter')">
          <option value="">{{ text('全部映射证据', 'All mapping evidence') }}</option><option value="strict_rbh">Strict RBH</option><option value="dbd_calibrated">Calibrated DBD</option><option value="dbd_exploratory">Exploratory DBD</option>
        </select>
        <select v-if="!priorActiveLayerIsPlantRegmap" v-model="priorGroupFilter" class="form-select form-select-sm" style="width: auto" :aria-label="text('共享 PWM 组', 'Shared PWM group')"><option value="">{{ text('全部 PWM 组', 'All PWM groups') }}</option><option v-for="group in priorGroupOptions" :key="group" :value="group">{{ group }}</option></select>
      </div>
      <div v-if="priorError" class="alert alert-warning small">{{ priorError }}</div>
      <template v-if="priorAnalysis">
        <RegulatoryGraph
          v-if="priorEdgesAvailable"
          :edges="priorAnalysis.edges"
          :visible-tf-ids="priorVisibleTfIds"
          v-model:focus-tf="priorFocusTf"
          :module-color="priorGraphModuleColor"
          :module-name="selectedModuleId"
          :tf-target-counts="priorTfTargetCounts"
          :target-cap="priorAnalysis.layer?.target_cap ?? 2000"
        />
        <div v-else class="alert alert-light border small mt-2 mb-2">
          <i class="bi bi-diagram-2 me-1"></i>
          <template v-if="priorActiveLayerIsDefault || priorActiveLayerIsExtended">{{ text('该 final 层响应未包含关系边（契约异常或 sidecar 版本过旧），无法绘制子图或核验 coverage；上方已给出 warning。请更新 ReguTrace 或重新导入/导出 final tf_target_relations.db。', 'This final-layer response did not include relation edges (contract violation or outdated sidecar), so the graph cannot be drawn and coverage cannot be verified; a warning is shown above. Update ReguTrace or re-import/export the final tf_target_relations.db.') }}</template>
          <template v-else-if="priorActiveLayerIsPlantRegmap">{{ text('PlantRegMap 外部 prior 只有 TF–target 对与证据标签，没有 ReguTrace 的位点级/置信度字段，因此本版不绘制 RegulatoryGraph；请使用上表的模块 target 数、fold 与 FDR。', 'The PlantRegMap external prior has only TF-target pairs and evidence tags, no ReguTrace site-level/confidence fields; no RegulatoryGraph is drawn in this version. Use the table module targets, fold and FDR.') }}</template>
          <template v-else>{{ text('旧 prior 不含 TF–target 关系边（无 final relations 层），无法绘制调控子图；请导入 final tf_target_relations.db。', 'This prior has no TF–target relation edges (no final relations layer), so the regulatory subgraph cannot be drawn; import the final tf_target_relations.db.') }}</template>
        </div>
      </template>
      <template v-if="!priorError && priorDisplayRows.length">
        <p class="small text-muted mb-1">{{ priorActiveLayerIsPlantRegmap ? text('下表主列为模块内 target 数、富集倍数与 BH FDR；可按建网保留状态筛选。', 'The table main columns are module targets, fold enrichment and BH FDR; filter by network retention.') : text('点击任意 TF 行可在上方子图中聚焦该 TF；子图只绘制当前表筛选后可见的 TF，与下表一致。', 'Click a TF row to focus that TF in the graph above; the graph draws only TFs visible after the current table filters, matching the table below.') }}</p>
        <SimpleTable :columns="[
          { key: 'tf_id', label: 'TF' },
          { key: 'module_targets', label: text('模块候选数', 'Module hits') },
          { key: 'fold_enrichment', label: text('富集倍数', 'Fold') },
          { key: 'fdr', label: 'FDR (BH)' },
          { key: 'confidence_label', label: 'confidence_label' },
          { key: 'stat_weight', label: 'stat_weight' },
          { key: 'target_fraction_pct', label: 'target_fraction' },
          { key: 'truncated_label', label: 'truncated' },
          { key: 'mapping', label: text('映射证据', 'Mapping') },
          { key: 'module_correlation', label: 'TF–module kME' },
          { key: 'tf_retained', label: text('建网状态', 'Network status') },
          { key: 'shared_group_tfs', label: text('同 PWM 组 TF 数', 'Shared TFs') },
        ]" :rows="priorDisplayRows" scroll-height="560px" :filename="'module_tf_candidates_' + (selectedModuleId || 'module')" @row-click="onPriorRowClick" />
        <details class="mt-2"><summary>{{ text('完整证据表与导出（背景数、期望数、位点和来源）', 'Full evidence and export (background, expectation, sites and provenance)') }}</summary>
      <SimpleTable  :columns="[
        { key: 'tf_id', label: 'TF ID' },
        { key: 'tf_symbol', label: 'TF symbol' },
        { key: 'family', label: 'Family' },
        { key: 'module_targets', label: text('模块内 target 数', 'Module targets') },
        { key: 'background_targets', label: text('背景命中基因', 'Background targets') },
        { key: 'expected_targets', label: text('模块期望数', 'Expected targets') },
        { key: 'fold_enrichment', label: text('富集倍数', 'Fold enrichment') },
        { key: 'fdr', label: 'FDR (BH)' },
        { key: 'mapping', label: text('映射证据', 'Mapping evidence') },
        { key: 'confidence_label', label: 'confidence_label' },
        { key: 'stat_weight', label: 'stat_weight' },
        { key: 'mapping_tier', label: 'mapping_tier' },
        { key: 'site_tier', label: 'site_tier' },
        { key: 'motif', label: text('motif（ID · 名称）', 'Motif (ID · name)') },
        { key: 'best_p', label: 'best_p' },
        { key: 'motif_threshold_t', label: 'motif_threshold_t' },
        { key: 'best_score', label: 'best_score' },
        { key: 'n_sites', label: text('n_sites（最强 motif 独立位点）', 'n_sites (strongest-motif independent sites)') },
        { key: 'n_supporting_motifs', label: 'n_supporting_motifs' },
        { key: 'target_fraction_pct', label: 'target_fraction' },
        { key: 'truncated_label', label: 'truncated' },
        { key: 'n_targets_before_cap', label: 'n_targets_before_cap' },
        { key: 'broad_label', label: 'broad' },
        { key: 'cluster_id', label: 'cluster_id' },
        { key: 'is_representative_label', label: 'is_representative' },
        { key: 'excluded_reason', label: 'excluded_reason' },
        { key: 'tf_retained', label: text('TF 表达可用性', 'TF availability') },
        { key: 'module_correlation', label: 'TF–module kME' },
        { key: 'motif_group', label: text('PWM 组', 'PWM group') },
        { key: 'shared_group_tfs', label: text('同 PWM 组 TF 数', 'TFs in PWM group') },
        { key: 'evidence_levels', label: priorActiveLayerIsPlantRegmap ? text('PlantRegMap 证据类型', 'PlantRegMap evidence types') : text('证据级别', 'Evidence levels') },
      ]" :rows="priorDisplayRows" scroll-height="560px" :filename="'tf_target_full_evidence_' + (selectedModuleId || 'module')" />
        </details>
      </template>
      <p v-else-if="!priorError && !priorLoading && priorAnalysis" class="text-muted small">
        {{ text('当前条件下没有候选。可关闭富集/建网筛选查看全部；检查 prior 层覆盖和基因 ID。不显著不等于没有调控，排除也不等于没有结合；如需放宽覆盖可显式打开 extended（有警告）。', 'No candidates under these filters. Disable enrichment/network filters to inspect all; check prior layer coverage and gene IDs. Lack of significance does not prove absence of regulation, and exclusion does not prove no binding; explicitly enable extended (with warning) if you need broader coverage.') }}
      </p>
    </template>

    <template v-else-if="tab === 'focused'">
      <template v-if="focusedResult">
        <p class="text-muted small mb-1">
          {{ focusedResult.matched_count }} / {{ focusedResult.input_genes.length }} {{ text('输入基因匹配', 'input genes matched') }}
          · {{ focusedResult.n_nodes }} {{ text('节点', 'nodes') }} · {{ focusedResult.n_edges }} {{ text('边', 'edges') }}
          · {{ focusedResult.cross_module ? focusedResult.modules.length + ' ' + text('个模块（跨模块）', 'modules (cross-module)') : (focusedResult.modules[0] || '—') }}
          · TOM power {{ focusedResult.power }} · {{ text('阈值', 'threshold') }} {{ focusedResult.weight_threshold }}
        </p>
        <div v-if="focusedStale" class="alert alert-warning py-1 small">{{ text('参数或网络已变更，需要重新运行。', 'Settings or network changed; run again.') }}</div>
        <div v-for="(w, i) in focusedResult.warnings" :key="i" class="alert alert-warning py-1 small">{{ w }}</div>
        <div v-if="focusedTfOverlayAnalysis" class="small text-muted mb-1">TF→target（{{ focusedTfOverlayTargetScopeLabel }}）：{{ focusedTfOverlayStats.tfs }} TF · {{ focusedTfOverlayStats.edges }} {{ text('条边', 'edges') }}<span v-if="!focusedTfOverlayHasEdges"> · {{ text('此 prior 无 edge-level 信息', 'no edge-level data in this prior') }}</span></div>
        <NetworkGraph
          v-if="focusedNetwork"
          :network="focusedTfOverlayNetwork ?? focusedNetwork"
          :layout="layout"
          :size-basis="focusedSizeBasis"
          :node-size-min="nodeSizeMin"
          :node-size-max="nodeSizeMax"
          :edge-low-color="edgeLowColor"
          :edge-high-color="edgeHighColor"
          :edge-width="edgeWidth"
          :label-size="labelSize"
          :label-mode="focusedLabelMode"
          :gene-map="focusedGeneMap"
          :annotations="focusedAnnotationByGene"
          color-mode="module"
          :node-low-color="nodeLowColor"
          :node-high-color="nodeHighColor"
          :hub-node-color="hubNodeColor"
          :hub-border-color="hubBorderColor"
          :node-border-color="nodeBorderColor"
          :node-border-width="nodeBorderWidth"
          :ring-top-n="ringTopN"
          :ring-inner-n="ringInnerN"
          :tf-border-color="tfBorderColor"
          :tf-border-width="tfBorderWidth"
          @select="onFocusedSelect"
          @clear="focusedSelected = null"
        />
        <p v-if="focusedSelected" class="small text-muted mt-1">
          <template v-if="focusedSelected.kind === 'node'">{{ focusedSelected.data.label || focusedSelected.data.id }} · {{ focusedSelected.data.moduleColor || '' }} · degree {{ focusedSelected.data.degree }} · TOM {{ Number(focusedSelected.data.tomStrength ?? 0).toFixed(2) }}</template>
          <template v-else>{{ focusedSelected.data.source }} — {{ focusedSelected.data.target }} · weight {{ Number(focusedSelected.data.weight).toFixed(4) }}</template>
          <button class="btn btn-link btn-sm p-0 ms-2" @click="focusedSelected = null">{{ text('清除', 'clear') }}</button>
        </p>
        <SimpleTable class="mt-3" :columns="[
          { key: 'gene', label: text('基因', 'Gene') },
          { key: 'module', label: text('模块', 'Module') },
          { key: 'role', label: text('角色', 'Role') },
          { key: 'degree', label: 'degree' },
          { key: 'tom_strength', label: 'TOM strength' },
        ]" :rows="focusedNodeRows" filename="focused_features_nodes" />
        <details class="mt-2"><summary class="small">{{ text('边表', 'Edge table') }} ({{ focusedEdgeRows.length }})</summary>
          <SimpleTable :columns="[{ key: 'source', label: text('基因 A', 'Gene A') }, { key: 'target', label: text('基因 B', 'Gene B') }, { key: 'weight', label: 'TOM weight' }]" :rows="focusedEdgeRows" filename="focused_features_edges" scroll-height="360px" />
        </details>
        <section class="mt-4">
          <div class="d-flex align-items-center gap-2 flex-wrap mb-2">
            <h6 class="mb-0">{{ text('基因集富集', 'Gene-set enrichment') }}</h6>
            <div class="btn-group btn-group-sm">
              <button class="btn" :class="focusedEnrichType === 'go' ? 'btn-primary' : 'btn-outline-primary'" @click="focusedEnrichType = 'go'">GO</button>
              <button class="btn" :class="focusedEnrichType === 'kegg' ? 'btn-primary' : 'btn-outline-primary'" @click="focusedEnrichType = 'kegg'">KEGG</button>
            </div>
            <label class="small mb-0">FDR <input type="number" class="form-control form-control-sm" style="width:80px" v-model.number="enrichFdr" step="0.01" min="0.01" max="1" /></label>
            <label class="small mb-0">top <input type="number" class="form-control form-control-sm" style="width:72px" v-model.number="enrichTop" min="0" max="1000" /></label>
            <label class="small mb-0 d-flex align-items-center gap-1"><input type="checkbox" v-model="maxCountOn" class="form-check-input" />{{ text('去掉大条目', 'Drop broad terms') }}</label>
            <button class="btn btn-sm btn-primary" :disabled="focusedEnrichLoading" @click="loadFocusedEnrich">{{ focusedEnrichLoading ? text('运行中…', 'Running…') : text('运行富集', 'Run') }}</button>
            <div v-if="focusedEnrichType === 'go'" class="btn-group btn-group-sm">
              <button class="btn" :class="focusedGoOntology === 'ALL' ? 'btn-primary' : 'btn-outline-primary'" @click="focusedGoOntology = 'ALL'">ALL</button>
              <button class="btn" :class="focusedGoOntology === 'MF' ? 'btn-primary' : 'btn-outline-primary'" @click="focusedGoOntology = 'MF'">MF</button>
              <button class="btn" :class="focusedGoOntology === 'BP' ? 'btn-primary' : 'btn-outline-primary'" @click="focusedGoOntology = 'BP'">BP</button>
              <button class="btn" :class="focusedGoOntology === 'CC' ? 'btn-primary' : 'btn-outline-primary'" @click="focusedGoOntology = 'CC'">CC</button>
            </div>
          </div>
          <template v-if="focusedFilteredEnrich.length">
            <div class="row g-3">
              <div class="col-lg-7"><ResizableChart :option="focusedEnrichOption" /></div>
              <div class="col-lg-5"><SimpleTable :columns="[
                { key: 'id', label: 'ID' },
                { key: 'description', label: 'Description' },
                { key: 'gene_ratio', label: 'GeneRatio' },
                { key: 'bg_ratio', label: 'BgRatio' },
                { key: 'p_adjust', label: 'p.adjust' },
                { key: 'count', label: 'Count' },
              ]" :rows="focusedEnrichRows" filename="focused_features_enrichment" scroll-height="460px" @row-click="onFocusedEnrichRowClick" /></div>
            </div>
          </template>
          <p v-else-if="focusedEnrichLoaded" class="text-muted small">{{ text('无显著富集结果。', 'No significant enrichment.') }}</p>
          <p v-else class="text-muted small">{{ text('点击运行，对匹配到的输入基因集做 GO / KEGG 富集。', 'Run GO / KEGG enrichment on the matched input gene set.') }}</p>
          <div v-if="selectedTerm" class="mt-3">
            <h6 class="fw-semibold">{{ selectedTerm.source }} · {{ selectedTerm.termId }} · {{ selectedTerm.description }} · {{ selectedTerm.genes.length }} {{ text('个基因', 'genes') }}</h6>
            <SimpleTable :columns="[
              { key: 'gene', label: text('基因', 'Gene') },
              { key: 'symbol', label: text('符号', 'Symbol') },
              { key: 'gene_name', label: text('基因名', 'Gene name') },
              { key: 'mean', label: text('平均表达', 'Mean expr') },
            ]" :rows="termGeneRows" scroll-height="320px" :filename="selectedTerm.termId + '_genes'" />
            <div v-if="termExprLoading" class="text-muted small my-2">{{ text('加载中…', 'Loading…') }}</div>
            <ResizableChart v-else-if="termExpr" class="mt-3" :option="termHeatOption" />
          </div>
        </section>
      </template>
      <p v-else class="text-muted">{{ text('在左侧输入基因 ID 并点击“构建聚焦网络”。', 'Enter gene IDs on the left and click Build focused network.') }}</p>
    </template>

    <template v-else>
      <div class="d-flex align-items-center gap-2 flex-wrap mb-2">
        <label class="small mb-0">fdr <input type="number" class="form-control form-control-sm" style="width:80px" v-model.number="enrichFdr" step="0.01" min="0.01" max="1" /></label>
        <label class="small mb-0">top <input type="number" class="form-control form-control-sm" style="width:72px" v-model.number="enrichTop" min="0" max="1000" title="0 = all" /></label>
        <label class="small mb-0 d-flex align-items-center gap-1"><input type="checkbox" v-model="maxCountOn" class="form-check-input me-1" />{{ text('去掉大条目', 'Drop broad terms') }}</label>
        <button class="btn btn-sm btn-primary" :disabled="enrichLoading" @click="loadEnrich"><i class="bi bi-arrow-repeat me-1"></i>{{ text('运行富集', 'Run') }}</button>
        <button v-if="enrichResults.length" class="btn btn-sm btn-outline-primary ms-auto" @click="showExportEnrich = true"><i class="bi bi-download me-1"></i>{{ text('导出富集图', 'Export') }}</button>
        <div v-if="enrichType === 'go'" class="btn-group btn-group-sm">
          <button class="btn" :class="goOntology === 'ALL' ? 'btn-primary' : 'btn-outline-primary'" @click="goOntology = 'ALL'">ALL</button>
          <button class="btn" :class="goOntology === 'MF' ? 'btn-primary' : 'btn-outline-primary'" @click="goOntology = 'MF'">MF</button>
          <button class="btn" :class="goOntology === 'BP' ? 'btn-primary' : 'btn-outline-primary'" @click="goOntology = 'BP'">BP</button>
          <button class="btn" :class="goOntology === 'CC' ? 'btn-primary' : 'btn-outline-primary'" @click="goOntology = 'CC'">CC</button>
        </div>
      </div>
      <div v-if="enrichLoading" class="text-muted small">{{ text('运行中…', 'Running…') }}</div>
      <template v-else-if="enrichResults.length">
        <div class="row g-3">
          <div class="col-lg-7"><ResizableChart :option="enrichOption" @chart-click="onChartClick" /></div>
          <div class="col-lg-5"><SimpleTable :columns="[
            { key: 'id', label: 'ID' },
            { key: 'description', label: 'Description' },
            { key: 'gene_ratio', label: 'GeneRatio' },
            { key: 'bg_ratio', label: 'BgRatio' },
            { key: 'p_adjust', label: 'p.adjust' },
            { key: 'count', label: 'Count' },
          ]" :rows="enrichRows" filename="enrich" scroll-height="460px" @row-click="onEnrichRowClick" /></div>
        </div>
        <div v-if="selectedTerm" class="mt-3">
          <h6 class="fw-semibold">{{ selectedTerm.source }} · {{ selectedTerm.termId }} · {{ selectedTerm.description }} · {{ selectedTerm.genes.length }} {{ text('个基因', 'genes') }}</h6>
          <SimpleTable :columns="[
            { key: 'gene', label: text('基因', 'Gene') },
            { key: 'symbol', label: text('符号', 'Symbol') },
            { key: 'gene_name', label: text('基因名', 'Gene name') },
            { key: 'mean', label: text('平均表达', 'Mean expr') },
          ]" :rows="termGeneRows" scroll-height="320px" :filename="selectedTerm.termId + '_genes'" />
          <div v-if="termExprLoading" class="text-muted small my-2">{{ text('加载中…', 'Loading…') }}</div>
          <ResizableChart v-else-if="termExpr" class="mt-3" :option="termHeatOption" />
        </div>
      </template>
      <p v-else class="text-muted">{{ text('选择模块后点击运行富集。', 'Select a module and run enrichment.') }}</p>
      <PlotDownloadWidget kind="enrich" :type="enrichType" :module="selectedModuleId" :fdr="enrichFdr" :top="enrichTop" :ontology="goOntology" :show="showExportEnrich" @close="showExportEnrich = false" />
    </template>
    <PlotDownloadWidget kind="gsmm" :show="showExportGsmm" @close="showExportGsmm = false" />
    <PlotDownloadWidget kind="geneheatmap" :show="showExportHeatmap" @close="showExportHeatmap = false" />

    <div v-if="nodeInfoOpen" class="modal d-block" tabindex="-1" style="background: rgba(15,23,42,0.5)">
      <div class="modal-dialog modal-lg modal-dialog-scrollable">
        <div class="modal-content">
          <div class="modal-header py-2">
            <h6 class="modal-title">{{ text('节点信息与标签', 'Node info & labels') }}</h6>
            <button class="btn-close" @click="nodeInfoOpen = false"></button>
          </div>
          <div class="modal-body py-2">
            <p class="small text-muted mb-2">{{ text('第三列标注 hub；第四列可自定义显示标签（留空则回退 symbol/gene_name/gene_id）。', 'Column 3 marks hubs; column 4 sets a custom label (empty falls back to symbol/gene_name/gene_id).') }}</p>
            <table class="table table-sm table-hover align-middle mb-0">
              <thead><tr><th style="width:24%">GeneID</th><th style="width:20%">Symbol</th><th style="width:12%">{{ text('Hub', 'Hub') }}</th><th>{{ text('标签（可编辑）', 'Label (editable)') }}</th></tr></thead>
              <tbody>
                <tr v-for="r in nodeInfoRows" :key="r.gene_id">
                  <td class="small text-nowrap">{{ r.gene_id }}</td>
                  <td class="small text-nowrap">{{ r.symbol }}</td>
                  <td><span v-if="r.is_hub" class="badge text-bg-danger">hub</span></td>
                  <td><input class="form-control form-control-sm" :value="labelOverrides[r.gene_id] ?? ''" :placeholder="r.autoLabel" @input="onLabelInput(r.gene_id, $event)" /></td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="modal-footer py-2">
            <button class="btn btn-sm btn-outline-secondary" @click="clearLabels">{{ text('清空自定义标签', 'Clear custom labels') }}</button>
            <button class="btn btn-sm btn-primary" @click="nodeInfoOpen = false">{{ text('完成', 'Done') }}</button>
          </div>
        </div>
      </div>
    </div>
  </SidebarDrawer>
</template>
