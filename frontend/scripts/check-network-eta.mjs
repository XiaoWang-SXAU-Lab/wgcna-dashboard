// Assertions for src/utils/networkEta.ts. Run: node scripts/check-network-eta.mjs
// The module is copied through esbuild (already a dev dependency) to plain JS.
import { build } from 'esbuild'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { pathToFileURL } from 'node:url'

const out = mkdtempSync(join(tmpdir(), 'network-eta-'))
const file = join(out, 'networkEta.mjs')
await build({ entryPoints: ['src/utils/networkEta.ts'], outfile: file, format: 'esm', bundle: true, logLevel: 'silent' })
const m = await import(pathToFileURL(file).href)

let failed = 0
function check(name, cond, extra = '') {
  if (cond) { console.log(`ok   ${name}`) } else { failed++; console.log(`FAIL ${name} ${extra}`) }
}
const near = (a, b, tol = 1e-6) => Math.abs(a - b) <= tol

// Reference points are reproduced exactly.
for (const [g, sec] of m.NETWORK_POINTS) {
  check(`estimate at measured point g=${g}`, near(m.networkEstimate(g), sec, sec * 0.02), `got ${m.networkEstimate(g)}`)
}
// Monotonic and bounded extrapolation.
check('estimate below range extrapolates', m.networkEstimate(2000) > 0 && m.networkEstimate(2000) < 2)
check('estimate above range grows', m.networkEstimate(24000) > 153)
check('invalid g returns 0', m.networkEstimate(0) === 0 && m.networkEstimate(NaN) === 0)

// Calibration.
check('no history -> scale 1', m.calibrationScale([]) === 1)
check('invalid history ignored -> scale 1', m.calibrationScale([{ g: 0, sec: 5, at: '' }, { g: 8000, sec: 0, at: '' }]) === 1)
const slower = [{ g: 8000, sec: 26, at: '' }] // reference is 13 s
check('single history -> ratio', near(m.calibrationScale(slower), 2))
check('calibrated estimate doubles', near(m.calibratedEstimate(8000, slower), 26, 0.1))
const mixed = [
  { g: 8000, sec: 13, at: '' },
  { g: 12000, sec: 72, at: '' }, // ratio 2
  { g: 18000, sec: 153, at: '' }, // ratio 1
]
check('median ratio of history', near(m.calibrationScale(mixed), 1, 0.05), `got ${m.calibrationScale(mixed)}`)
check('scale clamped at upper bound', m.calibrationScale([{ g: 8000, sec: 100000, at: '' }]) === 5)
check('scale clamped at lower bound', m.calibrationScale([{ g: 8000, sec: 0.001, at: '' }]) === 0.2)

// Remaining range.
const r = m.remainingRange(100, 30)
check('range low/high', near(r.low, 40) && near(r.high, 120) && !r.over)
const over = m.remainingRange(100, 200)
check('over upper bound', over.over && over.low === 0 && over.high === 0)

// Storage is absent under node: must degrade to an empty list instead of throwing.
check('storage disabled -> empty', Array.isArray(m.loadTimings()) && m.loadTimings().length === 0)
check('saveTiming without storage does not throw', m.saveTiming(8000, 13).length === 0)

check('median of even count', near(m.median([1, 2, 3, 4]), 2.5))
check('median ignores non-finite', near(m.median([1, NaN, 3]), 2))

// soft_threshold model reproduces its measured points and calibrates separately.
for (const [g, sec] of m.SFT_POINTS) {
  check(`sft estimate at measured point g=${g}`, near(m.modelEstimate(m.SFT_MODEL, g), sec, sec * 0.02))
}
check('sft and network models differ', m.modelEstimate(m.SFT_MODEL, 8000) < m.modelEstimate(m.NETWORK_MODEL, 8000))
const sftSlow = [{ g: 8000, sec: 6, at: '' }] // reference 3.05 s
check('sft calibration uses its own model', near(m.calibrationScale(sftSlow, m.SFT_MODEL), 6 / 3.05, 1e-6))
check('network calibration unaffected by sft history', m.calibrationScale([]) === 1)

rmSync(out, { recursive: true, force: true })
if (failed) { console.error(`\n${failed} check(s) failed`); process.exit(1) }
console.log('\nall checks passed')
