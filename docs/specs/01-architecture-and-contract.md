---
title: wsctl 架构设计与契约规范
summary: 定义 wsctl 的定位边界、.ws.yaml 配置契约（Schema v1，含标准 Layer 插件装配）、WS-* 校验规则码、Core 与内置 Layer 包边界及上下文感知 CLI 命令契约
doc_type: spec
updated: 2026-12-14
---

# wsctl 架构设计与契约规范

本规范是 `wsctl` 的顶层设计契约与唯一事实源（SSOT）。后续所有 Go 包实现、测试夹具与命令行行为必须与本文件保持一致。

---

## 一 目标、定位与非目标

### 1.1 目标

`wsctl` 起源于将单文件 Python 工作区管理脚本 `tools/ws.py`（约 2,400 行）演进为独立维护的 Go CLI 工具，达成四个目标：

1. **可维护与可调试**：拆分配置、Schema、标准 Layer、加载、校验、渲染、变更职责，消除全局可变状态与无类型 `dict` 魔术字段，提供精确到 `file:line:col` 的错误定位与 `--format json` 机器可读输出。
2. **多形态仓库通用复用**：通过仓库根目录 `.ws.yaml` 装配内置标准 Layer 插件（如 `specs`、`adr`、`runbooks`、`plans`、`archive`）或开关管理模块与枚举字典，同时支撑“团队多方向规划仓”、“单一项目工作区”与“工程代码仓文档治理”，不改代码即可适配异质仓库。
3. **契约防漂移**：通过 `schema_version` 与 `min_cli_version` 双重门禁，避免独立分发二进制后出现 CLI 与工作区 Schema 版本不匹配。
4. **单二进制极简交付**：仅依赖 Go 标准库与三个成熟纯 Go 第三方库（`cobra`、`yaml.v3`、`jsonschema/v6`），零 CGo 静态编译，跨 Linux / macOS / Windows 一致运行。

### 1.2 非目标（明确边界）

1. **不做任意 Schema DSL 与运行时外部插件**：不允许用户在 `.ws.yaml` 中自定义任意实体模型、字段类型公式、自定义视图模板语言，也不加载进程外/动态插件（Go plugin、WASM 或外部钩子脚本）；仓库遵循内置统一的领域模型与标准 Layer 契约，通过装配与开关裁剪能力（详见 [ADR-0002](../adr/0002-builtin-layer-plugin-architecture.md)）。
2. **不引入数据库或常驻守护进程**：纯文本文件（Markdown + YAML）是唯一事实源，CLI 为无状态瞬时执行。
3. **不接管研发细任务排期与特定仓库构建 CI**：`issues` 仅追踪管理级跨周重点事项；特定代码仓的构建补丁/锁文件校验（如 `patches/*.patch`、`pnpm-lock.yaml` 哈希校验）由各仓自身脚本负责，不纳入 `wsctl` 核心。
4. **不保留旧顶层布尔 flag**：统一收口为 Cobra 子命令树（如 `wsctl check`、`wsctl index`），不再兼容 `ws.py` 时期的 `--check`、`--index`、`--status` 等顶层互斥 flag。

---

## 二 `.ws.yaml` 配置契约（Schema v1）

### 2.1 寻根与加载机制

1. 若显式传入 `--root <dir>`，直接将该目录作为工作区根并读取 `<dir>/.ws.yaml`；若目录不存在或缺少 `.ws.yaml`，立即报错退出（退出码 `2`）。
2. 未传 `--root` 时，从当前工作目录逐级向父目录查找 `.ws.yaml`，命中即停；到达文件系统根目录仍未找到时，报 `WS-CFG-000` 并退出（退出码 `2`）。
3. 本契约不依赖当前工作目录在根路径，保证用户在仓库任意子目录下执行 `wsctl` 都能获得一致结果。

### 2.2 版本兼容门禁

`.ws.yaml` 顶层必须声明版本契约：

- `schema_version`（必填整数）：当前唯一支持值为 `1`。`layers:` 装配机制作为 `schema_version: 1` 的向后兼容扩展引入。遇到大于或不支持的值时，直接报 `WS-CFG-001` 并退出（退出码 `2`），拒绝继续执行校验或写操作。
- `min_cli_version`（必填语义化版本字符串，如 `"0.1.0"`；使用 `layers:` 能力的仓库须设为 `"0.2.0"` 或更高）：当前 `wsctl` 二进制版本低于该值时，报 `WS-CFG-002` 提示升级 CLI 并退出（退出码 `2`）；开发期未注入版本标签的 `dev` 构建允许通过 `--allow-dev` 或构建默认规则处理，但正式发布版本必须严格校验。

### 2.3 内置状态机与外置配置的分层原则

划分哪些枚举留在 Go 代码、哪些放进 `.ws.yaml`，遵循公理“本质属性先于样例特征”：

1. **代码内置（本质状态机）**：直接决定“算不算活跃、是否触发告警、能否被引用”的状态枚举固化在代码中，不可通过 `.ws.yaml` 改名或扩展语义：
   - `doc_status`（知识仓文档）：`active | draft | superseded | archived`（活动页可省略，默认 `active`）
   - `repo_doc_status`（代码仓 Layer `status` 字段）：`active | draft | archived`（`specs`/`runbooks` 可省略，默认 `active`；`archive` 必填 `archived`）
   - `plan_status`（阶段施工计划）：`proposed | active | completed | superseded | dropped`（其中 `active` 参与上游契约漂移检测，`completed`/`superseded`/`dropped` 为收口冻结态）
   - `lifecycle`：`active | paused | retired | draft`
   - `decision_status`：`proposed | accepted | superseded | rejected`
   - `issue_status`：`open | in_progress | waiting | blocked | done | dropped`（其中 `done`、`dropped` 为收口态，其余为活跃态）
   - `issue_priority`：`P0 | P1 | P2`（排序权重 `0 < 1 < 2`）
   - `people_status`：`active | transitioning | inactive`
2. **外置配置（`.ws.yaml` 场景特征）**：随团队组织、业务方向和文档约定变化的目录结构、装配层清单、阈值、列表与展示词典全部放进 `.ws.yaml`：
   - `workspace`：`name`（工作区显示名）、`root_scope`（根级作用域标识，如 `team` 或 `project`）、`root_scope_label`（显示标签，如 `团队级` 或 `项目级`）。
   - `layers`（可选有序列表）：声明当前仓库装配的内置标准 Layer 插件清单，每项支持 `id`（必填，如 `specs`、`adr`、`runbooks`、`plans`、`archive`）、`path`（可选，覆盖默认挂载目录）、`title`（可选，覆盖投影标题）。配置顺序即 `wsctl index` 展示顺序。未配置 `layers` 时完全沿用存量 `modules` 知识工作区路径。
   - `modules`：8 个可选管理模块的布尔开关（`archive`、`references`、`decisions`、`issues`、`team`、`portfolio`、`projects`、`diagrams`）。存量知识工作区下 `docs`（基础治理文档与门禁）常驻开启；配置了 `layers` 的仓库可按需叠加非冲突传统模块（如 `issues`、`diagrams`）。
   - `rules`：
     - `require_changelog`（可选布尔）：是否强制检查文末变更记录表。省略时：配置了 `layers` 默认 `false`，传统 `modules` 仓默认 `true`。
     - `line_limit`（可选整数）：活动文档行数告警阈值；`0` 表示关闭行数限制。省略时：配置了 `layers` 默认 `0`，传统 `modules` 仓默认 `150`。
     - `ref_max_kb`（默认 `500`）：参考原文单文件体积告警阈值。
     - `diagram_max_kb`（默认 `500`）：矢量图源单文件体积告警阈值。
     - `people_stale_days`（默认 `180`）：人员条目未更新告警天数。
     - `issue_active_warn_limit`（默认 `40`）：全仓活跃重点事项告警上限。
     - `changelog_heading`（默认 `"## 变更记录"`）：普通文档变更记录章节标题。
     - `tombstone_prefix`（默认 `"> 本页已"`）：归档页正文首行墓碑前缀。
     - `no_frontmatter_globs`：允许省略 frontmatter 的入口/索引 Markdown 路径 glob 列表。配置了 `layers` 时，各已挂载 Layer 目录下的 `README.md` 自动豁免 frontmatter。
     - `forbid_manual_index_globs`：禁止手写文档总表的目录说明页 glob 列表。
     - `forbid_manual_index_headings`（可选字符串列表）：在命中 `forbid_manual_index_globs` 的文件中额外禁止的标题行列表；传统仓默认包含 `"## 当前文档"`。
   - `governance`：`required_docs`（必须存在的治理/入口页路径列表；在 `layers` 仓中作为必备存在性、链接与路径巡检入口，不再强制套用知识仓 `doc` Schema）、`extra_docs`（可选，除 `required_docs` 外需纳入链接与本机绝对路径巡检的仓级 `.md` 路径列表）、`docs_root`（可选，受控分层文档父目录，配置了 `layers` 且存在 `docs/<subpath>` 挂载时默认 `"docs"`，设 `""` 关闭父目录孤立 `.md` 检查）、`scan_dirs`（传统知识仓纳入治理文档扫描的目录列表，如 `["docs"]`）、`index_order`（`wsctl index` 中治理页排序表）。
   - `portfolio`：`blocks`（有序方向 ID 列表，替代旧版硬编码 `BLOCK_ORDER`）。
   - `weekly`：`progress_heading_pattern`（从方向 `status.md` 抽取进展条目的二级标题正则，默认 `^## 一 当前进展`）、`header_note`（周报底稿顶部可选提示语，避免将特定方向名称硬编码进二进制）。
   - `enums`：
     - `roles`：有序 `{id, label}` 列表（列表顺序即角色排序权重 `ROLE_RANK`）。
     - `also_roles`：`{id, label}` 列表（如 `tl-backup -> 技术负责人 B 角`）。
     - `tags`：能力标签白名单字符串列表。
     - `duties`：团队接口职责字符串列表。
     - `health`：方向健康度枚举列表。
     - `milestone_status` 与 `milestone_closed`：里程碑全部状态及收口态子集。
     - `project_types`、`project_status` 与 `project_closed`：客户项目类型、阶段及收口态子集。
     - `source_types`：参考原文 `{id, label}` 列表。

### 2.4 模块依赖、标准 Layer 插件契约与冲突矩阵

#### A. 标准 Layer 插件（`layers:`）契约

`wsctl` 在编译期内置 5 个标准文档 Layer 插件（详见 [ADR-0002](../adr/0002-builtin-layer-plugin-architecture.md)）。每个 Layer 声明自身默认挂载目录、生命周期角色（`active | record | historical`）、内置 Schema、单层不变量与专属子命令：

| Layer ID | 默认 `path` | 角色 `role` | 内置 Schema | 扫描与命名规则 | 专属子命令 |
|---|---|---|---|---|---|
| `specs` | `docs/specs` | `active` | `repo-doc`（`doc_type: spec`） | 递归扫描 `**/*.md`（排除 `README.md`） | 无（归口 `index specs` / `status`） |
| `adr` | `docs/adr` | `record` | `repo-adr`（`doc_type: adr`） | 扁平一层，强制 `NNNN-<slug>.md`（4 位数字 + 全小写短横线） | `wsctl adr`（与 `wsctl decisions` 互通） |
| `runbooks` | `docs/runbooks` | `active` | `repo-doc`（`doc_type: runbook`） | 递归扫描 `**/*.md`（排除 `README.md`） | 无（归口 `index runbooks` / `status`） |
| `plans` | `docs/plans` | `record` | `repo-plan`（`doc_type: plan`） | 扁平一层，强制 `YYYYMMDD-<slug>.md`（8 位日期 + 全小写短横线） | `wsctl plans [--all]` |
| `archive` | `docs/archive` | `historical` | `repo-archive`（`doc_type: archive`） | 递归扫描 `**/*.md`（排除 `README.md`） | 无（归口 `index archive` / `status`） |

**`layers:` 配置校验与模块组合规则（冲突直接报 `WS-CFG-005`，退出码 `2`）：**

1. `layers[].id` 必须属于编译期注册表；未知 Layer ID 或重复声明同一 Layer ID 均报 `WS-CFG-005`。
2. 任意两个已挂载 Layer 的规范化 `path` 不可相同，也不可互为父子目录（防止归属歧义），违例报 `WS-CFG-005`。
3. 语义重叠拦截：挂载 `adr` Layer 时禁止同时设置 `modules.decisions: true`；挂载 `archive` Layer 时禁止同时设置 `modules.archive: true`；`layers:` 仓允许按需叠加非冲突模块（如 `modules.issues: true`、`modules.diagrams: true`），但禁止叠加依赖知识仓全仓治理假设的 `portfolio`、`projects`、`team`、`references`（违例报 `WS-CFG-005`）。

#### B. 传统管理模块（`modules:`）依赖与降级矩阵

配置加载阶段强制检查模块间依赖与降级语义：

| 模块 | 依赖前置 | 关闭或部分开启时的降级行为 |
|---|---|---|
| `docs` | 无（常驻） | 校验 `governance.required_docs` 与 `governance.scan_dirs` 下的 Markdown，执行链接、路径、行数与变更记录门禁 |
| `archive` | 无 | 开启时校验 `archive/**/*.md` 与活动页禁链归档页；关闭时不扫描 `archive/`，但普通文档仍执行断链检查 |
| `references` | 无 | `portfolio: true` 时允许 `scope` 为 `root_scope` 或任一 `portfolio.blocks`；`portfolio: false` 时仅允许 `references/<root_scope>/YYYY-MM-DD-*.md` |
| `decisions` | 无 | `portfolio: true` 时扫描根级 `decisions/` 与各方向 `design/adr/`；`portfolio: false` 时仅扫描根级 `decisions/`，且 `scope` 仅允许 `root_scope` |
| `issues` | 无 | `team: true` 时 `owner` 与 `participants` 强制校验存在于 `team/people/*.yaml`，且支持中文姓名解析；`team: false` 时退化为非空字符串标识校验（`participants` 仍校验去重且不可与 `owner` 重复），`issue by-member` 按标识聚合 |
| `team` | 无 | `portfolio: true` 时校验 `blocks`/`former_blocks` 在 `portfolio.blocks` 内；`portfolio: false` 时跳过方向归属校验，人员视为均属工作区本身 |
| `portfolio` | 无 | 开启时加载 `portfolio/<block>/status.md` 及下属文档；`team: true` 时校验 `status.md` 的 `owner` 为有效人员 ID，`team: false` 时 `owner` 退化为非空字符串 |
| `projects` | **强依赖 `portfolio: true`** | 若 `projects: true` 但 `portfolio: false`，配置校验阶段直接报 `WS-CFG-003`；关闭时跳过客户项目解析与 `engagements` 视图 |
| `diagrams` | 无 | `portfolio: true` 时扫描 `portfolio/<block>/design/diagrams/`；`portfolio: false` 时扫描根级 `design/diagrams/` |

### 2.5 `.ws.yaml` 完整实例

#### 示例 A：团队多方向工作区（对应现有团队仓全量能力）

```yaml
schema_version: 1
min_cli_version: "0.1.0"

workspace:
  name: 示例团队多方向工作区
  root_scope: team
  root_scope_label: 团队级

modules:
  archive: true
  references: true
  decisions: true
  issues: true
  team: true
  portfolio: true
  projects: true
  diagrams: true

rules:
  line_limit: 150
  ref_max_kb: 500
  diagram_max_kb: 500
  people_stale_days: 180
  issue_active_warn_limit: 40
  changelog_heading: "## 变更记录"
  tombstone_prefix: "> 本页已"
  no_frontmatter_globs:
    - "README.md"
    - "AGENTS.md"
    - "portfolio/README.md"
    - "decisions/README.md"
    - "archive/README.md"
    - "references/README.md"
    - "issues/README.md"
    - "portfolio/*/README.md"
    - "portfolio/*/design/README.md"
    - "portfolio/*/product/README.md"
    - "portfolio/*/design/adr/README.md"
  forbid_manual_index_globs:
    - "portfolio/*/design/README.md"
    - "portfolio/*/product/README.md"

governance:
  required_docs:
    - "00-charter.md"
    - "team/README.md"
  scan_dirs:
    - "docs"
  index_order:
    - "00-charter.md"
    - "docs/常用场景操作指南.md"
    - "docs/schema.md"
    - "docs/文档维护规范.md"
    - "docs/团队运行接口.md"
    - "docs/术语表.md"
    - "team/README.md"

portfolio:
  blocks:
    - ai-workflow
    - core-platform
    - cloud-db
    - storage-engine
    - data-sync

weekly:
  progress_heading_pattern: "^## 一 当前进展"
  header_note: "对外按活跃方向汇总时可略去已暂停方向。"

enums:
  roles:
    - { id: leader, label: 负责人 }
    - { id: pm, label: 产品经理 }
    - { id: tl, label: 技术负责人 }
    - { id: dev, label: 研发 }
    - { id: fe, label: 前端 }
    - { id: test, label: 测试 }
    - { id: ops, label: 运维 }
  also_roles:
    - { id: pm, label: 产品经理 }
    - { id: tl, label: 技术负责人 }
    - { id: tl-backup, label: 技术负责人 B 角 }
  tags: [ai, arch, frontend, security, db, data]
  duties: [安全接口人, 工程效能接口人, 质量接口人, 创新接口人, 综合事务接口人]
  health: [正常, 关注, 风险, 未知]
  milestone_status: [未开始, 进行中, 已达成, 延期, 取消]
  milestone_closed: [已达成, 取消]
  project_types: [交付, 试用, 部署, 运维, 调研]
  project_status: [待启动, 待部署, 推进中, 试用中, 已部署, 已交付, 暂停, 已结束]
  project_closed: [已部署, 已交付, 已结束, 暂停]
  source_types:
    - { id: meeting, label: 会议纪要 }
    - { id: product_doc, label: 产品文档 }
    - { id: review, label: 评审意见 }
    - { id: competitor, label: 竞品材料 }
    - { id: external_spec, label: 外部规范 }
    - { id: proposal, label: 立项与方案 }
```

#### 示例 B：单项目精简工作区（异质场景验证基准）

```yaml
schema_version: 1
min_cli_version: "0.1.0"

workspace:
  name: 单项目研发工作区
  root_scope: project
  root_scope_label: 项目级

modules:
  archive: true
  references: true
  decisions: true
  issues: true
  team: false
  portfolio: false
  projects: false
  diagrams: true

rules:
  line_limit: 150
  ref_max_kb: 500
  diagram_max_kb: 500
  issue_active_warn_limit: 40
  changelog_heading: "## 变更记录"
  tombstone_prefix: "> 本页已"
  no_frontmatter_globs:
    - "README.md"
    - "AGENTS.md"
    - "decisions/README.md"
    - "archive/README.md"
    - "references/README.md"
    - "issues/README.md"
    - "design/README.md"

governance:
  required_docs:
    - "00-charter.md"
  scan_dirs:
    - "docs"
    - "design"
    - "product"
  index_order:
    - "00-charter.md"
    - "docs/schema.md"

enums:
  source_types:
    - { id: meeting, label: 会议纪要 }
    - { id: product_doc, label: 产品文档 }
    - { id: review, label: 评审意见 }
    - { id: external_spec, label: 外部规范 }
```

#### 示例 C：工程代码仓标准分层装配（3 层至 5 层按需裁剪）

```yaml
schema_version: 1
min_cli_version: "0.2.0"

workspace:
  name: 示例工程代码仓

layers:
  - id: specs        # 默认 path: docs/specs
  - id: adr          # 默认 path: docs/adr
  - id: runbooks     # 默认 path: docs/runbooks（3 层仓直接删掉此项与 archive）
  - id: plans        # 默认 path: docs/plans
  - id: archive      # 默认 path: docs/archive

rules:
  require_changelog: false
  line_limit: 0
  forbid_manual_index_globs:
    - "docs/README.md"
    - "docs/adr/README.md"

governance:
  docs_root: "docs"
  required_docs:
    - "AGENTS.md"
    - "README.md"
    - "docs/README.md"
    - "docs/adr/README.md"
    - "docs/specs/00-architecture.md"
```

---

## 三 实体模型与校验规则体系

### 3.1 核心实体与路径映射

| 实体 | 路径模式 | 归属模块 / Layer | 关键约束摘要 |
|---|---|---|---|
| 治理与通用文档 | `governance.required_docs` 与 `governance.scan_dirs/**/*.md` | `docs`（知识仓） | 必填 `title`/`summary`/`updated`/`next_review`/`change_note`；可选 `doc_status`；禁写 `status`/`review_by` |
| 方向现状页 | `portfolio/<block>/status.md` | `portfolio` | 必填 `block`/`name`/`owner`/`lifecycle`/`stage`/`health`/`focus`/`updated`/`next_review`/`change_note`/`milestones`；同目录须有 `README.md` 与 `overview.md` |
| 方向子文档 | `portfolio/<block>/{overview,product/*,design/*}.md` | `portfolio` | 分类为 综述 / 产品 / 研发结论；除项目 `README.md` 外必填 `summary` |
| 客户项目页 | `portfolio/<block>/projects/<proj>/README.md` | `projects` | 必填 `project`/`direction`/`type`/`project_status`/`owners`/`due`/`due_note`；`due` 允许 `null` |
| 决策与 ADR（知识仓） | `decisions/NNNN-*.md` 或 `portfolio/<block>/design/adr/NNNN-*.md` | `decisions` | 必填 4 位字符串 `id`、`title`、`summary`、`decision_status`、`date`、`scope`、`supersedes`、`superseded_by`；不设 `next_review`；双向取代链互指 |
| 归档页（知识仓） | `archive/**/*.md` | `archive`（模块） | `doc_status` 限 `superseded \| archived`；必填 `title`/`archived_on`/`reason`；`superseded` 必填活动页 `superseded_by`；正文首行须为墓碑前缀 |
| 参考原文快照 | `references/<scope>/YYYY-MM-DD-*.md` | `references` | 仅允许 `.md`；只读冻结，不设 `next_review`、不查变更记录、不限 150 行；文件名前缀与 `source_date` 一致；超 `ref_max_kb` 告警 |
| 人员条目 | `team/people/<id>.yaml` | `team` | `id` 与文件名一致且全仓唯一、`name` 全仓唯一；`blocks` 与 `former_blocks` 不可重叠；非 `scope: team` 且非 `inactive` 须填 `blocks`；超 `people_stale_days` 告警 |
| 可视化图源 | `portfolio/<block>/design/diagrams/*`（或根 `design/diagrams/*`） | `diagrams` | 仅允许 `.drawio`/`.excalidraw`/`.svg` 且为 UTF-8 纯文本；`.drawio` 须含 `<mxGraphModel`；`.excalidraw` 须合法 JSON；禁止过程版本后缀 |
| 重点事项 | `issues/ISS-NNNNN.md` | `issues` | 扁平存放；不设 `next_review`、不限 150 行；以倒序 `## 进展日志` 替代 `## 变更记录`；活跃项必填 `next_check`；`participants` 不可重复或包含 `owner` |
| 标准契约与手册（`repo-doc`） | `<specs.path>/**/*.md`、`<runbooks.path>/**/*.md` | `specs` / `runbooks` Layer | 必填 `title`/`summary`/`doc_type`/`updated`；可选 `status`（`active \| draft \| archived`，省略默认 `active`）与 `based_on`；`doc_type` 须与层一致（`spec` / `runbook`）；免 `next_review`、`change_note`、行限与变更表 |
| 标准代码仓 ADR（`repo-adr`） | `<adr.path>/NNNN-<slug>.md` | `adr` Layer | 必填 4 位引号字符串 `id`、`title`、`summary`、`doc_type: adr`、`decision_status`、`date`、`supersedes`、`superseded_by`；可选 `based_on`；禁写 `next_review`；文件名 `NNNN-<slug>.md` 且双向取代链互指 |
| 标准施工计划（`repo-plan`） | `<plans.path>/YYYYMMDD-<slug>.md` | `plans` Layer | 必填 `title`/`summary`/`doc_type: plan`/`plan_status`/`created`/`updated`；可选 `based_on`；文件名 `YYYYMMDD-<slug>.md`；校验 `updated >= created`；`active` 态参与契约漂移检测 |
| 标准归档页（`repo-archive`） | `<archive.path>/**/*.md` | `archive` Layer | 必填 `title`/`summary`/`doc_type: archive`/`status: archived`/`updated`；可选 `based_on`；只读留痕，禁止被 `active` 角色层链接 |

### 3.2 关键校验语义细节（与 `ws.py` 对齐且禁止劣化）

1. **裸 ISO 日期强校验**：YAML `yaml.Node` 中日期标量必须解析为无引号的 ISO 日期（`node.Style == 0` 且符合 `YYYY-MM-DD`）。诸如 `updated: "2026-12-02"` 或 `updated: '2026-12-02'` 虽然在通用 YAML 中合法，但违反仓库 Schema 约定，必须报 `WS-DATE-002` ERROR。
2. **链接检查跳过代码块与行内代码**：扫描 Markdown 链接前必须先剥离 fenced code block（` ```...``` `）；在 `layers` 仓中同步剥离行内代码（`` `...` ``）并对目标路径做 URL 解码与可选链接标题剥离；跳过 `http://`、`https://`、`mailto:` 与纯页内锚点 `#...`；禁止跳出仓库根目录；归档隔离按角色执行：传统仓所有非 `archive/` 活动页禁止链接 `archive/` 内容页（豁免 `archive/INDEX.md`、`archive/README.md`），`layers` 仓所有 `role: active` 层（如 `specs`、`runbooks`）禁止链接 `role: historical` 层（如 `archive`）内容页（允许链接目录入口如 `archive/` 与 `archive/README.md`；`record` 角色层如已收口 `plans` 允许历史追溯引用）。
3. **变更记录检查**：仅在 `rules.require_changelog` 为 `true` 时执行。排除 fenced code block 后检查存在 `rules.changelog_heading`（默认 `## 变更记录`），表头前 3 列必须为 `["日期", "变更", "依据"]`，至少 1 条数据行，日期严格按倒序排列，且首行日期必须等于 frontmatter 中的 `updated`。豁免范围：`references/` 非 `README.md` 与 `issues/ISS-NNNNN.md` 跳过变更记录检查。
4. **图源更新时间计算优先级**：`diagram_updated_date` 按三级回退计算：先判断工作区存在 `.git` 且该文件 `git status --porcelain -- <relpath>` 无未提交修改时，取 `git log -1 --format=%cs -- <relpath>`；否则对 `.drawio` 提取 `<mxfile ... modified="YYYY-MM-DD...">`；最后回退到文件 `mtime` 日期。
5. **受控扫描边界与软链去重（`layers` 仓）**：受控文档集合为各已挂载 Layer 路径下的 `.md`、`governance.required_docs`、`governance.extra_docs` 与叠加传统模块目录（如 `issues/`）内的文档。若 `governance.docs_root` 非空（存在 `docs/<subpath>` 挂载时默认为 `"docs"`），则扫描该目录下未归属于已挂载 Layer 且未命中 `no_frontmatter_globs` 的孤立 `.md`，报 `WS-SCHEMA-004`。遍历跳过以 `.` 开头的子目录，直接配置为扫描根的目录仍可遍历。随附产物（如 HTML、图片）可作为链接目标。扫描通过真实路径（`filepath.EvalSymlinks`）对软链去重，并处理循环软链。
6. **`based_on` 单向依赖 DAG 与活跃计划契约漂移**：
   - 各 Layer 将文档的 `based_on`（仓根相对路径列表）与 `updated`（ADR 取 `date`）统一暴露给 Core。
   - Core 校验每条 `based_on` 不得跳出仓根且目标文件必须存在；`role != historical` 文档的 `based_on` 不得指向 `historical` 层内容页；全图执行 DFS 环检，发现循环依赖报 `WS-LINK-004`（ERROR）。
   - 对 `plans` 层中 `plan_status: active` 的文档，若其 `based_on` 任一上游文档的 `updated`（ADR 为 `date`）严格晚于该计划的 `updated`，报 `WS-DRIFT-001`（WARN），并在 `wsctl status` 与 `wsctl plans` 中醒目标注。
7. **全平台本机绝对路径拦截（`WS-PATH-001`）**：
   - 在 `layers` 仓中，剥离 fenced code 后，对 `historical` 层以外的受控文档只拦截实名路径 `/Users/<user>`、`/home/<user>`、`C:\Users\<user>` 及宿主盘符挂载路径 `/mnt/<drive>/`。路径前缀按大小写匹配，盘符接受大小写 ASCII 字母，用户名首字符须匹配 `[A-Za-z0-9_]`。放行 REST 路由 `/users/me`、通用 `~/` 和 `/tmp/` 路径、占位符、省略号及裸前缀。传统知识工作区沿用既有正则与扫描语义。
8. **禁止手写索引表检测（`WS-PATH-002`）**：
   - 对命中 `rules.forbid_manual_index_globs` 的说明页（如 `docs/README.md`、`docs/adr/README.md`）：传统仓保持检查 `## 当前文档`（及可选 `forbid_manual_index_headings`）；配置了 `layers:` 时，剥离 fenced code 与行内代码后，凡在 Markdown 表格行（以 `|` 开头）中直接出现指向任意已挂载 Layer 下非 `README.md` 文档文件的相对链接即报 `WS-PATH-002`（仍允许在分层说明表中链接目录入口如 `[specs/](specs/)` 或 `README.md`），同时叠加检查 `forbid_manual_index_headings`。

### 3.3 `WS-*` 结构化规则码表

每条诊断均归属于明确规则码，固定级别（`ERROR` 导致非零退出，`WARN` 在 `--strict` 下导致非零退出）：

| 规则族 | 代表规则码 | 级别 | 触发条件 |
|---|---|---|---|
| `WS-CFG` | `WS-CFG-000` ~ `005` | ERROR | 找不到 `.ws.yaml`、未知 `schema_version`、`min_cli_version` 不满足、模块依赖冲突（`003`）、调用未启用模块或未挂载 Layer 命令（`004`）、未知/重复 Layer 或路径重叠或与传统模块语义冲突（`005`） |
| `WS-FM` | `WS-FM-001` ~ `003` | ERROR | 缺少 frontmatter、YAML 语法错误、frontmatter 非映射结构 |
| `WS-DATE` | `WS-DATE-001` ~ `004` | ERROR | 缺日期字段、日期带引号（非裸 ISO）、日期格式非法、`next_review < updated` 或 `updated < created` |
| `WS-SCHEMA` | `WS-SCHEMA-001` ~ `007` | ERROR | 必填字段缺失、使用了已废弃字段（`status` / `review_by`）、枚举值或 `doc_type` 或格式非法、未纳入分类体系的孤立 `.md` 文件、人员或方向引用不存在、出现 Schema 未声明的多余字段（`additionalProperties: false`） |
| `WS-REF` | `WS-REF-001` ~ `005` | ERROR / WARN | `references/` 含非 `.md` 文件（E）、目录层级或 `scope` 不匹配（E）、文件名前缀日期与 `source_date` 不一致（E）、体积超 `ref_max_kb`（W） |
| `WS-LINK` | `WS-LINK-001` ~ `004` | ERROR | Markdown 断链（`001`）、链接跳出仓库边界（`002`）、活动/现行层链接指向归档页（`003`）、关联字段（`related`/`profile`/`based_on`）目标不存在/指向归档页/存在循环依赖（`004`） |
| `WS-CHANGELOG` | `WS-CHANGELOG-001` ~ `004` | ERROR | 缺少 `## 变更记录`、表头不规范或无数据行、日期非倒序、首行日期与 `updated` 不一致（受 `rules.require_changelog` 控制） |
| `WS-PATH` | `WS-PATH-001` ~ `002` | ERROR | 非归档文档正文出现本机绝对路径（`001`）；禁止手写索引页出现手写总表（表格内直链受控文档或命中禁止标题，`002`） |
| `WS-LIMIT` | `WS-LIMIT-001` ~ `005` | WARN | 活动文档超 `line_limit` 行（`line_limit > 0` 时启用）、页面已过 `next_review`、里程碑已过截止日未收口、客户项目已过截止日未收口、人员超 `people_stale_days` 未更新 |
| `WS-ADR` | `WS-ADR-001` ~ `004` | ERROR | 编号与文件名不一致或不符合 `NNNN-<slug>.md`、`scope` 与路径不一致、设了 `next_review`、`supersedes`/`superseded_by` 双向链断裂 |
| `WS-PLAN` | `WS-PLAN-001` | ERROR | `plans` Layer 下文件名不符合 `YYYYMMDD-<slug>.md`（全小写短横线） |
| `WS-DRIFT` | `WS-DRIFT-001` | WARN | `plan_status: active` 计划的 `based_on` 上游文档 `updated`（ADR 取 `date`）晚于该计划 `updated` |
| `WS-ARCHIVE` | `WS-ARCHIVE-001` ~ `003` | ERROR | `doc_status` 非归档值、`superseded` 缺有效活动页 `superseded_by`、正文首行缺少墓碑引用块（知识仓 `archive` 模块） |
| `WS-DIAG` | `WS-DIAG-001` ~ `005` | ERROR / WARN | 禁止扩展名（E）、过程后缀命名（E）、非 UTF-8 或压缩 `.drawio` / 非法 JSON `.excalidraw` / 非法 `.svg`（E）、体积超 `diagram_max_kb`（W） |
| `WS-ISSUE` | `WS-ISSUE-001` ~ `007` | ERROR / WARN | 非法文件名或目录下混入杂项（E）、缺 `## 进展日志` 或日期非倒序（E）、日志最新日期晚于 `updated`（E）、活跃项缺 `next_check`（E）、`due`/`next_check` 逾期或阻塞缺 `waiting_on` 或活跃超上限（W） |
| `WS-EXPORT` | `WS-EXPORT-001` ~ `002` | ERROR | `--out` 或 `--csv` 目标位于仓库内部（E）、`export --check` 与已生成静态文件不一致（E） |

---

## 四 Go 工程架构与包边界

### 4.1 依赖与目录结构

工具链要求 Go 1.25+。第三方直接依赖严格限制为 `github.com/spf13/cobra`、`gopkg.in/yaml.v3` 与 `github.com/santhosh-tekuri/jsonschema/v6`（详见 [ADR-0001](../adr/0001-embedded-json-schema-validation.md)）。

```text
wsctl/
├── go.mod
├── cmd/wsctl/
│   └── main.go                  # 极薄入口，调用 cli.Execute() 并转换退出码
├── internal/
│   ├── config/                  # .ws.yaml 向上寻根、解析、layers/modules 冲突校验与版本门禁
│   ├── diag/                    # Diagnostic 结构体、Collector、text/json 格式化
│   ├── frontmatter/             # 基于 yaml.Node 的解析、行列号定位、裸日期判定、保序写回
│   ├── schema/                  # //go:embed 内置 Draft 2020-12 JSON Schema（8 知识仓 + 4 Layer）、动态枚举注入与 YAML AST 桥接校验
│   ├── model/                   # 强类型领域结构体（Workspace, LayerDoc, DriftNotice, Person, Block, DocPage, Decision, Issue, ...）
│   ├── layer/                   # 编译期内置标准 Layer 插件接口（含声明式 CommandSpec）、Registry 与 5 个标准 Layer 实现（specs/adr/runbooks/plans/archive）
│   ├── loader/                  # 驱动已挂载 Layer 与传统模块分实体加载、单文件字段校验（只读磁盘，写入 Collector）
│   ├── validator/               # Core 跨层与跨文件门禁（孤立文件、链接与归档隔离、based_on DAG 与契约漂移、变更记录、路径、手写索引表、行数）
│   ├── renderer/                # 纯函数投影（Markdown/CSV/JSON 视图渲染、Layer 统一 list/show 投影与仓外导出）
│   ├── mutate/                  # 写操作层（issue new / issue log + 内存回跑校验 + 原子写盘）
│   ├── filewrite/               # 受目标目录限制的同目录临时文件与原子替换
│   ├── scaffold/                # //go:embed 模板，实现 wsctl init --preset team|project|repo
│   └── cli/                     # 上下文感知 Cobra 命令树动态装配、三组菜单裁剪、全局 flags 解析与模块/Layer 启用检查
├── scripts/                     # 验收辅助脚本（如与旧 ws.py 的自动化对拍脚本）
├── docs/specs/                  # 架构契约与验收方案 Spec
└── testdata/                    # 最小规则夹具与集成测试场景目录
```

### 4.2 四层单向依赖约束

```mermaid
flowchart LR
    CLI["cli (命令装配)"] --> CFG["config (.ws.yaml)"]
    CLI --> SCH["schema (内置 JSON Schema)"]
    CLI --> LAY["layer (内置标准 Layer 插件)"]
    CLI --> LDR["loader (解析建库)"]
    CLI --> VAL["validator (Core 跨层校验)"]
    CLI --> RND["renderer (纯函数投影)"]
    CLI --> MUT["mutate (原子写操作)"]
    CLI --> SCF["scaffold (初始化骨架)"]

    SCH --> CFG
    SCH --> FM["frontmatter (yaml.Node AST)"]
    SCH --> DIAG["diag (诊断收集)"]

    LAY --> CFG
    LAY --> FM
    LAY --> SCH
    LAY --> MOD["model (领域结构体)"]
    LAY --> DIAG

    LDR --> CFG
    LDR --> FM
    LDR --> SCH
    LDR --> LAY
    LDR --> MOD
    LDR --> DIAG

    VAL --> CFG
    VAL --> LAY
    VAL --> MOD
    VAL --> DIAG

    RND --> CFG
    RND --> LAY
    RND --> MOD
    RND --> DIAG

    MUT --> CFG
    MUT --> FM
    MUT --> LDR
    MUT --> VAL
    MUT --> DIAG
```

关键架构纪律：

1. **零全局可变状态**：`diag.Collector` 由命令入口创建后显式传入 `layer`、`loader`、`validator`、`mutate`；`renderer` 仅接收只读 `*model.Workspace` 与配置/诊断快照，禁止任何包级 `var errors []string`。编译期 `layer.Registry` 仅暴露不可变只读元信息与无状态插件实例。
2. **Core 与 Layer 严格正交**：不同 Layer 实现之间禁止互相导入或直接读取他层目录。各 Layer 通过标准化 `model.LayerDoc` 元数据向 Core 上报，并通过纯声明式 `CommandSpec` 向 `cli` 描述自身命令名、简述、合法状态集合、默认状态筛选集与单篇匹配特征（`internal/layer` 严禁导入 `github.com/spf13/cobra`）。frontmatter 可解析时，Schema 诊断与仍可解包的字段一并保留，供统计、取代链和依赖校验使用。日期比较要求有效日期。`validator` 通过挂载配置和 `layer.Registry` 查询文档角色，并统一执行跨层链接、归档隔离、`based_on` DAG 环检与契约漂移检查。
3. **解析层与位置保真**：`internal/frontmatter` 封装 `yaml.Node` 遍历器，提供 `FieldPos(key)` 返回精确 `Line`、`Column`，提供 `DecodeBareDate(node)` 校验标量必须为未加引号的合法 `YYYY-MM-DD`。
4. **写操作原子性与写前自检**：`internal/mutate` 在写回 `issues/ISS-NNNNN.md` 时，构造有序 `yaml.Node`（字段固定顺序：`id`, `title`, `issue_status`, `priority`, `scope`, `project`, `owner`, `participants`, `waiting_on`, `created`, `updated`, `due`, `next_check`, `done_when`, `related`；空可选字段省略，绝不输出 YAML alias），拼装正文并在内存复用 `loader` 解析校验确认 0 ERROR 后，通过同目录临时文件 + `os.Rename` 原子落盘。 `init` 在写入前渲染模板并检查已有同名文件，发现冲突时退出码为 `2`。初始化最后发布 `.ws.yaml`。静态视图导出和初始化以受限目标目录内的同目录临时文件逐个原子替换。

### 4.3 `mutate` 状态流转不变量（`issue new` / `issue log`）

1. **编号归一化**：支持 `1`、`00001`、`ISS-1`、`iss-00001` 统一归一化为 `ISS-00001`。
2. **人员解析**：当 `modules.team: true` 时，支持按人员 `id` 或中文 `name` 解析；若传入值既非有效 `id` 也不匹配唯一 `name`，立即拒绝操作且不修改磁盘文件。
3. **协同人去重与互斥**：`participants` 自动去重并剔除当前 `owner`；若 `issue log --owner <新人>` 将原协同人升为主责，自动从 `participants` 中移除该人。
4. **收口与重启规则**：
   - `issue new` 创建活跃态事项且未传 `--next-check` 时，默认 `next_check = today + 7 天`。
   - `issue log` 将状态变更为收口态（`done`/`dropped`）时，若未显式传 `--next-check` 则自动置为 `null`；若未显式传 `--waiting-on` 则自动清除 `waiting_on`。
   - `issue log` 将已收口事项重新打开为活跃态（或从 `null` 变为活跃态）且未传 `--next-check` 时，自动补齐 `next_check = today + 7 天`。
   - 状态发生变化时，日志条目自动添加前缀 `[状态：<旧中文态> → <新中文态>] `。
5. **进展日志插入顺序**：在 `## 进展日志` 下查找 `### YYYY-MM-DD`；若与当日相同则插入该日期块的首条 bullet（最新在上），若为新日期则在顶部插入新日期小节，严格保证全文日期倒序。

---

## 五 CLI 命令树与退出码契约

### 5.1 全局标志

| 标志 | 默认值 | 说明 |
|---|---|---|
| `--root <dir>` | 自动向上查找 | 显式指定工作区根目录 |
| `--today <YYYY-MM-DD>` | 系统当天日期 | 指定基准日期（用于逾期计算、日志日期与可复现测试） |
| `--format <fmt>` | `check` 默认 `text`，其余视图默认 `md` | 输出格式：`text` / `md` / `json` |
| `--strict` | `false` | 存在 `WARN` 时也返回非零退出码（`1`） |
| `--verbose` | `false` | 打印命中的 `.ws.yaml`、启用模块、扫描文件数与各阶段耗时到 `stderr` |

### 5.2 上下文感知动态菜单与三组命令分类（ADR-0003）

`wsctl` 采用**按 `.ws.yaml` 动态装配的三组命令菜单**，让 `--help` 与 shell 补全只呈现当前仓库真正具备的能力，不再将知识工作区命令泄漏到纯代码仓中（详见 [ADR-0003](../adr/0003-context-aware-cli-and-unified-layer-commands.md)）：

1. **非致命配置预探测**：`cli.Execute()` 在拼装根命令前，先解析 `args` 中的 `--root <dir>` / `--root=<dir>`（若未提供则从 `os.Getwd()` 向上寻根）并尝试读取 `.ws.yaml`。
   - 命中有效 `.ws.yaml`：按实际挂载的 `layers` 与启用的 `modules` 决定领域命令可见性。
   - 未找到 `.ws.yaml` 或 `.ws.yaml` 存在语法/版本/冲突错误：预探测静默降级为“无上下文模式”，绝不阻断 `wsctl --help` / `wsctl version` / `wsctl init` / `wsctl schema`；真正执行业务命令时仍按原契约返回 `WS-CFG-000` ~ `005`（退出码 `2`）。
2. **三组 Cobra Command Groups**：
   - **`core`（工作区通用命令）**：`check`、`index`、`status`、`export`——跨层全局视角，不与单个目录 1:1 绑定，在任何仓库形态下常驻可见。
   - **`domain`（当前仓库领域命令）**：仅展示当前 `.ws.yaml` 实际挂载的 Layer 与启用的模块命令：
     - `layers:` 仓：按挂载清单显现对应 Layer 命令（`specs`、`adr`、`runbooks`、`plans`、`archive`）；若同时开启 `modules.issues: true`，自动显现 `issue`。未挂载 Layer 与知识仓专属命令（`overview`、`milestones`、`engagements`、`team`、`weekly-draft`、`decisions`）全部设为 `Hidden: true`。
     - 传统 `modules:` 知识仓：按启用开关显现对应模块命令（`portfolio` → `overview`/`milestones`、`projects` → `engagements`、`team` → `team`、`decisions` → `decisions`、`issues` → `issue`，常驻 `weekly-draft`）；5 个标准 Layer 命令（`specs`/`adr`/`runbooks`/`plans`/`archive`）全部设为 `Hidden: true`。
     - 无上下文模式（未找到或未通过预探测）：隐藏全部领域命令，仅展示 `core` 与 `tooling` 两组，并在帮助页补充初始化与寻根提示。
   - **`tooling`（初始化与工具命令）**：`init`、`schema`、`version`。
3. **隐藏而非移除注册**：未启用模块与未挂载 Layer 命令保持 Cobra 注册但标记 `Hidden: true`——既保证 `--help` 与自动补全零噪音，又保证显式调用时稳定返回 `WS-CFG-004` 与退出码 `2`。
4. **`adr` 与 `decisions` 主从规则**：挂载 `adr` Layer 时主显 `wsctl adr`，`decisions` 退为隐藏兼容别名；开启传统 `modules.decisions: true` 时主显 `wsctl decisions`，`adr` 退为隐藏兼容别名；两者均未开启时双双隐藏，调用任一均报 `WS-CFG-004`（退出码 `2`）。

### 5.3 跨层通用命令与单层领域命令的分工

子命令设计以用户意图为准，不强求与目录一一对应：

| 用户意图 | 对应命令 | 视角边界 |
|---|---|---|
| “仓库文档有没有违规或漂移？” | `wsctl check` | 跨层/跨文件只读门禁，返回规则码与精确行列号 |
| “整个仓库有哪些受控文档与布局？” | `wsctl index [block\|layer]` | 跨层全景地图（含入口页 + 各层区块 + 叠加模块），支持截取单方向或单层地图 |
| “现在哪些事项/计划/草稿需要关注？” | `wsctl status` | 跨层健康仪表盘（活跃计划、契约漂移、草稿、未定稿 ADR、逾期提醒与最近更新） |
| “离线发给别人看或校验静态产物” | `wsctl export --out <dir>` | 仓外静态视图物化与幂等核对 |
| “专门筛选某一层文档，或看某篇的依赖关系” | `wsctl <layer> [list\|show]` | 单层领域聚焦：统一筛选（`--status`、`--all`、`--q`）、结构化 JSON 与单篇 `show`（含实时反算 `referenced_by`） |

### 5.4 五个标准 Layer 统一只读子命令契约（`list` 与 `show`）

所有 5 个内置标准 Layer（`specs`、`adr`、`runbooks`、`plans`、`archive`）由 `internal/layer` 的 `CommandSpec` 声明元数据，由 `internal/cli` 统一装配，遵循完全一致的只读交互尺度：

#### 1. 列表查询：`wsctl <layer>`（等价于 `wsctl <layer> list`）

| 标志 | 默认值 | 行为契约 |
|---|---|---|
| `--status <s1,s2>` | 空（走层默认筛选） | 按状态过滤，支持逗号分隔多值；传入该层合法枚举之外的值时立即返回退出码 `2` 并列出合法状态 |
| `--all` | `false` | 覆盖默认状态筛选，展示该层全部状态文档（显式传 `--status` 时以 `--status` 为准） |
| `--q <keyword>` | 空 | 对标题（`title`）、仓根相对路径（`path`）、摘要（`summary`）及 ADR 编号（`id`）执行大小写不敏感子串过滤 |
| `--format md\|json` | `md` | `md` 输出带该层专属列的 Markdown 表格（`plans` 附漂移区块）；`json` 输出结构化对象 `{layer, path, title, count, items, drifts?}` |

各层默认状态筛选与合法状态枚举：

| Layer | 合法状态枚举（`--status`） | 默认展示（未传 `--all`/`--status`） | 表格专属列 |
|---|---|---|---|
| `specs` | `active`, `draft`, `archived` | `active`, `draft` | `文档 \| 状态 \| 更新 \| 摘要` |
| `runbooks` | `active`, `draft`, `archived` | `active`, `draft` | `文档 \| 状态 \| 更新 \| 摘要` |
| `adr` | `proposed`, `accepted`, `superseded`, `rejected` | 全部（保持编号序列连续可读） | `编号 \| 文档 \| 状态 \| 日期 \| 取代关系 \| 摘要` |
| `plans` | `proposed`, `active`, `completed`, `superseded`, `dropped` | `active`, `proposed`（并附契约漂移区块） | `计划 \| 状态 \| 创建 \| 更新 \| 摘要` |
| `archive` | `archived` | 全部 | `文档 \| 状态 \| 更新 \| 摘要` |

#### 2. 单篇检视：`wsctl <layer> show <target>`

- **目标解析规则（按优先级顺序命中即停）**：
  1. 精确匹配仓根相对路径（如 `docs/specs/01-architecture-and-contract.md`）或层内相对路径（如 `01-architecture-and-contract.md`）；
  2. 精确匹配去掉 `.md` 后的 slug / 文件基名（如 `01-architecture-and-contract`）；
  3. 对 `adr` Layer：支持短编号归一化匹配（`2`、`02`、`0002`、`ADR-0002`、`adr-2` 均可匹配 `id == "0002"`）；
  4. 对 `plans` Layer：支持日期前缀匹配（如 `20261214`）或唯一基名前缀/子串匹配；其他层亦支持唯一基名前缀匹配。
  - 若命中 0 篇，返回退出码 `2` 并提示未找到；若命中多篇产生歧义，返回退出码 `2` 并列出全部候选路径要求用户精确指定，禁止静默取第一篇。
- **专属标志与输出**：
  - `--meta-only`：仅输出元数据摘要卡片与上下游依赖关系，不输出正文；默认输出元数据卡片 + 分隔线 + 源文档正文（剥离 frontmatter）。
  - 元数据卡片统一包含：标题、仓根相对路径、所属 Layer 与角色、状态、日期（`updated` / `created` / `date`）、摘要、上游依赖（`based_on`）、**实时反算的下游引用（`referenced_by`，扫描全仓 `LayerDoc.BasedOn` 指向本页的文档列表，零双写）**，以及按层展示 ADR 取代关系（`supersedes`/`superseded_by`）或 Plan 契约漂移告警。
  - `--format json`：输出结构化对象 `{layer, path, title, status, summary, date/created/updated, based_on, referenced_by, supersedes?, superseded_by?, drifts?, body?}`（传 `--meta-only` 时省略 `body`）。

### 5.5 完整子命令清单

| 命令 | 分组 | 依赖模块 / Layer | 核心行为与专属标志 |
|---|---|---|---|
| `wsctl check` | `core` | 常驻 | 全仓源数据与跨层/跨文件门禁校验（只读）；支持 `--format text\|json` 与 `--strict`；文本与 JSON 摘要自动按已装配 `layers`/`modules` 输出统计 |
| `wsctl index [target]` | `core` | 常驻 | 输出全仓文件地图；传统仓传 `[block]`（需开启 `portfolio`）过滤单方向，`layers` 仓传 `[layer]`（如 `specs`/`adr`/`runbooks`/`plans`/`archive`）过滤单层 |
| `wsctl status` | `core` | 常驻 | 传统仓输出内容状态、活跃事项、草稿、复核排期与人员概览；`layers` 仓输出活跃/提议计划、契约漂移告警（`WS-DRIFT-001`）、草稿文档、未定稿 ADR（`proposed`）、各层统计与最近更新 |
| `wsctl export --out <仓外目录> [--check]` | `core` | 常驻 | 将已启用模块/Layer 的 Markdown 视图与适用的 `roster.csv` 导出至仓外目录，仓内源文件链接转为 `file://`。`layers` 仓导出 `INDEX.md`、`STATUS.md`，挂载 ADR 时另导出 `<adr.path>/INDEX.md`。加 `--check` 只比对导出结果 |
| `wsctl specs [list\|show <target>]` | `domain` | `specs` Layer | 浏览、按状态/关键词筛选规范文档或检视单篇元数据与上下游依赖 |
| `wsctl adr [list\|show <target>]` | `domain` | `adr` Layer（兼通 `decisions` 模块） | 浏览、筛选 ADR 总索引与取代关系，或按编号/slug 检视单篇 ADR（`layers` 仓主显 `adr`，`decisions` 为隐藏兼容别名） |
| `wsctl runbooks [list\|show <target>]` | `domain` | `runbooks` Layer | 浏览、按状态/关键词筛选运行手册或检视单篇元数据与上下游依赖 |
| `wsctl plans [list\|show <target>]` | `domain` | `plans` Layer | 列出施工计划与上游契约漂移（默认 `active` + `proposed`，`--all` 含收口态），或按日期前缀/slug 检视单篇计划 |
| `wsctl archive [list\|show <target>]` | `domain` | `archive` Layer | 浏览、按关键词筛选归档文档或检视单篇归档元信息与正文 |
| `wsctl decisions` | `domain` | `decisions` 模块（兼通 `adr` Layer） | 传统知识仓主显的决策与 ADR 总索引；`layers` 仓退为隐藏兼容别名并与 `wsctl adr` 互通 |
| `wsctl overview` | `domain` | `portfolio` | 输出多方向总览表 |
| `wsctl milestones` | `domain` | `portfolio` | 按截止日合并排序输出方向里程碑与客户节点日历 |
| `wsctl engagements` | `domain` | `projects` | 输出跨方向客户项目总表 |
| `wsctl team [--csv <仓外路径>]` | `domain` | `team` | 输出人员视图；传 `--csv` 时导出带 UTF-8 BOM 的人员表到仓外路径 |
| `wsctl weekly-draft` | `domain` | 传统知识工作区 | 汇总各方向现状、项目跟进、近 7 天重点事项日志与当前告警，输出周报底稿。`layers` 仓隐藏并在直接调用时返回 `WS-CFG-004`（退出码 `2`） |
| `wsctl issue <list\|by-member\|show\|new\|log>` | `domain` | `issues` | 查询、创建与追加本地重点事项（`issues/ISS-NNNNN.md`）；传统仓与叠加了 `issues` 的 `layers` 仓均可见可用 |
| `wsctl init [--preset team\|project\|repo]` | `tooling` | 无 | 在目标目录生成 `.ws.yaml` 模板与最小合法工作区/代码仓目录骨架（`preset` 仅为初始化脚手架，运行时不作为模式分支依据） |
| `wsctl schema [entity]` | `tooling` | 无 | 列出全部 12 份内置实体 Schema（8 份知识仓 + 4 份代码仓 Layer）、输出结合 `.ws.yaml` 动态枚举的 Draft 2020-12 JSON Schema（或 `--format md`、`--raw`）、或通过 `--all --out <仓外目录>` 批量导出 |
| `wsctl version` | `tooling` | 无 | 输出二进制版本号、Git Commit 与支持的 `schema_version` |

### 5.6 退出码与模块/Layer 禁用契约

- **`0`**：执行成功，且无 `ERROR`（非 `--strict` 模式下允许存在 `WARN`）。
- **`1`**：校验或导出比对发现至少一条 `ERROR`，或在 `--strict` 模式下存在至少一条 `WARN`。
- **`2`**：命令行参数错误（含非法 `--status`、`show` 未命中或歧义）、找不到 `.ws.yaml`、`.ws.yaml` 解析/版本门禁/Layer 配置冲突失败、调用当前仓库未启用模块或未挂载 Layer 的专属命令、目标路径违反仓外写入安全边界、或文件系统读写异常。

当用户显式调用已被隐藏的未开启模块或未挂载 Layer 命令（例如在 `team: false` 的工作区运行 `wsctl team`，在未挂载 `runbooks` 的仓库运行 `wsctl runbooks`，或在纯 `layers` 仓运行 `wsctl issue` / `wsctl weekly-draft`）时，CLI 必须立即返回退出码 `2`（`WS-CFG-004`）并输出明确的引导信息，说明需在 `.ws.yaml` 中开启对应模块或挂载对应 Layer，禁止输出空表格误导用户。
