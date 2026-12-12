# AGENTS.md

进入 `wsctl` 仓库的 Coding Agent 入口契约。开始任何设计、编码或测试修改前，必须先按顺序读取核心文档。

## 一 必读顺序

| 顺序 | 文件 | 解决什么 |
|---|---|---|
| 1 | [README.md](README.md) | 仓库定位、当前阶段与规划命令全貌 |
| 2 | [docs/specs/01-architecture-and-contract.md](docs/specs/01-architecture-and-contract.md) | `.ws.yaml` 契约、内置状态机与外置枚举边界、`WS-*` 规则码、Go 包边界与 CLI 契约 |
| 3 | [docs/specs/02-acceptance-spec.md](docs/specs/02-acceptance-spec.md) | 长期验收标准：五层验收金字塔、全量对拍规范、差异白名单与质量门槛 |
| 4 | [docs/adr/README.md](docs/adr/README.md) | 架构决策记录（ADR）规范与触发条件（实时决策索引运行 `wsctl adr`） |

## 二 文档分层与引用机制

1. **三层正交文档体系（契约 / 决策 / 施工分离）**：
   - `docs/specs/` 存放随系统长期演进、无日期前缀的持久契约（`doc_type: spec`），**只描述“系统当前是什么”**，与代码实现长期锚定、原地同步更新，不夹带阶段性施工步骤。
   - `docs/adr/` 存放以 `NNNN-<slug>.md` 命名的架构决策记录（`doc_type: adr`，含 `decision_status: proposed | accepted | superseded | rejected`），**只记录“为什么从旧设计演进到新设计、否决了什么备选、带来什么影响”**，用于追溯架构演进全过程；旧决策被推翻时原地改状态并与新 ADR 双向互指。
   - `docs/plans/` 存放以 `YYYYMMDD-<slug>.md` 命名的阶段性施工计划（`doc_type: plan`，含 `plan_status: proposed | active | completed | superseded | dropped`），是一次性施工图，仅在推进对应阶段施工时按需查阅（不列入本文件全局必读清单），收口后原地改状态冻结留痕；新一轮重构另开带新日期的计划文件。
2. **单向引用契约（`based_on` + 锚点链接）**：
   - 下游文档必须在 frontmatter 通过 `based_on`（仓根相对路径列表）声明所依赖的上游文档，形成单向依赖图（DAG）；禁止在上游文档手工维护 `referenced_by` 反向清单，避免双写漂移。
   - 正文涉及具体章节跳转时，使用标准相对路径 Markdown 链接直指目标章节；若上游契约 `updated` 晚于活跃施工计划的 `updated`，需核对是否存在契约漂移。

## 三 工程不变量（硬约束）

1. **Spec-Anchored 锚定式演进（杜绝一次性 Spec + 配套 ADR 留痕）**：本仓采用 **Spec-Anchored** 而非一次性 Spec-First 模式。Spec 不是开发前写完就扔的启动文档；一旦立下，必须对它的全生命周期负责。每次迭代凡涉及以下任一变更，必须在**同一次提交**内同步更新 `docs/specs/` 对应持久契约（含 frontmatter `updated` 日期），涉及命令树、阶段状态或工程不变量时同步更新 `README.md` 与 `AGENTS.md`，禁止“先改代码、以后再补文档”：
   - `.ws.yaml` 配置字段、默认值、内置标准 Layer 契约或模块依赖/冲突矩阵
   - 实体 Frontmatter / YAML 字段 Schema、内置状态机枚举或校验规则码（`WS-*`）
   - CLI 子命令、参数标志、输出格式或退出码
   - Go 包边界、Core 与 Layer 职责划分、数据流方向或第三方运行时依赖
   - L1 至 L5 验收矩阵、差异白名单或质量门槛
   - **ADR 同步留痕**：凡对 [docs/specs/01-architecture-and-contract.md](docs/specs/01-architecture-and-contract.md) 做出架构级或契约级变更（包边界、核心引擎、标准 Layer 插件契约、第三方依赖、`.ws.yaml` 破坏性变更、校验严格度或安全边界调整），必须在同一次提交中在 `docs/adr/` 新增或更新对应 ADR（索引由 `wsctl adr` 实时投影，禁止在 `docs/adr/README.md` 手写索引表），确保演进脉络可追溯。
2. **Core 与 Layer 正交单向依赖**：严格维持 `config -> schema -> layer -> loader -> validator -> renderer / mutate` 单向数据流。禁止反向依赖，禁止不同 Layer 实现之间互相导入或直接读取他层目录（跨层链接、归档隔离、`based_on` DAG 与契约漂移统一由 Core `validator` 基于标准化元数据执行），禁止引入包级可变全局状态（严禁全局 `errors`/`warnings` 切片，编译期 `layer.Registry` 仅暴露只读元信息与无状态插件实例）。
3. **YAML AST 保真度**：Frontmatter 解析与写回统一通过 `internal/frontmatter` 基于 `yaml.Node` 实现，必须保留精确 `Line`/`Column` 定位，严格区分裸 ISO 日期与带引号字符串，写回时保持键序、裸日期与无 alias。
4. **最小外部依赖**：第三方运行时依赖收敛为 `github.com/spf13/cobra`、`gopkg.in/yaml.v3` 与 `github.com/santhosh-tekuri/jsonschema/v6`，其余优先使用 Go 标准库。
5. **原子写与安全边界**：写操作（`issue new` / `issue log` / `export` / `init`）必须先校验目标路径合法性（如导出目录严禁落在仓库内），写盘前在内存中完成 Schema 校验，通过临时文件写入后原子替换。
6. **通用性与禁止硬编码**：禁止将特定团队名称、特定方向列表（如固定业务线 ID）、特定客户项目名称或特定代码仓构建校验（如 `patches/*.patch`、`pnpm-lock.yaml` 哈希检查）写死在 Go 代码中；所有业务特征枚举、Layer 装配清单、挂载路径覆写与开关必须从 `.ws.yaml` 读取。禁止把运行时外部动态插件或用户自定义 Schema DSL 引入核心引擎。

## 四 开发、验证与提交纪律

- **TDD 开发节奏与 RED 硬判据**：默认采用 TDD 节奏开发，按“定接口与类型契约（配最小桩实现 stub）→ 写测试并运行确认 RED → 写实现转 GREEN → 重构”推进。**编译不通过（如类型未定义、方法或函数签名缺失/不匹配）不算 RED；只有测试代码正常编译通过且运行后因断言失败退出，才算有效 RED。** 严禁在接口尚未定义清楚时抢跑写无法编译的测试。
- 每次代码或文档改动后必须运行 `go test -race ./...` 与 `wsctl check --strict`（或 `make check-docs`），并按 [docs/specs/02-acceptance-spec.md](docs/specs/02-acceptance-spec.md) 与当前施工计划要求执行黑盒集成测试与真实工作区对拍。
- **提交前 Spec-Anchored 与 ADR 一致性门禁**：每次 `git commit` 前必须运行 `wsctl check --strict` 确认 0 ERROR / 0 WARN，并对照改动文件逐项核对 [docs/specs/01-architecture-and-contract.md](docs/specs/01-architecture-and-contract.md)、[docs/specs/02-acceptance-spec.md](docs/specs/02-acceptance-spec.md)、[README.md](README.md) 与当前活跃计划的 `updated` 日期和条款；若实现已偏离 Spec、或发生了架构/契约变更却未同步补记 ADR，视作阻塞缺陷，不得提交。
- 只用显式路径暂存（`git add <具体文件>`），禁止 `git add -A`。
- 仓库内文档一律使用仓库相对路径，禁止出现实名本机绝对路径（`/Users/<user>`、`/home/<user>`、`/mnt/<drive>/`、`C:\Users\<user>`）。
