---
id: "0003"
title: 采用上下文感知动态菜单与五层统一只读子命令重构 CLI 命令面（v0.3）
summary: 按当前仓库 .ws.yaml 预探测结果将 CLI 分为核心、已挂载领域、工具三组并隐藏未启用命令（保留 WS-CFG-004 退出码 2），由 Layer 声明式暴露 CommandSpec 统一装配 specs/adr/runbooks/plans/archive 的 list 与 show 只读子命令
doc_type: adr
decision_status: accepted
date: 2026-12-14
supersedes: []
superseded_by: ""
based_on:
  - docs/specs/01-architecture-and-contract.md
  - docs/adr/0002-builtin-layer-plugin-architecture.md
---

# ADR-0003：采用上下文感知动态菜单与五层统一只读子命令重构 CLI 命令面（v0.3）

## 一 背景与问题

[ADR-0002](0002-builtin-layer-plugin-architecture.md) 确立了编译期内置标准 Layer 插件架构，完成了 `config -> schema -> layer -> loader -> validator -> renderer` 的引擎解耦，但 `v0.2` 在 CLI 命令面存在两处明显违背用户直觉的设计残留：

1. **命令菜单静态全量注册，与当前仓库装配严重脱节**：`internal/cli/root.go` 在读取 `.ws.yaml` 前就将全部 15 个子命令一次性注册到根命令。在仅装配 `specs/adr/runbooks/plans/archive` 的工程代码仓运行 `wsctl --help`，仍会看到满屏的 `issue`、`team`、`overview`、`milestones`、`engagements`、`weekly-draft`（调用后又报 `WS-CFG-004` 不可用），而真正挂载的 `adr` 反而藏在 `decisions` 的别名里，在帮助菜单中不可见。
2. **五层标准 Layer 交互尺度不对称，缺少统一领域查询入口**：`v0.2` 只为 `adr`（依附 `decisions`）与 `plans` 提供了只读命令，`specs`、`runbooks`、`archive` 没有任何独立子命令，只能通过 `wsctl index <layer>` 间接查看全量表格，既无法按状态或关键词筛选，也无法直接检视单篇文档的元数据与 `based_on` / 被引用关系。

同时，良好的 CLI 体验并不等于机械地把目录名 1:1 映射为子命令：跨层全景视图（`index`、`status`、`check`、`export`）回答的是仓库级全局问题，必须与单层领域视图形成清晰、直观的分工。

## 二 决策结论

1. **建立三组正交的 CLI 命令分类与上下文感知动态菜单**：
   - 在 `cli.Execute()` 装配 Cobra 根命令前，增加**非致命配置预探测**（优先识别命令行中的 `--root <dir>` / `--root=<dir>`，未传时从当前工作目录向上寻根读取 `.ws.yaml`）。
   - 使用 Cobra Command Groups 将可见命令固定分为三组：
     1. **工作区通用命令（`core`）**：`check`、`index`、`status`、`export`——面向全仓的跨层门禁、地图、健康态势与仓外导出，不对应单一目录，始终按仓库形态自适应输出。
     2. **当前仓库领域命令（`domain`）**：仅展示当前 `.ws.yaml` 实际挂载的 Layer 命令（`specs`、`adr`、`runbooks`、`plans`、`archive`）与实际启用的模块命令（`overview`、`milestones`、`engagements`、`team`、`decisions`、`weekly-draft`、`issue`）。其中 `layers` 仓挂载 `adr` 时主显 `adr`、`decisions` 退为隐藏兼容别名；传统知识仓开启 `modules.decisions` 时主显 `decisions`、`adr` 退为隐藏兼容别名；`layers` 仓叠加 `modules.issues: true` 时自动显现 `issue`。
     3. **初始化与工具命令（`tooling`）**：`init`、`schema`、`version`。
   - **未启用命令采用 `Hidden: true` 而非移除注册**：`--help` 与 shell 补全完全屏蔽无关命令，使帮助菜单高度贴合当前仓库；当脚本或用户显式调用未启用命令时，仍命中既有的 `WS-CFG-004` 诊断与退出码 `2`，确保明确引导且 100% 兼容现有契约。
   - **无 `.ws.yaml` 或配置损坏时优雅降级**：运行 `wsctl --help` 永不因找不到或解析失败 `.ws.yaml` 而报错，自动只展示 `core` + `tooling` 两组并附一句引导提示；真正执行业务命令时仍照常触发 `WS-CFG-000` ~ `005`（退出码 `2`）。
2. **由 `layer.Layer` 声明式提供 `CommandSpec`，统一 5 个标准 Layer 的只读子命令尺度**：
   - 在 `internal/layer` 新增纯数据结构 `CommandSpec`（不引入 `cobra` 依赖，维持 `layer` 对 `cli` 的零反向依赖），声明该层的命令名、简述、合法状态枚举、默认状态筛选集与单篇解析特征（ADR 4 位编号前缀、Plan 8 位日期前缀）。
   - `internal/cli` 通过统一构造器为每个内置标准 Layer 生成完全一致的只读子命令面：
     - **`wsctl <layer>` / `wsctl <layer> list`**：支持统一标志 `--status <s1,s2>`（非法状态报退出码 `2`）、`--all`（展开默认过滤的历史/收口态）、`--q <keyword>`（标题/路径/摘要大小写不敏感子串过滤）与 `--format md|json`（结构化 JSON 列表）。无参调用等价于 `list`，保持最短操作路径。
     - **`wsctl <layer> show <target>`**：支持精确相对路径、文件名/去后缀 slug、ADR 短编号（如 `2`/`0002`/`ADR-0002`）及唯一前缀匹配（歧义或未命中报退出码 `2` 并列出候选）；输出文档元数据卡片、上游 `based_on`、**实时反算的下游 `referenced_by`**、ADR 取代链/Plan 漂移提示与正文（支持 `--meta-only` 与 `--format json`）。
3. **本阶段（v0.3）严格聚焦只读体验收口，暂不引入 Layer 写命令**：
   - 保持设计简洁，`specs`/`adr`/`runbooks`/`plans`/`archive` 本轮不新增 `new`/`close`/`supersede`/`archive move` 等变更命令；待动态菜单与统一只读子命令在多仓稳定使用后，再按实际高频痛点评估后续版本是否扩展写能力。

## 三 备选方案与否决理由

### 备选 A：保持静态全量 `--help`，仅靠分组标题或文档说明哪些命令在代码仓不可用

**否决理由**：

1. 开发者与 Coding Agent 第一次在工程代码仓运行 `wsctl --help` 时，仍需自行甄别并忽略一半报错命令，认知噪音高，且与“按 `.ws.yaml` 装配插件”的核心心智矛盾。

### 备选 B：彻底移除未挂载命令的 Cobra 注册（而非 `Hidden: true`）

**否决理由**：

1. 用户在代码仓误敲 `wsctl issue` 或 `wsctl team` 时，Cobra 只会打印 `unknown command "issue"`，无法给出 `WS-CFG-004` 与开启 `.ws.yaml` 对应模块/Layer 的精准引导，且会破坏既有 L2/L4 禁用拦截契约。

### 备选 C：让 `internal/layer` 直接构造并返回 `*cobra.Command`

**否决理由**：

1. 会把 `cobra` 与渲染/执行上下文拉入 `internal/layer`，打破 [架构设计与契约规范 §4.2](../specs/01-architecture-and-contract.md#42-四层单向依赖约束) 确立的单向依赖边界，也会使 `layer` 单元测试耦合 CLI 框架。由 `layer` 暴露纯声明式 `CommandSpec`、由 `cli` 统一装配是更干净的解耦方式。

### 备选 D：按目录 1:1 拆分所有命令并移除 `index` 等跨层命令

**否决理由**：

1. 用户进入仓库时的首要诉求通常是跨层全景导航（`wsctl index`）、全仓健康聚焦（`wsctl status`）与门禁检查（`wsctl check`），这些能力天然横跨入口页、多个 Layer 与叠加模块，无法被单个目录子命令替代。跨层全局命令与单层领域命令应正交共存，而非互相取代。

## 四 影响与同步范围

- **持久契约**：
  - [docs/specs/01-architecture-and-contract.md](../specs/01-architecture-and-contract.md)：补充 `layer.CommandSpec` 包契约、§5 三组动态菜单装配规则、跨层与单层命令分工表，以及 5 个标准 Layer 统一只读子命令（`list`/`show`、筛选标志、JSON 结构与 `adr`/`decisions` 主从规则）。
  - [docs/specs/02-acceptance-spec.md](../specs/02-acceptance-spec.md)：扩充 L1/L2/L3/L4 对动态菜单多场景验证（含无 `.ws.yaml`、损坏 `.ws.yaml`、`--root` 预探测、隐藏命令退码 `2`）及 5 层统一 `list`/`show` 验收矩阵。
- **入口文档**：
  - [README.md](../../README.md)：同步三组命令结构与 v0.3 演进说明。
- **施工计划**：
  - [docs/plans/20261214-context-aware-cli-and-unified-layer-commands.md](../plans/20261214-context-aware-cli-and-unified-layer-commands.md)：分阶段 TDD 施工与五层验收方案。
- **兼容性与依赖**：
  - 不新增任何第三方依赖（保持 `cobra`、`yaml.v3`、`jsonschema/v6`）。
  - 存量 `.ws.yaml` 零配置变更，`schema_version` 保持 `1`；既有 `make parity` 13 组对拍、`wsctl adr`/`wsctl decisions`/`wsctl plans [--all]`、`wsctl index [target]` 与 `WS-CFG-004` 退出码契约 100% 向后兼容。
