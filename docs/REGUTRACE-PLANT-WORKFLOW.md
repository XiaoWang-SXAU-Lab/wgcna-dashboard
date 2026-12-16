# ReguTrace plant workflow

This document describes the release workflow with the license-clean
`plant-pfam-jaspar-v1` reference pack and the default TF–target relations layer
introduced on 2026-12-17.

1. Read the user's genome FASTA, GFF3, and either CDS or protein FASTA. For CDS,
   translate coding sequences and use the GFF to resolve local gene IDs. The
   dashboard accepts an annotation TSV or eggNOG table and uses it for gene names
   and descriptions.
2. Identify TFs with the bundled `plant-pfam-jaspar-v1` pack: 56 Pfam 39.0 domain
   HMMs (CC0 1.0) and self-authored plant TF family rules
   (`regutrace-plant-pfam-rules-1.0`: 7 groups, 50 subfamily rules, 38 families;
   domain cutoffs are the Pfam gathering thresholds). Keep a complete catalogue
   including genes with no transferred motif and rows whose family remains
   ambiguous. On Darmor v5 this gives 5,510 catalogue TFs (5,508 identified,
   2 ambiguous); 95,530 genes are not classified as TFs.
3. Compare identified TF proteins with the 619 rebuilt UniProt donor proteins
   mapped to JASPAR 2024 CORE plants matrices, in both directions using BLASTP.
   First restrict hit ranking to compatible TF families and collapse local
   isoforms by gene. Require reciprocal best bit scores, amino-acid identity at
   least 35%, at least 60% alignment span on each protein, and E-value at most
   1e-5. Keep exact score ties; tied candidates are flagged and excluded from the
   default policy. These thresholds are implementation defaults. The donor set,
   reference map and family labels are rebuilt from JASPAR 2024 metadata, UniProt
   release 2026_04 and the self-authored Pfam rules; no PlantTFDB/PlantTFHunter/
   TAPscan/Plant-TFClass data or code is used.
4. Transfer the representative matrix of the matched donor and scan the local
   GFF-defined promoters. The default promoter window is **TSS -500/+100**
   (`--promoter-len 500 --downstream 100`), scanned on both strands with the
   empirical promoter-composition null at p ≤ 1e-4. Then calibrate per-motif
   α=0.05 decoy thresholds (20 dinucleotide-preserving decoys, p grid
   `1e-4,1e-5,1e-6`, k grid `1,2`, seed 1). The default pipeline runs this
   thresholds stage for the scanned motifs and fails rather than silently falling
   back to a fixed p-value. Apply each motif's threshold t and independent-site
   requirement k; independent sites are non-overlapping windows (earliest-finish,
   plus/minus strands at the same position counted once). On Darmor v5 the
   resulting best@0.8 background has 415 TFs with targets and 1,019,988 raw
   TF–target pairs (471 strict mappings, 75 tied candidates excluded).
5. Finalize the relation tables once, in `regutrace relations`, rather than
   recomputing filters in the UI: only strict reciprocal whole-protein mappings,
   cluster representatives, `target_fraction ≤ 2%`, and per-TF cap 2,000 for the
   **default** layer; `≤ 10%`, representatives and cap 2,000 for the **extended**
   layer; raw pairs (including broad/overbroad and cluster non-representatives)
   only in the audit **full** layer. `target_fraction` is the number of targets
   divided by the number of scanned promoters (101,040 for Darmor v5).
   - Darmor v5, clean pack, 500+100, α=0.05: default **266 TFs / 242,509 pairs**
     (2 capped TFs), extended **369 / 448,509** (105 capped), full **415 /
     1,019,988**, catalogue **5,510**. Excluded reasons: overbroad 21, broad 103,
     cluster non-representative 25, no target 56, no motif 4,962, ambiguous 2,
     tied 75.
   - The historical internal `plant-jaspar-2024-rbh` pack produced 260 / 237,311
     default pairs on the same window. That pack is tainted (PlantTFDB-derived
     HMMs/rules/donors) and must not be distributed; its numbers are not the
     release baseline.
   - `stat_weight = clamp(log10(t_motif / best_p), 0, 4)` is the edge width;
     `confidence_label = min(mapping_tier, site_tier)` is the edge colour, with
     strict mapping=high, `best_p ≤ t/100` high else medium. The labels are an
     engineering stratification, not an FDR or experimental validation.
6. Report the identified and mapped TF counts, matrices scanned, matrices with a
   passing site, distinct predicted target genes, distinct TF–target pairs,
   broad/overbroad/cluster exclusions, and layer coverage. Module Explorer reads
   the final default table (`tf_target_relations`) by default; extended is an
   explicit, warned layer and is never mixed into default. Raw `pairs` databases
   are rejected as a default prior. The regulatory subgraph uses edge width =
   `stat_weight`, edge colour = `confidence_label`, node size = degree/TF target
   count, and node colour = family/module, with tooltip/table fields taken from
   the same relation record.

The same-family reciprocal best-hit transfer is a method reference to the
published PlantTFDB workflow (see https://pmc.ncbi.nlm.nih.gov/articles/PMC5210657/
and https://planttfdb.gao-lab.org/help_bind_motif.php); no PlantTFDB data, code,
HMMs or rules are bundled or required. The current pack uses only Pfam 39.0
(CC0 1.0), JASPAR 2024 CORE plants (CC BY 4.0), UniProt 2026_04 donor sequences
(CC BY 4.0) and self-authored ReguTrace rules. See the pack `NOTICE.txt`,
`README.md`, `manifest.json` and `provenance/` for attribution and file hashes.

Limitations: 2%, 10% and 2,000 are product thresholds, not biological constants;
overbroad/broad TFs may be genuine broad binders (for example BPC/GAGA or
ERF/GCC-box) and are visible in extended/catalogue rather than silently removed.
Strict RBH only; no DBD calibrated/exploratory or family-level fallback. Pfam
coverage is incomplete (Trihelix, GARP/ARR-B/G2-like, WOX, SAP, HRT-like and
others lack a suitable model). Unmapped TFs are not evidence of no regulation.
All PWM associations are evidence level D computational candidates. The 500+100
thresholds and broad lists are not comparable to the earlier 1 kb runs.
