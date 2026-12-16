<!--
  ReguTrace TF–target regulatory subgraph (bipartite, deterministic SVG).
  This is intentionally NOT NetworkGraph.vue: WGCNA edge weight/colour semantics
  do not apply. Encoding (REGUTRACE-DEFAULT-SCHEME §3):
    edge width  = stat_weight (0–4)
    edge colour = confidence_label (high/medium/low; Okabe–Ito, low also dashed)
    node size   = degree / TF target count
    node colour = family (TF) / current module (target)
  Tooltip / inspector / edge table all read the same edge record and formatters.
-->
<script setup lang="ts">
import { computed, ref, useId, watch } from 'vue'
import SimpleTable from './SimpleTable.vue'
import { locale } from '../utils/i18n'
import {
  CONFIDENCE_COLORS,
  CONFIDENCE_LEVELS,
  buildRegulatoryGraph,
  confidenceText,
  edgeTooltipFields,
  graphEdgeTableRows,
  statWeightToWidth,
  type GraphEdge,
  type GraphNode,
  type RegulatoryEdgeInput,
} from '../utils/regulatoryGraph'

const text = (zh: string, en: string) => (locale.value === 'zh' ? zh : en)

const props = withDefaults(
  defineProps<{
    edges: RegulatoryEdgeInput[] | null | undefined
    /** TFs currently visible in the prior table (null/undefined = no table filter). */
    visibleTfIds?: string[] | null
    focusTf?: string
    moduleColor?: string
    moduleName?: string
    /** Module target count per TF (the table's module_targets). */
    tfTargetCounts?: Record<string, number> | null
    targetCap?: number
    defaultMaxEdges?: number
  }>(),
  { visibleTfIds: null, focusTf: '', moduleColor: '#3182bd', moduleName: '', tfTargetCounts: null, targetCap: 2000, defaultMaxEdges: 120 },
)

const emit = defineEmits<{ (e: 'update:focusTf', value: string): void }>()

// Multiple graph instances must not share a DOM id for aria-labelledby.
const titleId = useId()
const maxEdges = ref(props.defaultMaxEdges)
const hovered = ref<{ edgeId: string; x: number; y: number } | null>(null)
const inspectedId = ref('')
const wrap = ref<HTMLElement | null>(null)

const edgeList = computed<RegulatoryEdgeInput[]>(() => (Array.isArray(props.edges) ? props.edges : []))
const model = computed(() =>
  buildRegulatoryGraph(edgeList.value, {
    visibleTfIds: props.visibleTfIds ?? null,
    focusTf: props.focusTf,
    maxEdges: maxEdges.value,
    moduleColor: props.moduleColor,
    tfTargetCounts: props.tfTargetCounts,
    targetCap: props.targetCap,
  }),
)

const focusModel = computed<string>({
  get: () => model.value.focusTf,
  set: (value: string) => emit('update:focusTf', value),
})

const inspectedEdge = computed<GraphEdge | null>(() => model.value.edges.find((e) => e.id === inspectedId.value) ?? null)
const hoveredEdge = computed<GraphEdge | null>(() => (hovered.value ? model.value.edges.find((e) => e.id === hovered.value!.edgeId) ?? null : null))
const tooltipFields = computed(() => (inspectedEdge.value ? edgeTooltipFields(inspectedEdge.value.row, model.value.targetCap) : []))
const tableRows = computed(() => graphEdgeTableRows(model.value))

const edgeTableColumns = computed(() => [
  { key: 'tf', label: 'TF' },
  { key: 'target', label: text('靶基因', 'Target') },
  { key: 'family', label: 'Family' },
  { key: 'confidence_label', label: 'confidence_label' },
  { key: 'stat_weight', label: 'stat_weight' },
  { key: 'edge_width_px', label: text('边宽 (px)', 'Edge width (px)') },
  { key: 'n_sites', label: 'n_sites' },
  { key: 'n_supporting_motifs', label: 'n_supporting_motifs' },
  { key: 'motif', label: 'Motif' },
  { key: 'best_p', label: 'p (best_p)' },
  { key: 'motif_threshold_t', label: 't (motif_threshold_t)' },
  { key: 'target_fraction', label: 'target_fraction' },
  { key: 'truncated', label: 'truncated' },
  { key: 'evidence_level', label: 'evidence_level' },
  { key: 'mapping', label: 'mapping' },
])

const widthSamples = computed(() => [
  { weight: 0, width: statWeightToWidth(0) },
  { weight: 2, width: statWeightToWidth(2) },
  { weight: 4, width: statWeightToWidth(4) },
])

const svgLabel = computed(() => {
  const m = model.value
  if (!m.hasData) return text('ReguTrace TF–target 子图（无数据）', 'ReguTrace TF–target graph (no data)')
  return text(
    `ReguTrace TF–target 子图：${m.edges.length} 条边、${m.nodes.filter((n) => n.kind === 'tf').length} 个 TF、${m.nodes.filter((n) => n.kind === 'target').length} 个靶基因。边宽=stat_weight，边色=confidence_label，节点大小=degree/TF target 数，节点颜色=family/module。`,
    `ReguTrace TF–target graph: ${m.edges.length} edges, ${m.nodes.filter((n) => n.kind === 'tf').length} TFs, ${m.nodes.filter((n) => n.kind === 'target').length} targets. Edge width = stat_weight, edge colour = confidence_label, node size = degree/TF target count, node colour = family/module.`,
  )
})

function tooltipPoint(event: PointerEvent | MouseEvent): { x: number; y: number } {
  const el = wrap.value
  if (!el) return { x: 16, y: 16 }
  const bounds = el.getBoundingClientRect()
  // Position inside the scrollable canvas content, clamped so the 340px
  // tooltip stays reachable for edges near the right/bottom edge.
  const rawX = event.clientX - bounds.left + el.scrollLeft + 14
  const rawY = event.clientY - bounds.top + el.scrollTop + 14
  const maxX = Math.max(8, el.scrollLeft + el.clientWidth - 360)
  const maxY = Math.max(8, el.scrollTop + el.clientHeight - 190)
  return { x: Math.max(el.scrollLeft + 8, Math.min(rawX, maxX)), y: Math.max(el.scrollTop + 8, Math.min(rawY, maxY)) }
}
function onEdgeEnter(event: PointerEvent | MouseEvent, edge: GraphEdge) {
  const point = tooltipPoint(event)
  hovered.value = { edgeId: edge.id, x: point.x, y: point.y }
  inspectedId.value = edge.id
}
function onEdgeMove(event: PointerEvent | MouseEvent) {
  if (!hovered.value) return
  const point = tooltipPoint(event)
  hovered.value = { edgeId: hovered.value.edgeId, x: point.x, y: point.y }
}
function onEdgeLeave() {
  hovered.value = null
}
function onEdgeFocus(edge: GraphEdge) {
  inspectedId.value = edge.id
}
function onEdgeBlur(edge: GraphEdge) {
  if (inspectedId.value === edge.id && !hovered.value) inspectedId.value = ''
}
function onEdgeKey(event: KeyboardEvent, edge: GraphEdge) {
  if (event.key === 'Enter' || event.key === ' ') {
    event.preventDefault()
    inspectedId.value = edge.id
  }
}
function selectTf(tfId: string) {
  emit('update:focusTf', tfId)
}
function toggleTf(tfId: string) {
  emit('update:focusTf', model.value.focusTf === tfId ? '' : tfId)
}
function onNodeClick(node: GraphNode) {
  if (node.kind === 'tf') toggleTf(node.key)
}
function onNodeKey(event: KeyboardEvent, node: GraphNode) {
  if (node.kind === 'tf' && (event.key === 'Enter' || event.key === ' ')) {
    event.preventDefault()
    toggleTf(node.key)
  }
}

watch(
  () => [props.edges, props.visibleTfIds, props.focusTf, props.moduleColor, maxEdges.value, props.targetCap, props.tfTargetCounts],
  () => {
    hovered.value = null
    if (inspectedId.value && !model.value.edges.some((e) => e.id === inspectedId.value)) inspectedId.value = ''
  },
)
</script>

<template>
  <section class="rg-wrap" :aria-labelledby="titleId">
    <div class="d-flex align-items-center flex-wrap gap-2 mb-1">
      <h6 :id="titleId" class="mb-0">{{ text('TF → target 调控子图（当前 prior 层）', 'TF → target regulatory subgraph (current prior layer)') }}</h6>
      <span class="badge text-bg-light border">{{ text('边宽 = stat_weight · 边色 = confidence_label', 'width = stat_weight · colour = confidence_label') }}</span>
      <span class="small text-muted ms-auto">
        {{ text('边宽 = stat_weight；边色 = confidence_label；节点大小 = degree/TF target 数；节点颜色 = family/module', 'Edge width = stat_weight; edge colour = confidence_label; node size = degree/TF target count; node colour = family/module') }}
      </span>
    </div>

    <!-- Legend: always visible (colour + text + shape/dash double encoding). -->
    <div class="rg-legend" role="group" :aria-label="text('子图图例', 'Graph legend')">
      <div class="rg-legend-block">
        <span class="rg-legend-title">{{ text('边色 = confidence_label', 'Edge colour = confidence_label') }}</span>
        <span v-for="label in CONFIDENCE_LEVELS" :key="label" class="rg-legend-item">
          <svg width="34" height="12" aria-hidden="true"><line x1="1" y1="6" x2="33" y2="6" :stroke="CONFIDENCE_COLORS[label]" stroke-width="3" :stroke-dasharray="label === 'low' ? '5 3' : undefined" stroke-linecap="round" /></svg>
          <span><b>{{ label }}</b> ({{ text({ high: '高', medium: '中', low: '低' }[label], label) }})<template v-if="label === 'low'"> · {{ text('虚线', 'dashed') }}</template></span>
        </span>
        <span class="small text-muted">{{ text('默认层仅 high/medium；low（extended 可能出现）另用虚线编码。', 'Default layer is high/medium only; low (possible in extended) is also dashed.') }}</span>
      </div>
      <div class="rg-legend-block">
        <span class="rg-legend-title">{{ text('边宽 = stat_weight', 'Edge width = stat_weight') }}</span>
        <span v-for="sample in widthSamples" :key="sample.weight" class="rg-legend-item">
          <svg width="34" height="12" aria-hidden="true"><line x1="1" y1="6" x2="33" y2="6" stroke="#495057" :stroke-width="sample.width" stroke-linecap="round" /></svg>
          <span>stat_weight {{ sample.weight }} → {{ sample.width }} px</span>
        </span>
        <span class="small text-muted">{{ text('stat_weight = clamp(log10(t/best_p), 0, 4)，是相对该 motif 阈值的强度。', 'stat_weight = clamp(log10(t/best_p), 0, 4), strength relative to that motif threshold.') }}</span>
      </div>
      <div class="rg-legend-block">
        <span class="rg-legend-title">{{ text('节点', 'Nodes') }}</span>
        <span class="rg-legend-item"><svg width="20" height="20" aria-hidden="true"><circle cx="10" cy="10" r="7" fill="#6c757d" /></svg><span>{{ text('TF：大小 = 模块内 target 数（表 module_targets）；颜色 = family', 'TF: size = module target count (table module_targets); colour = family') }}</span></span>
        <span class="rg-legend-item"><svg width="20" height="20" aria-hidden="true"><circle cx="10" cy="10" r="7" :fill="moduleColor" stroke="#212529" stroke-width="1" /></svg><span>{{ text('靶基因：大小 = 子图内 degree；颜色 = 当前模块', 'Target: size = degree in subgraph; colour = current module') }}<template v-if="moduleName"> ({{ moduleName }})</template></span></span>
      </div>
      <div v-if="model.families.length" class="rg-legend-block">
        <span class="rg-legend-title">{{ text('TF family', 'TF families') }}</span>
        <span v-for="item in model.families" :key="item.family" class="rg-legend-item">
          <svg width="16" height="16" aria-hidden="true"><circle cx="8" cy="8" r="6" :fill="item.color" /></svg>
          <span>{{ item.family }} <span class="text-muted">({{ item.count }})</span></span>
        </span>
      </div>
    </div>

    <!-- Focus + cap controls -->
    <div v-if="model.visibleEdges > 0 || model.excludedByTableFilter > 0" class="d-flex flex-wrap align-items-end gap-2 mb-2">
      <label class="small mb-0">
        <span class="d-block text-muted">{{ text('聚焦 TF', 'Focus TF') }}</span>
        <select v-model="focusModel" class="form-select form-select-sm" style="min-width: 220px" :aria-label="text('聚焦 TF 子图', 'Focus graph on TF')">
          <option value="">{{ text('全部当前表可见 TF', 'All TFs visible in table') }}</option>
          <option v-for="option in model.tfOptions" :key="option.id" :value="option.id">{{ option.label }} · {{ option.count }} {{ text('个 target', 'targets') }}</option>
        </select>
      </label>
      <label class="small mb-0">
        <span class="d-block text-muted">{{ text('最多绘制边数', 'Max rendered edges') }}</span>
        <select v-model.number="maxEdges" class="form-select form-select-sm" style="width: auto" :aria-label="text('最多绘制边数', 'Maximum rendered edges')">
          <option :value="60">60</option>
          <option :value="120">120</option>
          <option :value="200">200</option>
          <option :value="300">300</option>
        </select>
      </label>
      <button v-if="model.focusTf" class="btn btn-sm btn-outline-secondary" @click="selectTf('')">
        <i class="bi bi-x-circle me-1"></i>{{ text('清除聚焦', 'Clear focus') }}
      </button>
      <span class="small text-muted ms-auto">
        {{ text('当前层模块内边', 'Layer edges in module') }}: {{ model.inputEdges.toLocaleString() }} ·
        {{ text('当前表可见 TF 范围内', 'In visible table TFs') }}: {{ model.visibleEdges.toLocaleString() }} ·
        {{ text('聚焦候选', 'Candidates after focus') }}: {{ model.candidateEdges.toLocaleString() }} ·
        <b>{{ text('已绘制', 'Rendered') }}: {{ model.renderedEdges.toLocaleString() }} / {{ model.maxEdges }}</b>
      </span>
    </div>

    <div v-if="model.truncated" class="alert alert-warning py-2 small" role="status">
      <i class="bi bi-exclamation-triangle-fill me-1"></i>
      {{ text(
        `为性能与可读性，本图最多绘制 ${model.maxEdges} 条边（按 stat_weight 降序取前 ${model.maxEdges}）：当前候选 ${model.candidateEdges.toLocaleString()} 条，已绘制 ${model.renderedEdges.toLocaleString()} 条，未绘制 ${model.hiddenEdges.toLocaleString()} 条。可聚焦单个 TF、提高上限（≤300），或在下方“已绘制边数据表”中按字段核验；完整关系表见当前 prior 层导出。`,
        `For performance and readability the graph renders at most ${model.maxEdges} edges (top ${model.maxEdges} by stat_weight): ${model.candidateEdges.toLocaleString()} candidate edges, ${model.renderedEdges.toLocaleString()} rendered, ${model.hiddenEdges.toLocaleString()} not drawn. Focus a TF, raise the cap (≤300), or verify fields in the rendered-edge table below; the full relation table is the current prior layer export.`,
      ) }}
      <span v-if="model.excludedByFocus > 0"> {{ text(`另因聚焦而隐含 ${model.excludedByFocus.toLocaleString()} 条。`, `A further ${model.excludedByFocus.toLocaleString()} are hidden by the TF focus.`) }}</span>
      <span v-if="model.excludedByTableFilter > 0"> {{ text(`另有 ${model.excludedByTableFilter.toLocaleString()} 条属于当前表筛选未显示的 TF。`, `A further ${model.excludedByTableFilter.toLocaleString()} belong to TFs hidden by the current table filters.`) }}</span>
    </div>
    <p v-else-if="model.hasData && model.excludedByTableFilter > 0" class="small text-muted mb-2">
      <i class="bi bi-info-circle me-1"></i>
      {{ text(
        `图中只绘制当前表格筛选后可见的 TF；另有 ${model.excludedByTableFilter.toLocaleString()} 条边属于被表筛选隐藏的 TF（关闭“仅富集”等筛选可在图中显示）。当前绘制 ${model.renderedEdges.toLocaleString()} / 候选 ${model.candidateEdges.toLocaleString()} 条。`,
        `Only TFs visible in the current table are drawn; ${model.excludedByTableFilter.toLocaleString()} more edges belong to TFs hidden by the table filters (disable filters such as "only enriched" to show them). Rendering ${model.renderedEdges.toLocaleString()} of ${model.candidateEdges.toLocaleString()} candidate edges.`,
      ) }}
    </p>

    <!-- Empty states -->
    <div v-if="model.inputEdges === 0" class="alert alert-light border small mb-0" role="status">
      <i class="bi bi-diagram-2 me-1"></i>
      {{ text(
        '当前 prior 层的当前模块没有 TF–target 关系边，无法绘制子图。可能原因：模块基因不在 prior 的扫描/命中范围；默认层仅保留 target_fraction ≤2% 的 TF；或导入的 prior 不是 final relations 层。可查看上方覆盖提示、核对基因 ID，或显式切换 extended（会显示警告）。',
        'No TF–target relation edges for this module in the current prior layer, so there is nothing to draw. Possible reasons: module genes are outside the prior scanned/target range; the default layer keeps only TFs with target_fraction ≤2%; or the imported prior is not the final relations layer. Check the coverage note above, verify gene IDs, or explicitly switch to extended (with its warning).',
      ) }}
    </div>
    <div v-else-if="!model.hasData" class="alert alert-light border small mb-0" role="status">
      <i class="bi bi-funnel me-1"></i>
      {{ text(
        `当前层有 ${model.inputEdges.toLocaleString()} 条模块内边，但当前表格筛选/聚焦下没有可绘制的边（可见 TF 范围 ${model.visibleEdges.toLocaleString()} 条，聚焦候选 ${model.candidateEdges.toLocaleString()} 条）。请调整表格筛选或清除聚焦。`,
        `This layer has ${model.inputEdges.toLocaleString()} edges in the module, but none are drawable under the current table filter/focus (${model.visibleEdges.toLocaleString()} in visible TFs, ${model.candidateEdges.toLocaleString()} after focus). Adjust the table filters or clear the focus.`,
      ) }}
    </div>

    <!-- Graph -->
    <template v-else>
      <p class="small text-muted mb-1">
        {{ text('悬停或键盘聚焦一条边查看 tooltip；点击 TF 节点可聚焦/取消聚焦。每一条边都对应下方“已绘制边数据表”中的一行。', 'Hover or keyboard-focus an edge for its tooltip; click a TF node to focus/unfocus. Every drawn edge is one row of the rendered-edge data table below.') }}
      </p>
      <div ref="wrap" class="rg-canvas">
        <svg
          :width="model.width"
          :height="model.height"
          :viewBox="`0 0 ${model.width} ${model.height}`"
          role="group"
          :aria-label="svgLabel"
          class="rg-svg"
        >
          <title>{{ svgLabel }}</title>
          <desc>{{ text('二分图：左列为 TF，右列为靶基因。边的宽度与颜色编码 stat_weight 与 confidence_label；悬停或用 Tab 聚焦可读取 motif、p、t、n_sites、target_fraction、truncated、evidence_level。', 'Bipartite graph: TFs on the left, target genes on the right. Edge width and colour encode stat_weight and confidence_label; hover or Tab-focus an edge to read motif, p, t, n_sites, target_fraction, truncated and evidence_level.') }}</desc>

          <!-- Active edge halo (does not alter the encoded width). -->
          <path
            v-if="inspectedEdge"
            :d="inspectedEdge.path"
            fill="none"
            stroke="#212529"
            stroke-opacity="0.22"
            :stroke-width="inspectedEdge.width + 6"
            stroke-linecap="round"
            pointer-events="none"
          />

          <g
            v-for="edge in model.edges"
            :key="edge.id"
            class="rg-edge"
            :class="{ 'is-active': inspectedId === edge.id }"
            tabindex="0"
            role="img"
            :aria-label="edge.ariaLabel"
            @pointerenter="onEdgeEnter($event, edge)"
            @pointermove="onEdgeMove"
            @pointerleave="onEdgeLeave"
            @focus="onEdgeFocus(edge)"
            @blur="onEdgeBlur(edge)"
            @keydown="onEdgeKey($event, edge)"
          >
            <title>{{ edge.ariaLabel }}</title>
            <path :d="edge.path" fill="none" stroke="transparent" :stroke-width="edge.width + 8" pointer-events="stroke" />
            <path
              :d="edge.path"
              fill="none"
              :stroke="edge.color"
              :stroke-width="edge.width"
              :stroke-dasharray="edge.dash"
              stroke-linecap="round"
              :stroke-opacity="inspectedId && inspectedId !== edge.id ? 0.28 : 0.85"
              pointer-events="none"
            />
          </g>

          <!-- Nodes -->
          <g
            v-for="node in model.nodes"
            :key="node.id"
            class="rg-node"
            :class="node.kind === 'tf' ? 'rg-node-tf' : 'rg-node-target'"
            :tabindex="node.kind === 'tf' ? 0 : -1"
            :role="node.kind === 'tf' ? 'button' : 'img'"
            :aria-label="node.ariaLabel"
            :aria-pressed="node.kind === 'tf' ? model.focusTf === node.key : undefined"
            @click="onNodeClick(node)"
            @keydown="onNodeKey($event, node)"
          >
            <title>{{ node.title }}</title>
            <circle
              :cx="node.x"
              :cy="node.y"
              :r="node.radius"
              :fill="node.color"
              :stroke="node.kind === 'tf' && model.focusTf === node.key ? '#111' : '#fff'"
              :stroke-width="node.kind === 'tf' && model.focusTf === node.key ? 2.5 : 1.5"
            />
            <text
              v-if="node.kind === 'tf'"
              :x="node.x - node.radius - 6"
              :y="node.y + 4"
              text-anchor="end"
              class="rg-node-label"
            >{{ node.label }}</text>
            <text
              v-else
              :x="node.x + node.radius + 5"
              :y="node.y + 4"
              text-anchor="start"
              class="rg-node-label"
            >{{ node.label }}</text>
          </g>
        </svg>

        <!-- Floating pointer tooltip -->
        <div
          v-if="hovered && hoveredEdge"
          class="rg-tooltip"
          role="tooltip"
          :style="{ left: `${hovered.x}px`, top: `${hovered.y}px` }"
        >
          <div class="fw-semibold mb-1">{{ hoveredEdge.row.tf_symbol || hoveredEdge.row.tf_id }} → {{ hoveredEdge.row.target_symbol || hoveredEdge.row.target_id }}</div>
          <dl class="mb-0">
            <template v-for="field in edgeTooltipFields(hoveredEdge.row, model.targetCap)" :key="field.key">
              <dt>{{ field.label }}</dt><dd>{{ field.value }}</dd>
            </template>
          </dl>
        </div>
      </div>

      <!-- Keyboard-accessible inspector: same fields as the hover tooltip. -->
      <div v-if="inspectedEdge" class="rg-inspector small" aria-live="polite">
        <div class="fw-semibold mb-1">
          <i class="bi bi-info-circle me-1"></i>
          {{ text('边详情', 'Edge details') }}: {{ inspectedEdge.row.tf_symbol || inspectedEdge.row.tf_id }} → {{ inspectedEdge.row.target_symbol || inspectedEdge.row.target_id }}
          <span class="badge text-bg-light border ms-1">confidence {{ confidenceText(inspectedEdge.row.confidence_label) }}</span>
          <span class="badge text-bg-light border">stat_weight {{ inspectedEdge.row.stat_weight == null ? '—' : Number(inspectedEdge.row.stat_weight).toFixed(2) }} → {{ inspectedEdge.width }} px</span>
        </div>
        <dl class="rg-fields mb-0">
          <template v-for="field in tooltipFields" :key="field.key">
            <dt>{{ field.label }}</dt><dd>{{ field.value }}</dd>
          </template>
        </dl>
      </div>

      <details class="mt-2">
        <summary class="small">{{ text(`已绘制边数据表（${tableRows.length} 行，与图/tooltip 字段一致）`, `Rendered-edge data table (${tableRows.length} rows; same fields as graph/tooltip)`) }}</summary>
        <div class="mt-2">
          <SimpleTable :columns="edgeTableColumns" :rows="tableRows" scroll-height="320px" :filename="`regulatory_graph_edges_${moduleName || 'module'}_${model.focusTf || 'all'}`" />
        </div>
      </details>
    </template>
  </section>
</template>

<style scoped>
.rg-wrap {
  border: 1px solid var(--bs-border-color, #dee2e6);
  border-radius: 0.5rem;
  padding: 0.75rem 0.9rem;
  margin-top: 0.75rem;
  background: #fff;
}
.rg-legend {
  display: flex;
  flex-wrap: wrap;
  gap: 0.35rem 1.25rem;
  padding: 0.45rem 0.6rem;
  margin-bottom: 0.6rem;
  border: 1px dashed #ced4da;
  border-radius: 0.4rem;
  background: #f8f9fa;
  font-size: 0.8rem;
}
.rg-legend-block {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 0.25rem 0.7rem;
}
.rg-legend-title {
  font-weight: 600;
  color: #495057;
}
.rg-legend-item {
  display: inline-flex;
  align-items: center;
  gap: 0.28rem;
  white-space: nowrap;
}
.rg-canvas {
  position: relative;
  max-width: 100%;
  max-height: 640px;
  overflow: auto;
  border: 1px solid #e9ecef;
  border-radius: 0.35rem;
  background: #fff;
}
.rg-svg {
  display: block;
}
.rg-edge {
  cursor: pointer;
  outline: none;
}
.rg-edge:focus-visible path:nth-of-type(2),
.rg-edge:hover path:nth-of-type(2) {
  stroke-opacity: 1 !important;
}
.rg-edge:focus-visible {
  outline: 2px solid #0d6efd;
  outline-offset: 1px;
}
.rg-node-tf {
  cursor: pointer;
  outline: none;
}
.rg-node-tf:focus-visible circle {
  stroke: #0d6efd;
  stroke-width: 1.5;
}
.rg-node-label {
  font-size: 12px;
  fill: #212529;
  user-select: none;
  pointer-events: none;
}
.rg-tooltip {
  position: absolute;
  z-index: 20;
  max-width: 340px;
  padding: 0.5rem 0.6rem;
  border-radius: 0.35rem;
  background: rgba(33, 37, 41, 0.96);
  color: #fff;
  font-size: 0.76rem;
  line-height: 1.35;
  pointer-events: none;
  box-shadow: 0 4px 14px rgba(0, 0, 0, 0.25);
}
.rg-tooltip dl {
  display: grid;
  grid-template-columns: auto 1fr;
  gap: 0.05rem 0.5rem;
}
.rg-tooltip dt {
  font-weight: 500;
  color: #ced4da;
  white-space: nowrap;
}
.rg-tooltip dd {
  margin: 0;
  word-break: break-word;
}
.rg-inspector {
  margin-top: 0.5rem;
  padding: 0.45rem 0.6rem;
  border-left: 3px solid #0d6efd;
  background: #f8f9fa;
  border-radius: 0.25rem;
}
.rg-fields {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(230px, 1fr));
  gap: 0.1rem 1rem;
}
.rg-fields dt {
  display: inline;
  font-weight: 500;
  color: #6c757d;
  margin-right: 0.3rem;
}
.rg-fields dt::after {
  content: ':';
}
.rg-fields dd {
  display: inline;
  margin: 0;
  word-break: break-word;
}
</style>
