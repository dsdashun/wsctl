---
id: "0002"
title: 采用编译期内置标准 Layer 插件架构支持多形态仓库文档治理
summary: 通过 .ws.yaml 显式装配内置标准 Layer（specs/adr/runbooks/plans/archive）与 Core 跨层引擎解耦仓库形态，保持存量 modules 知识仓 100% 兼容，否决 mode 硬二分法、运行时动态插件与重写旧模块三种备选
doc_type: adr
decision_status: accepted
date: 2026-12-12
supersedes: []
superseded_by: ""
based_on:
  - docs/specs/01-architecture-and-contract.md
---

# ADR-0002：采用编译期内置标准 Layer 插件架构支持多形态仓库文档治理

## 一 背景与问题

`wsctl` v1 面向知识/团队管理工作区（如 `data-platform-workspace`）设计，通过 8 个布尔 `modules` 开关支撑多方向规划仓与单项目工作区。随着 `wsctl` 需要扩展治理团队的工程代码仓（包括 `wsctl` 自身 3 层文档结构和 `data-agent` 5 层文档结构），既有模型暴露出三处结构性约束：

1. **扫描边界与写作假设强绑定知识工作区**：`doc.schema.json` 强制要求 `next_review` 与 `change_note`，校验器全仓扫描未分类 `.md` 并硬性检查 150 行上限与文末 `## 变更记录` 表格。直接套用到工程代码仓会误伤 `packages/`、`demo/`、`testdata/` 等目录，并对不需要时间复核与手工变更表的技术 Spec 产生纯摩擦。
2. **目录挂载与实体映射写死**：既有 `decisions` 固定扫描根级 `decisions/` 与 `portfolio/*/design/adr/` 且强制 `scope` 字段，`archive` 固定扫描根级 `archive/` 且强制墓碑首行与 `archived_on`，无法直接适配代码仓通用的 `docs/{specs,adr,runbooks,plans,archive}` 分层布局。
3. **简单的二元模式开关难以演进**：若仅在 `.ws.yaml` 中增加 `workspace.mode: workspace | repo` 并在 `loader`/`validator`/`renderer`/`cli` 四处写 `if mode == "repo"` 分支，一旦出现跨形态组合仓（例如代码仓同时启用 `specs + adr + plans` 与 `issues` 追踪技术债，或未来接入其他标准文档层），二分法会立刻演变为分支膨胀与架构僵化。

## 二 决策结论

1. **引入编译期内置标准 Layer 插件架构（`internal/layer`）**：
   - 将文档分层能力抽象为统一的 `layer.Layer` Go 接口，由编译期注册表（`Registry`）管理内置标准 Layer 实现。
   - 第一批内置 5 个标准文档 Layer：`specs`（默认 `docs/specs`）、`adr`（默认 `docs/adr`）、`runbooks`（默认 `docs/runbooks`）、`plans`（默认 `docs/plans`）、`archive`（默认 `docs/archive`）。每个 Layer 内聚封装：默认路径与角色（`active | record | historical`）、内置 Draft 2020-12 JSON Schema（`repo-doc` / `repo-adr` / `repo-plan` / `repo-archive`）、单层加载与层内不变量校验、视图区块贡献与专属子命令绑定。
   - `.ws.yaml` 保持 `schema_version: 1` 不变，新增可选顶层列表 `layers:` 声明当前仓库装配的 Layer 清单（支持可选覆盖 `path` 与 `title`），搭配 `min_cli_version: "0.2.0"` 阻断旧版 CLI 误读。
2. **明确 Core 与 Layer 的正交职责边界**：
   - **Core** 负责寻根、配置冲突与版本门禁、受控文件边界计算（仅扫描已挂载 Layer 目录 + `governance.required_docs` / `extra_docs` + 公共 `docs_root` 孤立检查 + 软链去重）、以及所有跨层通用校验：Markdown 相对链接有效性、`active` 层禁链 `historical` 层、基于各 Layer 暴露元数据统一执行的 `based_on` 单向 DAG 校验与活跃计划契约漂移检测（`WS-DRIFT-001`）、全平台本机绝对路径拦截（`WS-PATH-001`）、禁止手写索引表表格链接检测（`WS-PATH-002`）以及通用基础命令（`check` / `index` / `status` / `export` / `schema` / `init` / `version`）。
   - **Layer** 绝不互相导入，也不下沉跨层逻辑；只负责单层加载、层内不变量与向 Core 提供标准化文档元数据与视图区块。
3. **统一全局写作规则开关与命令面**：
   - 新增 `rules.require_changelog`（存在 `layers:` 时默认 `false`，传统 `modules:` 仓默认 `true`）与 `rules.line_limit: 0`（存在 `layers:` 时默认 `0` 表示不限行，传统仓默认 `150`），让写作约束显式由配置决定而非靠模式猜测。
   - 专属子命令与 Layer 绑定：挂载 `adr` Layer 激活 `wsctl adr` 并与既有 `wsctl decisions` 互通；挂载 `plans` Layer 激活 `wsctl plans [--all]`；`wsctl index [block|layer]` 统一支持按方向或按层过滤；未挂载对应 Layer 时统一返回退出码 `2`（`WS-CFG-004`）。
   - 新增 `wsctl init --preset repo` 初始化标准代码仓骨架（`preset` 仅为初始化模板，运行时仅识别实际装配的 `layers:` 与 `modules:`）。
4. **渐进兼容存量知识工作区**：
   - 未声明 `layers:` 的存量 `.ws.yaml`（如 `data-platform-workspace` 与 `--preset team|project`）100% 沿用既有 `modules:` 路径，保证 L3 全量对拍零回归；同时允许声明 `layers:` 的仓库按需叠加非冲突既有模块（如 `issues`、`diagrams`），并在配置加载阶段通过 `WS-CFG-005` 拦截冲突组合（如同时挂载 `adr` Layer 与 `modules.decisions: true`，或同时挂载 `archive` Layer 与 `modules.archive: true`）。

## 三 备选方案与否决理由

### 备选 A：通过 `workspace.mode: workspace | repo` 硬二分控制行为

**否决理由**：

1. 将“仓库装配了哪些层”和“开启哪些写作门禁”硬捆绑进枚举值 `mode`，会在 `loader`、`validator`、`renderer`、`cli` 四处产生 `if cfg.Mode == "repo"` 平行分支，新增第三类形态或跨形态混搭时难以扩展。
2. 无法优雅支持按仓裁剪层目录（如某些代码仓将规范置于根目录 `specs/` 而非 `docs/specs/`）。

### 备选 B：支持运行时外部动态插件（Go plugin / WASM / 外部可执行脚本）或用户自定义 Schema DSL

**否决理由**：

1. 违背单二进制、零 CGo 跨平台交付与“不做任意 Schema DSL”的顶层非目标，大幅抬高运维与调试复杂度。
2. 团队跨仓库文档治理的核心价值在于规范统一（Frontmatter 字段、状态机、命名约定一致），而非放任各仓自定义互不兼容的方言。编译期内置标准 Layer 足以在灵活性与一致性之间取得最优平衡。

### 备选 C：一次性推倒重写既有 8 个知识工作区模块全部迁入 `layer.Layer`

**否决理由**：

1. 现有 `portfolio`、`projects`、`team`、`weekly-draft`、`export` 已通过 `data-platform-workspace` 的 13 组 L3 逐行/字节级对拍验收，强行大爆炸重写风险高、周期长，且对当前代码仓治理诉求无直接增量收益。
2. 采用“新标准 Layer 走 `internal/layer` 接口 + 存量 `modules:` 平滑共存并按需叠加”的渐进路线，可在不破坏任何已有对拍的前提下立刻交付价值，后续如需收口老模块也可逐个平滑迁移。

## 四 影响与同步范围

本决策已确认并进入设计收口与分阶段施工，同步覆盖以下文档与工程模块：

- **持久契约**：
  - [docs/specs/01-architecture-and-contract.md](../specs/01-architecture-and-contract.md)：补充 `.ws.yaml` `layers:` 契约、规则开关、Core 与 Layer 边界、5 个标准 Layer 与 4 份 `repo-*` Schema、新增规则码（`WS-CFG-005`、`WS-PLAN-001`、`WS-DRIFT-001`）、`internal/layer` 包边界与 CLI 命令树。
  - [docs/specs/02-acceptance-spec.md](../specs/02-acceptance-spec.md)：补充 Layer 架构 L1–L5 验收矩阵、三仓回归与对拍验收规范（`data-platform-workspace`、`wsctl` 自身、`data-agent`）及故障注入用例。
- **入口与规章**：
  - [AGENTS.md](../../AGENTS.md)：更新包依赖边界与工程不变量（明确 Core/Layer 单向隔离与无跨 Layer 互引）。
  - [README.md](../../README.md)：更新定位描述与完整命令树。
- **施工计划**：
  - [docs/plans/20261212-builtin-layer-plugin-architecture.md](../plans/20261212-builtin-layer-plugin-architecture.md)：分阶段 TDD 施工路线、文件改动清单与五层验收方案。
- **第三方依赖与兼容性**：不新增任何第三方运行时依赖（保持 `cobra`、`yaml.v3`、`jsonschema/v6` 三个）；存量 `team`/`project` 工作区零配置变更、零行为回归。

### 初始化与导出落盘

代码仓预设可在已有目录运行。初始化先检查同名文件冲突，再写入模板，最后发布 `.ws.yaml`，以避免覆盖已有治理页或过早启用未写完的骨架。初始化与静态视图导出均使用受限目标目录下的同目录临时文件逐个原子替换，以限制符号链接越界并避免半写文件。


### 评审后的代码仓边界

`WS-PATH-001` 在 Layer 仓只报告实名用户名路径和宿主盘符挂载路径。REST 路由的大小写有区分，通用 `~/` 与 `/tmp/` 路径是运行手册的合法写法。知识仓继续采用原检测口径，以维持对拍兼容。

Core 以注册表中的角色执行归档隔离。可解析的文档即使存在字段诊断，也保留能解包的字段供统计、依赖检查和 ADR 取代链使用，避免一处拼写错误使取代链断裂误报。目录遍历跳过隐藏子目录，ADR 导出跟随配置的挂载路径。
