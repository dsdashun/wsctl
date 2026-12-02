---
title: wsctl CLI 验收标准规范
summary: 定义 wsctl 的长期验收标准，包含五层验收金字塔、WS-* 规则覆盖矩阵、CLI 黑盒读写闭环用例、全量对拍规范与性能可调试性门槛
doc_type: spec
updated: 2026-12-03
based_on:
  - docs/specs/01-architecture-and-contract.md
---

# wsctl CLI 验收标准规范

本规范定义 `wsctl` 的长期验收标尺与质量门槛，各项规则码、配置契约与状态流转不变量以 [架构设计与契约规范](01-architecture-and-contract.md) 为准。阶段性施工排期与具体版本对拍基线见 `docs/plans/` 下的对应计划文档。

---

## 一 验收理念与总原则

### 1.1 四类一手证据

`go test` 全绿只是底线，不能单独作为交付完成的判据。`wsctl` 的完整验收必须同时满足四类一手证据：

1. **包级单测证据**：覆盖每一条 `WS-*` 正反例、解析边界与竞态检查。
2. **黑盒写路径回读证据**：真实编译 `wsctl` 二进制在隔离临时工作区执行读写命令，写后重新运行 `wsctl check` 并回读文件字节与格式。
3. **真实工作区全量对拍证据**：以 `data-platform-workspace` 为基准样本，逐命令与旧版 `python3 tools/ws.py` 输出 diff 对拍，所有差异必须落在显式白名单内。
4. **异质工作区与故障注入证据**：用剥离 `team`/`portfolio`/`projects` 的单项目工作区验证通用性，用损坏输入验证不崩溃、不写坏原文件。

### 1.2 阻断级红线（零容忍缺陷）

出现以下任意情况，本次验收直接判定失败：

1. 任何输入触发进程 `panic` 或未捕获的异常退出。
2. 写操作（`issue new`/`issue log`/`export`/`init`）中途失败导致目标文件被截断、乱码或丢失原有内容。
3. 静态视图或导出文件写入了工作区仓库内部（违反仓外导出安全边界）。
4. 已知在 `ws.py` 下会报 `ERROR` 的源数据缺陷在 `wsctl` 下被静默放过（退出码 `0`）。

---

## 二 五层验收金字塔总览

| 层级 | 名称 | 执行方式 | 核心目标 |
|---|---|---|---|
| **L1** | 包级表驱动单元测试 | `go test -race ./...` | 验证 `config`/`frontmatter`/`loader`/`validator`/`renderer`/`mutate` 每条规则与边界条件 |
| **L2** | CLI 黑盒集成测试 | 编译真实 `wsctl` 二进制跑隔离临时目录 | 验证完整命令行参数解析、退出码、`issue` 读写闭环与 `export` 幂等性 |
| **L3** | 真实工作区全量对拍（Parity） | 对拍脚本并行执行 `wsctl` 与 `ws.py` | 验证迁移后行为、计数、排序、过滤与 10+ 投影视图零功能回退 |
| **L4** | 异质工作区与异常边界验收 | 单项目精简仓 + 故障注入夹具 | 验证“通用一类工作区”能力、禁用模块拦截、版本门禁与异常输入鲁棒性 |
| **L5** | 性能、可调试性与跨平台交付 | 基准计时 + JSON/Verbose 抽查 + 交叉编译 | 验证冷启动性能、`file:line:col` 准确性、`jq` 可消费性与零 CGo 多平台产物 |

---

## 三 逐层验收用例矩阵与硬判据

### 3.1 L1：规则覆盖与表驱动单测矩阵

要求每一条 `WS-*` 规则至少包含 1 个合法正例（0 诊断）与 1 个触发反例（精确断言 `Code`、`Severity`、`File`、`Line`）。核心覆盖清单如下：

| 规则域 | 必须覆盖的测试矩阵（正例 + 反例） |
|---|---|
| **Frontmatter 与日期（`WS-FM` / `WS-DATE`）** | 合法裸 ISO `2026-12-02`（正例）；缺少 `---` 边界、非法 YAML 缩进、frontmatter 为列表而非映射；带双引号 `"2026-12-02"` 或单引号 `'2026-12-02'`（必报 `WS-DATE-002` 并精确指向该行）；`2026-02-30` 非法日期；`next_review < updated`；`updated < created` |
| **通用 Schema 与分类（`WS-SCHEMA`）** | `doc_status` 省略默认为 `active`；误用 `status`/`review_by`；各实体必填字段缺失；枚举值拼写错误；未声明的多余字段（`WS-SCHEMA-007` 且精确指向键名行号）；`x-ws-enum` 动态枚举注入；JSON Pointer 反查行号与内置 Schema 防漂移契约校验；仓内出现未纳入分类且不在 `no_frontmatter_globs` 的孤立 `.md`；人员 `blocks` 与 `former_blocks` 重叠；方向/项目引用不存在的人员 ID |
| **链接与路径（`WS-LINK` / `WS-PATH`）** | 合法相对路径与带 `#anchor` 链接（正例）；代码块 ` ```...``` ` 内假链接与 `https://` 外链豁免（正例）；断链；相对路径用 `..` 跳出仓库根；活动页链向 `archive/` 内容页（`archive/README.md` 与 `archive/INDEX.md` 豁免）；活动页正文含绝对路径或波浪线路径；禁用清单页出现 `## 当前文档` |
| **变更记录与体积期限（`WS-CHANGELOG` / `WS-LIMIT`）** | 倒序且首行日期等于 `updated`（正例）；缺失 `## 变更记录`、表头错误、空数据行、日期正序、首行日期与 `updated` 不一致；活动页超 `line_limit` 行（WARN）；`next_review` / 里程碑 / 客户项目逾期（WARN）；人员超 `people_stale_days` 未更新（WARN）；`references/` 与 `issues/ISS-NNNNN.md` 豁免 150 行上限与变更记录检查 |
| **ADR 与归档链（`WS-ADR` / `WS-ARCHIVE`）** | 双向 `supersedes`/`superseded_by` 互指（正例）；`id` 与文件名前缀不一致；`scope` 与所在目录不一致；ADR 误填 `next_review`；仅单向指向或指向非 ADR 文件；归档页缺 `> 本页已` 首行墓碑；`superseded` 归档页 `superseded_by` 指向另一个归档页 |
| **参考原文与图源（`WS-REF` / `WS-DIAG`）** | `references/` 混入 `.pdf`/`.png`；文件名前缀日期与 `source_date` 不一致；`design/diagrams/` 混入 `.png`；文件名带 `_v2`/`最终版`/`草稿` 后缀；压缩态 `.drawio`（无 `<mxGraphModel`）；非法 JSON `.excalidraw`；非 UTF-8 编码文件；超 500KB（WARN）；`diagram_updated_date` 三级优先级（git clean log > `<mxfile modified>` > `mtime`） |
| **重点事项（`WS-ISSUE`）** | 活跃项填 `next_check`、收口项 `next_check: null`（正例）；目录下出现非 `ISS-\d{5}.md`；`id` 与文件名不一致；`participants` 重复或包含 `owner`；活跃项缺 `next_check`；`## 进展日志` 日期非倒序或最新日期晚于 `updated`；活跃数超 40 条或 `waiting`/`blocked` 缺 `waiting_on`（WARN） |

### 3.2 L2：CLI 二进制黑盒写路径闭环用例

使用编译出的真实 `wsctl` 二进制，把真实工作区复制到隔离临时目录后，按用户实际操作顺序串联跑通以下 4 组闭环：

1. **事项创建闭环（`issue new` -> `check` -> 回读）**
   - 用中文姓名传入 `--owner` 和 `--participants`（其中故意夹带一名与 `--owner` 相同的人员以及重复姓名），验证自动解析为人员 ID、自动去重且剔除主责。
   - 不传 `--next-check` 创建活跃项，验证落盘文件自动填入 `today + 7 天` 且为裸 ISO 日期，frontmatter 键序与 [架构设计与契约规范 §4.2-4.3](01-architecture-and-contract.md#43-mutate-状态流转不变量issue-new--issue-log) 一致、无 YAML alias。
   - 立即在工作区执行 `wsctl check --today <同日>`，断言退出码 `0` 且无新增 `ERROR`。
2. **编号归一化与查看闭环（`issue show`）**
   - 分别执行 `wsctl issue show 1`、`wsctl issue show ISS-1`、`wsctl issue show ISS-00001`，断言三者输出完全一致，顶部摘要正确展示状态、主责与协同人员中文名。
3. **事项跟进与原子拒绝闭环（`issue log` -> `check` -> 回读）**
   - **同日多条追加**：同一天连续调用两次 `issue log`，回读验证两条记录合并在同一 `### YYYY-MM-DD` 小节下且新记录在最上方。
   - **跨日倒序追加**：传 `--today` 为次日再追加一次，回读验证新日期小节插在旧日期小节上方，全文日期严格倒序。
   - **状态流转与前缀注入**：由 `open` 改为 `waiting` 并设 `--waiting-on "外部接口确认"`，验证日志自动带 `[状态：待开始 → 等待反馈]` 前缀；随后传 `--waiting-on none` 验证字段从 frontmatter 中移除；再传 `--status done` 验证 `next_check` 自动置为 `null`；最后传 `--status in_progress` 重开事项，验证 `next_check` 自动补回 `today + 7 天`。
   - **协同与主责切换**：`--add-participants`、`--remove-participants` 后再用 `--owner` 将一名原协同人升为主责，验证该人员自动从 `participants` 中移除。
   - **故障原子性**：传入不存在的 `--owner`、跳出仓库边界的 `--add-related`、或非法的 `--due` 日期，断言命令返回退出码 `2`（或非零），且目标 `ISS-NNNNN.md` 文件修改前后的 SHA-256 哈希完全一致。
   - 以上全部合法操作完成后执行 `wsctl check`，断言 0 ERROR。
4. **仓外导出与安全边界闭环（`export` & `team --csv`）**
   - 执行 `wsctl export --out <仓外临时目录>` 生成全套视图与 `team/roster.csv`，紧接着执行 `wsctl export --out <仓外临时目录> --check` 断言退出码 `0`（完全幂等）；任意修改其中一页后再跑 `--check` 断言退出码 `1`。
   - 检查导出的 Markdown 视图：非导出生成的仓内文件链接已转为 `file://` URI，相互引用的生成视图保留相对链接。
   - 传仓库内部相对路径或子目录给 `wsctl export --out` 与 `wsctl team --csv`，断言命令立即报错拒绝（退出码 `2`）且未在仓库内创建任何文件。
5. **内置 Schema 查看与仓外导出闭环（`schema`）**
   - 执行 `wsctl schema --list`、`wsctl schema <entity>`（含 `.ws.yaml` 动态枚举注入）、`wsctl schema <entity> --raw`（无 `.ws.yaml` 目录回退）与 `wsctl schema --all --out <仓外目录>`，验证输出均为合法 Draft 2020-12 JSON Schema 且不含内部 `x-ws-*` 扩展键；传仓内路径给 `wsctl schema --all --out` 时断言返回退出码 `2`（`WS-EXPORT-001`）。

### 3.3 L3：真实工作区全量对拍规范（Parity Test）

#### 基准样本选取原则

对拍须选定至少一个全模块启用的真实工作区作为基准样本，并在执行时固定 `--today` 参数以保证逾期计算与周报时间窗可复现；具体样本名称、冻结日期与实体基线计数在各期施工计划（`docs/plans/`）中登记。

#### 自动化对拍命令清单

仓库 `scripts/` 下提供对拍脚本，在固定 `--today` 下同时驱动 `python3 tools/ws.py` 与 `wsctl` 对比以下全部命令矩阵：

| 序号 | `tools/ws.py` 命令 | `wsctl` 对应命令 | 对比标准 |
|---|---|---|---|
| 1 | `--check --today <D>` | `check --today <D>` | 同为退出码 `0`；0 ERROR；WARN 数量与涉及文件/条目语义逐条一致；统计实体计数完全相等 |
| 2 | `--check --strict --today <D>` | `check --strict --today <D>` | 退出码与当前告警状态一致（无告警同为 `0`，有告警同为 `1`；并固定未来日期验证有告警时同为 `1`） |
| 3 | `--index` / `--index data-agent` / `--index dbaas` | `index` / `index data-agent` / `index dbaas` | 逐行对比（仅允许白名单第 1 条命令提示差异） |
| 4 | `--status --today <D>` | `status --today <D>` | 逐行对比（仅允许白名单第 1 条差异） |
| 5 | `--overview --today <D>` | `overview --today <D>` | 逐行对比（仅允许白名单第 1 条差异） |
| 6 | `--milestones --today <D>` | `milestones --today <D>` | 逐行对比 |
| 7 | `--engagements` | `engagements` | 逐行对比（仅允许白名单第 1 条差异） |
| 8 | `--team` | `team` | 逐行对比 |
| 9 | `--export-csv <A>` | `team --csv <B>` | **字节级完全一致**（含开头 UTF-8 BOM `\ufeff` 与换行符） |
| 10 | `--decisions` | `decisions` | 逐行对比 |
| 11 | `--weekly-draft --today <D>` | `weekly-draft --today <D>` | 逐行对比（允许白名单第 1、2 条差异） |
| 12 | `--issues` / `--issue-all` / `--scope` / `--owner` / `--member` / `--issue-status` / `--by-member` | `issue list`（各过滤组合）/ `issue by-member` / `issue show` | 逐行对比（仅允许白名单第 1 条差异） |
| 13 | `--out <DirA>` | `export --out <DirB>` | 导出文件相对路径集合完全一致；逐文件 diff（仅允许白名单第 1 条与生成头注释差异） |

#### 显式允许差异白名单

对拍时除以下 3 类显式登记的预期演进差异外，任何文本、排序、数字或退出码差异均判定为回归缺陷，必须修复到完全对齐：

1. **CLI 自引用提示文案**：旧输出中的 `python3 tools/ws.py ...` 提示语替换为 `wsctl ...`（含生成文件首行注释）。
2. **周报底稿提示语配置化**：`wsctl weekly-draft` 顶部提示语从 `.ws.yaml` 的 `weekly.header_note` 读取，不再在二进制中硬编码特定方向名称。
3. **`check` 诊断格式升级**：`wsctl check` 新增 `[WS-*]` 规则码与 `:line:col` 位置前缀；对拍脚本剥离规则码与行列号前缀后，按“严重级别 + 文件路径 + 问题语义”逐条匹配，确认无漏报、无误报。
4. **通用数量与作用域去硬编码**：`index` 与 `overview` 中原硬编码的“五个投入方向”与“团队级决策”改由 `.ws.yaml` 实际方向数量与 `workspace.root_scope_label` 动态生成。

### 3.4 L4：异质工作区与异常边界验收

1. **单项目精简工作区（通用性试金石）**
   - 在空临时目录执行 `wsctl init --preset project` 生成如 [架构设计与契约规范 §2.5 示例 B](01-architecture-and-contract.md#示例-b单项目精简工作区异质场景验证基准) 所示的配置（`team: false`, `portfolio: false`, `projects: false`）。
   - 执行全流程：`wsctl check`（0 ERROR）-> `wsctl index` -> 新建 `decisions/0001-arch.md` 并运行 `wsctl decisions` -> 执行 `wsctl issue new --scope project --owner zhang-san ...`、`wsctl issue log 1 "推进完成" --status done`、`wsctl issue by-member` -> 再次 `wsctl check`（0 ERROR）。
   - 验证禁用拦截：在该工作区运行 `wsctl team`、`wsctl overview`、`wsctl milestones`、`wsctl engagements`，断言全部返回退出码 `2` 且报错提示需开启对应 `.ws.yaml` 模块。
2. **寻根与目录无关性**
   - 在嵌套 3 层的子目录中不传 `--root` 执行 `wsctl check` 与 `wsctl issue list`，结果与在工作区根目录执行完全一致。
   - 在不包含任何 `.ws.yaml` 的独立目录执行 `wsctl check`，断言返回退出码 `2` 且报 `WS-CFG-000`。
3. **版本与配置契约门禁**
   - `schema_version: 99` -> 退出码 `2`，报 `WS-CFG-001`。
   - `min_cli_version: "9.9.9"` -> 退出码 `2`，报 `WS-CFG-002`。
   - `modules.projects: true` 且 `modules.portfolio: false` -> 退出码 `2`，报 `WS-CFG-003`。
   - `.ws.yaml` 语法错误 -> 退出码 `2`。
4. **故障注入鲁棒性**
   - 构造损坏的 frontmatter、含非法 UTF-8 字节的 `.drawio`、空 `issues/` 目录、权限为只读的 `ISS-00001.md` 执行 `issue log`，断言均正常返回非零退出码并打印可读错误，全程 0 `panic`。

### 3.5 L5：性能、可调试性与跨平台交付验收

1. **冷启动性能**：在 `data-platform-workspace` 上连续运行 10 次 `wsctl check`，冷启动与中位耗时均须小于 `100ms`（目标小于 `30ms`），相比 `python3 tools/ws.py --check` 有显著提速。
2. **可调试性核验**：
   - 执行 `wsctl check --format json`，输出须能直接被 `jq` 解析，且顶层至少包含 `schema_version`、`root`、`summary`、`diagnostics`（每项含 `severity`、`code`、`file`、`line`、`col`、`message`）字段。
   - 执行 `wsctl check --verbose`，`stderr` 必须输出命中的 `.ws.yaml` 路径、启用模块清单、扫描文件数与各阶段耗时。
   - 人工抽查：在临时复制仓库中人为制造 3 处错误（带引号日期、断链、倒序错误变更记录），核对 `wsctl check` 输出的 `file:line:col` 与源文件实际行列完全一致。
3. **跨平台零 CGo 构建**：在 `CGO_ENABLED=0` 下完成 `linux/amd64`、`darwin/arm64`、`windows/amd64` 三个目标平台构建且无警告错误。
