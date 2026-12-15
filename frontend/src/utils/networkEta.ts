// Step duration models and local calibration.
//
// Reference points are measured runs on an 8-core / 16 GB machine with 60
// samples. A user's machine differs, so completed runs are stored locally and
// their ratio to the reference prediction adjusts the estimate.

export interface StepTiming {
  g: number
  sec: number
  at: string
}
export type NetworkTiming = StepTiming

export interface StepModel {
  key: string
  points: [number, number][]
  // Power-law exponents used outside the measured range.
  lowExp: number
  highExp: number
}

// network: measured 4k..18k, roughly g^2.5..g^3.6.
export const NETWORK_POINTS: [number, number][] = [
  [4000, 2],
  [8000, 13],
  [12000, 36],
  [18000, 153],
]
// soft_threshold (scan of powers 1..20): measured 4k..18k, roughly g^1.8.
export const SFT_POINTS: [number, number][] = [
  [4000, 0.9],
  [8000, 3.05],
  [12000, 8.6],
  [18000, 14.8],
]

export const NETWORK_MODEL: StepModel = { key: 'rswgcna.networkTimings', points: NETWORK_POINTS, lowExp: 2.5, highExp: 3.6 }
export const SFT_MODEL: StepModel = { key: 'rswgcna.sftTimings', points: SFT_POINTS, lowExp: 1.8, highExp: 1.8 }

export const STORAGE_KEY = NETWORK_MODEL.key
export const MAX_TIMINGS = 20
const SCALE_MIN = 0.2
const SCALE_MAX = 5

// Reference prediction in seconds for g genes, log-log interpolation between
// measured points and power-law extrapolation outside them.
export function modelEstimate(model: StepModel, g: number): number {
  const pts = model.points
  if (!Number.isFinite(g) || g <= 0) return 0
  if (g <= pts[0][0]) return pts[0][1] * Math.pow(g / pts[0][0], model.lowExp)
  const last = pts[pts.length - 1]
  if (g >= last[0]) return last[1] * Math.pow(g / last[0], model.highExp)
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

export function networkEstimate(g: number): number {
  return modelEstimate(NETWORK_MODEL, g)
}

export function median(values: number[]): number {
  const v = values.filter(x => Number.isFinite(x)).sort((a, b) => a - b)
  if (v.length === 0) return 0
  const mid = Math.floor(v.length / 2)
  return v.length % 2 ? v[mid] : (v[mid - 1] + v[mid]) / 2
}

// How much slower or faster this machine is than the reference prediction.
// Returns 1 with no usable history, and is clamped so one bad run cannot
// distort every later estimate.
export function calibrationScale(timings: StepTiming[], model: StepModel = NETWORK_MODEL): number {
  const ratios: number[] = []
  for (const t of timings) {
    if (!Number.isFinite(t.sec) || !Number.isFinite(t.g) || t.sec <= 0 || t.g <= 0) continue
    const ref = modelEstimate(model, t.g)
    if (ref > 0) ratios.push(t.sec / ref)
  }
  if (ratios.length === 0) return 1
  return Math.min(SCALE_MAX, Math.max(SCALE_MIN, median(ratios)))
}

export function calibratedEstimate(g: number, timings: StepTiming[], model: StepModel = NETWORK_MODEL): number {
  return modelEstimate(model, g) * calibrationScale(timings, model)
}

// Remaining-time range from an estimate and the elapsed seconds. Past the upper
// bound the caller shows "taking longer than expected" instead.
export function remainingRange(estimate: number, elapsed: number): { low: number; high: number; over: boolean } {
  const low = estimate * 0.7
  const high = estimate * 1.5
  if (elapsed >= high) return { low: 0, high: 0, over: true }
  return { low: Math.max(0, low - elapsed), high: Math.max(0, high - elapsed), over: false }
}

function storage(): Storage | null {
  try {
    return typeof window !== 'undefined' ? window.localStorage : null
  } catch {
    return null
  }
}

export function loadTimings(model: StepModel = NETWORK_MODEL): StepTiming[] {
  const s = storage()
  if (!s) return []
  try {
    const raw = s.getItem(model.key)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed.filter(
      (t): t is StepTiming =>
        t && typeof t.g === 'number' && typeof t.sec === 'number' && t.g > 0 && t.sec > 0,
    )
  } catch {
    return []
  }
}

export function saveTiming(g: number, sec: number, model: StepModel = NETWORK_MODEL): StepTiming[] {
  const s = storage()
  if (!s || !Number.isFinite(g) || !Number.isFinite(sec) || g <= 0 || sec <= 0) return loadTimings(model)
  const next = [...loadTimings(model), { g, sec, at: new Date().toISOString() }].slice(-MAX_TIMINGS)
  try {
    s.setItem(model.key, JSON.stringify(next))
  } catch {
    // Quota or privacy mode: keep the in-memory value but do not fail the run.
  }
  return next
}
