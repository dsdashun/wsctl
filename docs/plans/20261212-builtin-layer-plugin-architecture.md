---
title: wsctl 内置标准 Layer 插件架构总体施工与验收计划
summary: 基于 ADR-0002 落地编译期内置标准 Layer 插件架构（specs/adr/runbooks/plans/archive），实现 Core 跨层引擎、4 份 repo-* Schema、Layer 视图与子命令及三仓五层完整验收体系
doc_type: plan
plan_status: completed
created: 2026-12-12
updated: 2026-12-12
based_on:
  - docs/specs/01-architecture-and-contract.md
  - docs/specs/02-acceptance-spec.md
  - docs/adr/0002-builtin-layer-plugin-architecture.md
---

# wsctl 内置标准 Layer 插件架构总体施工与验收计划

本计划对应 [ADR-0002](../adr/0002-builtin-layer-plugin-architecture.md)，将 [架构设计与契约规范](../specs/01-architecture-and-contract.md) 与 [CLI 验收标准规范](../specs/02-acceptance-spec.md) 中已定稿的**内置标准 Layer 插件架构**拆解为 6 个可独立验证的 TDD 施工阶段，并定义可直接落地的五层验收方案。

> **状态说明**：本计划已完成，实测结果见第六节。全部设计契约与 ADR-0002 已同步定稿，编码阶段遵循严格 TDD（定接口与最小桩 → 编译通过并断言失败的 RED → 实现转 GREEN → 重构），且每个阶段结束均回归存量对拍。

---

## 一 施工目标与硬边界

### 1.1 交付目标

1. **配置与插件底座**：`.ws.yaml` 支持 `layers:` 有序装配列表（可选覆写 `path`/`title`）、`rules.require_changelog`、`rules.line_limit: 0`、`rules.forbid_manual_index_headings`、`governance.docs_root` 与 `governance.extra_docs`，并完整拦截配置冲突（`WS-CFG-005`）。
2. **内置 4 份代码仓 Schema 与 5 个标准 Layer**：落地 `repo-doc`、`repo-adr`、`repo-plan`、`repo-archive` 四份 Draft 2020-12 Schema 与 `internal/layer` 下的 `specs`、`adr`、`runbooks`、`plans`、`archive` 五个编译期内置标准 Layer 实现。
3. **Core 跨层引擎升级**：受控扫描边界收敛与软链去重、三档角色（`active | record | historical`）归档链接隔离、`based_on` 单向 DAG 校验与环检（`WS-LINK-004`）、活跃计划契约漂移告警（`WS-DRIFT-001`）、全平台本机绝对路径拦截（`WS-PATH-001`）与表格直链手写索引表拦截（`WS-PATH-002`）。
4. **统一视图、专属子命令与脚手架**：升级 `check` / `index [block|layer]` / `status` / `decisions` / `export` / `schema`，新增 `wsctl adr`（与 `decisions` 互通）、`wsctl plans [--all]` 与 `wsctl init --preset repo`。
5. **三仓落地与自举吃狗粮**：`data-platform-workspace` 13 组全量对拍 0 回归；`wsctl` 自身接入 `.ws.yaml`（3 层：`specs + adr + plans`）并清理手写 ADR 索引表；在 `data-agent`（5 层：`specs + adr + runbooks + plans + archive`）隔离副本与真仓验证全量文档治理与故障拦截。

### 1.2 不变红线

- 不新增任何第三方运行时依赖（保持 `cobra`、`yaml.v3`、`jsonschema/v6`）。
- 严格保持 `config -> schema -> layer -> loader -> validator -> renderer / mutate` 单向依赖；Layer 实现之间零互引；零包级可变全局状态。
- 存量无 `layers:` 的 `.ws.yaml` 100% 沿用原有路径，不得破坏 `data-platform-workspace` 任何一条既有对拍断言。
- 不把 `data-agent` 特有的 `patches/*.patch` 或 `pnpm-lock.yaml` 校验逻辑塞进 `wsctl`。

---

## 二 核心接口与包变更蓝图

```text
internal/
├── config/       # 新增 LayerMount、Layers、RulesConfig 指针默认值（RequireChangelog / LineLimit / ForbidManualIndexHeadings）、GovernanceConfig（DocsRoot / ExtraDocs）、WS-CFG-005 冲突校验
├── model/        # 新增 LayerRole、LayerDoc、DriftNotice、Workspace.LayerDocs / LayerOrder / Drifts、SummaryCounts 代码仓扩展字段（omitempty 保持旧 JSON 兼容）
├── schema/       # schemas/ 新增 repo-doc / repo-adr / repo-plan / repo-archive 4 份 JSON Schema；registry.go 扩至 12 份实体并标注分组；contract_test.go 覆盖全部 12 份
├── layer/        # 新增包：Layer 接口、Compiled Registry（无状态只读）、5 个标准 Layer 实现（specs.go / adr.go / runbooks.go / plans.go / archive.go）与单层测试
├── loader/       # 驱动已挂载 Layer 加载并汇总 LayerDocs；在 layers 仓中保留 required_docs 存在性检查与叠加模块（如 issues/diagrams）加载
├── validator/    # Core 跨层引擎：受控边界与 docs_root 孤立检查、symlink 去重、三档角色链接与归档隔离、based_on DAG 存在性/环检与契约漂移、全平台绝对路径、表格直链禁手写索引表
├── renderer/     # 按已挂载 Layer 渲染 index / index <layer> / status / adr(decisions) / plans / export；check 摘要按仓形态输出（杜绝代码仓出现“人员 0 方向 0”）
├── scaffold/     # 新增 templates/repo/，支持 wsctl init --preset repo
└── cli/          # 新增 wsctl adr、wsctl plans [--all]；扩展 index [block|layer]、init --preset repo、schema 分组展示与 WS-CFG-004 未挂载 Layer 拦截
```

核心 `layer.Layer` 接口契约（定于 Phase 2 起始）：

- `ID() string` / `DefaultPath() string` / `DefaultTitle() string` / `Role() model.LayerRole`
- `SchemaID() string`
- `Load(cfg *config.Config, mount config.LayerMount, schemas *schema.Set, col *diag.Collector) ([]model.LayerDoc, []model.Decision)`
  （由各 Layer 封装目录遍历、命名校验、Schema 校验与层内不变量，如 `adr` 的双向取代链、`plans` 的 `created <= updated`；返回标准化 `LayerDoc` 供 Core 统一建图）
- `RenderIndexSection(docs []model.LayerDoc, drifts []model.DriftNotice) string`

---

## 三 分阶段 TDD 施工路线（Phase 1 – Phase 6）

每个阶段均严格执行：**定接口与最小桩 → 写测试跑确认有效 RED（编译通过且断言失败） → 写实现转 GREEN → `go test -race ./...` + 回归 `make parity`**。

### Phase 1：配置契约扩展与冲突门禁（`internal/config`、`internal/model`）

- **改动范围**：
  - `config.go`：支持 `layers:` 解析（`id`、`path`、`title`）、`HasLayers()` / `LayerMount(id)` / `RequireLayer(id)`；将 `require_changelog` 与 `line_limit` 改为指针字段以精确区分“未配置”和“显式配置为 `false`/`0`”；新增 `forbid_manual_index_headings`、`governance.docs_root`（未显式设置且存在 `docs/<subpath>` Layer 时自动推断为 `"docs"`）、`governance.extra_docs`。
  - 实现 `WS-CFG-005` 校验：未知 Layer ID、重复 ID、路径重叠/父子包含、与冲突模块（`adr`+`decisions`、`archive`+`archive`、`layers`+`portfolio`/`projects`/`team`/`references`）同时开启。
  - `model.go`：新增 `LayerRole`、`LayerDoc`、`DriftNotice` 及 `Workspace` / `SummaryCounts` 扩展字段。
- **TDD 与阶段门禁**：
  - `config_test.go` 表驱动覆盖全部正反例（含存量无 `layers:` 默认值不漂移验证）。
  - `go test -race ./...` 全绿 + `make parity` 13 组 PASS。

### Phase 2：4 份 `repo-*` 内置 Schema 与 `internal/layer` 插件底座

- **改动范围**：
  - 新增 `repo-doc.schema.json`、`repo-adr.schema.json`、`repo-plan.schema.json`、`repo-archive.schema.json`，注册到 `internal/schema/registry.go`（共 12 份实体），更新 `contract_test.go` 校验元 Schema 与模型字段对齐。
  - 新建 `internal/layer` 包：定义 `Layer` 接口、只读 `Registry` 与 5 个内置标准 Layer（`specs`、`adr`、`runbooks`、`plans`、`archive`），其中：
    - `specs` / `runbooks`：校验 `doc_type` 与层匹配、`status` 可选默认 `active`；
    - `adr`：校验 `NNNN-<slug>.md`、`id` 与前缀一致、`decision_status`、裸 `date`、禁填 `next_review` 与 `supersedes`/`superseded_by` 双向链（支持精确行列号）；
    - `plans`：校验 `YYYYMMDD-<slug>.md`（`WS-PLAN-001`）、`plan_status`、裸 `created`/`updated` 与 `updated >= created`（`WS-DATE-004`）；
    - `archive`：递归加载并校验 `doc_type: archive` 与 `status: archived`。
- **TDD 与阶段门禁**：
  - `schema_test.go`、`contract_test.go` 与 `layer/layer_test.go` 覆盖每个 Layer 的正例、缺字段、多字段（`WS-SCHEMA-007`）、带引号日期（`WS-DATE-002`）、命名违例与 ADR 双向链断裂。
  - 静态依赖检查确认 `internal/layer` 内各 Layer 彼此零互引，且不反向依赖 `loader`/`validator`/`renderer`/`cli`。

### Phase 3：Loader 接入与 Core 跨层校验引擎（`internal/loader`、`internal/validator`）

- **改动范围**：
  - `loader/loader.go`：当 `cfg.HasLayers()` 时按配置顺序驱动各已挂载 Layer 加载，将结果写入 `ws.LayerDocs`、`ws.Decisions`（来自 `adr` Layer）、`ws.UpdatedMap`（ADR 写入 `date`），检查 `governance.required_docs` 存在性，并兼容叠加加载已开启的非冲突模块（如 `issues`、`diagrams`）。
  - `validator/classified.go`：在 `layers` 仓中按受控边界收集 `allMD`（各 Layer 路径 + `required_docs` + `extra_docs` + 叠加模块），通过 `filepath.EvalSymlinks` 去重与防循环软链；仅在 `governance.docs_root` 下执行孤立 `.md` 检查（`WS-SCHEMA-004`），绝不误扫 `packages/`、`demo/`、`testdata/`。
  - `validator/links.go`：支持行内代码剥离、URL 解码与链接标题剥离；按三档角色执行归档链接隔离（`active` 禁链 `historical` 内容页，放行目录入口与 `record` 历史引用）；新增 `CheckBasedOnDAGAndDrift` 执行 `based_on` 存在性、非归档禁依赖归档、DFS 环检（`WS-LINK-004`）与活跃计划契约漂移（`WS-DRIFT-001` WARN）。
  - `validator/paths.go`：全平台绝对路径正则（`/Users/<user>`、`/home/<user>`、`/mnt/<drive>/`、`~/<path>`、`/tmp/<path>`、`C:\Users\<user>`，剥离 fenced code，自动放行 `<placeholder>` 与裸前缀）；在 `layers` 仓对命中 `forbid_manual_index_globs` 的文件执行“表格行直链受控非 `README.md` 文档”检测 + `forbid_manual_index_headings` 检测（`WS-PATH-002`）。
  - `validator/changelog.go` & `limits.go`：遵守 `cfg.RequireChangelog()` 与 `cfg.LineLimit() > 0` 开关。
- **TDD 与阶段门禁**：
  - `loader_test.go` 与 `validator_test.go` 覆盖全部新增规则码正反例（含 2/3 节点 `based_on` 环、活跃 vs 已完成计划漂移、placeholder 放行、目录入口放行 vs 文档直链拦截、symlink 循环防死循环）。
  - `make parity` 13 组全 PASS（确认存量知识仓行为零偏移）。

### Phase 4：投影视图、专属子命令与 `init --preset repo`（`internal/renderer`、`internal/scaffold`、`internal/cli`）

- **改动范围**：
  - `renderer/`：
    - `index.go`：`layers` 仓按配置顺序渲染入口页 + 各挂载 Layer 索引表，支持 `index <layer>` 单层投影（叠加了 `issues`/`diagrams` 时一并投影）。
    - `status.go`：`layers` 仓渲染健康面板（活跃/提议计划、契约漂移 `WS-DRIFT-001`、草稿文档、未闭环 `proposed` ADR、各层计数与最近更新 Top N）。
    - `decisions.go`：适配 `adr` Layer 数据渲染（去除硬编码知识仓 `docs/schema.md` 提示，动态引导）。
    - 新增 `plans.go`：渲染 `wsctl plans [--all]` 视图（含状态、创建/更新日期、上游漂移标注与摘要）。
    - `export.go`：`layers` 仓导出 `INDEX.md`、`STATUS.md` 及（挂载 `adr` 时）`docs/adr/INDEX.md`，保留仓外安全边界与 `file://` 绝对化。
  - `cli/`：
    - `check.go`：`layers` 仓输出代码仓维度统计摘要（如 `Spec N，ADR N，Runbook N，Plan N（活跃 M），归档 N`），JSON 输出包含完整 `summary` 与 `diagnostics`。
    - `views.go`：新增 `wsctl adr`（与 `wsctl decisions` 共享实现，校验 `decisions` 模块或 `adr` Layer）、`wsctl plans [--all]`（校验 `plans` Layer）；`index [block|layer]` 兼容按层过滤；在纯 `layers` 仓调用 `weekly-draft` / `overview` / `team` 等未启用命令统一返回退出码 `2`（`WS-CFG-004`）。
    - `schema.go`：`--list` 展示全部 12 份 Schema（标注所属模式/Layer）。
  - `scaffold/`：新增 `templates/repo/` 与 `wsctl init --preset repo`（生成 `.ws.yaml`、`AGENTS.md`、`docs/README.md`、`docs/specs/00-architecture.md`、`docs/adr/README.md`）。
- **TDD 与阶段门禁**：
  - `renderer_test.go`、`scaffold_test.go` 与 `e2e/cli_test.go` 覆盖完整 L2 黑盒闭环与 L4 异质组合（混搭仓 + 自定义路径 + 禁用拦截）。

### Phase 5：真实仓自举、三仓对拍与变异故障注入验收

- **执行内容**：
  1. **自举吃狗粮（`wsctl` 自身仓）**：在 `wsctl` 根目录新增 `.ws.yaml`（装配 `specs`、`adr`、`plans`，配置 `forbid_manual_index_globs: ["docs/adr/README.md"]`），按实际验证结果将 `docs/adr/README.md` 的手写决策索引表替换为 `wsctl adr` 投影说明，使 `wsctl check` 在本仓 0 ERROR、0 WARN。
  2. **5 层代码仓验证（`data-agent` 隔离副本）**：在隔离副本写入 `.ws.yaml` 跑全量对拍与 7 类变异故障注入（详见第四节），完整记录真实仓实测发现。
  3. **存量知识仓零回归（`data-platform-workspace`）**：运行 `make parity` 确认 13 组全量 PASS。
  4. **性能与跨平台构建**：执行三仓冷启动计时与 `make build-all` 零 CGo 三平台产物检查。

### Phase 6：收口冻结

- 核对 Spec-Anchored 与 ADR 一致性（确保实现零偏离）。
- 在本计划末尾填写实测验收记录表，并将 `plan_status` 改为 `completed` 冻结留痕。
- 评估是否同步在 `data-agent` 仓库提交 `.ws.yaml` 接入改造（作为独立仓库操作，提交前另行确认）。

---

## 四 完整验收方案（如何证明“真的改对了、没有漏报、没有回归”）

验收绝不以“跑完 `go test` 绿灯”收场，而是按以下 **5 道硬关卡 + 一手证据清单** 逐项过关；任一关卡不达标不得宣称完成。

### 关卡 1：L1 单元、契约防漂移与包边界门禁

| 检查项 | 执行命令 | 硬判据 |
|---|---|---|
| 全量单测与竞态检查 | `go test -count=1 -race ./...` | 全部包 PASS，0 race，每条新增规则码（`WS-CFG-005`、`WS-PLAN-001`、`WS-DRIFT-001`、`WS-LINK-004`、`WS-PATH-001/002`）均有正例 + 精确 `Code/Severity/File/Line/Col` 反例 |
| 12 份 Schema 防漂移 | `go test -v -run TestContract ./internal/schema` | 12 份 `.schema.json` 全部通过 Draft 2020-12 元 Schema 编译，无悬空 `x-ws-enum`，属性集与 Go 解包模型一致 |
| 包单向依赖审计 | `go list -f '{{.ImportPath}} -> {{.Imports}}' ./internal/...` | 人工与单测双重确认：`layer` 不依赖 `loader`/`validator`/`renderer`/`cli`；`config` 与 `schema` 无反向依赖；`go.mod` 维持 3 个直接依赖 |

### 关卡 2：L2 编译真实二进制黑盒闭环（`e2e/cli_test.go`）

编译真实 `wsctl` 二进制在隔离临时目录执行完整用户路径：

1. **代码仓脚手架闭环**：`wsctl init --preset repo` → 立刻 `wsctl check`（退出码 `0`，0 ERROR / 0 WARN）→ 写入 5 层文档 + 仓外代码目录 `packages/foo/README.md` + 软链 `CLAUDE.md -> AGENTS.md` → 依次运行 `check`、`index`、`index specs`、`index plans`、`status`、`adr`、`decisions`、`plans`、`plans --all`、`export --out <仓外目录>`、`export --out <仓外目录> --check`，全部返回 `0` 且 `adr` 与 `decisions` 输出一致。
2. **契约漂移闭环**：修改上游 Spec 的 `updated` 晚于 `active` 计划 → `wsctl check` 返回 `0` 并输出 `WS-DRIFT-001` WARN → `wsctl check --strict` 返回 `1` → `wsctl status` 与 `wsctl plans` 均可见漂移提示；将计划改为 `completed` 后漂移自动消失。
3. **禁用拦截与仓外边界闭环**：在代码仓执行 `team` / `overview` / `milestones` / `engagements` / `weekly-draft`，或在未挂 `plans` 的仓执行 `plans`，全部返回退出码 `2` 且含 `WS-CFG-004`；`export --out` 传仓内路径返回退出码 `2` 且不落盘。

### 关卡 3：L3 三仓真实世界验收（最关键的一手证据）

#### 3A. 存量全模块知识仓零回归（`data-platform-workspace`）

- 执行 `make parity`（对拍脚本对比旧版 `tools/ws.py` 全部 13 组命令与 14 个导出产物 + UTF-8 BOM CSV）。
- **硬判据**：13 组全部 `PASS`，实体统计计数与白名单外字节完全一致，确认 `layers:` 引入对存量知识仓零副作用。

#### 3B. 3 层自举吃狗粮（`wsctl` 自身仓库：`specs + adr + plans`）

- 先保留 `docs/adr/README.md` 现有手写决策索引表，运行 `wsctl check`，**实证 `WS-PATH-002` 精准拦截手写表并指明行号**（证明门禁真有效，不是假绿灯）。
- 移除手写决策表（改为引导运行 `wsctl adr`）后复跑：
  - `wsctl check --strict` 返回 `0`（0 ERROR，0 WARN）；
  - 人工核对 `wsctl index`、`wsctl status`、`wsctl adr`、`wsctl plans --all` 输出的每一行与仓内真实 2 篇 Spec、2 份 ADR、3 份 Plan 完全吻合，且未误报 `testdata/`、`internal/scaffold/templates/`、`README.md`。

#### 3C. 5 层真实工程代码仓对拍 + 变异故障注入（`data-agent` 隔离副本）

采用**隔离临时副本**（不污染原 `data-agent` 工作树）分三步验证：

1. **基线真实问题捕手验证（直接跑当前 `data-agent` 快照）**：
   - 在隔离副本写入 `.ws.yaml`（装配 `specs`、`adr`、`runbooks`、`plans`、`archive`，配置 `forbid_manual_index_globs: ["docs/README.md", "docs/adr/README.md"]`）后首次运行 `wsctl check`：
     - **预期精准命中 3 类真实存量问题**：
       1. `docs/README.md` 与 `docs/adr/README.md` 的手写总表被 `WS-PATH-002` 精准拦截（同时分层说明表中的 `[specs/](specs/)` 等目录链接不被误报）；
       2. `docs/specs/interactive-artifacts.md` ↔ `docs/adr/0002-remove-inline-number-provenance.md` 的真实 `based_on` 互指环被 `WS-LINK-004` 精准抓出；
     - **预期零误报项**：
       1. `docs/plans/20261201-data-platform-m0-audit.md`（`completed`）引用 `../archive/data-platform-console-handoff.md` 不被误报 `WS-LINK-003`；
       2. `AGENTS.md` 中的裸前缀示例（`/Users/`、`/home/`、`/mnt/`、`C:\`）不被误报 `WS-PATH-001`；
       3. `CLAUDE.md` 软链不重复报错；`demo/*.md`、`scripts/public-tunnel/README.md`、`testenv/x86/README.md`、`docs/plans/*.html`、`docs/archive/samples/` 全部零误报。
2. **修复副本基线转绿 + 逐项对比 `scripts/check-docs.mjs`**：
   - 在副本中移除两处手写索引表并打破该处 `based_on` 互指环，验证 `wsctl check --strict` 返回 `0`，统计计数精确等于 `data-agent` 真实文档量（11 Spec、3 ADR、4 Runbook、4 Plan、6 Archive）。
   - 核对 `scripts/check-docs.mjs` 全部文档规则（必备文件、5 层 Frontmatter/命名、相对链接与归档隔离、4 类本机绝对路径、防 ADR 索引漂移）均已被 `wsctl` 等价或更严格覆盖（补丁哈希门禁明确留归原仓脚本）。
3. **7 类变异故障注入（Mutation Verification）**：
   - 在已转绿的 `data-agent` 隔离副本上逐一注入以下 7 处破坏，每次运行 `wsctl check --format json` 并断言精确 `code`、`severity`、`file`、`line`、`col` 与退出码：
     1. `docs/specs/00-architecture.md` 将 `updated` 改为 `"2026-12-12"` → `WS-DATE-002`（ERROR，行 6）
     2. `docs/specs/00-architecture.md` 增加拼错键 `statuz: active` → `WS-SCHEMA-007`（ERROR，精确行号）
     3. `docs/specs/00-architecture.md` 正文插入 `[old](../archive/session-switch-latency.md)` → `WS-LINK-003`（ERROR）
     4. `docs/runbooks/desktop-release.md` 正文注入带具体用户名的 macOS 与 Windows 本机绝对路径（形如 `/Users/<user>/...` 与 `C:\Users\<user>\...`）→ `WS-PATH-001`（ERROR，双处均命中）
     5. `docs/README.md` 表格插入 `| [00-architecture](specs/00-architecture.md) |` → `WS-PATH-002`（ERROR）
     6. `docs/plans/20261202-prd-data-catalog-semantics.md` 改为 `plan_status: active`（其上游 `nl-data-ops-interaction.md` 更新更晚或推进上游日期）→ `WS-DRIFT-001`（WARN，`--strict` 退出码 `1`）
     7. `docs/orphan.md` 新增未归类文件 → `WS-SCHEMA-004`（ERROR）

### 关卡 4：L4 异质组合与故障鲁棒性（证明不是换皮硬编码）

1. **跨形态混搭仓**：构造 `layers: [specs, adr, plans]` + `modules.issues: true` 的混合仓，验证 `wsctl check`、`wsctl index`、`wsctl issue new`、`wsctl issue log`、`wsctl plans` 全部协同通过，互不误触发知识仓 `next_review` / `## 变更记录`。
2. **自定义 Layer 路径覆写仓**：构造 `{ id: specs, path: architecture }` + `{ id: adr, path: decisions-adr }` + `{ id: archive, path: legacy }`，验证全套校验、归档链接隔离、禁手写索引与投影全部跟随自定义路径生效。
3. **配置冲突与异常输入**：未知 Layer、重复 Layer、父子重叠路径、`adr` + `modules.decisions`、`archive` + `modules.archive` 全部报 `WS-CFG-005`（退出码 `2`）；循环 symlink 目录、损坏 YAML、空层目录全程 0 `panic`、0 死循环。

### 关卡 5：L5 性能、可调试性与终端人工体验抽查

1. **冷启动性能**：在 `data-platform-workspace` 与 `data-agent` 隔离副本各连跑 10 次 `wsctl check`，冷启动与中位耗时均 `< 100ms`（目标 `< 30ms`）。
2. **机器可读输出**：`wsctl check --format json | jq .`、`wsctl index --format json | jq .`、`wsctl status --format json | jq .` 在知识仓与代码仓均合法解析；`--verbose` 清晰打印命中 `.ws.yaml`、已挂载 Layer 清单、扫描文件数与各阶段耗时。
3. **终端可见输出人工走读**：亲眼审阅 `wsctl` 自身仓与 `data-agent` 副本的 `check`、`index`、`status`、`adr`、`plans --all`、`schema repo-plan --format md` 终端原文，确保无空列、无错别字、无管理仓残留文案（如“人员 0，方向 0”）。
4. **跨平台零 CGo 构建**：`make build-all`（`linux/amd64`、`darwin/arm64`、`windows/amd64`）全绿。

---

## 五 风险点与前置应对

| 风险点 | 根因 | 应对措施 |
|---|---|---|
| `require_changelog` / `line_limit` 默认值变更误伤存量仓 | Go 零值无法区分“未写”与“显式写 `false`/`0`” | `RulesConfig` 使用 `*bool` / `*int`，仅在指针为 `nil` 时按 `cfg.HasLayers()` 补默认值，并提供 L1 专项测试与 `make parity` 回归 |
| 真实仓存在 `based_on` 互指或历史计划链接归档 | 前置实测发现 `data-agent` 中已收口计划引用归档页，且存在一处 Spec↔ADR 互指环 | 角色明确拆为 `active`/`record`/`historical` 三档（`record` 允许历史追溯链）；`based_on` 互指环作为真实 DAG 缺陷由 `WS-LINK-004` 精准抓出 |
| `forbid_manual_index_globs` 误伤分层目录导航表 | `docs/README.md` 第一节合法地用表格列出 `[specs/](specs/)` 目录说明 | 表格链接检测严格区分“目录入口 / `README.md`”与“具体受控文档文件”，只拦截后者 |
| 循环符号链接导致 `WalkDir` 死循环或重复诊断 | 代码仓常见 `CLAUDE.md -> AGENTS.md` 或测试用软链 | 所有扫描入口记录 `filepath.EvalSymlinks` 规范化真实路径集合，已访问目录与文件自动跳过 |

---

## 六 验收实测记录（2026-12-12）

| 验收关卡 | 实测命令 / 范围 | 实测结果 | 状态 |
|---|---|---|---|
| L1 单元、契约与依赖 | `go test -count=1 -race ./...`、`go test -v -run TestContract ./internal/schema`、`go list` | 全部通过，0 竞态。12 份 Schema 在三种配置下编译通过，字段契约与枚举来源测试通过。人工核对和 `TestLayerDependencyDirection` 均通过，直接依赖保持 3 项。 | 通过 |
| L2 真实二进制 | `go test -v -count=1 ./e2e/...` | `TestRepoPresetBlackBox` 通过。5 层脚手架及投影和导出闭环退出 0，`adr` 与 `decisions` 输出一致，漂移严格模式退出 1，禁用命令和仓内导出退出 2。 | 通过 |
| L3A 知识仓 | 各阶段及收口 `make parity` | 每次均输出 `ALL 13 PARITY CHECKS PASSED!`，14 个导出文件通过比较，UTF-8 BOM CSV 字节一致。 | 通过 |
| L3B 自举 | `wsctl check --format json`、`wsctl check --strict` 及四项投影 | 首次在 `docs/adr/README.md` 的 46:153、47:164 报 `WS-PATH-002`。替换手写表并复核仍在双轨期的 v1 计划后，严格检查退出 0，0 ERROR / 0 WARN，清点为 2 Spec、2 ADR、3 Plan。 | 通过 |
| L3C 工程仓副本 | `data-agent` 原快照的独立副本，基线检查、旧脚本对照及 7 项变异 | 初次退出 1，捕获手写表和实际互指环。修复副本后严格检查退出 0，0 ERROR / 0 WARN，清点为 11 Spec、3 ADR、4 Runbook、4 Plan、6 Archive。变异定位见下表。 | 通过 |
| L4 混搭、覆写与鲁棒性 | `TestLayerCombinationsAndFaults`、`TestLayerConfiguration` | 混搭仓的校验、索引、事项创建与追加、计划视图通过。自定义路径下目录入口可链接，归档直链和手工总表被拦截。配置冲突全部退出 2，循环软链、空层、损坏 YAML 均无 panic 或卡死。 | 通过 |
| L5 性能、可调试性与构建 | 三仓各 10 次新进程；3 个 JSON 命令、`--verbose`、人工走读以及 `make build-all` | 30 次均低于 100 ms。三个仓的 `check`、`index`、`status` 共 9 份 JSON 均由 `jq` 解析，verbose 显示配置、挂载、扫描量及阶段耗时。两代码仓终端视图无管理仓计数文案。`go version -m` 核对 3 个目标均为 `CGO_ENABLED=0`。 | 通过 |

### 真实快照诊断与对照

- `wsctl` 原手写决策表命中 2 个错误。v1 迁移计划还在双轨期，首次另外报告 2 个真实契约漂移警告。复核兼容性和 13 组对拍后，记录复核日期并保留其活跃状态。
- `data-agent` 首次命中 31 条手写表错误和 1 条 `based_on` 环。环定位在 `docs/adr/0002-remove-inline-number-provenance.md:11:5`，路径经过 `docs/specs/interactive-artifacts.md` 并回到 ADR。分层目录导航、已完成计划引用归档、裸路径前缀、`CLAUDE.md` 软链及示例目录与 HTML 产物均无误报。
- 同一快照还暴露 6 条契约问题。归档演示文档的 `subtitle`、`file`、`theme` 分别在第 3、4、5 行触发 `WS-SCHEMA-007`。主目录路径在 `docs/plans/20261130-chat-first-capability-plan.md:267:112` 及 `docs/runbooks/desktop-troubleshooting.md:32:12`、`33:12` 触发 `WS-PATH-001`。在副本内把渲染元数据移入正文 YAML 示例，并把主目录路径改为占位符。
- 在原快照的另一份独立副本执行 `node scripts/check-docs.mjs`，旧脚本清点 33 篇文档、3 份 ADR、8 个补丁，0 错误、0 告警。对照确认两套工具都检查必备文件、五层文档类型和日期、ADR/Plan 命名、相对链接及本机路径。标准 Layer 允许 Spec/Runbook 省略 `status` 并默认为 `active`，归档目录入口可链接，ADR 文件清单改为实时投影。旧脚本在已迁移副本上报告 3 条静态 ADR 表缺行，`wsctl adr` 投影包含全部 3 份 ADR。补丁与锁文件仍由原仓脚本治理，原工作树只读核对。

### 变异证据

每次仅注入该项变化，读取 `check --format json` 并断言完整诊断集合。恢复后均复跑 `check --strict`，退出 0。

| 变异 | Code / Severity | File:Line:Col | 退出码 |
|---|---|---|---|
| 引号日期 | `WS-DATE-002` / ERROR | `docs/specs/00-architecture.md:6:10` | 1 |
| 拼错字段 | `WS-SCHEMA-007` / ERROR | `docs/specs/00-architecture.md:7:1` | 1 |
| 现行层直链历史文档 | `WS-LINK-003` / ERROR | `docs/specs/00-architecture.md:8:7` | 1 |
| macOS 与 Windows 本机绝对路径 | `WS-PATH-001` / ERROR（两条） | `docs/runbooks/desktop-release.md:8:1`、`docs/runbooks/desktop-release.md:9:1` | 1 |
| 手写索引表 | `WS-PATH-002` / ERROR | `docs/README.md:1:21` | 1 |
| 激活计划并推进上游日期 | `WS-DRIFT-001` / WARN | `docs/plans/20261202-prd-data-catalog-semantics.md:9:5` | 普通 0，严格 1 |
| 孤立 Markdown | `WS-SCHEMA-004` / ERROR | `docs/orphan.md:1:1` | 1 |

### 三仓冷启动与构建证据

计时使用独立进程的实际墙钟时间，单位 ms。首次与编译并行的知识仓样本最高 217.00 ms，未过门槛。下表为构建与测试结束后串行执行的完整复测，测量包含进程启动、加载、校验和输出。

| 仓库 | 10 次采样 | 中位 | 最大 |
|---|---|---|---|
| `wsctl` | 15.13, 15.05, 14.27, 14.89, 14.54, 14.40, 14.80, 15.75, 15.24, 15.44 | 14.97 | 15.75 |
| `data-agent` 隔离副本 | 23.15, 22.58, 22.28, 22.83, 22.25, 22.25, 22.21, 22.60, 22.84, 22.73 | 22.59 | 23.15 |
| `data-platform-workspace` | 58.69, 60.29, 60.43, 58.08, 59.06, 60.95, 60.54, 59.05, 61.30, 61.15 | 60.36 | 61.30 |

终端逐项核对 `check`、`index`、`status`、`adr`、`plans --all` 和 `schema repo-plan --format md`。代码仓分别扫描 10 和 33 篇受控 Markdown，核对索引、ADR 编号及计划内容与源文件相符。`make build-all` 生成 Linux amd64 ELF、macOS arm64 Mach-O、Windows amd64 PE，三者均为零 CGo。

### 代码评审复测（2026-12-12）

| 范围 | 实测证据 |
|---|---|
| 路径与角色 | 单测断言小写 REST 路由、通用主目录与临时目录路径、占位符和省略号放行，四类实名或挂载路径按行命中。知识仓原报错集合保持一致。自定义归档挂载的路径跳过检查、正文链接拦截和 `based_on` 拦截通过，包依赖方向测试通过。 |
| 投影与扫描 | ADR 输出「取代关系」列，自定义挂载导出至对应目录且源文档链接转成 `file://`，导出 `--check` 通过。混搭代码仓的 `weekly-draft` 返回 `WS-CFG-004`、退出码 2。挂载根与 `docs_root` 的隐藏子目录测试通过。 |
| 字段恢复 | 带拼错键的 ADR 保留计数、日期与 `based_on`，双向取代链没有额外 `WS-ADR-004`。无有效日期的计划照常计数且不触发日期顺序或漂移告警。 |
| 全量复测 | `go test -count=1 -race ./...`、`make parity`（13 组全部通过）、本仓 `wsctl check --strict` 及 `make build-all` 均通过。三平台构建元数据均为 `CGO_ENABLED=0`。 |
| `data-agent` 隔离副本 | 使用原始内容重新复制。首轮退出 1，报手写索引 31 条、额外字段 3 条、依赖环 1 条，`WS-PATH-001` 为 0，且归档计数已为 6。仅修复副本中的索引、额外字段及互指环后，严格检查退出 0，五层计数依次为 11、3、4、4、6。上轮三处主目录路径所在文件保持字节一致，七项变异的代码、级别、文件、行列和退出码均与上表一致。 |
