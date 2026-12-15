<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useProjectStore } from '../stores/project'
import { locale } from '../utils/i18n'
import { calibratedEstimate, loadTimings, remainingRange, saveTiming, type NetworkTiming } from '../utils/networkEta'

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
onBeforeUnmount(() => {
  if (ticker) clearInterval(ticker)
  // A run interrupted by navigation is not a timing sample.
  pendingNetwork = null
})

const elapsedSec = computed(() => Math.max(0, Math.floor((now.value - startedAt.value) / 1000)))

// Timings from this browser, used to scale the reference model.
const timings = ref<NetworkTiming[]>(loadTimings())

// Genes actually used by this network run: n_keep is what the user asked for,
// but the filter step may keep fewer genes. The filter result is preferred.
function currentGeneCount(): number {
  const final = Number((store.results?.filter as { n_genes_final?: number } | undefined)?.n_genes_final)
  if (Number.isFinite(final) && final > 0) return final
  const keep = Number(store.draft?.filter?.n_keep)
  return Number.isFinite(keep) && keep > 0 ? keep : 0
}

// A network run is timed from the moment it starts until the next state where
// it is done. Nothing is recorded if the step ends in error or is cancelled.
let pendingNetwork: { g: number; at: number } | null = null

watch(() => [store.busy, runningStep.value] as const, ([busy, step]) => {
  if (busy && step === 'network' && !pendingNetwork) {
    const g = currentGeneCount()
    pendingNetwork = g > 0 ? { g, at: Date.now() } : null
    return
  }
  if (!busy && pendingNetwork) {
    const p = pendingNetwork
    pendingNetwork = null
    if (store.current?.state.steps?.network?.status !== 'done') return
    const sec = Math.round((Date.now() - p.at) / 1000)
    if (sec > 0) timings.value = saveTiming(p.g, sec)
  }
}, { immediate: true })

const estimateSec = computed<number | null>(() => {
  if (runningStep.value !== 'network') return null
  const g = currentGeneCount()
  if (g <= 0) return null
  return calibratedEstimate(g, timings.value)
})

const calibrated = computed(() => timings.value.length > 0)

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
  const r = remainingRange(est, elapsedSec.value)
  if (r.over) {
    return text('已超过预计时间，仍在计算（可以继续等待或取消）', 'Past the estimate; still running (wait or cancel)')
  }
  return text(
    `预计还需约 ${fmt(r.low)}–${fmt(r.high)}`,
    `Estimated remaining ${fmt(r.low)}–${fmt(r.high)}`,
  )
})

const calibratedHint = computed(() => (calibrated.value && etaText.value ? text('（按本机历史校准）', '(calibrated to this machine)') : ''))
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
        <div class="d-flex small mt-1 text-muted flex-wrap gap-2">
          <span>{{ elapsedText }}</span>
          <span v-if="etaText" class="ms-auto">{{ etaText }}<span v-if="calibratedHint" class="ms-1">{{ calibratedHint }}</span></span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.prp-overlay { position: fixed; inset: 0; background: rgba(15, 23, 42, 0.35); display: flex; align-items: center; justify-content: center; z-index: 2000; }
.prp-modal { width: 360px; max-width: 90vw; }
</style>
