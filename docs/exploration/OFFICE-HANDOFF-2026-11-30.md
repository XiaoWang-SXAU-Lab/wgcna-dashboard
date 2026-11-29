# 办公室接续交接 — 2026-11-30

## 源码基线

- dashboard：`explore/project-copilot`，功能提交 `24a149127b3c285e3ac770b3a4170a54554f645d`；本交接文档随后另有 docs 提交，接手时使用该分支最新 HEAD。
- ReguTrace：`main`，`d1fb27fc8c2fd2cdab460ffecf742b230d353bd0`。此次推送包含父提交 `11cc7a3`（此前未推送的 opt-in Markov-1），未改变 dashboard empirical 零阶默认。
- rs_WGCNA：`explore/project-copilot`，`10ae0be0831031573e603df3b55d36b92a8db36a`，未改、与 origin 一致。
- 用户已明确授权提交与推送；不切分支、不合并、不打 tag、不发布安装器。最终推送结果与 HEAD 以同步盘 STATE 顶部为准。
- dashboard 唯一应保留的未跟踪文件：`frontend/_tmp_16_1fc2eb270591a453a55282bbed919652`，既有遗留、未提交、未删除；其余本轮源码均已入提交。

## 已完成与验证边界

ReguTrace 单页改版、折叠原始靶标计数、按当前策略与 ≥2 非重叠位点显示候选；DB 导出默认 filtered、可选 all，保留 schema v3，记录 admission provenance。旧 DB 不自动转换，旧任务仅驻内存，不能凭磁盘目录存在判断可恢复；需要应用新门槛时使用新版重新运行并导出。

Module Explorer 新增候选 TF 面板：背景 U=当前建网基因∩已扫描启动子，模块 M=当前模块∩U；单侧 Fisher、BH 含背景有命中但模块零命中的 TF，先校正再显示筛选。按 FDR/倍数排序；默认 FDR≤0.05 且倍数>1。映射证据、共享已选 PWM 组、建网保留与有效 module_trait 的 signed kME 分开展示。旧库无扫描背景时仅给计数，缺失/过期表达证据不写成零。拒绝过期网络和查询期间 prior/执行变化。

准确方法及边界见 [REGUTRACE-MODULE-PRIOR.md](REGUTRACE-MODULE-PRIOR.md)。这是探索性候选分析，不是因果推断；未控制启动子长度/组成和共享 motif 依赖，不将相关符号解释为激活抑制。

验证已完成：Rust workspace 144 tests；Go ReguTrace/API（设置真实新 sidecar，含导入、服务器推导背景、kME/缺失 TF、过期结果拒绝）；vue-tsc/Vite；diff --check；合成 DB validate-db、实际 HTTP 项目导入/查询、浏览器证据筛选/模块切换/完整表展开，console error/warn 空。合成例子 fold=10、FDR=0.005263、kME=0.8，仅作软件验收。

既有 manager E2E fixture 原先隐含 uniform，但产品默认已 empirical，导致真实二进制测试计数变化；该 fixture 现显式固定 uniform，未修改产品默认。保留既有 bundle-size 提示。rustfmt 组件不可用，未声称完成 rustfmt 检查。

**未验证**：真实 HF1 新门槛大库导出/导入及模块结果、Mac 构建/原生 GUI、本轮生物学准确率。未生成安装器、未签名或公开发布。

## 办公室第一步

1. 先读同步盘 AGENTS、STATE、docs/BUILD-RELEASE-HANDOFF，再读本文件和 BUILDING.md。确认家里不再运行 AI 写入会话。
2. 在本机 `~/Bio-info-PRJ` 核对三仓库 `git status --short --branch`、HEAD 与当前分支。已有本地改动或分支不符时保留并核对，不自动覆盖/切换/合并。
3. 源码只从 GitHub 获取。分支正确且工作树干净时，可执行：

```bash
git -C ~/Bio-info-PRJ/wgcna-dashboard fetch origin
git -C ~/Bio-info-PRJ/wgcna-dashboard pull --ff-only origin explore/project-copilot
git -C ~/Bio-info-PRJ/regutrace fetch origin
git -C ~/Bio-info-PRJ/regutrace pull --ff-only origin main
git -C ~/Bio-info-PRJ/rs_WGCNA fetch origin
git -C ~/Bio-info-PRJ/rs_WGCNA pull --ff-only origin explore/project-copilot
```

4. 核对 ReguTrace 为 d1fb27f，dashboard 包含 24a1491 与本交接 docs 提交。依赖、缓存、R 和构建均放该机器本地，禁止从同步盘或 Windows 包借运行时。按 BUILDING.md 在 Mac 本机隔离构建，准备 Mac HMMER/BLAST 和 R；不要复用家里 Windows EXE。
5. 优先用新版生成的 HF1 filtered DB 导入真实表达项目：检查有效背景/模块覆盖、广谱 TF 与特异 TF 排名、映射状态与共享 PWM 组、TF 建网保留和 kME、换模块/换 prior/结果过期。全量与 filtered 是两个明确口径，不用小候选数冒充生物学准确率。

## 尚未实现的产品链路

目前候选 TF 表主要给汇总；**TF → 本模块内具体靶基因 → 网络位置/GS/kME 的一键钻取**尚未实现，网络图未叠加 ReguTrace 边，hub-priority 分数也未整合调控证据。此前用户问到这些作用时已明确说明。完成真实数据验收后，优先考虑这条钻取链路，而不是直接再加一个未经验证的综合分数。

## 本机产物与进程

家里 Windows 最新本地预览是 `runs/20261130-005605-25f18c/app`，由相同源码工作文件构建（提交前）；EXE SHA256 `489C93366524C93BE83D43A5B669B2752DAB0B6DDC42EF6FDB6E8510DFB27921`。含四 pack、HMMER/BLAST、R。产物与 QA 项目只在本机，未复制同步盘；精确机器路径、QA目录、进程记录在本机 `_rsWGCNA-local`。

本轮 Go/Vite 开发服务、QA 服务已停止，无构建或扫描运行；用户旧版原生 GUI未强制关闭。换机前用户需退出原生程序/Claude Code，办公室再开始单机写会话。无需同步 Codex/Claude 的私有配置或凭据。
