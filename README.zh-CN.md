<p align="center"><img src="frontend/public/rsWGCNA_icon.png" alt="rsWGCNA logo" width="180"></p>

# rsWGCNA Dashboard

**开箱即用的加权基因共表达网络分析（WGCNA）Web dashboard：Go 后端 + Vue 3 前端 + Rust worker。**

[![English](https://img.shields.io/badge/English-README-blue.svg)](README.md)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8.svg)](https://go.dev)
[![Vue](https://img.shields.io/badge/Vue-3-42b883.svg)](https://vuejs.org)
[![Rust worker](https://img.shields.io/badge/Rust-worker-rs--wgcna-orange.svg)](https://github.com/XiaoWang-SXAU-Lab/rs-wgcna)
[![部署](https://img.shields.io/badge/部署-sidecar%20安装包-lightgrey.svg)](#构建)

> [`rs-wgcna`](https://github.com/XiaoWang-SXAU-Lab/rs-wgcna) 的图形界面：上传数据、调参，生成交互图表和结果表格，无需使用命令行。部分绘图需要随发行包提供的 R 运行环境。

> **探索分支说明：** 当前分支（`explore/project-copilot`）包含尚未发布的
> 项目工作区、候选优先级和离线证据解读。最新带标签的稳定版是
> **v0.6.0**；生产安装包请使用 Releases 页面。

---

## 下载 / 安装

预编译的桌面安装包发布在
[Releases](https://github.com/XiaoWang-SXAU-Lab/wgcna-dashboard/releases) 页面，
自带 R 运行时，无需另外安装 R。安装包也内置 ReguTrace 参考 pack、HMMER 和
NCBI BLAST+；参考 pack 模式只需基因组、GFF3 和蛋白 FASTA，用户无需安装工具或设置
`WGCNA_*` 路径变量。

- **Windows** — `rsWGCNA-setup-0.6.0.exe`：标准 Inno Setup 安装器，无需管理员
  权限，安装到 `%LOCALAPPDATA%\rsWGCNA`，创建开始菜单 / 桌面快捷方式，自带卸载程序。
  窗口使用 Win10/11 内置的 WebView2。
- **macOS（Apple Silicon）** — `rsWGCNA-0.6.0.dmg`：打开镜像，把 `rsWGCNA.app`
  拖进“应用程序”。应用做了临时签名但未做 Apple 公证，首次打开若被 Gatekeeper 拦截，可右键（或
  Control 点击）应用选择“打开”，或在终端执行
  `xattr -cr /Applications/rsWGCNA.app` 后再双击。

从源码构建见下文[构建](#构建)。

## 代码签名政策

Windows 发布包已向 [SignPath Foundation](https://signpath.org/) 申请代码签名，
目前等待审核。计划中的发布流程见[代码签名政策](CODE_SIGNING_POLICY.md)。
macOS 构建使用 ad-hoc 签名，未经 Apple 公证。

---

## 概览

`rsWGCNA Dashboard` 是一个 **B/S（浏览器/服务器）应用**，把纯 Rust 的
[`rs-wgcna`](https://github.com/XiaoWang-SXAU-Lab/rs-wgcna) 内核包进友好的 Web
界面。前端资源内嵌在**一个 Go 可执行文件**中；Rust worker 和 ReguTrace
扫描器作为 **sidecar 可执行文件**安装在主程序旁边（运行时不再从主程序释放到临时目录）。

| 层 | 技术 |
|---|---|
| 前端 | Vue 3 + Vite + ECharts + AG Grid + Bootstrap + Pinia + Vue Router |
| 后端 | Go（REST API + 作业调度 + 文件管理 + AI 领航员） |
| 计算 | Rust worker（`rs-wgcna-worker`）——rs-wgcna 内核 |

---

## 功能

- **项目工作区 + 分步管线**：新建/打开/最近项目、可追溯的草稿与结果、项目级
  问题卡、每步执行 provenance；分析路径为导入质检 → 清洗过滤 → 软阈值 β →
  网络与模块 → 模块-性状 → 模块深入 → 候选优先级 → 报告。
- **运行进度与时间预估**：进度浮层对每一步显示已用时间；网络步骤额外给出剩余时间范围，先用参考机器的实测值，再用本浏览器已完成的运行自动校准（记录在本地）。超过预估时会明确提示，不会卡住不动。预估只是参考，不影响任何计算。
- **两种模式**：
  - *step-by-step*——分步运行；改某步参数只重算该步及其下游（脏级联），结果缓存复用。
- **候选优先级 / 证据**：对固定完整模块做 bootstrap，按模块内 kWithin 排名稳定性
  排序；输出有效/无效轮次、midrank/P05/P95、top-K 频率、带注释的候选表，并对
  `g²×B` 工程预算做明确保护。离线证据解读仅从服务器当前原子 evidence envelope
  重建，不需要在线模型。这些是连接稳定性描述，不是概率、性状关联或因果 hub。
- **交互式可视化**：ECharts 树状图（模块上色样本树）、模块-性状热图、GS/MM 散点、
  AG Grid 基因表；每个图都可缩放、换色、下载 PNG/SVG。
  如需查看已选连接对样本重采样的敏感程度，可在模块解析的网络下方展开
  **边稳定性（可选）**，查看有效重复中超过 TOM 阈值的比例。
- **ReguTrace TF–target prior**：全量证据支持 SQLite/TSV/CSV/gzip/JSONL 导出；
  Data Import 可选上传 prior；Module Explorer 增加“上游 TF”面板。ReguTrace
  toolkit 仍独立于 WGCNA 项目执行。
- **可发表级绘图**：SFT 与树状图导出 PDF/SVG。
- **AI 领航员**：多厂商 LLM（OpenAI 兼容）+ 本地向量 RAG + 加密 API key +
  流式富文本问答 + 一键错误诊断。
- **数据类型与归一化**：FPKM/TPM（`log10(x+1)`）、raw count（`vst (DESeq2)`，
  纯 Rust）、峰面积（`log10(x)`）、蛋白丰度（`log2(x)`）；支持 TSV/CSV/XLSX。
  低表达过滤使用 **0–1 样本比例滑条**（`0` = 关闭）；旧百分比草稿会自动迁移。
- **i18n**：English / 中文 切换。

---

## 架构

```
Web 前端 (Vue3 + ECharts + AG Grid)
   │ HTTP / SSE
Go 后端 (API + 作业调度 + 文件 + AI 领航员)
   │ spawn + 进度/文件
Rust worker (rs-wgcna-worker --job-dir --step)
```

后端在 `WGCNA_JOBS_DIR` 下管理作业，通过 SSE 推送进度，并按步调用 sidecar
`rs-wgcna-worker`。AI 领航员基于本地向量索引回答代码库与 WGCNA 原理相关问题。

---

## 演示数据

内置演示数据为甘蓝型油菜 Darmor 田间单株叶片表达与产量相关表型（De Meyer et al.,
PLoS Comput Biol 2023，doi:10.1371/journal.pcbi.1011161）。共 60 株，76,808 个
基因，54 个数值性状（已去掉比例型性状；排除了 01C 和 04G）。表达值为论文 S1 Data
中经批次校正的 rlog 矩阵；注释基于 Darmor-bzh v5，由 UniProt 与拟南芥 DIAMOND 比对
生成，约 40% 的基因有功能描述。

加载演示数据后，过滤步骤会自动设为 `normalized_count`，标准化为 `raw`，即 rlog
值直接使用。修改这些设置需要重新运行过滤步骤。

分析结果与生成它的 worker 程序绑定。重新编译 worker 后，用旧引擎运行的步骤会被标记为
过期，需要重新运行。

## 目录

```
wgcna-dashboard/
├── backend/             # Go 后端（api / job / ai / plot / web / worker）
│   └── internal/...
├── frontend/            # Vue 3 前端
│   └── src/views, components, stores, utils
├── schemas/             # JSON 契约（参数 / 管线 / 结果）
├── NEWS.md              # 更新日志
└── Makefile             # 构建任务
```

---

## 构建

Windows 与 macOS 使用各自的本机构建目录，避免同步依赖和引擎时相互覆盖。
完整环境及输出位置见 [BUILDING.md](BUILDING.md)。需要 Node、pnpm、Go（版本以 `backend/go.mod` 为准）和 Rust。

```bash
# macOS：在同步盘外构建（前端内嵌，worker/ReguTrace 作为 sidecar 输出）
bash scripts/build-macos.sh
```

Windows（PowerShell）：

```powershell
.\scripts\build-windows.ps1 -Launch
```

---

## 路线图

- [x] 分步 WGCNA 分析流程与交互式结果探索
- [x] 带 per-step provenance 与过期结果检测的项目工作区
- [x] 候选优先级稳定性排序、带注释表格与离线证据解读
- [x] AI 领航员（LLM + RAG + 错误诊断）
- [x] raw count 的 vst 归一化（纯 Rust）
- [ ] 注释一致性 / TF–target 先验层（设计阶段；尚不作为已验证的方向性结论）
- ~~去掉 R 绘图依赖（原生 Rust/SVG 图），实现完全自包含、无 R 的 DMG/EXE 打包~~
  部分绘图仍依赖 R 的 **ggplot2**、**ComplexHeatmap** 和 **circlize**；桌面发行包保留 R 运行环境，常规交互报告图表使用 ECharts。
- [x] 桌面打包（macOS `.dmg` / Windows `.exe`）

---

## 贡献者

- [**Shawn Wang**](https://github.com/ShawnWx2019) — 设计与实现
- [**DeepSeek**](https://github.com/deepseek-ai) — AI 协同开发

## License

[MIT](LICENSE) © 2026 Shawn Wang (Xiao Wang-SXAU-Lab) and contributors


### 植物 ReguTrace 流程

上传基因组 FASTA、GFF3、CDS 或蛋白 FASTA 及基因注释表。ReguTrace 自动鉴定本地 TF，在同家族内找双向最佳蛋白匹配，转移 JASPAR 代表 motif，再扫描启动子。结果页展示全量 TF 家族统计、可搜索的 TF 目录、带注释的 TF–target 关系、基因结构、蛋白结构域和启动子结合位点。参见[技术路线与 HF1 验收](docs/REGUTRACE-PLANT-WORKFLOW.md)及[更新记录](NEWS.md)。
