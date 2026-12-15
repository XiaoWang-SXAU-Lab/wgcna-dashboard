<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { viewer, closeFigureViewer } from '../utils/viewer'
import { locale } from '../utils/i18n'
import EChart from './EChart.vue'
import type { EChartsOption } from 'echarts'

const text = (zh: string, en: string) => locale.value === 'zh' ? zh : en

// Live ECharts mode: the chart is re-drawn full size and stays interactive.
const chartMode = computed(() => !!viewer.option)
const chartOption = computed(() => viewer.option as EChartsOption)

const stage = ref<HTMLElement>()
const img = ref<HTMLImageElement>()
const scale = ref(1)
const tx = ref(0)
const ty = ref(0)
const natW = ref(0)
const natH = ref(0)
const dragging = ref(false)
let startX = 0
let startY = 0
let originX = 0
let originY = 0

const MIN = 0.05
const MAX = 12
const percent = computed(() => Math.round(scale.value * 100))
const transform = computed(() => `translate(calc(-50% + ${tx.value}px), calc(-50% + ${ty.value}px)) scale(${scale.value})`)

function stageSize() {
  const r = stage.value?.getBoundingClientRect()
  return { w: r?.width ?? window.innerWidth, h: r?.height ?? window.innerHeight }
}

function fit() {
  if (!natW.value || !natH.value) return
  const { w, h } = stageSize()
  scale.value = Math.min((w - 48) / natW.value, (h - 48) / natH.value)
  tx.value = 0
  ty.value = 0
}

function actual() {
  scale.value = 1
  tx.value = 0
  ty.value = 0
}

function zoomBy(factor: number) {
  scale.value = Math.min(MAX, Math.max(MIN, scale.value * factor))
}

function onWheel(e: WheelEvent) {
  e.preventDefault()
  const r = stage.value?.getBoundingClientRect()
  if (!r) return
  const factor = e.deltaY < 0 ? 1.12 : 1 / 1.12
  const next = Math.min(MAX, Math.max(MIN, scale.value * factor))
  const px = e.clientX - (r.left + r.width / 2)
  const py = e.clientY - (r.top + r.height / 2)
  const k = next / scale.value
  tx.value = px - (px - tx.value) * k
  ty.value = py - (py - ty.value) * k
  scale.value = next
}

function onPointerDown(e: PointerEvent) {
  if (e.button !== 0) return
  dragging.value = true
  startX = e.clientX
  startY = e.clientY
  originX = tx.value
  originY = ty.value
  ;(e.currentTarget as HTMLElement).setPointerCapture(e.pointerId)
}
function onPointerMove(e: PointerEvent) {
  if (!dragging.value) return
  tx.value = originX + (e.clientX - startX)
  ty.value = originY + (e.clientY - startY)
}
function onPointerUp() {
  dragging.value = false
}

function onDoubleClick() {
  if (Math.abs(scale.value - 1) < 0.01) fit()
  else actual()
}

function onImgLoad() {
  if (!img.value) return
  natW.value = img.value.naturalWidth
  natH.value = img.value.naturalHeight
  fit()
}

function onKey(e: KeyboardEvent) {
  if (!viewer.open) return
  if (e.key === 'Escape') { closeFigureViewer(); return }
  if (chartMode.value) return
  if (e.key === '+' || e.key === '=') zoomBy(1.2)
  else if (e.key === '-' || e.key === '_') zoomBy(1 / 1.2)
  else if (e.key === '0') actual()
  else if (e.key === 'f' || e.key === 'F') fit()
}

watch(() => viewer.open, async (open) => {
  if (open) {
    scale.value = 1
    tx.value = 0
    ty.value = 0
    await nextTick()
    if (!chartMode.value && img.value?.complete && img.value.naturalWidth) onImgLoad()
  }
})

onMounted(() => window.addEventListener('keydown', onKey))
onBeforeUnmount(() => window.removeEventListener('keydown', onKey))
</script>

<template>
  <Transition name="fv">
    <div v-if="viewer.open" class="fv-backdrop">
      <div class="fv-toolbar">
        <div class="fv-title" :title="viewer.title">
          <i class="bi bi-image me-2"></i>{{ viewer.title || text('图片预览', 'Image preview') }}
          <span v-if="chartMode" class="fv-badge"><i class="bi bi-cursor me-1"></i>{{ text('交互图', 'Interactive') }}</span>
        </div>
        <div class="fv-tools">
          <template v-if="!chartMode">
            <button class="fv-btn" type="button" :title="text('适应屏幕 (F)', 'Fit to screen (F)')" @click="fit">
              <i class="bi bi-arrows-fullscreen"></i><span>{{ text('适应屏幕', 'Fit') }}</span>
            </button>
            <button class="fv-btn" type="button" :title="text('原始大小 (0)', 'Actual size (0)')" @click="actual">
              <i class="bi bi-aspect-ratio"></i><span>100%</span>
            </button>
            <span class="fv-sep"></span>
            <button class="fv-btn fv-icon" type="button" :title="text('缩小 (-)', 'Zoom out (-)')" @click="zoomBy(1 / 1.25)">
              <i class="bi bi-zoom-out"></i>
            </button>
            <span class="fv-pct">{{ percent }}%</span>
            <button class="fv-btn fv-icon" type="button" :title="text('放大 (+)', 'Zoom in (+)')" @click="zoomBy(1.25)">
              <i class="bi bi-zoom-in"></i>
            </button>
            <span class="fv-sep"></span>
          </template>
          <a v-if="viewer.src" class="fv-btn" :href="viewer.src" :download="viewer.downloadName" :title="text('下载图片', 'Download image')">
            <i class="bi bi-download"></i><span>{{ text('下载', 'Download') }}</span>
          </a>
          <button class="fv-btn fv-close" type="button" :title="text('关闭 (Esc)', 'Close (Esc)')" @click="closeFigureViewer">
            <i class="bi bi-x-lg"></i>
          </button>
        </div>
      </div>

      <div v-if="chartMode" class="fv-chart">
        <EChart :option="chartOption" height="100%" />
      </div>
      <div
        v-else
        ref="stage"
        class="fv-stage"
        :class="{ 'fv-grabbing': dragging }"
        @wheel="onWheel"
        @pointerdown="onPointerDown"
        @pointermove="onPointerMove"
        @pointerup="onPointerUp"
        @pointercancel="onPointerUp"
        @dblclick="onDoubleClick"
      >
        <img
          ref="img"
          :src="viewer.src"
          :alt="viewer.title"
          class="fv-img"
          :style="{ transform }"
          draggable="false"
          @load="onImgLoad"
        />
      </div>

      <div class="fv-hint">
        <template v-if="chartMode">
          {{ text('悬停查看数值 · 图表自带的缩放、图例、工具栏可直接使用 · Esc 关闭', 'Hover for values · use the chart’s own zoom, legend and toolbox · Esc to close') }}
        </template>
        <template v-else>
          {{ text('滚轮缩放 · 拖动平移 · 双击切换适应/原始大小 · Esc 关闭', 'Scroll to zoom · drag to pan · double-click to toggle fit/actual · Esc to close') }}
        </template>
      </div>
    </div>
  </Transition>
</template>

<style scoped>
.fv-backdrop {
  position: fixed; inset: 0; z-index: 3000;
  background: rgba(15, 23, 42, .92);
  display: flex; flex-direction: column;
}
.fv-toolbar {
  display: flex; align-items: center; justify-content: space-between; gap: 12px;
  padding: 10px 14px; background: rgba(255, 255, 255, .06);
  border-bottom: 1px solid rgba(255, 255, 255, .08); color: #e2e8f0;
}
.fv-title { font-weight: 600; font-size: .95rem; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; display: flex; align-items: center; gap: 8px; }
.fv-badge {
  font-size: .72rem; font-weight: 500; padding: 2px 8px; border-radius: 999px;
  background: rgba(45, 212, 191, .18); color: #5eead4; border: 1px solid rgba(45, 212, 191, .35);
}
.fv-tools { display: flex; align-items: center; gap: 6px; flex: 0 0 auto; }
.fv-btn {
  display: inline-flex; align-items: center; gap: 6px;
  background: rgba(255, 255, 255, .1); color: #f1f5f9; border: 1px solid rgba(255, 255, 255, .12);
  border-radius: 8px; padding: 6px 12px; font-size: .85rem; text-decoration: none; cursor: pointer;
}
.fv-btn:hover { background: rgba(255, 255, 255, .2); color: #fff; }
.fv-icon { padding: 6px 9px; }
.fv-close { background: rgba(239, 68, 68, .25); border-color: rgba(239, 68, 68, .4); }
.fv-close:hover { background: rgba(239, 68, 68, .45); }
.fv-pct { min-width: 54px; text-align: center; font-variant-numeric: tabular-nums; font-size: .85rem; color: #cbd5e1; }
.fv-sep { width: 1px; height: 22px; background: rgba(255, 255, 255, .15); margin: 0 4px; }
.fv-stage {
  flex: 1; position: relative; overflow: hidden; cursor: grab; user-select: none; touch-action: none;
}
.fv-grabbing { cursor: grabbing; }
.fv-img {
  position: absolute; left: 50%; top: 50%;
  transform-origin: center center;
  max-width: none; max-height: none;
  background: #fff; border-radius: 4px;
  box-shadow: 0 10px 40px rgba(0, 0, 0, .4);
  will-change: transform;
}
.fv-chart {
  flex: 1; min-height: 0; padding: 14px;
}
.fv-chart > :deep(div) { background: #fff; border-radius: 10px; }
.fv-hint {
  text-align: center; color: #94a3b8; font-size: .78rem; padding: 6px 10px 8px;
  background: rgba(255, 255, 255, .03); border-top: 1px solid rgba(255, 255, 255, .06);
}
.fv-enter-active, .fv-leave-active { transition: opacity .18s ease; }
.fv-enter-from, .fv-leave-to { opacity: 0; }
</style>
