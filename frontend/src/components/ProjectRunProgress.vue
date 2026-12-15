<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useProjectStore } from '../stores/project'
import { locale } from '../utils/i18n'

const store = useProjectStore()
const text = (zh: string, en: string) => locale.value === 'zh' ? zh : en
const TITLES: Record<string, [string, string]> = {
  filter: ['数据与过滤', 'Data & filtering'],
  soft_threshold: ['软阈值', 'Soft threshold'],
  network: ['网络与模块', 'Network & modules'],
  module_trait: ['模块与性状', 'Module–trait'],
  module_detail: ['模块详情', 'Module detail'],
  hub: ['候选基因', 'Hub genes'],
}
const runningStep = computed(() => {
  const pr = store.current?.progress?.step
  if (pr) return pr
  for (const [name, s] of Object.entries(store.current?.state.steps ?? {})) {
    if (s.status === 'running') return name
  }
  return ''
})
const title = computed(() => {
  const m = TITLES[runningStep.value]
  return m ? text(m[0], m[1]) : text('分析计算', 'Analysis')
})
const pct = computed(() => Math.round((store.current?.progress?.progress ?? 0) * 100))
const message = computed(() => store.current?.progress?.message ?? '')

// Elapsed time is shown for every step. It restarts when a new step starts.
const startedAt = ref(Date.now())
const now = ref(Date.now())
let ticker: ReturnType<typeof setInterval> | undefined
watch(() => [store.busy, runningStep.value], () => { startedAt.value = Date.now(); now.value = startedAt.value })
onMounted(() => { ticker = setInterval(() => { now.value = Date.now() }, 1000) })
onBeforeUnmount(() => { if (ticker) clearInterval(ticker) })

const elapsedSec = computed(() => Math.max(0, Math.floor((now.value - startedAt.value) / 1000)))

// Measured network-step times on the reference machine (8 cores, 16 GB), in seconds,
// for n genes after filtering with 60 samples. Log-log interpolation between points.
// The range is 0.7x to 1.5x of the estimate. This is a rough guide, not a guarantee.
const NETWORK_POINTS: [number, number][] = [[4000, 2], [8000, 13], [12000, 36], [18000, 153]]

function networkEstimate(g: number): number {
  const pts = NETWORK_POINTS
  if (g <= pts[0][0]) return pts[0][1] * Math.pow(g / pts[0][0], 2.5)
  const last = pts[pts.length - 1]
  if (g >= last[0]) return last[1] * Math.pow(g / last[0], 3.6)
  for (let i = 0; i < pts.length - 1; i++) {
    const [x0, y0] = pts[i]
    const [x1, y1] = pts[i + 1]
    if (g >= x0 && g <= x1) {
      const t = (Math.log(g) - Math.log(x0)) / (Math.log(x1) - Math.log(x0))
      return Math.exp(Math.log(y0) + t * (Math.log(y1) - Math.log(y0)))
    }
  }
  return last[1]
}

const estimateSec = computed<number | null>(() => {
  if (runningStep.value !== 'network') return null
  const g = Number(store.draft?.filter?.n_keep)
  if (!Number.isFinite(g) || g <= 0) return null
  return networkEstimate(g)
})

function fmt(sec: number): string {
  const s = Math.max(0, Math.round(sec))
  const m = Math.floor(s / 60)
  const r = s % 60
  return m > 0 ? `${m}:${String(r).padStart(2, '0')}` : `${r}s`
}

const elapsedText = computed(() => text(`已用 ${fmt(elapsedSec.value)}`, `Elapsed ${fmt(elapsedSec.value)}`))

const etaText = computed<string>(() => {
  const est = estimateSec.value
  if (est == null) return ''
  const low = est * 0.7
  const high = est * 1.5
  if (elapsedSec.value >= high) {
    return text('已超过预计时间，仍在计算（可以继续等待或取消）', 'Past the estimate; still running (wait or cancel)')
  }
  const remLow = Math.max(0, low - elapsedSec.value)
  const remHigh = Math.max(0, high - elapsedSec.value)
  return text(
    `预计还需约 ${fmt(remLow)}–${fmt(remHigh)}`,
    `Estimated remaining ${fmt(remLow)}–${fmt(remHigh)}`,
  )
})
</script>

<template>
  <div v-if="store.busy" class="prp-overlay">
    <div class="prp-modal card shadow-lg">
      <div class="card-body p-3">
        <div class="d-flex align-items-center gap-2 mb-2">
          <div class="spinner-border spinner-border-sm text-primary"></div>
          <span class="fw-semibold">{{ title }}</span>
          <span class="ms-auto small text-muted">{{ pct }}%</span>
        </div>
        <div class="progress" style="height: 8px">
          <div class="progress-bar progress-bar-striped progress-bar-animated" :style="{ width: pct + '%' }"></div>
        </div>
        <div class="text-muted small mt-2 text-truncate">{{ message || '…' }}</div>
        <div class="d-flex small mt-1 text-muted">
          <span>{{ elapsedText }}</span>
          <span v-if="etaText" class="ms-auto">{{ etaText }}</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.prp-overlay { position: fixed; inset: 0; background: rgba(15, 23, 42, 0.35); display: flex; align-items: center; justify-content: center; z-index: 2000; }
.prp-modal { width: 360px; max-width: 90vw; }
</style>
