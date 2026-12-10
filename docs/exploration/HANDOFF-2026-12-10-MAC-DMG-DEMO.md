# 交接 2026-12-10：macOS DMG 与真实表型+转录组 demo 数据

本机：macOS arm64（darwin 27.2.1）。工作区仓库：`~/Bio-info-PRJ/`。同步盘只放文档与清单，不放依赖、产物或数据。

## 1. 仓库状态（推送前核对）

| 仓库 | 分支 | 本次提交 | 远端 HEAD（推送前） |
|---|---|---|---|
| wgcna-dashboard | `explore/project-copilot` | `743d3aa` build(macos): relocate bundled R.framework into app bundle；本文档在其后的 `f94212f` | `559fb23`（推送后为 `f94212f`） |
| regutrace | `main` | `2af4cd9` Add opt-in Phase 6 testability fallback replay（rebase 到 `d1fb27f` 之上） | `d1fb27f` |
| rs_WGCNA（worker） | `explore/project-copilot` | 无改动 | `10ae0be` |

- 本机保留的备份：regutrace 分支 `backup/main-764c2b0`（旧的本地提交，只存在本机）；dashboard 旧文档未提交改动的补丁在 `_rsWGCNA-local/git-backup-20261210/dashboard-uncommitted-docs-091b259.patch`。
- 两个备份不需要推送，确认不用后可以删。
- dashboard 工作树里若仍有既有未跟踪目录 `frontend/_tmp_16_1fc2eb270591a453a55282bbed919652`，保留，不纳入提交（本次 `git status` 未显示它）。

## 2. macOS DMG

- 最新可用包：`~/Library/Caches/rsWGCNA-build/macos/package/rsWGCNA-0.6.0-20261210-171720.dmg`
- SHA-256：`7d196367e7f67186cbbe700e52e299f8e8c8123cca4589e4b7df12e5061637f1`
- **不要使用** `…-171432.dmg`：其中 R 框架因 `R_HOME` 写死在 `/Library/Frameworks` 而无法独立运行。
- 本次修复：`scripts/build-macos-package.sh` 不再 `cp` 后删除 R.framework 根符号链接，改为调用新增的 `scripts/relocate-r-framework-macos.py`，把启动器和 Mach-O 安装名改为相对 app 包的路径。

已验证（本机）：
- `hdiutil verify` 通过；`codesign --verify --deep --strict` 通过（ad-hoc 签名）。
- 内置 R 4.5.1 正常运行，`R.home()` 指向包内；Mach-O 的 `install_name` 已指向包内；启动器中仅剩兜底分支（`if test "${R_HOME_DIR}" = …`）里有 `/Library` 字样，正常路径不走那里。
- 应用实际使用的绘图包全部加载成功：jsonlite、ggplot2、patchwork、circlize、igraph、svglite、ComplexHeatmap。
- 冒烟测试：app 启动，`/api/health` 返回 ok，worker 位于包内。内置 `hmmsearch`（3.4）、`blastp`（2.17.0+）、`regutrace` 可用。

**未验证（必须做，才算"开箱即用"）：**
- 在没有系统 R 的干净 Mac 或新用户账户中安装 DMG 并运行。
- 实际跑一次绘图任务（目前只检查了 R 能加载包）。
- GitHub Actions 的 macOS 任务（`.github/workflows/release.yml`）还没跑过这次改动。它安装的 R 来自 CRAN 的 pkg 安装包，路径布局相同，理论上一致，但未实测。
- 没有做 Apple 公证。首次打开需要右键→打开。

## 3. 浏览器工具（browse）

- browse 0.4.0 已装在 `~/.local/bin/browse`（PATH 已写入 `~/.zshrc`）。
- 已配对的是 **Chrome on Mac**（扩展 0.3.1，profile `e28d9b1d-…`）。
- 夸克里也装了 browse 扩展，但没有配对，所以不会被使用。
- 检查方法：`browse status` 或 `browse pair --list`。
- 注意：一次配对码只能用一次，有效期 10 分钟；之前在 shell 里直接跑 `browse pair` 会因为 `head` 管道或后台而拿不到码，需要 `> file` 重定向后读取。

## 4. 文献检索工具（paper-search-mcp）

- 安装：`~/Bio-info-PRJ/_rsWGCNA-local/tools/paper-search-venv/bin/paper-search`（pip 安装，不在同步盘）。
- OpenAlex API key：保存在 `~/.config/paper-search-mcp/.env`（chmod 600），**不要**写入仓库或同步盘。来源文件是 `07-Tempfiles/OpenAlex.txt`，那个文件本身也含有 key，注意不要同步出去。
- 用法示例：`paper-search search "…" -s openalex,crossref,pubmed,europepmc -n 20`。Europe PMC 偶尔超时，属于上游问题。

## 5. 真实表型 + 转录组 demo 数据：调研结论

目标：已发表、植物（棉花）、有纤维品质/产量表型、有转录组，适合 rsWGCNA 导入。

| 数据集 | 样本规模 | 表型 | 表达量 | 结论 |
|---|---|---|---|---|
| **Nature Genetics 2025**（doi 10.1038/s41588-025-02363-3；PRJNA776409） | 403 个陆地棉材料（胚珠 RNA-seq，ENA 382 个 run） | 补充表 3：每材料 BLUP 值 BW、LP、FL、FS、MIC（2021&22） | **无**。补充材料只有原始 RNA-seq；方法引用 RSEM，但矩阵未公开 | **首选**。需自行定量 |
| Frontiers 2023（doi 10.3389/fpls.2023.1189490；PRJNA821165） | 2 个材料 × 6 个时期 × 3 次重复 | Table_1.xlsx：2 材料 × 4 环境 = 8 行（LP、FL、FS） | 无 | 样本太少，不适合做性状相关 |
| Plants 2024（doi 10.3390/plants13081127；PRJNA1063919） | 2 个株系 × 7 个时期，42 个样本（ENA 公开） | 只有图 1c 里的统计值，补充里没有原始表型 | 无 | 表型不足 |
| CottonGVD（db.genomics.cn/cottonGVD） | 1245 个材料 | `phenotype.fiber.quality.xlsx`：纤维长度/强度/马克隆/伸长率 BLUP（2017–18） | **无**（Readme 只列了基因组、重测序和表型） | 只有表型，ID 与 PRJNA776409 不同（GH0086 vs K001），需要映射 |

ENA 核查（2026-12-10）：PRJNA1063919、PRJNA821165、PRJNA776409 均可查询到 run 列表；PRJNA508480 查询超时；PRJCA014806 是 GSA 号，不能用 ENA 查。

本机下载的文件（不在同步盘，不在仓库中）：
- `~/Bio-info-PRJ/_rsWGCNA-local/demo-data/cotton-NatGenet2025-PRJNA776409/`：MOESM3.xlsx（补充表 1–21）、ena-PRJNA776409.tsv（382 行）、MOESM1/2/4.pdf
- `~/Bio-info-PRJ/_rsWGCNA-local/demo-data/cotton-EZ60-PRJNA821165/`：Table_1–3.xlsx
- `~/Bio-info-PRJ/_rsWGCNA-local/demo-data/cotton-CottonGVD/`：Readme.txt、phenotype.fiber.quality.xlsx

## 6. 下一步（按优先级）

1. **向 Nature Genetics 2025 第一作者索取表达量矩阵**（用户是共同作者）。请求内容：每个样本的 read count 或 RSEM TPM/FPKM 矩阵（胚珠，PRJNA776409），以及材料编号与 ENA run 的对应关系。如果对方能给，可以跳过下面的自行定量。
2. 若要自行定量：挑 40–60 个材料（优先选有完整表型、且 ENA 上组织为胚珠的），用 TM-1 或 ZJU-AD1 参考基因组（需先确认版本与论文一致），用 RSEM 或 Salmon 定量，生成 TPM/count 矩阵，再与 BLUP 表型合并，做成 rsWGCNA 可导入格式。
3. 把 CottonGVD 表型的 ID 映射到 PRJNA776409 的 Genotype_ID（K 编号）。需要确认映射表。
4. 在干净 Mac 上验证 DMG（见第 2 节）；检查 GitHub Actions macOS 任务。

## 7. 未决问题

- ENA 上 PRJNA776409 的组织类型需要核对（论文称胚珠，尚未在 run 元数据中确认）。
- 参考基因组版本需确认（TM-1 或 ZJU-AD1）。
- 是否在 `regutrace/backup/main-764c2b0` 备份分支上保留或删除，由用户决定。

## 8. 授权记录

- 2026-12-10：用户授权提交两个仓库的本地改动并推送（dashboard `743d3aa`、regutrace `2af4cd9`）。worker 无改动，未推送。
