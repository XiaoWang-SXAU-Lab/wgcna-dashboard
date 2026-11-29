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
