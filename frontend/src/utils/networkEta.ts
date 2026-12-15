// Network-step duration model and local calibration.
//
// The reference points come from measured runs on an 8-core / 16 GB machine
// (60 samples). A user's machine differs, so completed runs are stored locally
// and their ratio to the reference prediction adjusts the estimate.

export interface NetworkTiming {
  g: number
  sec: number
  at: string
}

export const NETWORK_POINTS: [number, number][] = [
  [4000, 2],
  [8000, 13],
  [12000, 36],
  [18000, 153],
]

export const STORAGE_KEY = 'rswgcna.networkTimings'
export const MAX_TIMINGS = 20
const SCALE_MIN = 0.2
const SCALE_MAX = 5

// Reference prediction in seconds for g genes, log-log interpolation between
// measured points and power-law extrapolation outside them.
export function networkEstimate(g: number): number {
  const pts = NETWORK_POINTS
  if (!Number.isFinite(g) || g <= 0) return 0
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

export function median(values: number[]): number {
  const v = values.filter(x => Number.isFinite(x)).sort((a, b) => a - b)
  if (v.length === 0) return 0
  const mid = Math.floor(v.length / 2)
  return v.length % 2 ? v[mid] : (v[mid - 1] + v[mid]) / 2
}

// How much slower or faster this machine is than the reference prediction.
// Returns 1 with no usable history, and is clamped so one bad run cannot
// distort every later estimate.
export function calibrationScale(timings: NetworkTiming[]): number {
  const ratios: number[] = []
  for (const t of timings) {
    if (!Number.isFinite(t.sec) || !Number.isFinite(t.g) || t.sec <= 0 || t.g <= 0) continue
    const ref = networkEstimate(t.g)
    if (ref > 0) ratios.push(t.sec / ref)
  }
  if (ratios.length === 0) return 1
  return Math.min(SCALE_MAX, Math.max(SCALE_MIN, median(ratios)))
}

export function calibratedEstimate(g: number, timings: NetworkTiming[]): number {
  return networkEstimate(g) * calibrationScale(timings)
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

export function loadTimings(): NetworkTiming[] {
  const s = storage()
  if (!s) return []
  try {
    const raw = s.getItem(STORAGE_KEY)
    if (!raw) return []
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return []
    return parsed.filter(
      (t): t is NetworkTiming =>
        t && typeof t.g === 'number' && typeof t.sec === 'number' && t.g > 0 && t.sec > 0,
    )
  } catch {
    return []
  }
}

export function saveTiming(g: number, sec: number): NetworkTiming[] {
  const s = storage()
  if (!s || !Number.isFinite(g) || !Number.isFinite(sec) || g <= 0 || sec <= 0) return loadTimings()
  const next = [...loadTimings(), { g, sec, at: new Date().toISOString() }].slice(-MAX_TIMINGS)
  try {
    s.setItem(STORAGE_KEY, JSON.stringify(next))
  } catch {
    // Quota or privacy mode: keep the in-memory value but do not fail the run.
  }
  return next
}
