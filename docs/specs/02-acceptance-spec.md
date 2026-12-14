---
title: wsctl CLI 验收标准规范
summary: 定义 wsctl 的长期验收标准，包含五层验收金字塔、WS-* 规则覆盖矩阵、多形态真实仓（知识仓与工程代码仓）对拍规范、CLI 黑盒读写闭环与性能可调试性门槛
doc_type: spec
updated: 2026-12-14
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
3. **多形态真实仓全量对拍证据**：同时覆盖存量全模块知识仓（与旧版 `tools/ws.py` 13 组逐项对拍，保证零回归）与工程代码仓（3 层自举仓 `wsctl` 自身 + 5 层参考工程代码仓与其文档校验规则逐项对拍并做故障注入验证）。
4. **异质组合与故障注入证据**：用单项目精简仓、自定义 Layer 路径覆写仓、跨形态混搭仓（`layers` 叠加 `issues`）验证组合自由度，用损坏输入、路径重叠、循环依赖与循环软链验证不崩溃、不误伤、不写坏原文件。

### 1.2 阻断级红线（零容忍缺陷）

出现以下任意情况，本次验收直接判定失败：

1. 任何输入触发进程 `panic`、无限递归或未捕获的异常退出。
2. 写操作（`issue new`/`issue log`/`export`/`init`）中途失败导致目标文件被截断、乱码或丢失原有内容。
3. 静态视图或导出文件写入了工作区仓库内部（违反仓外导出安全边界）。
4. 已知在 `ws.py` 或代码仓既有文档门禁下会报 `ERROR` 的文档缺陷在 `wsctl` 下被静默放过（退出码 `0`）。
5. 配置了 `layers:` 的工程代码仓误扫 `packages/`、`demo/`、`testdata/`、`vendor/` 等受控边界外的代码/样例目录并产生误报。

---

## 二 五层验收金字塔总览

| 层级 | 名称 | 执行方式 | 核心目标 |
|---|---|---|---|
| **L1** | 包级表驱动单元测试 | `go test -race ./...` | 验证 `config`/`frontmatter`/`schema`/`layer`/`loader`/`validator`/`renderer`/`mutate` 每条规则与边界条件 |
| **L2** | CLI 黑盒集成测试 | 编译真实 `wsctl` 二进制跑隔离临时目录 | 验证完整命令行参数解析、退出码、`issue` 读写闭环、`init --preset repo` Layer 闭环与 `export` 幂等性 |
| **L3** | 多形态真实仓全量对拍（Parity） | 三仓验证：知识仓对拍脚本 + 3 层自举仓 + 5 层真实代码仓 | 验证存量知识仓 13 组零回归、代码仓文档治理全量覆盖且零误伤 |
| **L4** | 异质组合与异常边界验收 | 单项目仓 + 跨形态混搭仓 + 故障注入夹具 | 验证 Layer 自由组合、自定义路径、禁用模块/Layer 拦截、版本/冲突门禁与异常输入鲁棒性 |
| **L5** | 性能、可调试性与跨平台交付 | 三仓基准计时 + JSON/Verbose 抽查 + 交叉编译 | 验证冷启动性能、`file:line:col` 准确性、`jq` 可消费性与零 CGo 多平台产物 |

---

## 三 逐层验收用例矩阵与硬判据

### 3.1 L1：规则覆盖与表驱动单测矩阵

要求每一条 `WS-*` 规则至少包含 1 个合法正例（0 诊断）与 1 个触发反例（精确断言 `Code`、`Severity`、`File`、`Line`）。核心覆盖清单如下：

| 规则域 | 必须覆盖的测试矩阵（正例 + 反例） |
|---|---|
| **Frontmatter 与日期（`WS-FM` / `WS-DATE`）** | 合法裸 ISO `2026-12-02`（正例）；缺少 `---` 边界、非法 YAML 缩进、frontmatter 为列表而非映射；带双引号 `"2026-12-02"` 或单引号 `'2026-12-02'`（必报 `WS-DATE-002` 并精确指向该行）；`2026-02-30` 非法日期；`next_review < updated`；`updated < created` |
| **通用 Schema 与分类（`WS-SCHEMA`）** | `doc_status` 省略默认为 `active`；误用 `status`/`review_by`；各实体必填字段缺失；枚举值拼写错误；未声明的多余字段（`WS-SCHEMA-007` 且精确指向键名行号）；`x-ws-enum` 动态枚举注入；JSON Pointer 反查行号与全部 12 份内置 Schema 防漂移契约校验；孤立 `.md` 检测（传统仓全仓、`layers` 仓收敛至 `docs_root` 内且放行仓外代码目录与非 `.md` 随附文件）；人员 `blocks` 与 `former_blocks` 重叠；方向/项目引用不存在的人员 ID |
| **标准 Layer 插件与配置（`WS-CFG` / `WS-PLAN` / `WS-DRIFT`）** | 5 个标准 Layer（`specs`/`adr`/`runbooks`/`plans`/`archive`）正常加载与自定义 `path` 覆盖（正例）；每个 Layer 的 `CommandSpec` 元数据完整且合法状态与内置 Schema 对齐、`internal/layer` 零 `cobra` 依赖；未知/重复 Layer ID、路径重叠或父子包含、与 `modules.decisions`/`modules.archive`/`modules.portfolio` 语义冲突（均报 `WS-CFG-005`）；`doc_type` 与所在层不匹配（`WS-SCHEMA-003`）；`specs`/`runbooks` 省略 `status` 默认 `active`（正例）；`archive` 非 `archived`（反例）；Plan 非 `YYYYMMDD-<slug>.md`（`WS-PLAN-001`）与 `updated < created`（`WS-DATE-004`）；`plan_status: active` 且上游 `based_on` 文档 `updated`/ADR `date` 更新时触发 `WS-DRIFT-001`（WARN），`completed` 计划不触发漂移（正例） |
| **链接、依赖 DAG 与路径（`WS-LINK` / `WS-PATH`）** | 合法相对路径、URL 编码中文文件名、带 `#anchor` 与带标题链接（正例）；fenced code 与行内代码内假链接及外链豁免（正例）；断链（`WS-LINK-001`）；`..` 跳出仓根（`WS-LINK-002`）；`active` 层（`specs`/`runbooks`）链向 `historical` 层内容页报 `WS-LINK-003`，而链接目录入口（`archive/`、`archive/README.md`）或 `record` 层（已收口 `plans`）历史引用放行（正例）；`based_on` 断链、非归档文档 `based_on` 归档页、2 节点与 3 节点循环依赖均报 `WS-LINK-004`；`layers` 仓实名路径（`/Users/<user>`、`/home/<user>`、`C:\Users\<user>`）及宿主盘符挂载路径（`/mnt/<drive>/`）报 `WS-PATH-001`，放行 `/users/me` 等 REST 路由、`~/` 与 `/tmp/` 通用路径、占位符、省略号和裸前缀，传统知识仓保持原检测口径；禁手写索引页（`WS-PATH-002`）在 `layers` 仓拦截表格行内直链受控非 `README.md` 文档并放行目录入口链接，传统仓保持拦截 `## 当前文档` |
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
   - 执行 `wsctl schema --list`、`wsctl schema <entity>`（含 `.ws.yaml` 动态枚举注入与新增 4 份 `repo-*` Schema）、`wsctl schema <entity> --raw`（无 `.ws.yaml` 目录回退）与 `wsctl schema --all --out <仓外目录>`，验证输出均为合法 Draft 2020-12 JSON Schema 且不含内部 `x-ws-*` 扩展键；传仓内路径给 `wsctl schema --all --out` 时断言返回退出码 `2`（`WS-EXPORT-001`）。
6. **标准代码仓 Layer 脚手架与全链路闭环（`init --preset repo` -> 投影 -> 漂移 -> 导出）**
   - 在空临时目录执行 `wsctl init --preset repo`，立即运行 `wsctl check` 断言退出码 `0`（0 ERROR、0 WARN）。
   - 依次写入合法 `docs/specs/*.md`、`docs/adr/0001-*.md`、`docs/runbooks/*.md`、`docs/plans/YYYYMMDD-*.md`（含 `plan_status: active` 与 `based_on`）、`docs/archive/*.md` 及非受控的 `packages/demo/README.md` 与 `CLAUDE.md -> AGENTS.md` 软链。
   - 串联执行 `wsctl check`、`wsctl index`、`wsctl index specs`、`wsctl index plans`、`wsctl status`、`wsctl specs`、`wsctl runbooks`、`wsctl adr`、`wsctl decisions`（断言与 `adr` 输出一致）、`wsctl plans`、`wsctl plans --all`、`wsctl archive` 与 `wsctl export --out <仓外目录> [--check]`，断言均返回退出码 `0` 且不误报 `packages/` 与软链。
   - 将上游 Spec 的 `updated` 推进至晚于活跃 Plan 的 `updated`，断言 `wsctl check` 报 `WS-DRIFT-001`（非严格模式退出码 `0`，`--strict` 退出码 `1`），且 `wsctl status` 与 `wsctl plans` 均标出漂移提醒。
   - 校验禁用拦截：在该代码仓运行 `wsctl team`、`wsctl overview`、`wsctl engagements`、`wsctl weekly-draft`、`wsctl issue list`，在裁剪掉 `plans` 或 `runbooks` Layer 的仓运行 `wsctl plans` / `wsctl runbooks`，断言均返回退出码 `2`（`WS-CFG-004`）。
7. **上下文感知动态菜单与五层统一只读子命令闭环（v0.3）**
   - **多上下文 `--help` 菜单裁剪验证**：分别在 6 种上下文运行 `wsctl --help` 并断言可见分组与命令列表精确匹配：
     1. 5 层代码仓：仅显示 `core`（`check`/`index`/`status`/`export`）、`domain`（`specs`/`adr`/`runbooks`/`plans`/`archive`）与 `tooling`（`init`/`schema`/`version`），绝不出现 `issue`/`team`/`overview`/`milestones`/`engagements`/`weekly-draft`/`decisions`。
     2. 3 层代码仓（`specs` + `adr` + `plans`）：`domain` 仅出现 `specs`/`adr`/`plans`，绝不出现 `runbooks`/`archive` 及知识仓命令。
     3. 混搭仓（`specs` + `adr` + `modules.issues: true`）：`domain` 出现 `specs`/`adr`/`issue`，不出现 `team`/`overview`/`weekly-draft`。
     4. 传统多模块知识仓：`domain` 按启用模块显示 `overview`/`milestones`/`engagements`/`team`/`decisions`/`weekly-draft`/`issue`，绝不出现 `specs`/`adr`/`runbooks`/`plans`/`archive`。
     5. 无 `.ws.yaml` 空目录与损坏 `.ws.yaml` 目录：`wsctl --help` 均返回退出码 `0`，仅显示 `core` 与 `tooling` 两组并附初始化提示。
     6. 从仓外空目录传入 `wsctl --root <5层代码仓> --help`：菜单正确反映目标仓挂载的 5 个 Layer。
   - **五层统一 `list` 与 `show` 闭环**：在 5 层代码仓逐一对 `specs`/`adr`/`runbooks`/`plans`/`archive` 验证：
     - `wsctl <layer>` 与 `wsctl <layer> list` 输出一致；`--status` 合法多值过滤准确、非法枚举返回退出码 `2`；`--all` 展开默认隐藏的 `archived`/收口计划；`--q` 关键词过滤准确；`--format json` 可被 `jq` 解析且含 `layer`/`path`/`count`/`items`。
     - `wsctl <layer> show <target>` 验证精确路径、slug、ADR 短编号（`1`/`0001`/`ADR-0001`）与 Plan 日期前缀匹配；验证 `referenced_by` 实时反算准确（上游 Spec `show` 可见引用它的 ADR 与 Plan）；验证 `--meta-only` 与 `--format json`；验证不存在目标与多篇歧义目标均返回退出码 `2`。

### 3.3 L3：多形态真实仓全量对拍与验证规范（Parity & Real-Repo Test）

L3 由两轨并行组成，缺一不可：

#### L3-A：存量全模块知识仓零回归对拍（参考知识工作区）

对拍须选定全模块启用的真实工作区作为基准样本，并在执行时固定 `--today` 参数以保证逾期计算与周报时间窗可复现；具体样本名称、冻结日期与实体基线计数在各期施工计划（`docs/plans/`）中登记。

#### 自动化对拍命令清单

仓库 `scripts/` 下提供对拍脚本，在固定 `--today` 下同时驱动 `python3 tools/ws.py` 与 `wsctl` 对比以下全部命令矩阵：

| 序号 | `tools/ws.py` 命令 | `wsctl` 对应命令 | 对比标准 |
|---|---|---|---|
| 1 | `--check --today <D>` | `check --today <D>` | 同为退出码 `0`；0 ERROR；WARN 数量与涉及文件/条目语义逐条一致；统计实体计数完全相等 |
| 2 | `--check --strict --today <D>` | `check --strict --today <D>` | 退出码与当前告警状态一致（无告警同为 `0`，有告警同为 `1`；并固定未来日期验证有告警时同为 `1`） |
| 3 | `--index` / `--index <blockA>` / `--index <blockB>` | `index` / `index <blockA>` / `index <blockB>` | 逐行对比（仅允许白名单第 1 条命令提示差异） |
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

#### L3-B：工程代码仓双规模真实仓验证（3 层自举 + 5 层对拍 + 隔离故障注入）

1. **3 层自举吃狗粮（`wsctl` 自身仓库：`specs + adr + plans`）**：
   - 在 `wsctl` 仓根配置 `.ws.yaml`（装配 `specs`、`adr`、`plans`），验证 `wsctl check` 0 ERROR，验证 `wsctl index`、`wsctl status`、`wsctl adr`、`wsctl plans --all` 与仓内真实文档数及状态逐条吻合；验证在 `docs/adr/README.md` 存在手写决策表时 `WS-PATH-002` 准确触发，移除手写表改为 `wsctl adr` 投影说明后复跑转绿。
2. **5 层工程代码仓对拍（参考 5 层代码仓，`specs + adr + runbooks + plans + archive`）**：
   - 在隔离副本或接入后配置 `.ws.yaml`，与原 `scripts/check-docs.mjs` 的文档门禁能力逐项对照，验证覆盖全部必备文件、5 层 Frontmatter 与命名、相对链接与归档隔离、全平台绝对路径泄露与 ADR 索引防漂移；确认仓内 `demo/`、`scripts/`、`testenv/`、`CLAUDE.md` 软链及随附 `.html` 产物零误报。
   - **隔离副本变异故障注入（Mutation Verification）**：严禁只看真实仓绿灯。必须在真实代码仓的隔离临时副本上人为注入至少 7 类典型缺陷并逐项核对精确 `Code`、`Severity`、`File`、`Line`、`Col`：
     1. Spec 带引号 `updated: "2026-12-12"` -> `WS-DATE-002`
     2. Spec 出现未声明键名（如 `next_reivew`）-> `WS-SCHEMA-007`
     3. Spec 正文链接 `../archive/...` -> `WS-LINK-003`
     4. Spec 正文注入带具体用户名的 macOS 或 Windows 本机绝对路径（形如 `/Users/<user>/...` 或 `C:\Users\<user>\...`）-> `WS-PATH-001`
     5. `docs/README.md` 表格内手写 `[spec](specs/00-architecture.md)` -> `WS-PATH-002`
     6. `based_on` 制造 2 节点互指环 -> `WS-LINK-004`
     7. 将某计划改为 `plan_status: active` 且上游 Spec `updated` 晚于该计划 -> `WS-DRIFT-001`（WARN，`--strict` 返回 `1`）

### 3.4 L4：异质组合与异常边界验收

1. **单项目精简工作区（经典模块裁剪试金石）**
   - 在空临时目录执行 `wsctl init --preset project` 生成如 [架构设计与契约规范 §2.5 示例 B](01-architecture-and-contract.md#示例-b单项目精简工作区异质场景验证基准) 所示的配置（`team: false`, `portfolio: false`, `projects: false`）。
   - 执行全流程：`wsctl check`（0 ERROR）-> `wsctl index` -> 新建 `decisions/0001-arch.md` 并运行 `wsctl decisions` -> 执行 `wsctl issue new --scope project --owner zhang-san ...`、`wsctl issue log 1 "推进完成" --status done`、`wsctl issue by-member` -> 再次 `wsctl check`（0 ERROR）。
   - 验证禁用拦截：在该工作区运行 `wsctl team`、`wsctl overview`、`wsctl milestones`、`wsctl engagements`、`wsctl plans`，断言全部返回退出码 `2` 且报错提示需开启对应 `.ws.yaml` 模块或挂载对应 Layer。
2. **跨形态混搭仓与自定义路径覆写（Layer 插件架构试金石）**
   - 构造装配 `layers: [{ id: specs, path: specs }, { id: adr, path: adr }, { id: plans }]` 且同时启用 `modules.issues: true` 的混合仓库：验证自定义路径正常加载、ADR 含取代关系列且按挂载路径导出、`wsctl index` 完整投影三层与活跃事项、`wsctl issue new` -> `issue log` -> `check` 全闭环 0 ERROR，且不因开启 `issues` 误触知识仓的 `next_review` 或 `## 变更记录` 强制门禁。
3. **寻根与目录无关性**
   - 在嵌套 3 层的子目录中不传 `--root` 执行 `wsctl check` 与 `wsctl issue list` / `wsctl plans`，结果与在工作区根目录执行完全一致。
   - 在不包含任何 `.ws.yaml` 的独立目录执行 `wsctl check`，断言返回退出码 `2` 且报 `WS-CFG-000`。
4. **版本与配置契约门禁**
   - `schema_version: 99` -> 退出码 `2`，报 `WS-CFG-001`。
   - `min_cli_version: "9.9.9"` -> 退出码 `2`，报 `WS-CFG-002`。
   - `modules.projects: true` 且 `modules.portfolio: false` -> 退出码 `2`，报 `WS-CFG-003`。
   - 未知 Layer ID、重复 Layer ID、两个 Layer 挂载路径互为父子（如 `docs` 与 `docs/specs`）、同时挂载 `adr` Layer 与 `modules.decisions: true` -> 退出码 `2`，报 `WS-CFG-005`。
   - `.ws.yaml` 语法错误 -> 退出码 `2`。
5. **故障注入鲁棒性**
   - 构造损坏的 frontmatter、含非法 UTF-8 字节的 `.drawio`、空 `issues/` 目录、空 `docs/plans/` 目录、指向自身的循环 symlink 目录、权限为只读的 `ISS-00001.md` 执行 `issue log`，断言均正常返回预期退出码并打印可读错误，全程 0 `panic`、0 死循环。验证 Layer 与 `docs_root` 跳过隐藏子目录，含额外字段的 ADR 仍计入统计且双向取代链无连锁误报。

### 3.5 L5：性能、可调试性与跨平台交付验收

1. **冷启动性能**：在全模块知识工作区与 5 层工程代码仓上各连续运行 10 次 `wsctl check`，冷启动与中位耗时均须小于 `100ms`（目标小于 `30ms`）。
2. **可调试性核验**：
   - 在知识仓与代码仓分别执行 `wsctl check --format json`，输出须能直接被 `jq` 解析，且顶层至少包含 `schema_version`、`root`、`summary`、`diagnostics`（每项含 `severity`、`code`、`file`、`line`、`col`、`message`）字段。
   - 执行 `wsctl check --verbose`，`stderr` 必须输出命中的 `.ws.yaml` 路径、启用模块/挂载 Layer 清单、扫描文件数与各阶段耗时。
   - 人工抽查：在临时复制仓库中人为制造错误（带引号日期、断链、倒序错误变更记录、手写索引表、契约漂移），核对 `wsctl check` 输出的 `file:line:col` 与源文件实际行列完全一致。
3. **跨平台零 CGo 构建**：在 `CGO_ENABLED=0` 下完成 `linux/amd64`、`linux/arm64`、`darwin/arm64`、`darwin/amd64`、`windows/amd64` 五个目标平台静态构建并生成基名 `checksums.txt`，通过 `sha256sum -c`、`go version -m`（`CGO_ENABLED=0`）及 Linux 产物无动态库依赖校验。
