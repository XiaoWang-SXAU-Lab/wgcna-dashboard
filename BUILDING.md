# 本机 Windows / macOS 隔离构建

> `explore/project-copilot` 探索版补充：遵守 `AGENTS.md` 和
> `docs/exploration/HANDOFF.md`。依赖、R 运行环境与探索版成品全部保存在
> 本机非同步目录，不执行下文稳定版旧流程中向相邻 `releases/rsWGCNA-current/`
> 复制成品的步骤。既有目录不自动删除。构建脚本默认位置已在同步盘外，
> 但仍需检查包管理器缓存及环境变量是否另有同步路径覆盖。

探索版项目核心验证（复制源码到本机临时快照，不安装同步目录依赖）：

```powershell
./scripts/test-project-windows.ps1
# 可选：加 -Worker <本机 rs-wgcna-worker.exe 的绝对路径> 运行真实引擎集成
```

```bash
bash scripts/test-project-macos.sh
# 可选：第一个参数为本机 native worker 的绝对路径
```

未指定 worker 时，真实 Rust 集成项明确 SKIP，其余使用测试子进程验证。
实现进度、接口和限制见 `docs/exploration/PROJECT_CONTRACT.md`。

源码共用；依赖、工具链、缓存、内嵌资源和可执行程序按操作系统分开。
不要在同步目录直接运行 `pnpm install` 或 `cargo build`。
`make build` 现已按平台转调下面的隔离构建脚本。
`.gitignore` 只控制 Git，不会阻止同步软件传输这些目录。

## Windows

```powershell
powershell -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1
# 构建后打开原生窗口
powershell -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1 -Launch
# 产品构建：把参考 pack、HMMER、BLAST+ 和 R 一起放进 app 目录
powershell -ExecutionPolicy Bypass -File .\scripts\build-windows.ps1 `
  -PackSource C:\path\to\pack-source `
  -ToolSource C:\path\to\tools-with-hmmer-win-and-blast-win `
  -RSource C:\path\to\R
```

`-PackSource` 目录下应有 release 用的 license-clean pack 子目录
`plant-pfam-jaspar-v1/`（Pfam 39.0 HMM CC0 + 自写植物 TF rules + JASPAR 2024 CC BY 4.0
+ UniProt donors；旧 `plant-jaspar-2024-rbh` 为 PlantTFDB 派生、tainted，bundler 会拒绝打包）。
`-ToolSource` 下应有：
`hmmer-win\{hmmsearch.exe,cygwin1.dll,LICENSE,CYGWIN-LICENSE.txt,cygwin-3.3.3-source.tar.xz}`
和 `blast-win\{blastp.exe,nghttp2.dll,LICENSE,NGHTTP2-LICENSE.txt}`。
Cygwin 源码归档必须与 `cygwin1.dll` 的 3.3.3 版本对应，供 GPL/LGPL 再分发使用。
脚本生成 `packs/`、`tools/`、`tools/manifest.json`、`THIRD_PARTY_NOTICES.md`；
`build-info.json` 记录清单和声明的 SHA-256。随后把 app 目录内容覆盖到
`dist-windows`（保留 `R/`），运行 `ISCC.exe packaging\setup.iss`。安装器会把
`packs/`、`tools/`（含 `tools/sources/`）、第三方声明和 `build-info.json` 一起
安装到 `{app}`。app 启动时验证 `tools/manifest.json` 及工具/DLL/许可/源码哈希；
pack 模式启动时 `regutrace pipeline` 再验证 pack manifest/SHA-256。正常用户不需要
设置 `WGCNA_REGUTRACE_PACKS`、`WGCNA_HMMERSEARCH`、`WGCNA_BLASTP`。

GitHub release workflow 通过仓库变量取资产：`RSWGCNA_REFERENCE_PACKS_URL` 指向包含
`plant-pfam-jaspar-v1/` 的 pack-source ZIP；Windows 还需要 `RSWGCNA_WIN_TOOLS_URL`，指向根目录含
`hmmer-win/` 和 `blast-win/` 的 ZIP（含 Cygwin 源码与全部许可证）。未配置时
workflow 会在打包前明确失败，避免产出缺少 pack/tools 的安装器。可用：

```powershell
Compress-Archive -Path .\pack-source\* -DestinationPath .\regutrace-packs.zip
Compress-Archive -Path .\hmmer-win,.\blast-win -DestinationPath .\regutrace-win-tools.zip
```

再把两个 ZIP 放到 workflow 可下载的 HTTPS 位置，并在仓库 Variables 中配置 URL。

需要 Windows GNU Rust 工具链（`rustup toolchain install stable-x86_64-pc-windows-gnu`）、
w64devkit、Go（以 backend/go.mod 为准）、Node 和 pnpm。
默认 GCC 路径为 `%LOCALAPPDATA%\w64devkit\w64devkit\bin`，可用 `-GccBin` 指定。
默认 Rust 源码为相邻 `rs_WGCNA`，可用 `-WorkerSource` 指定。

前端的 `frontend/.npmrc` 使用 `node-linker=hoisted`，避免 pnpm 在无符号链接权限的
Windows 账户下安装依赖时出现 `ERR_PNPM_EPERM`。无需管理员权限或开启开发者模式。
该配置会随前端源码复制到每次全新的隔离快照，因此无需删除同步目录内的旧依赖。
已有依赖目录不会被脚本复用；请直接重新运行上述构建命令。

脚本显式使用 Windows GNU 工具链和 `-C link-self-contained=yes`，让 Rust 使用
自身携带的 CRT/展开支持库；该设置同时覆盖宿主构建脚本，因此不额外传 `--target`。
这解决当前 w64devkit 缺少 `libgcc_eh` 的链接失败，无需改变系统默认 Rust 工具链。

产物及源文件快照在 `%LOCALAPPDATA%\rsWGCNA-build\windows\runs\...\app`。
`%LOCALAPPDATA%\rsWGCNA-build\windows\latest-app.txt` 保存最新成功构建位置。
每次构建使用新快照，包含尚未提交的工作文件；不写回同步源码，也不复用旧的内嵌引擎。
`build-info.json` 记录源码提交和 Windows EXE / 引擎的 SHA-256。

供用户打开的本地版本统一复制到相邻 `releases/rsWGCNA-current/`，后续覆盖更新该目录，
不再为每次 UI 修改新建发布目录。隔离构建快照仍保留在本机缓存，避免同步编译依赖。
固定发布目录必须保留 `R/` 运行环境（含 ComplexHeatmap 等绘图包）。首次准备时从
现有 Windows 发行包复制完整 `R/`；后续仅覆盖 EXE、worker 和构建信息，不删除 `R/`。
只复制编译生成的三个文件会导致 Overview Figure 等 R 图表无法预览。

## macOS

```bash
bash scripts/build-macos.sh
```

需要 Xcode Command Line Tools、Rust stable、Go、Node 和 pnpm。
产物在 `~/Library/Caches/rsWGCNA-build/macos/run-.../app`，
`latest-app.txt` 保存最新成功构建位置。
可用 `WGCNA_WORKER_SOURCE` 和 `WGCNA_BUILD_ROOT` 指定源目录与本机构建根目录。
此脚本只生成本机程序；带 R.framework 的 DMG 由下面的打包步骤生成。

产品打包（在 Mac 实机执行）：

```bash
# 1) 准备 macOS HMMER 3.4 + NCBI BLAST+ 2.17.0+ 及许可证
bash scripts/prepare-macos-regutrace-tools.sh "$HOME/regutrace-mac-tools"

# 2) 准备与 Windows 相同的 license-clean pack 目录（plant-pfam-jaspar-v1；如通过同步盘复制 pack-source）

# 3) 组装 .app，加入 Contents/Resources/{packs,tools}，嵌入 R.framework，签名并生成 DMG
APP_DIR="$(cat "$HOME/Library/Caches/rsWGCNA-build/macos/latest-app.txt")"
WGCNA_PACK_SOURCE="$HOME/pack-source" \
WGCNA_TOOL_SOURCE="$HOME/regutrace-mac-tools" \
WGCNA_R_FRAMEWORK="/Library/Frameworks/R.framework" \
bash scripts/build-macos-package.sh "$APP_DIR"
```

`build-macos-package.sh` 调用 `bundle-regutrace-assets-macos.py` 生成同样的
`tools/manifest.json` schema、pack 元数据和 `THIRD_PARTY_NOTICES.md`；app 在
`Contents/Resources` 下发现 pack/tool，无需 `WGCNA_*` 变量。
打包结果文件名稳定：app 固定为 `rsWGCNA.app`、DMG 固定为 `rsWGCNA.dmg`，
签名清单为 `rsWGCNA-signed-SHA256SUMS.txt`（不带日期/版本后缀，成功打包后替换前一次同名文件，
因此拖进 `/Applications` 永远只是同一个 `rsWGCNA.app`）。`build-info.json` 写入 `Contents/Resources`。
DMG 中的 app 仍是 ad-hoc 签名，未做 Apple 公证。

`build-macos-package.sh` 在 codesign 之后用签名后的文件字节重写
`tools/manifest.json` 的工具 SHA-256（否则 macOS 的 `VerifyBundledTools` 会把
hmmsearch/blastp 判为 `checksum_mismatch` 并拒绝 reference-pack 任务），然后重新校验；
还会在 DMG 旁写 `rsWGCNA-signed-SHA256SUMS.txt`，记录最终签名后的
可执行文件与工具哈希。`build-info.json` 的 `exe_sha256` 是首次封签后的值，由于该文件
写入后需要再次封签，最终签名后的主程序 hash 以上述 SHA256SUMS 为准。

**验证状态（2026-11-16）**：Windows 已完成干净安装和浏览器流程验收；macOS
打包脚本已写好并通过 shell/Python 语法检查，但尚未在 Mac 实机运行、签名验证或
安装 DMG。需要在 Mac 上执行上述三步并完成 `plant-pfam-jaspar-v1` pack 流程后才能标记通过。

GitHub macOS job 使用 `RSWGCNA_REFERENCE_PACKS_URL` 下载 `plant-pfam-jaspar-v1` pack，随后运行
`prepare-macos-regutrace-tools.sh` 和 `build-macos-package.sh`；未配置 pack URL
时会在打包前明确失败。

## 绘图与同步

本地程序仍需要 R 及绘图包。可设置 `WGCNA_RSCRIPT` 指向本机 `Rscript`，
或按现有发布布局把 R 放在程序旁；单独构建 EXE 不会自动安装 R。

同步软件应排除 `.git/`、`node_modules/`、`target/`、`dist/`、
`backend/internal/web/dist/` 和本机临时产物。
源码、锁文件和脚本可以同步；Git 历史更适合通过远端 push/pull 传递。
当前脚本已将新产物移出同步盘，但不自动修改同步客户端规则或删除历史文件。
如需要共享成品，请分别使用 `windows-x64/`、`macos-arm64/` 等目录。

GitHub Actions 两个平台运行在独立 runner，其现有构建互不覆盖。

## Report 面板

报告会在独立临时快照中自动准备全部模块详情，不要求交互流程先生成
`step5_detail_all.json`，也不修改当前模块选择、任务参数或进度。
生成完成后可直接在 Report 面板内阅读；最近一次成功报告的位置保存在任务的
`report-latest.json`，重新进入或重启后可以恢复。

报告不再包含全局总览网络。常规图表（样本树、软阈值、基因树、模块性状、
GS/MM、单模块表达、富集、建议K和Hub网络）使用离线 ECharts；
只有模块与聚类的综合三联热图使用 ComplexHeatmap。
Hub 网络可缩放、拖动、搜索和悬停查看邻居；每图可导出 PNG。
单模块表达图明确显示 |MM| 最高的150个基因，完整数据仍在 detail.json。
所有表达热图按 `sample_id` 直接升序排列（普通字符串排序），不使用
sample_info 的材料/时间优先级；即使缺少 metadata 也保持相同顺序。
数值列、ME曲线和注释与样本标签一起移动，ComplexHeatmap 不再按元数据切分重排列。
`report/report-charts.js` 与数据一同导出，无需 CDN 或在线后台，
保留整个报告目录即可用 `file://` 离线阅读。报告设置见
`result/00_provenance/report-settings.json`。
没有生成的图不会显示破图；执行问题列在面板及 `export-warnings.json`。

已有输出项目目录不会被覆盖。每次生成请使用新的项目名。
可用 `/report?job=<任务ID>` 重开该任务的报告面板；本机启动时可设置
`WGCNA_START_PATH=/report?job=<任务ID>`，直接进入该面板。
