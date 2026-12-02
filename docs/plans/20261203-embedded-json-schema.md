---
title: wsctl 内置 JSON Schema 校验引擎与导出改造计划
summary: 将 8 类核心实体的单文件字段结构收口至内置 Draft 2020-12 JSON Schema（go:embed），运行时注入 .ws.yaml 动态枚举并保留 yaml.Node 行列号与裸日期校验，同时新增 wsctl schema 导出子命令
doc_type: plan
plan_status: completed
created: 2026-12-03
updated: 2026-12-03
based_on:
  - docs/specs/01-architecture-and-contract.md
  - docs/specs/02-acceptance-spec.md
---

# wsctl 内置 JSON Schema 校验引擎与导出改造计划

本计划定义 `wsctl` 将单文件字段结构校验迁移至内置标准 JSON Schema（Draft 2020-12）的设计方案、边界划分与分阶段施工拆解。现有系统架构契约见 [架构设计与契约规范](../specs/01-architecture-and-contract.md)，长期测试标准见 [CLI 验收标准规范](../specs/02-acceptance-spec.md)。

> **契约同步说明**：本计划当前为 `proposed` 态，待确认进入施工后原地改为 `active`；[docs/specs/](../specs/01-architecture-and-contract.md) 只描述系统已落地的当前状态，对应 Spec 变更在各施工阶段与代码同提交落地（见第四节同步清单）。

---

## 一 背景、目标与边界

### 1.1 问题背景

当前 `wsctl` 的实体字段规则（必填项、类型、废弃字段、内置枚举）以过程式 `if` 语句分散写在 `internal/loader/` 下 7 个 Go 文件中，带来三个维护问题：

1. **规则不可一眼审视**：查看某个实体的完整字段定义需要通读对应 loader 源码，难以与文档和 AI 消费侧保持一致。
2. **样板代码重复**：各 loader 重复编写必填、类型、列表元素和废弃字段判断。
3. **缺少多余字段拦截**：除显式硬编码的 `status` 与 `review_by` 外，拼错的 frontmatter 字段名（如 `next_reivew`）当前会被静默忽略。

### 1.2 改造目标

1. **内置 JSON Schema 作为单文件结构 SSOT**：在仓内维护 8 份标准 Draft 2020-12 `.schema.json` 文件，通过 `//go:embed` 打进二进制，与 Go 消费代码同版本演进。
2. **动态枚举零双写**：内置状态机直接声明在 `.schema.json`；来自 `.ws.yaml` 的业务枚举在运行时注入内存 Schema 副本，同时用于校验和导出。
3. **不丢 YAML AST 诊断精度**：保留裸 ISO 日期引号校验（`WS-DATE-002`）与精确 `file:line:col` 定位，补齐未知字段拦截（`additionalProperties: false`）。
4. **提供 `wsctl schema` 导出命令**：实时输出结合当前工作区 `.ws.yaml` 的标准 JSON Schema 或人类可读字段表，供人、AI 与 IDE（YAML Language Server）直接消费。

### 1.3 明确非目标（硬边界）

1. **不支持外部业务仓覆盖内置实体 Schema**：内置实体的字段名与状态机被 `renderer`、`mutate` 强消费，不允许通过 `.ws.yaml` 指向外部 Schema 文件去改写内置实体契约，防止二进制与外部契约双源漂移。
2. **不把语义与跨文件门禁硬塞进 JSON Schema**：以下规则继续由 Go 层负责：
   - YAML AST 裸 ISO 日期无引号校验（`WS-DATE-002`）
   - 同文件跨字段时序比较（`next_review >= updated`、`updated >= created`）
   - 路径与文件名一致性（`id` 与文件名一致、`scope` 与目录一致、`source_date` 与文件名前缀一致）
   - 跨文件引用与图约束（`owner`/`participants` 存在于 `team/people/*.yaml`、`project` 存在于有效项目、ADR `supersedes`/`superseded_by` 双向链、`related`/`profile` 路径存在且不指归档）
   - 正文结构校验（`## 变更记录`、`## 进展日志`、归档首行墓碑前缀）
3. **本阶段暂不包含 `.ws.yaml` 自身 Schema 化与自定义文档类型扩展**：待内置 8 类实体跑稳后再评估是否单独开计划扩展自定义 `glob -> schema.json`。

---

## 二 目标架构与关键设计决策

### 2.1 包边界与单向依赖

新增 `internal/schema` 包，严格保持单向依赖，不引入包级可变全局状态：

```text
internal/
├── schema/
│   ├── schemas/                 # //go:embed 内置 Draft 2020-12 JSON Schema 文件
│   │   ├── doc.schema.json
│   │   ├── project.schema.json
│   │   ├── block-status.schema.json
│   │   ├── decision.schema.json
│   │   ├── archive.schema.json
│   │   ├── reference.schema.json
│   │   ├── issue.schema.json
│   │   └── person.schema.json
│   ├── registry.go              # 实体清单、embed 加载、按 .ws.yaml 动态注入枚举（Hydrate）
│   ├── validator.go             # 编译与校验入口：AST 裸日期预检 + JSON Schema 校验 + 诊断转换
│   ├── yamlbridge.go            # *yaml.Node -> JSON-compatible value 转换 & JSON Pointer 反查 Line/Col
│   └── render.go                # Markdown 字段表投影（供 wsctl schema --format md）
```

依赖方向：`cli -> schema -> config / frontmatter / diag`；`loader -> schema`。`renderer` 与 `mutate` 不直接依赖 `internal/schema`（`mutate` 仍通过复跑 `loader` 触发写前自检）。

### 2.2 第三方依赖调整

引入纯 Go、零 CGo、完整兼容 Draft 2020-12 的校验库 `github.com/santhosh-tekuri/jsonschema/v6`，不手写半成品 JSON Schema 解释器。实施时须同步更新 [架构设计与契约规范 §4.1](../specs/01-architecture-and-contract.md#41-依赖与目录结构) 与 [AGENTS.md](../../AGENTS.md) 中的外部依赖清单（由 2 个扩展为 3 个：`cobra`、`yaml.v3`、`jsonschema/v6`）。

### 2.3 八类内置实体 Schema 清单

| 实体 ID | Schema 文件 | 覆盖路径 | 动态注入自 `.ws.yaml` 的字段 |
|---|---|---|---|
| `doc` | `doc.schema.json` | 治理页与方向普通子文档 | 无（内置 `doc_status`） |
| `project` | `project.schema.json` | `portfolio/<block>/projects/<proj>/README.md` | `type` (`project_types`)、`project_status` (`project_status`) |
| `block-status` | `block-status.schema.json` | `portfolio/<block>/status.md` | `block` (`portfolio.blocks`)、`health` (`health`)、`milestones[].status` (`milestone_status`) |
| `decision` | `decision.schema.json` | `decisions/NNNN-*.md` 与方向 ADR | `scope` (`ValidScopes`) |
| `archive` | `archive.schema.json` | `archive/**/*.md` | 无（内置 `doc_status`；`if/then` 表达 `superseded` 必有 `superseded_by`） |
| `reference` | `reference.schema.json` | `references/<scope>/YYYY-MM-DD-*.md` | `source_type` (`source_types[].id`)、`scope` (`ValidScopes`) |
| `issue` | `issue.schema.json` | `issues/ISS-NNNNN.md` | `scope` (`ValidScopes`) |
| `person` | `person.schema.json` | `team/people/<id>.yaml` | `role` (`roles[].id`)、`also[]` (`also_roles[].id`)、`tags[]` (`tags`)、`duties[]` (`duties`)、`blocks[]`/`former_blocks[]` (`portfolio.blocks`) |

### 2.4 动态枚举注入机制（Hydration）

为了避免在 `.schema.json` 和 `.ws.yaml` 之间重复写业务枚举，采用声明式注解 `x-ws-enum`：

1. 在 `.schema.json` 对应属性上声明占位注解，例如 `"x-ws-enum": "enums.source_types"` 或 `"x-ws-enum": "portfolio.blocks"`（不含静态 `enum` 数组）。
2. `schema.Resolve(entityID, cfg)` 读取嵌入的 JSON 文档深拷贝，递归扫描 `x-ws-enum`：
   - 若传入了有效 `*config.Config` 且对应枚举列表非空，则原地写入标准 `"enum": [...]` 字段；
   - 若请求 `--raw` 或无 `.ws.yaml` 上下文，保留原始模板（不含工作区动态值）；
   - 当模块关闭导致某约束退化（如 `portfolio: false` 时 `person.blocks` 不限制方向），注入逻辑遵循 [架构设计与契约规范 §2.4](../specs/01-architecture-and-contract.md#24-模块依赖与降级矩阵)。
3. 编译后的 `*jsonschema.Schema` 绑定到单次运行的 `*schema.Set`（随 `LoadWorkspace` 生命周期创建与销毁），不存全局缓存，遵守零包级可变状态约束。

### 2.5 YAML AST 桥接、裸日期与行列定位

单次 `schema.Validate(entityID, doc, rel, col)` 按以下四步执行：

1. **废弃字段优先检查（`WS-SCHEMA-002`）**：读取 Schema 顶层 `x-ws-deprecated` 映射（如 `"status": "重点事项请使用 issue_status 替代 status"`），若 `doc.Has(k)`，直接用 `doc.FieldPos(k)` 报 `WS-SCHEMA-002`，并记录已报错字段避免后续重复刷屏。
2. **AST 裸日期检查（`WS-DATE-001` ~ `003`）**：根据 Schema 中标记了 `"format": "date"`（或 `oneOf`/`type: ["string", "null"]` 配 `"format": "date"`）的字段路径（含 `milestones[].due` 等嵌套数组路径），直接在 `*yaml.Node` 上调用 `frontmatter.ParseBareDate`，严格拦截带引号日期（`WS-DATE-002`）与非法日期（`WS-DATE-003`）。
3. **AST 转 JSON 值并跑 JSON Schema 校验**：`yamlbridge.NodeToValue(doc.Root)` 将 `*yaml.Node` 转为标准 JSON Go 值（其中 `!!timestamp` 裸日期标量转为原始 `YYYY-MM-DD` 字符串，供 `format: "date"` 正常通过），送入 `jsonschema/v6` 校验。
4. **错误映射与行号反查**：遍历校验错误树（叶子错误），通过 `yamlbridge.PosByJSONPointer(doc.Root, instanceLocation)` 反查 `*yaml.Node` 的精确 `Line`/`Column`：
   - 缺失必填字段（`required`）-> `WS-SCHEMA-001`（若该字段是日期字段且已在步骤 2 报 `WS-DATE-001`，去重不重复报）
   - 类型错误 / 枚举不匹配 / 正则不匹配 / 数组元素不合法 -> `WS-SCHEMA-003`
   - 未声明的多余字段（`additionalProperties: false`）-> 新增规则码 `WS-SCHEMA-007`（ERROR，精确指向该多余键所在行）

### 2.6 `internal/loader/` 瘦身与防漂移门禁

- 迁移完成后，7 个 loader 文件删除所有重复的必填、类型、废弃字段和枚举 `if` 块，统一先调 `schemaSet.Validate(...)`，随后只保留：将字段解包到 `model.*` 结构体 + 跨文件/正文语义校验。
- 新增契约单测 `internal/schema/contract_test.go`：
  1. 校验 8 份内置 `.schema.json` 全部通过 Draft 2020-12 元 Schema 编译；
  2. 校验所有 `x-ws-enum` 引用名在 `registry.go` 中都有合法解析器，无悬空引用；
  3. 校验每个实体的 Schema 顶层 `properties` 与对应 `model.*` 结构体 / `mutate` 写回字段清单一致，防止改了 Schema 漏改 Go 解包或反之。

---

## 三 `wsctl schema` 子命令契约

新增只读子命令 `wsctl schema`，不依赖任何可选模块开关：

| 命令用法 | 行为说明 |
|---|---|
| `wsctl schema` 或 `wsctl schema --list` | 列出全部 8 个内置实体 ID、适用路径模式与一句话说明（支持 `--format text\|md\|json`） |
| `wsctl schema <entity>` | 默认 `--format json`，输出标准 Draft 2020-12 JSON Schema；若当前目录（或 `--root`）能命中 `.ws.yaml`，自动注入当前工作区动态枚举 |
| `wsctl schema <entity> --raw` | 输出未注入 `.ws.yaml` 的原始内置 Schema 模板（可在任意无 `.ws.yaml` 目录运行） |
| `wsctl schema <entity> --format md` | 实时投影人类可读的 Markdown 字段说明表（字段名、类型、必填、枚举/说明、废弃提示） |
| `wsctl schema --all --out <仓外目录>` | 将全部 8 份合并当前工作区枚举后的 `.schema.json` 批量导出到指定仓外目录（遵守仓外写入安全边界，若目标在仓库内返回退出码 `2`；供外部工具或编辑器集中引用） |

退出码约定：
- `0`：正常输出或导出成功；
- `2`：未知 `<entity>` 名称、`--out` 落入仓库内、或显式传了 `--root` 但 `.ws.yaml` 非法。未传 `--root` 且未找到 `.ws.yaml` 时，`wsctl schema <entity>` 自动回退为 `--raw` 并在 `--verbose` 下提示，不报错退出。

---

## 四 实施时必须同步更新的持久契约与 ADR（Spec-Anchored 清单）

按 [AGENTS.md](../../AGENTS.md) 的 **Spec-Anchored** 锚定式演进约束，进入施工后必须在对应阶段**同一次提交**内同步更新以下持久文档与架构决策记录：

| 同步目标文档 | 必须同步更新的内容 | 触发阶段 |
|---|---|---|
| [docs/specs/01-architecture-and-contract.md](../specs/01-architecture-and-contract.md) | §1.1/§4.1 依赖清单加入 `santhosh-tekuri/jsonschema/v6`；§3.3 `WS-SCHEMA` 规则表补充 `WS-SCHEMA-007`（未知字段）；§4.1-4.2 目录树与包依赖图加入 `internal/schema`；§5.2 子命令清单加入 `wsctl schema`；更新 frontmatter `updated` | Phase 1 同步新增，Phase 2 补齐全实体收口 |
| [docs/specs/02-acceptance-spec.md](../specs/02-acceptance-spec.md) | §3.1 L1 矩阵补充 `WS-SCHEMA-007`（未知字段）、`x-ws-enum` 动态注入、JSON Pointer 行号反查与契约防漂移单测；§3.2 L2 补充 `wsctl schema` 导出与仓外边界测试；更新 frontmatter `updated` | Phase 1 / Phase 3 |
| [docs/adr/0001-embedded-json-schema-validation.md](../adr/0001-embedded-json-schema-validation.md) | 将 `decision_status` 从 `proposed` 更新为 `accepted`，并同步更新 [docs/adr/README.md](../adr/README.md) 索引状态 | Phase 1 |
| [README.md](../../README.md) | 命令树表补充 `wsctl schema` 行 | Phase 1 |
| [AGENTS.md](../../AGENTS.md) | §三 第 2、4 条更新四层依赖表述（纳入 `schema`）与最小外部依赖清单（3 个直接依赖） | Phase 1 |

---

## 五 分阶段施工拆解与准出门禁

### Phase 1：校验引擎打样（`reference` + `issue`）与 `wsctl schema`

- **交付内容**：
  1. 引入 `github.com/santhosh-tekuri/jsonschema/v6`，实现 `internal/schema` 核心（`registry.go`、`yamlbridge.go`、`validator.go`、`render.go`）。
  2. 落地 `reference.schema.json` 与 `issue.schema.json` 两份样本 Schema（覆盖扁平字段、动态 `source_type`/`scope` 枚举、可空裸日期 `due`/`next_check`、数组字段与废弃字段）。
  3. 将 `internal/loader/references.go` 与 `internal/loader/issues.go` 接入 `internal/schema` 并删去重复结构检查代码。
  4. 装配 `wsctl schema` 子命令（`--list`、`--raw`、`--format json|md`、`--all --out`）。
  5. 同提交更新第四节所列 Spec 与 `README.md`、`AGENTS.md`。
- **准出门禁**：
  - `go test -race ./...` 全绿，覆盖裸日期引号（`WS-DATE-002`）、未知字段（`WS-SCHEMA-007`）、JSON Pointer 精确行列号与 `wsctl schema` 导出。
  - 在 `data-platform-workspace` 上运行 `make parity` 确认 13 组对拍全部 PASS，且 `wsctl check` 中位耗时仍小于 `100ms`。

### Phase 2：全量 8 实体迁移与存量真实仓字段审计

- **前置审计**：在开启 `additionalProperties: false` 前，先用测试脚本扫一遍 `data-platform-workspace` 与 `testdata/` 全量实体文件的 frontmatter 键集合，核对是否存在合法但此前未登记的字段，逐一确认是纳入 Schema 可选字段还是修正存量文件。
- **交付内容**：
  1. 落地其余 6 份内置 Schema：`doc.schema.json`、`project.schema.json`、`block-status.schema.json`（含嵌套 `milestones` 对象数组）、`decision.schema.json`、`archive.schema.json`（含 `if/then` 条件必填）、`person.schema.json`。
  2. 将剩余 5 个 loader（`docs.go`、`portfolio.go`、`decisions.go`、`archive.go`、`people.go`）统一接入 `internal/schema` 并完成瘦身。
- **准出门禁**：
  - 全部 8 份 Schema 均启用 `additionalProperties: false` 且 `go test -race ./...` 全绿。
  - `make parity` 13 组命令全部 PASS，零回归。

### Phase 3：防漂移契约测试与 L1-L5 全量收口

- **交付内容**：
  1. 补齐 `internal/schema/contract_test.go`（元 Schema 合法性、`x-ws-enum` 完整性、Schema 属性与 `model`/`mutate` 字段对齐校验）。
  2. 补齐 L2/L4 黑盒测试（`wsctl schema --all --out` 仓外安全边界、无 `.ws.yaml` 回退 `--raw`、单项目预设下动态枚举裁剪）。
  3. 执行 L5 冷启动耗时回归与 `CGO_ENABLED=0` 三平台构建验收（验证引入 `jsonschema/v6` 后二进制体积与冷启动耗时无明显劣化）。
  4. 在本计划文档记录验收实测结果，将 `plan_status` 更新为 `completed`。

---

## 六 开工前待确认项

1. **第三方依赖放宽**：允许 `go.mod` 新增纯 Go 库 `github.com/santhosh-tekuri/jsonschema/v6`（从 2 个直接依赖变为 3 个），换取 100% 标准 Draft 2020-12 兼容性。
2. **未知字段严格度（`WS-SCHEMA-007`）**：默认设为 `ERROR`（即 `additionalProperties: false` 直接阻断拼错或未声明字段），并在 Phase 2 前先对真实团队仓做一次全量字段审计，确认不误伤存量合法字段。
3. **`person` 纳入范围**：`team/people/<id>.yaml` 虽然不是 Markdown frontmatter，但同样走 YAML 映射校验，本计划将其一并纳入 8 份内置 Schema 统一治理。

---

## 七 验收实测记录（2026-12-03）

| 验收层级 | 实测命令 / 范围 | 实测结果 | 状态 |
|---|---|---|---|
| **L1 单元测试与契约门禁** | `make test`（`go test -count=1 -race ./...`） | 全部包（含 `internal/schema` 单测与 `contract_test.go` 防漂移校验、`internal/loader`、`e2e`）全通过，0 竞态 | 通过 |
| **L2 & L4 黑盒验收** | `go test -v -count=1 ./e2e/...` | `TestL2BlackBoxWriteLoops`、`TestL4HeterogeneousAndFaultInjection`、`TestL2AndL4SchemaCommandAndStrictFields`（含 `team` 脚手架、`wsctl schema` 导出/回退/仓外拦截、`WS-SCHEMA-007` 精准行列定位）全通过 | 通过 |
| **L3 真实工作区全量对拍** | `make parity`（13 组命令对拍 `data-platform-workspace`） | 13 组全部 `PASS`（35 人员、5 方向、6 里程碑、4 项目、8 决策/ADR、13 活跃事项、4 图源、5 参考原文、2 归档；0 ERROR，14 导出文件与 BOM CSV 一致） | 通过 |
| **L5 性能与跨平台交付** | 10 次 `wsctl check` 计时、`--format json \| jq`、`--verbose`、`make build-all` | 首次 `53.9 ms`、中位 `50.9 ms`、最大 `60.6 ms`（均 `< 100ms`）；`--verbose` 报告 `md_files=84 total=46.125ms`；`linux/amd64` (`4.7M`)、`darwin/arm64` (`4.6M`)、`windows/amd64` (`4.9M`) 零 CGo 构建全通过 | 通过 |

全部 Phase 1 至 Phase 3 交付物与 L1 至 L5 验收门禁已收口完成，本计划原地冻结留痕。
