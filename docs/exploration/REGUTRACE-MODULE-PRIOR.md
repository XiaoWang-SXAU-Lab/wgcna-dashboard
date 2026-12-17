# Module candidate TF analysis (2026-11-30)

The Module Explorer panel is a candidate browser, not a causal regulator ranking. It uses the imported DB `pairs` (best motif policy), the current committed network, and optional current module-trait kME. The backend derives module membership and the background from the saved network; client gene lists cannot replace that universe. Busy/stale network results are rejected. Prior checksum and network execution ID accompany the result.

## Admission and counting

Both the target UI and filtered DB require at least two non-overlapping inclusive intervals of one motif. Earliest-finish interval scheduling is shared semantically with ReguTrace `background --site-count independent`; opposite strands at the same position count once. Sites from different motifs cannot be combined to pass the gate. The original scan stays unchanged. Full DB exports keep single-site candidates. Previously exported overlapping-count DBs are not rewritten and should be re-exported for the new gate.

## Enrichment

Let U be network genes intersected with scanned promoters; M is current module genes intersected with U. For each TF, K is its unique target count in U and k its unique target count in M. Expected overlap is |M| K / |U|, and fold enrichment is k divided by this expectation. A one-sided Fisher/hypergeometric upper tail gives P(X >= k). BH correction includes every TF with K > 0, including zero module overlaps, before UI display filters. Rows sort by FDR then fold, not raw hit count. Coverage denominators are displayed. Legacy priors without a scanned-promoter table provide counts only, with no enrichment or FDR.

The module is the unit of multiple-test correction. Promoter length/composition, motif sharing and correlations among TF hypotheses are not controlled; these are exploratory sequence-association statistics, not experimentally calibrated regulatory confidence.

## Evidence and display

Rows retain selected mapping statuses and a stable signature of the exact selected PWM hash set. TFs with the same signature can be inspected together through the group selector; they are not independent evidence for separate regulators. Network retention is displayed without calling absent genes unexpressed. Signed kME is the existing correlation of each TF with this module eigengene, only when the module-trait result is current. Missing/stale values remain uncomputed. Correlation sign is not interpreted as activation/repression.

The main table defaults to FDR <= 0.05 and fold > 1. Users can inspect all candidates, filter network retention and mapping evidence, and view a full evidence table. Lack of significant enrichment is not evidence of no regulation. Background scope, site counting, input checksum and execution provenance are available in the panel.

## Verification

Rust CLI tests cover broad versus specific TFs with equal module counts, zero-overlap hypotheses in BH, partial scan coverage, shared PWM groups, legacy priors and mismatched identifiers; Fisher tests include dense/depleted cases to catch unsigned arithmetic and probability underflow. Go tests exercise real CLI import/query, server-derived universes, kME/missing TFs and stale network rejection. A separate synthetic project verifies the built HTTP app and UI; this is software acceptance, not a biological benchmark. Full HF1 and assay validation remain separate acceptance work.

---

# 2026-12-17 Phase 2: final default relations prior in Module Explorer

> **Phase 4 release update (2026-12-17)**: the release baseline is the license-clean
> `plant-pfam-jaspar-v1` pack, re-run on 500+100 α=.05:
> `runs/windows-x64/regutrace-pfam-500-100-2026-12-17/` — default **266 TF / 242,509 pairs**,
> extended **369 / 448,509**, full **415 / 1,019,988**, catalogue **5,510**. The
> 260 / 237,311 (extended 365 / 447,311; full 411 / 1,030,168) numbers below are the Phase 1/2
> acceptance fixture produced with the historical internal pack, kept for verification history;
> the UI always reads `layer_counts` from the imported DB rather than hard-coding either set.
> Do not use `plant-jaspar-2024-rbh` for release (tainted; bundlers reject it). See
> `docs/HANDOFF-2026-12-17-REGUTRACE-PHASE1-4.md` in the sync workspace.

ReguTrace Phase 1 (`relations` finalize, in the regutrace repo) writes the filtered
TF–target relation layers. The dashboard Phase 2 reads them by default; it never
re-filters or re-derives the default table in Go/Vue. Rules are in the sync-drive
docs `REGUTRACE-DEFAULT-SCHEME-2026-12-17.md` and
`REGUTRACE-IMPLEMENTATION-PLAN-2026-12-17.md`.

## Layers and flags

| Layer | DB table | Default? | TF / pairs (500+100, α=.05) |
|---|---|---|---|
| default | `tf_target_relations` | **yes** | 260 / 237,311 |
| extended | `tf_target_relations_extended` | explicit `include_extended` only | 365 / 447,311 |
| raw/full | `tf_target_relations.full.tsv` (audit only) | never in the UI | 411 / 1,030,168 |

- The sidecar `module-prior` is invoked with `--require-relations` on every default
  request. A legacy raw `pairs` DB is **rejected** (HTTP 400) with a message telling
  the user to import the final `tf_target_relations.db`; there is no silent fallback
  to raw pairs. `allow_legacy_prior` is an explicit request-only audit/test opt-in
  (never exposed by the UI), and the Go contract additionally refuses any response
  whose `prior_layer` is `legacy`/missing unless that flag is set.
  The same gate applies to the historical genes-only branch of
  `POST /api/projects/{id}/tf-target/upstream` (no `module`): it runs the old
  `regutrace prior` command over the raw `pairs` table, so it is audit-only and is
  rejected by default too; with `allow_legacy_prior` it is labelled
  `prior_layer: "legacy"` and carries no final-layer metadata.
- `include_extended=true` sends `--include-extended`, which reads **only**
  `tf_target_relations_extended`. The Go contract rejects an extended layer returned
  without the flag and a default layer returned for the flag, so default and extended
  can never be silently mixed. Extended responses carry an explicit warning from the
  sidecar and a second warning is appended by the backend if missing.
- No UI control requests raw/full. Full remains an audit export handled outside
  Module Explorer.

## Sidecar JSON consumed by the dashboard (`module-prior`)

Top-level additions (existing enrichment fields unchanged):

- `prior_layer` (`default` | `extended` | `legacy`), `include_extended`;
- `layer`: `{key, tf_count, pair_count, promoter_upstream, promoter_downstream,
  alpha, max_target_fraction, target_cap, min_sites, mapping_policy, rules_version,
  method_version, target_fraction_denominator}`;
- `layer_counts`: `{default:{tf_count,pair_count}, extended:{tf_count,pair_count}}`;
- `excluded`: counts aggregated from `tf_catalogue.excluded_reason` — canonical keys
  `overbroad` 21, `broad` 105, `cluster_nonrepresentative` 25, `no_target` 56,
  `no_motif` 5,301, `ambiguous` 191, `tied` 69 (sum = catalogue 6,028), plus
  `in_default` 260 / `in_extended` 365 membership counts. `catalogue_available=false`
  (or a missing map) degrades to `excluded: null` + a warning; the UI never invents a
  zero breakdown;
- `catalogue_tf_count` 6,028; `edges_truncated` (backend edge cap 50,000);
- `edges`: one row per relation in the selected layer whose `target_id` is in the
  current module (network-derived, never a client gene list), sorted by
  `stat_weight` desc; the fields RegulatoryGraph needs (`tf_id, tf_symbol, family,
  target_id, target_symbol, motif_id, motif_name, evidence_level, mapping_status,
  mapping_tier, site_tier, confidence_label, stat_weight, n_sites,
  n_supporting_motifs, best_p, best_score, motif_threshold_t, target_fraction,
  truncated, n_targets_before_cap, target_rank`);
- rows additionally carry `confidence_label, stat_weight, n_sites` (strongest-motif
  independent sites), `n_supporting_motifs, motif_id, motif_name, best_p, best_score,
  motif_threshold_t, site_tier, mapping_tier, mapping_status, target_fraction,
  truncated, n_targets_before_cap, broad, cluster_id, is_representative, family,
  excluded_reason`.

`target_fraction` / `max_target_fraction` are 0–1 fractions (0.02 = 2%).
The final DB also keeps `promoter(gene_id)` (101,040 rows) so `enrichment_available`
stays true and the existing Fisher/BH universe semantics (`U` = network ∩ scanned
promoters, `M` = module ∩ `U`) are unchanged. The module prior's enrichment is the
`default` layer; switching to extended explicitly switches enrichment/table/graph to
the extended layer and shows the warning.

## Backend validation (`module_prior_contract.go`)

Before a response is sent, Go enforces the layer invariants from the scheme and
rejects (HTTP 502 "invalid module prior layer") rather than displaying bad data:

- default: every row/edge has `confidence_label` high or medium, `target_fraction`
  ≤ 0.02, `is_representative` true, no `broad`, and `mapping_status` not
  calibrated/exploratory; `stat_weight` within [0, 4]; target_fraction must be a 0–1
  fraction;
- extended: `target_fraction` ≤ 0.10, representative, `low` confidence allowed,
  `broad` allowed; overbroad (>10%) rejected;
- layer key/prior_layer mismatches, missing `confidence_label`/`target_fraction`, and
  extended-without-flag / default-for-extended-flag are rejected;
- module coverage is computed server-side from `edges` ∩ module genes
  (`module_genes`, `covered_genes`, `fraction`, `scanned_module_genes`). Because the
  sidecar caps `edges` at 50,000, a coverage derived from a truncated edge list is
  only a **lower bound**: `module_coverage.partial=true` is set (and a warning is
  added) whenever `edges_truncated` is true **or** `sum(rows[].module_targets)`
  shows that some module edges were not returned. The UI renders it as
  `≥ covered / module` and never rounds a lower bound up. If the final-layer
  response contains no edges at all, coverage/graph are not fabricated: coverage is
  omitted and a warning says it is unavailable.
- additional cross-record invariants enforced after the review (see §Review):
  duplicate row TF ids, missing `stat_weight`/`broad`/`is_representative`/
  `truncated`/`n_targets_before_cap`/`mapping_status` are rejected; every edge's
  TF must exist in the validated module rows (so broad/extended-only/non-representative
  TFs cannot leak through the graph) and every edge target must be a member of the
  current module; per-TF cap consistency is enforced for both default and extended
  (`truncated=true` iff `n_targets_before_cap > target_cap`, `module_targets` never
  exceeds the cap or the pre-cap count); `len(edges)` must equal
  `sum(rows[].module_targets)` unless edges are truncated, in which case it is
  flagged partial (more edges than the rows account for is rejected);
  `layer` metadata is required for final layers; legacy audit responses have
  `layer`/`layer_counts`/`edges`/`excluded`/catalogue/coverage stripped so they
  cannot masquerade as a final layer.

Provenance gains `prior_layer`, `include_extended`, `promoter_window` (e.g.
`TSS -500/+100`), `promoter_upstream`, `promoter_downstream`, `threshold_alpha`,
`max_target_fraction`, `target_cap`, `rules_version` alongside the existing prior
checksum / network execution ID / module.

## Module Explorer UI

- Prior tab shows a **DEFAULT prior** banner with the rules from `layer`
  (`TSS -500/+100 · strict_rbh · α=0.05 · ≥2 sites · target_fraction ≤2% · cap 2,000`)
  and the selected layer's `tf_count / pair_count` (260 / 237,311 for default);
  `layer_counts` also shows both default and extended counts. A legacy prior gets a
  distinct "LEGACY prior" notice and no default-layer claims.
- "Include broad/extended (explicit, ≤10%)" checkbox is off by default. Turning it on
  shows a warning immediately and re-queries; the extended banner states 365 TFs /
  447,311 pairs and that it is not the default prior. `excluded` counts are rendered
  as chips (overbroad / broad / cluster non-representative / no_target / no_motif /
  ambiguous / tied / in_default / in_extended) with the caveat that exclusion is not
  evidence of no regulation. Missing catalogue → explicit "excluded unavailable
  (null)" text.
- Coverage line: module genes covered by the current layer / module genes, plus the
  existing covered/scanned-promoter counts; when `module_coverage.partial` the line
  is shown as `≥ covered / module (≥ x%)` with an explicit lower-bound note, and a
  truncated `edges` response says that the graph/tooltip/coverage only use returned
  edges (focusing a TF cannot recover edges the backend did not return; use the
  layer export for the complete relations). Window/denominator line uses
  `layer.target_fraction_denominator` instead of a hardcoded 101,040; warnings and
  provenance remain in the collapsible details.
- Main table adds `confidence_label`, `stat_weight`, `target_fraction` (percent
  display), `truncated` (`top 2,000 of N`); the full-evidence table adds all new
  fields (`family`, motif/threshold/best_score, n_sites, n_supporting_motifs,
  mapping_tier, site_tier, target_fraction, n_targets_before_cap, broad, cluster_id,
  is_representative, excluded_reason). Clicking a TF row focuses that TF in the graph.
- `RegulatoryGraph.vue` (new, separate from `NetworkGraph.vue`) is a deterministic
  bipartite SVG: **edge width = stat_weight** (0–4 → 1–5 px), **edge colour =
  confidence_label** (Okabe–Ito high `#0072B2`, medium `#E69F00`, low `#CC79A7`;
  low is also dashed; legend always visible), **node size = degree / TF target count**
  (TF: module target count = table `module_targets`; target: degree in the drawn
  subgraph), **node colour = family (TF) / current module (target)**, with a family
  legend. Tooltip + keyboard-focus inspector + "rendered-edge data table" all use the
  same edge record and formatters, showing motif (ID · name), best_p (p), motif
  threshold t, n_sites, target_fraction, truncated (top 2,000 of N), evidence_level,
  confidence_label, stat_weight, n_supporting_motifs and mapping tiers.
- Consistency/perf: the graph only draws TFs visible in the current table
  (`visible_tf_ids` from the filtered table), can focus one TF, and caps rendering
  (`120` default, `60/120/200/300` selectable, hard max 300) sorted by stat_weight
  desc; it reports rendered/candidate/hidden counts and explains hidden edges (cap,
  focus, table filter). The backend already limits `edges` to module targets (cap
  50,000), so 1M raw pairs are never sent or rendered. Empty states cover: no module
  edges, no drawable edges under filters, legacy (no edges), missing catalogue.
  Accessibility: SVG title/desc, per-edge/node `aria-label` + `<title>`,
  keyboard-focusable edges/nodes (`tabindex`, Enter/Space to focus TF), visible
  colour+text+dash/width legend, `aria-live` inspector, and the alternative edge
  table. Pure logic lives in `frontend/src/utils/regulatoryGraph.ts`.

## Promoter window 500+100

- `backend/internal/regutrace/manager.go`: `DefaultPromoterUpstream=500`,
  `DefaultPromoterDownstream=100`; `defaultParams()` and `normalizeParams()` use
  them. `decodeParams` fills `downstream=100` only when the JSON field is omitted,
  so an explicit `downstream: 0` override is preserved. The frontend defaults/presets
  are 500/100. A pack only overrides the window when it declares **both**
  `defaults.promoter_len` and `defaults.downstream`; the legacy pack manifest's
  single `promoter_len: 1000` is ignored (matching Phase 1 pipeline precedence).
  The review fixed `packs.go` so `packManifestDefaults`/`ReferencePackInfo` actually
  expose `downstream` (as `*int`, so an explicit pack default of 0 bp survives
  `omitempty`) — before that fix the UI's `pack.downstream != null` check could
  never be true. Switching to a pack that does not declare both fields now resets
  the window to 500/100 instead of keeping a previously selected pack's window.
- UI shows `Promoter window: TSS -500/+100` in the run header and overview; window is
  in job params, scan manifest, and the background manifest
  (`promoter_definition.window` plus upstream/downstream bp), and in the prior
  provenance/UI line. Changing the window changes per-motif thresholds and broad
  lists; do not mix windows.

## Importing the default DB

Data Import → TF–target prior accepts the final `tf_target_relations.db`. Do not
import the raw `background_best08_alpha005.db` (or a TSV converted to raw pairs): it
validates as a raw background but is rejected when the prior tab is queried, with a
prompt to import the final DB. Existing projects with old raw priors keep working
only through the explicit test/audit `allow_legacy_prior` flag, not through the UI.

## Verification (2026-12-17)

Commands (from the local dashboard repo):

```powershell
# backend
go test ./internal/regutrace ./internal/api
go vet ./internal/regutrace ./internal/api
# frontend
pnpm exec vue-tsc -b
pnpm exec vite build
node --test src/utils/regulatoryGraph.test.ts   # or: pnpm run test:regulatory
```

Go tests: `module_prior_contract_test.go` (default-layer invariants and leak
rejection, explicit extended + warning, no default/extended mixing, legacy raw-pair
rejection + explicit opt-in, catalogue-unavailable warning, JSON field mapping,
CLI args `--require-relations`/`--include-extended`, failure messages);
`module_prior_final_http_test.go` (synthetic final fixture through the real project
HTTP handler: default 260 TFs / 237,311 pairs, 2 rows / 3 edges, excluded catalogue
counts, module coverage 2/3, TF1 correlation, extended 365 / 447,311 with broad/low
row+edge and warning, switching back leaves no extended rows; legacy DB is 400 by
default and 200 only with `allow_legacy_prior`); `defaults_test.go`
(500/100 defaults, explicit override preserved); existing module integration test
now opts into legacy explicitly and asserts the default rejection.

Frontend: Node `node:test` covers confidence colours/dashes, stat_weight→width,
node radius, family/module node colours, table/tooltip field consistency, cap and
hidden counts, determinism under input reorder, visible-TF/focus filtering, empty and
malformed inputs (9 tests). `vue-tsc -b` and `vite build` pass. A real-browser check
was performed for the graph component: a temporary Vite preview page rendered the real
`RegulatoryGraph.vue` with the real `module-prior` default-layer JSON (module blue,
120 real target genes, 223 TFs, 3,656 edges) in headless Chrome; screenshots
(focused-TF tooltip/inspector view and all-TF cap view showing "3,656 candidate,
120 rendered, 3,536 not drawn") plus MANIFEST are in the sync run dir
`runs/windows-x64/regutrace-phase2-module-explorer-2026-12-17/`
(`regulatory-graph-preview.png`, `regulatory-graph-all-cap-preview.png`). The full
desktop app / Module Explorer page was not driven end-to-end in a GUI in this
environment; that remains a manual desktop-build check.

### Real final DB acceptance (2026-12-17, Phase 1 artifacts)

DB: `D:\SynologyDrive\SynologyDrive\rsWGCNA\runs\windows-x64\regutrace-relations-best08-500-100-2026-12-17\tf_target_relations.db`
(502,681,600 bytes; sha256 `e44a14d04558590d3a6f7a1cffc37ab7d2504724551637208168ee678c829b30`;
phase 1's final `manifest.json` lists final output names and this matching bytes/sha256
for all five outputs — an earlier manifest revision with tmp names was fixed by phase 1
and the DB re-checkpointed; the acceptance below was rerun against this final hash).
`regutrace validate-db --db <final DB>` → `valid TF-target relations database (default
260 TFs / 237311 pairs; extended 365 TFs / 447311 pairs; catalogue 6028 TFs ...)`.

Acceptance harness (opt-in; not part of the default `go test`):

```powershell
$env:WGCNA_REGUTRACE='C:\Users\siriu\Bio-info-PRJ\regutrace\target\release\regutrace.exe'  # Phase 1 rebuild with --require-relations
$env:WGCNA_REGUTRACE_FINAL_DB='...\regutrace-relations-best08-500-100-2026-12-17\tf_target_relations.db'
$env:WGCNA_REGUTRACE_RAW_DB='...\regutrace-plantregmap-500-100-2026-12-16\background_best08_alpha005.db'
$env:PROJECT_MODULE_PRIOR_GENES_FILE='...\phase2-acceptance\genes.json'   # 1000 real prior target IDs; blue = first 120
go test ./internal/api -run 'TestModulePriorReal|TestModulePriorServerUniverseAndExpressionEvidence|TestTFTargetPriorUploadAndModuleQuery|TestValidateSQLitePrior' -v
```

Result: **PASS**. The real DB was uploaded through the project HTTP import
(`validate-db` via the real binary) and queried for a module of 120 real target genes
(universe = 1,000 real target genes; the fixture worker only produces the network
assignment — no real WGCNA claim):

- default: `prior_layer=default`, `layer` = 260 TF / 237,311 pairs, window 500/100,
  α=0.05, max_target_fraction=0.02, cap=2,000, `layer_counts.default` 260/237,311,
  `layer_counts.extended` 365/447,311; `enrichment_available=true`, `tested_tfs=259`,
  `gene_count=120`, `universe_size=1000`; **223 rows / 3,656 module edges**; module
  coverage 120/120; `truncated` TFs = 2; labels only high/medium; max target_fraction
  0.019962; zero broad / non-representative / exploratory / low rows or edges;
  `edges_truncated=false`; `excluded` = overbroad 21, broad 105,
  cluster_nonrepresentative 25, no_target 56, no_motif 5,301, ambiguous 191, tied 69,
  in_default 260, in_extended 365; catalogue 6,028; provenance includes
  `promoter_window=TSS -500/+100`, `prior_layer=default`, `include_extended=false`.
- extended (explicit `include_extended=true`): `prior_layer=extended`, 365 TF /
  447,311 pairs, max_target_fraction 0.10; **4,337 module edges**, 100 broad rows and
  102 truncated rows among 364 tested TFs; max target_fraction 0.097199; warning
  contains `EXTENDED prior layer (explicit include_extended)`; default layer counts
  and excluded counts unchanged; extending back to default restores exactly 223 rows
  / 3,656 edges with no broad rows.
- raw DB default rejection: `module-prior --require-relations` on
  `background_best08_alpha005.db` exits non-zero:
  `database ... has no tf_target_relations table: raw pairs are not an accepted
  default prior; import final tf_target_relations.db (default table
  tf_target_relations) instead` and writes no output.
- legacy integration (`TestModulePriorServerUniverseAndExpressionEvidence`): passes
  only through the explicit `allow_legacy_prior` opt-in; its default query is
  rejected with HTTP 400 and the guidance above.

Manifest/UI window: DB meta `promoter_upstream_bp=500` / `promoter_downstream_bp=100`
is what `module-prior` reports in `layer`, and the UI renders it in the default
prior banner and provenance. The manifest also has `promoter_window {upstream:500,
downstream:100}`.

## Phase 2 code review (2026-12-17)

Review of `6da9180` against `87ca15a` (23 files) using code-review-skill
(`SKILL.md`, `reference/go.md`, `reference/vue.md`, `reference/typescript.md`,
`reference/code-quality-universal.md`). Blocking/important findings were fixed in
the follow-up commit; details and residual nits are in
`_rsWGCNA-local/reviews/phase2-review.md` (local, not in the repo).

### Important findings fixed

1. **Coverage underestimation under edge truncation** (`module_prior_contract.go`):
   coverage was computed from the returned `edges` with no indication that the
   sidecar caps them at 50,000, so a truncated layer could report a too-small
   `covered_genes`/`fraction` as if exact. Now `module_coverage.partial=true`
   whenever `edges_truncated` is set **or** `sum(rows[].module_targets)` exceeds the
   returned edge count; a warning is added; the UI shows `≥ covered / module (≥x%)`
   and never rounds the lower bound up. Missing/empty edges with non-zero module
   targets yield "coverage unavailable" rather than a fabricated 0/N.
2. **Extended/default contract holes** (`module_prior_contract.go`): missing
   `mapping_status`/`broad`/`is_representative`/`truncated`/`n_targets_before_cap`/
   `stat_weight` were accepted for final layers; a non-strict unknown
   `mapping_status` passed the default check; extended rows could exceed the 2,000
   cap while staying inside the 10% fraction; edges were not tied to validated
   rows/targets (a broad/non-representative/extended-only TF could leak into the
   default graph); rows were not checked for duplicate TF ids; `layer` metadata was
   optional. All are rejected now, and `len(edges)` vs `sum(module_targets)` is
   cross-checked.
3. **Legacy audit responses could carry final-layer metadata** (coverage, edges,
   catalogue counts, layer). `allow_legacy_prior` now strips all final-only fields
   and still appends the catalogue-unavailable warning.
4. **Raw pairs were still readable by default through the genes-only branch** of
   `POST /api/projects/{id}/tf-target/upstream` (`regutrace prior` on the raw
   `pairs` table). That branch now requires `allow_legacy_prior`, returns the same
   actionable 400 otherwise, and labels an opted-in response `prior_layer:
   "legacy"` with a warning. Module Explorer only uses the module branch.
5. **Pack downstream default was dead code** (`packs.go` + `ToolkitRegutraceView.vue`):
   the frontend checked `pack.downstream != null`, but the Go pack manifest/info
   never exposed `downstream`, so no pack could ever override the window. Added
   `defaults.downstream` parsing and `ReferencePackInfo.Downstream` as `*int`
   (explicit 0 survives `omitempty`). Switching to a legacy pack without both
   fields now resets to 500/100 instead of keeping an earlier pack's window.
6. **Length/UI consistency**: the prior denominator is read from
   `layer.target_fraction_denominator` instead of hardcoded 101,040; the
   `edges_truncated` copy no longer claims focusing a TF recovers the full edges;
   the missing-edges empty state distinguishes final-layer contract failure from a
   legacy prior; hardcoded 260/237,311 and 365/447,311 help text is marked as the
   Phase 1 acceptance DB values (actual layer counts are authoritative).

### Nits recorded, not changed

- SVG edges are one tab stop each (up to 300) with no roving tabindex; the focus-TF
  select and the alternative edge table mitigate this. Row-click-to-focus is
  mouse-only, but the same focus is reachable from the keyboard via the select.
- Target `node scale` uses degree in the rendered subgraph, while the TF node uses
  full module target count; this is documented in the legend but the two node-size
  meanings differ.
- `truncated=true` table label is `top 2,000 of N` while tooltip/edge table say
  `yes (top 2,000 of N)`; same data, different wording.
- `RegulatoryGraph` target radius is capped at 13 while TF radius is capped at 18;
  intentional visual hierarchy, not a data encoding.

### Review verification (2026-12-17)

- `go test ./internal/regutrace ./internal/api` PASS (new tests: lower-bound
  coverage when edges were shortened with/without the flag; complete zero
  coverage; missing/empty edges; row/edge count mismatch; cap consistency for
  extended; missing flags; edge TF/target referential checks; legacy metadata
  stripping; pack `downstream` exposure including explicit 0; genes-only raw
  pairs rejection).
- `go vet ./internal/regutrace ./internal/api` PASS.
- Real final-DB acceptance re-run after the fixes:
  `TestModulePriorRealFinalDB` PASS — default 260 TFs / 237,311 pairs, 223 rows /
  3,656 edges, coverage 120/120 (`partial=false`); extended 365 / 447,311,
  4,337 edges, broad rows=100, coverage 120/120; every new invariant held on the
  real tables.
- `pnpm exec vue-tsc -b` PASS; `pnpm exec vite build` PASS (existing chunk-size
  warning only); `node --test src/utils/regulatoryGraph.test.ts` 9/9 PASS.

## PlantRegMap external prior (2026-12-17)

Data Import's optional tf_target input now also accepts a PlantRegMap **regulation_merged** download
directly, so a user who already has PlantRegMap predictions does not have to run ReguTrace.

- **Input**: headerless 5-column TSV — tf_id, literal regulates, target_id, species, evidence
  (evidence is comma-separated tags such as motif, motif_CE, FunTFBS; .txt.gz supported via the
  Data Import file control). Uploaded via POST /api/projects/{id}/inputs/tf_target; the Go handler sniffs
  the first non-empty line and calls the bundled regutrace import-plantregmap --input FILE --out DB.
  Other ReguTrace TSV/CSV and final .db inputs keep the existing path.
- **Storage**: SQLite plantregmap_pairs(tf_id, target_id, evidence) (PK tf_id+target_id, evidence tags
  normalized/sorted) + meta (schema_version=regutrace-plantregmap-prior-v1, format plantregmap-prior,
  source PlantRegMap, species, evidence_types, n_pairs/n_tfs/n_targets, input_sha256, imported_at,
  tool_version). Duplicate pairs merge their evidence tags; all rows must have 5 tab-separated columns,
  one species, and the literal regulates in column 2. validate-db recognizes and re-checks this schema
  (counts/type/integrity/duplicate checks).
- **Module query**: module-prior returns prior_layer: "plantregmap" (include_extended:false). Rows:
  module_targets, background_targets (K inside the network universe), expected_targets, fold_enrichment,
  enrichment_p (one-sided Fisher), FDR (BH across all TFs with K>0), evidence_levels = PlantRegMap
  evidence tags, tf_in_network. The universe is the current **network gene universe** (N=18,000 in the
  QA module) because PlantRegMap provides no scanned-promoter table; this is stated in a warning.
  Returned module_coverage is the fraction of module genes with >=1 PlantRegMap pair. There are **no**
  confidence_label/stat_weight/motif threshold/n_sites/target_fraction values. Since the hub-overlay
  round the response also carries capped evidence-level module edges (evidence_level; ≤50,000,
  edges_truncated warning) used only by the hub TF→target overlay; RegulatoryGraph stays hidden
  for this layer. --include-extended is rejected (400; only the ReguTrace final relations DB has
  extended). --require-relations accepts this marked prior and still rejects an unmarked legacy raw
  pairs DB. An explicit warning states this is an external predicted prior, not the ReguTrace final
  default layer.
- **Backend contract**: applyModulePriorContract has a plantregmap branch: requires layer summary and
  enrichment_available=true; keeps evidence-level PlantRegMap edges (hub overlay only) but clears layer_counts/excluded/catalogue fields and never runs the
  final-layer validator or edge-coverage derivation; adds a PLANTREGMAP external prior warning.
  Legacy still rejects by default. modulePriorFailureMessage mentions the PlantRegMap Data Import
  alternative; the include-extended error is passed through without misleading legacy guidance.
- **UI**: Data Import label/accept accept .txt/.txt.gz (gz allowed for tf_target), helper text explains
  both sources. Module Explorer adds a PLANTREGMAP banner (counts/rules/limits), conditional evidence
  labels and wording (evidence types, universe, no scanned-promoter claim), hides mapping/PWM filters
  and the extended checkbox for this layer, and shows a clear "no RegulatoryGraph for this prior"
  message. Only enriched: FDR<=0.05 and fold>1 remains default-checked and works on the FDR.
- **Verified 2026-12-17 (real file)**: regulation_merged_Bna.txt 139,007,817 B, sha256
  95a6b0b9...f8651, 2,190,629 rows, 588 TFs, 100,004 targets, Brassica napus, evidence tokens
  FunTFBS/motif/motif_CE. Import 5.31 s -> 287,346,688 B DB; validate-db PASS. Bna-Test blue module
  (2,421 genes, universe 18,000): prior_layer plantregmap, 588 rows, tested_tfs 588, coverage
  2,398/2,421 (99.05%), default-enriched filter 27 rows; e.g. BnaC06g33880D 251 module targets,
  fold 1.47, FDR 2.56e-8. The uploaded DB sha in the project was 8745787e...a76. Data Import UI
  upload (Playwright setInputFiles) 200; Module Explorer screenshot shows the PLANTREGMAP banner;
  console errors []. Evidence: sync runs/macos-arm64/plantregmap-prior-2026-12-17/.
- Tests: Rust workspace 175 passed (new import_plantregmap_prior_and_query covers import/validate/
  module-prior/--include-extended/malformed input); Go go test ./internal/... and go vet pass
  (TestModulePriorPlantRegMapLayer, TestLooksLikePlantRegMapFile); vue-tsc/vite pass.


## Hub TF→target overlay round (2026-12-17, later)

For the Intra-module hub overlay, `run_plantregmap` now also returns capped evidence-level module edges (`edges`: tf_id, target_id, evidence_level, mapping_status, n_sites:0; ordered tf_id,target_id; EDGE_LIMIT 50,000; `edges_truncated` true + warning when more). The Go plantregmap branch keeps those edges (still clears layer_counts/excluded/catalogue and does not run final-layer validation); the prior tab still hides RegulatoryGraph for plantregmap (`priorEdgesAvailable` excludes it). The hub overlay colours PlantRegMap edges by primary evidence type (FunTFBS > motif_CE > motif) instead of confidence_label, and leaves width uniform. ReguTrace overlay continues to use confidence_label + stat_weight. See sync `docs/HANDOFF-2026-12-17-HUB-FOCUSED.md` and evidence `runs/macos-arm64/hub-focused-features-2026-12-17/`.
