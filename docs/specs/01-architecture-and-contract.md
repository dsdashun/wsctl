---
title: wsctl 架构设计与契约规范
summary: 定义 wsctl 的定位边界、.ws.yaml 配置契约（Schema v1）、WS-* 校验规则码、Go 四层包架构、CLI 命令树及 M1-M4 演进路线
updated: 2026-12-02
---

# wsctl 架构设计与契约规范

本规范是 `wsctl` 的顶层设计契约与唯一事实源（SSOT）。后续所有 Go 包实现、测试夹具与命令行行为必须与本文件保持一致。

---

## 一 目标、定位与非目标

### 1.1 目标

`wsctl` 用于替代原 `data-platform-workspace` 仓库内 2,456 行单文件 Python 脚本 `tools/ws.py`，将工作区校验、实时视图投影与本地事项管理升级为独立维护的 Go CLI 工具，达成四个目标：

1. **可维护与可调试**：拆分加载、校验、渲染、变更四层职责，消除全局可变状态与无类型 `dict` 魔术字段，提供精确到 `file:line:col` 的错误定位与 `--format json` 机器可读输出。
2. **一类工作区通用复用**：通过仓库根目录 `.ws.yaml` 开关模块与配置枚举字典，同时支撑“团队多方向规划仓”与“单一项目工作区”，不改代码即可适配异质仓库。
3. **契约防漂移**：通过 `schema_version` 与 `min_cli_version` 双重门禁，避免独立分发二进制后出现 CLI 与工作区 Schema 版本不匹配。
4. **单二进制极简交付**：仅依赖 Go 标准库与两个成熟第三方库，零 CGo 静态编译，跨 Linux / macOS / Windows 一致运行。

### 1.2 非目标（明确边界）

1. **不做任意 Schema DSL**：不允许用户在 `.ws.yaml` 中自定义任意实体模型、字段类型公式或自定义视图模板语言；工作区遵循一套固定精简的领域模型，通过模块开关裁剪能力。
2. **不引入数据库或常驻守护进程**：纯文本文件（Markdown + YAML）是唯一事实源，CLI 为无状态瞬时执行。
3. **不接管研发细任务排期与代码 CI**：`issues` 仅追踪管理级跨周重点事项，不替代任务管理系统或 Git 流水线。
4. **不保留旧顶层布尔 flag**：统一收口为 Cobra 子命令树（如 `wsctl check`、`wsctl index`），不再兼容 `ws.py` 时期的 `--check`、`--index`、`--status` 等顶层互斥 flag。

---

## 二 `.ws.yaml` 配置契约（Schema v1）

### 2.1 寻根与加载机制

1. 若显式传入 `--root <dir>`，直接将该目录作为工作区根并读取 `<dir>/.ws.yaml`；若目录不存在或缺少 `.ws.yaml`，立即报错退出（退出码 `2`）。
2. 未传 `--root` 时，从当前工作目录逐级向父目录查找 `.ws.yaml`，命中即停；到达文件系统根目录仍未找到时，报 `WS-CFG-000` 并退出（退出码 `2`）。
3. 本契约不依赖当前工作目录在根路径，保证用户在仓库任意子目录下执行 `wsctl` 都能获得一致结果。

### 2.2 版本兼容门禁

`.ws.yaml` 顶层必须声明版本契约：

- `schema_version`（必填整数）：当前唯一支持值为 `1`。遇到大于或不支持的值时，直接报 `WS-CFG-001` 并退出（退出码 `2`），拒绝继续执行校验或写操作。
- `min_cli_version`（必填语义化版本字符串，如 `"0.1.0"`）：当前 `wsctl` 二进制版本低于该值时，报 `WS-CFG-002` 提示升级 CLI 并退出（退出码 `2`）；开发期未注入版本标签的 `dev` 构建允许通过 `--allow-dev` 或构建默认规则处理，但正式发布版本必须严格校验。

### 2.3 内置状态机与外置配置的分层原则

划分哪些枚举留在 Go 代码、哪些放进 `.ws.yaml`，遵循公理“本质属性先于样例特征”：

1. **代码内置（本质状态机）**：直接决定“算不算活跃、是否触发告警、能否被引用”的状态枚举固化在代码中，不可通过 `.ws.yaml` 改名或扩展语义：
   - `doc_status`：`active | draft | superseded | archived`（活动页可省略，默认 `active`）
   - `lifecycle`：`active | paused | retired | draft`
   - `decision_status`：`proposed | accepted | superseded | rejected`
   - `issue_status`：`open | in_progress | waiting | blocked | done | dropped`（其中 `done`、`dropped` 为收口态，其余为活跃态）
   - `issue_priority`：`P0 | P1 | P2`（排序权重 `0 < 1 < 2`）
   - `people_status`：`active | transitioning | inactive`
2. **外置配置（`.ws.yaml` 场景特征）**：随团队组织、业务方向和文档约定变化的目录结构、阈值、列表与展示词典全部放进 `.ws.yaml`：
   - `workspace`：`name`（工作区显示名）、`root_scope`（根级作用域标识，如 `team` 或 `project`）、`root_scope_label`（显示标签，如 `团队级` 或 `项目级`）。
   - `modules`：8 个可选模块的布尔开关（`archive`、`references`、`decisions`、`issues`、`team`、`portfolio`、`projects`、`diagrams`）。`docs`（基础文档与门禁）常驻开启，不可关闭。
   - `rules`：
     - `line_limit`（默认 `150`）：活动文档行数告警阈值。
     - `ref_max_kb`（默认 `500`）：参考原文单文件体积告警阈值。
     - `diagram_max_kb`（默认 `500`）：矢量图源单文件体积告警阈值。
     - `people_stale_days`（默认 `180`）：人员条目未更新告警天数。
     - `issue_active_warn_limit`（默认 `40`）：全仓活跃重点事项告警上限。
     - `changelog_heading`（默认 `"## 变更记录"`）：普通文档变更记录章节标题。
     - `tombstone_prefix`（默认 `"> 本页已"`）：归档页正文首行墓碑前缀。
     - `no_frontmatter_globs`：允许省略 frontmatter 的入口/索引 Markdown 路径 glob 列表。
     - `forbid_manual_index_globs`：禁止手写 `## 当前文档` 清单的目录说明页 glob 列表。
   - `governance`：`required_docs`（必须存在的治理页路径列表）、`scan_dirs`（纳入治理文档扫描的目录列表，如 `["docs"]`）、`index_order`（`wsctl index` 中治理页排序表）。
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

### 2.4 模块依赖与降级矩阵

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
  name: 数据平台班组工作区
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
    - data-agent
    - data-foundation
    - dbaas
    - haishan-pg
    - dts-dms

weekly:
  progress_heading_pattern: "^## 一 当前进展"
  header_note: "对外按四块汇报时可隐去暂停的 DBaaS。"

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
  duties: [安全接口人, AI Coding 接口人, 竞品账号接口人, 创新接口人, 综合事务接口人]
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

---

## 三 实体模型与校验规则体系

### 3.1 核心实体与路径映射

| 实体 | 路径模式 | 归属模块 | 关键约束摘要 |
|---|---|---|---|
| 治理与通用文档 | `governance.required_docs` 与 `governance.scan_dirs/**/*.md` | `docs` | 必填 `title`/`summary`/`updated`/`next_review`/`change_note`；可选 `doc_status`；禁写 `status`/`review_by` |
| 方向现状页 | `portfolio/<block>/status.md` | `portfolio` | 必填 `block`/`name`/`owner`/`lifecycle`/`stage`/`health`/`focus`/`updated`/`next_review`/`change_note`/`milestones`；同目录须有 `README.md` 与 `overview.md` |
| 方向子文档 | `portfolio/<block>/{overview,product/*,design/*}.md` | `portfolio` | 分类为 综述 / 产品 / 研发结论；除项目 `README.md` 外必填 `summary` |
| 客户项目页 | `portfolio/<block>/projects/<proj>/README.md` | `projects` | 必填 `project`/`direction`/`type`/`project_status`/`owners`/`due`/`due_note`；`due` 允许 `null` |
| 决策与 ADR | `decisions/NNNN-*.md` 或 `portfolio/<block>/design/adr/NNNN-*.md` | `decisions` | 必填 4 位字符串 `id`、`title`、`summary`、`decision_status`、`date`、`scope`、`supersedes`、`superseded_by`；不设 `next_review`；双向取代链互指 |
| 归档页 | `archive/**/*.md` | `archive` | `doc_status` 限 `superseded \| archived`；必填 `title`/`archived_on`/`reason`；`superseded` 必填活动页 `superseded_by`；正文首行须为墓碑前缀 |
| 参考原文快照 | `references/<scope>/YYYY-MM-DD-*.md` | `references` | 仅允许 `.md`；只读冻结，不设 `next_review`、不查变更记录、不限 150 行；文件名前缀与 `source_date` 一致；超 `ref_max_kb` 告警 |
| 人员条目 | `team/people/<id>.yaml` | `team` | `id` 与文件名一致且全仓唯一、`name` 全仓唯一；`blocks` 与 `former_blocks` 不可重叠；非 `scope: team` 且非 `inactive` 须填 `blocks`；超 `people_stale_days` 告警 |
| 可视化图源 | `portfolio/<block>/design/diagrams/*`（或根 `design/diagrams/*`） | `diagrams` | 仅允许 `.drawio`/`.excalidraw`/`.svg` 且为 UTF-8 纯文本；`.drawio` 须含 `<mxGraphModel`；`.excalidraw` 须合法 JSON；禁止过程版本后缀 |
| 重点事项 | `issues/ISS-NNNNN.md` | `issues` | 扁平存放；不设 `next_review`、不限 150 行；以倒序 `## 进展日志` 替代 `## 变更记录`；活跃项必填 `next_check`；`participants` 不可重复或包含 `owner` |

### 3.2 关键校验语义细节（与 `ws.py` 对齐且禁止劣化）

1. **裸 ISO 日期强校验**：YAML `yaml.Node` 中日期标量必须解析为无引号的 ISO 日期（`node.Style == 0` 且符合 `YYYY-MM-DD`）。诸如 `updated: "2026-12-02"` 或 `updated: '2026-12-02'` 虽然在通用 YAML 中合法，但违反仓库 Schema 约定，必须报 `WS-DATE-002` ERROR。
2. **链接检查跳过代码块**：扫描 Markdown 链接前必须先剥离 fenced code block（` ```...``` `）；跳过 `http://`、`https://`、`mailto:` 与纯页内锚点 `#...`；禁止跳出仓库根目录；活动页禁止指向 `archive/` 下内容页（仅豁免 `archive/INDEX.md`、`archive/README.md`）。
3. **变更记录检查**：排除 fenced code block 后检查存在 `rules.changelog_heading`（默认 `## 变更记录`），表头前 3 列必须为 `["日期", "变更", "依据"]`，至少 1 条数据行，日期严格按倒序排列，且首行日期必须等于 frontmatter 中的 `updated`。豁免范围：归档页不强制更新但当前仍按活动页外范围处理规则（具体按 `references/` 非 `README.md` 与 `issues/ISS-NNNNN.md` 跳过变更记录检查，`archive/` 在 `ws.py` 中对归档页是否查变更记录需注意：现行 `ws.py` `check_all_changelogs` 仅跳过了 `references/` 与 `is_issue_file`，归档页在归档时保留历史变更记录；Go 实现保持一致，若有冲突在 M1 对拍确认）。
4. **图源更新时间计算优先级**：`diagram_updated_date` 按三级回退计算：先判断工作区存在 `.git` 且该文件 `git status --porcelain -- <relpath>` 无未提交修改时，取 `git log -1 --format=%cs -- <relpath>`；否则对 `.drawio` 提取 `<mxfile ... modified="YYYY-MM-DD...">`；最后回退到文件 `mtime` 日期。

### 3.3 `WS-*` 结构化规则码表

每条诊断均归属于明确规则码，固定级别（`ERROR` 导致非零退出，`WARN` 在 `--strict` 下导致非零退出）：

| 规则族 | 代表规则码 | 级别 | 触发条件 |
|---|---|---|---|
| `WS-CFG` | `WS-CFG-000` ~ `004` | ERROR | 找不到 `.ws.yaml`、未知 `schema_version`、`min_cli_version` 不满足、模块依赖冲突（如 `projects` 开启但 `portfolio` 关闭）、调用未启用模块命令 |
| `WS-FM` | `WS-FM-001` ~ `003` | ERROR | 缺少 frontmatter、YAML 语法错误、frontmatter 非映射结构 |
| `WS-DATE` | `WS-DATE-001` ~ `004` | ERROR | 缺日期字段、日期带引号（非裸 ISO）、日期格式非法、`next_review < updated` 或 `updated < created` |
| `WS-SCHEMA` | `WS-SCHEMA-001` ~ `006` | ERROR | 必填字段缺失、使用了已废弃字段（`status` / `review_by`）、枚举值非法、未纳入分类体系的孤立 `.md` 文件、人员或方向引用不存在 |
| `WS-REF` | `WS-REF-001` ~ `005` | ERROR / WARN | `references/` 含非 `.md` 文件（E）、目录层级或 `scope` 不匹配（E）、文件名前缀日期与 `source_date` 不一致（E）、体积超 `ref_max_kb`（W） |
| `WS-LINK` | `WS-LINK-001` ~ `004` | ERROR | Markdown 断链、链接跳出仓库边界、活动页链接指向归档页、关联字段（`related`/`profile`）指向不存在或归档路径 |
| `WS-CHANGELOG` | `WS-CHANGELOG-001` ~ `004` | ERROR | 缺少 `## 变更记录`、表头不规范或无数据行、日期非倒序、首行日期与 `updated` 不一致 |
| `WS-PATH` | `WS-PATH-001` ~ `002` | ERROR | 活动文档正文出现仓外绝对路径（如 home 目录、波浪线用户目录或系统临时目录前缀）（E）；禁止的索引说明页出现手写 `## 当前文档`（E） |
| `WS-LIMIT` | `WS-LIMIT-001` ~ `005` | WARN | 活动文档超 `line_limit` 行、页面已过 `next_review`、里程碑已过截止日未收口、客户项目已过截止日未收口、人员超 `people_stale_days` 未更新 |
| `WS-ADR` | `WS-ADR-001` ~ `004` | ERROR | 编号与文件名不一致、`scope` 与路径不一致、设了 `next_review`、`supersedes`/`superseded_by` 双向链断裂 |
| `WS-ARCHIVE` | `WS-ARCHIVE-001` ~ `003` | ERROR | `doc_status` 非归档值、`superseded` 缺有效活动页 `superseded_by`、正文首行缺少墓碑引用块 |
| `WS-DIAG` | `WS-DIAG-001` ~ `005` | ERROR / WARN | 禁止扩展名（E）、过程后缀命名（E）、非 UTF-8 或压缩 `.drawio` / 非法 JSON `.excalidraw` / 非法 `.svg`（E）、体积超 `diagram_max_kb`（W） |
| `WS-ISSUE` | `WS-ISSUE-001` ~ `007` | ERROR / WARN | 非法文件名或目录下混入杂项（E）、缺 `## 进展日志` 或日期非倒序（E）、日志最新日期晚于 `updated`（E）、活跃项缺 `next_check`（E）、`due`/`next_check` 逾期或阻塞缺 `waiting_on` 或活跃超上限（W） |
| `WS-EXPORT` | `WS-EXPORT-001` ~ `002` | ERROR | `--out` 或 `--csv` 目标位于仓库内部（E）、`export --check` 与已生成静态文件不一致（E） |

---

## 四 Go 工程架构与包边界

### 4.1 依赖与目录结构

工具链要求 Go 1.25+。第三方直接依赖严格限制为 `github.com/spf13/cobra` 与 `gopkg.in/yaml.v3`。

```text
wsctl/
├── go.mod
├── cmd/wsctl/
│   └── main.go                  # 极薄入口，调用 cli.Execute() 并转换退出码
├── internal/
│   ├── config/                  # .ws.yaml 向上寻根、解析、模块依赖与版本门禁
│   ├── diag/                    # Diagnostic 结构体、Collector、text/json 格式化
│   ├── frontmatter/             # 基于 yaml.Node 的解析、行列号定位、裸日期判定、保序写回
│   ├── model/                   # 强类型领域结构体（Workspace, Person, Block, DocPage, Decision, Issue, ...）
│   ├── loader/                  # 分实体加载与单文件字段校验（只读磁盘，写入 Collector）
│   ├── validator/               # 跨文件门禁（未分类文件、链接、变更记录、路径、行数、ADR 双向链）
│   ├── renderer/                # 纯函数投影（Markdown/CSV/JSON 视图渲染 + 仓外链接绝对化与导出）
│   ├── mutate/                  # 写操作层（issue new / issue log + 内存回跑校验 + 原子写盘）
│   ├── scaffold/                # //go:embed 模板，实现 wsctl init --preset team|project
│   └── cli/                     # Cobra 命令树装配、全局 flags 解析、模块启用检查
├── scripts/                     # 验收辅助脚本（如与旧 ws.py 的自动化对拍脚本）
├── docs/specs/                  # 架构契约与验收方案 Spec
└── testdata/                    # 最小规则夹具与集成测试场景目录
```

### 4.2 四层单向依赖约束

```mermaid
flowchart LR
    CLI["cli (命令装配)"] --> CFG["config (.ws.yaml)"]
    CLI --> LDR["loader (解析建库)"]
    CLI --> VAL["validator (跨文件校验)"]
    CLI --> RND["renderer (纯函数投影)"]
    CLI --> MUT["mutate (原子写操作)"]
    CLI --> SCF["scaffold (初始化骨架)"]

    LDR --> CFG
    LDR --> FM["frontmatter (yaml.Node AST)"]
    LDR --> MOD["model (领域结构体)"]
    LDR --> DIAG["diag (诊断收集)"]

    VAL --> CFG
    VAL --> MOD
    VAL --> DIAG

    RND --> CFG
    RND --> MOD
    RND --> DIAG

    MUT --> CFG
    MUT --> FM
    MUT --> LDR
    MUT --> VAL
    MUT --> DIAG
```

关键架构纪律：

1. **零全局可变状态**：`diag.Collector` 由命令入口创建后显式传入 `loader`、`validator`、`mutate`；`renderer` 仅接收只读 `*model.Workspace` 与配置/诊断快照，禁止任何包级 `var errors []string`。
2. **解析层与位置保真**：`internal/frontmatter` 封装 `yaml.Node` 遍历器，提供 `FieldPos(key)` 返回精确 `Line`、`Column`，提供 `DecodeBareDate(node)` 校验标量必须为未加引号的合法 `YYYY-MM-DD`。
3. **写操作原子性与写前自检**：`internal/mutate` 在写回 `issues/ISS-NNNNN.md` 时，构造有序 `yaml.Node`（字段固定顺序：`id`, `title`, `issue_status`, `priority`, `scope`, `project`, `owner`, `participants`, `waiting_on`, `created`, `updated`, `due`, `next_check`, `done_when`, `related`；空可选字段省略，绝不输出 YAML alias），拼装正文并在内存复用 `loader` 解析校验确认 0 ERROR 后，通过同目录临时文件 + `os.Rename` 原子落盘。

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

### 5.2 子命令清单

| 命令 | 依赖模块 | 核心行为与专属标志 |
|---|---|---|
| `wsctl check` | `docs` | 全仓源数据与跨文件门禁校验；支持 `--format text\|json` 与 `--strict` |
| `wsctl index [block]` | `docs` | 输出全仓文件地图；传 `[block]` 时需开启 `portfolio`，输出单方向文件地图 |
| `wsctl status` | `docs` | 输出内容状态、活跃事项摘要、最近变更、草稿清单、复核排期与人员概览 |
| `wsctl overview` | `portfolio` | 输出多方向总览表 |
| `wsctl milestones` | `portfolio` | 按截止日合并排序输出方向里程碑与客户节点日历 |
| `wsctl engagements` | `projects` | 输出跨方向客户项目总表 |
| `wsctl team [--csv <仓外路径>]` | `team` | 输出人员视图；传 `--csv` 时导出带 UTF-8 BOM 的人员表到仓外路径 |
| `wsctl decisions` | `decisions` | 输出根级决策与方向 ADR 总索引 |
| `wsctl weekly-draft` | `docs` | 汇总各方向现状、项目跟进、近 7 天重点事项日志与当前告警，输出周报底稿 |
| `wsctl export --out <仓外目录> [--check]` | `docs` | 将各视图 Markdown 与 `roster.csv` 导出至仓外目录并把仓内相对链接转为 `file://`；加 `--check` 时执行一致性比对而不写盘 |
| `wsctl issue list` | `issues` | 列出重点事项；支持 `--all`、`--scope`、`--owner`、`--member`、`--status` |
| `wsctl issue by-member` | `issues` | 按团队成员汇总主责与参与事项；支持 `--all` |
| `wsctl issue show <id>` | `issues` | 查看单条事项详情与顶部跟进人摘要 |
| `wsctl issue new` | `issues` | 新建事项并自动分配 `ISS-NNNNN` 编号；支持 `--title`/`--scope`/`--owner`/`--participants`/`--done-when`/`--priority`/`--status`/`--project`/`--waiting-on`/`--due`/`--next-check`/`--related`/`--bg`/`--log` |
| `wsctl issue log <id> <msg>` | `issues` | 追加进展日志并可选同步更新状态、优先级、范围、人员、截止/跟进日与关联文档 |
| `wsctl init [--preset team\|project]` | 无 | 在目标目录生成 `.ws.yaml` 模板与最小合法工作区目录骨架 |
| `wsctl version` | 无 | 输出二进制版本号、Git Commit 与支持的 `schema_version` |

### 5.3 退出码与模块禁用契约

- **`0`**：执行成功，且无 `ERROR`（非 `--strict` 模式下允许存在 `WARN`）。
- **`1`**：校验或导出比对发现至少一条 `ERROR`，或在 `--strict` 模式下存在至少一条 `WARN`。
- **`2`**：命令行参数错误、找不到 `.ws.yaml`、`.ws.yaml` 解析或版本门禁失败、调用当前工作区未启用的模块命令、目标路径违反仓外写入安全边界、或文件系统读写异常。

当用户调用未开启模块的专属命令（例如在 `team: false` 的工作区运行 `wsctl team`，或在 `projects: false` 时运行 `wsctl engagements`）时，CLI 必须立即返回退出码 `2` 并输出明确的引导信息，说明需在 `.ws.yaml` 中开启对应模块，禁止输出空表格误导用户。

---

## 六 四阶段演进路线（M1 至 M4）

1. **M1：核心骨架与 `check` 全量等价**：落地 `config`、`diag`、`frontmatter`、`model`、`loader`、`validator` 与 `wsctl check`/`version`，完成全部 `WS-*` 规则表驱动单测，并与真实仓库 `ws.py --check` 对拍达到 0 ERROR 误差。
2. **M2：只读视图投影与 `export` 全量对拍**：落地 `renderer` 全部分支与 `index`、`status`、`overview`、`milestones`、`engagements`、`team`、`decisions`、`weekly-draft`、`export` 子命令，跑通自动化视图对拍脚本。
3. **M3：`issue` 读写闭环与异质仓验证**：落地 `mutate` 层、`issue` 子命令族与 `init` 脚手架，完成黑盒写路径回读测试及单项目精简工作区（关闭 `team`/`portfolio`/`projects`）端到端验收。
4. **M4：跨平台发布与 `ws.py` 退役**：完成性能基准、JSON/Verbose 可调试性核验与多平台构建；在团队仓双轨并行一周无异常后，更新团队仓 `AGENTS.md` 与文档指向 `wsctl`，退役 `tools/ws.py`。
