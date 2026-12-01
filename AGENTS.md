# AGENTS.md

进入 `wsctl` 仓库的 Coding Agent 入口契约。开始任何设计、编码或测试修改前，必须先按顺序读取核心文档。

## 一 必读顺序

| 顺序 | 文件 | 解决什么 |
|---|---|---|
| 1 | [README.md](README.md) | 仓库定位、当前阶段与规划命令全貌 |
| 2 | [docs/specs/01-architecture-and-contract.md](docs/specs/01-architecture-and-contract.md) | `.ws.yaml` 契约、内置状态机与外置枚举边界、`WS-*` 规则码、Go 包边界与 CLI 契约 |
| 3 | [docs/specs/02-acceptance-spec.md](docs/specs/02-acceptance-spec.md) | 长期验收标准：五层验收金字塔、全量对拍规范、差异白名单与质量门槛 |
| 4 | [docs/plans/20261202-v1-migration.md](docs/plans/20261202-v1-migration.md) | 当前阶段（v1 迁移）的 M1 至 M4 施工拆解、基准样本与阶段准出门禁 |

## 二 文档分层与引用机制

1. **持久契约与阶段施工分离**：
   - `docs/specs/` 存放随系统长期演进、无日期前缀的持久契约（`doc_type: spec`），只描述“系统当前是什么”，不夹带阶段性施工步骤。
   - `docs/plans/` 存放以 `YYYYMMDD-<slug>.md` 命名的阶段性施工计划（`doc_type: plan`，含 `plan_status: proposed | active | completed | superseded | dropped`），收口后原地改状态冻结留痕；新一轮重构另开带新日期的计划文件。
2. **单向引用契约（`based_on` + 锚点链接）**：
   - 下游文档必须在 frontmatter 通过 `based_on`（仓根相对路径列表）声明所依赖的上游文档，形成单向依赖图（DAG）；禁止在上游文档手工维护 `referenced_by` 反向清单，避免双写漂移。
   - 正文涉及具体章节跳转时，使用标准相对路径 Markdown 链接直指目标章节；若上游契约 `updated` 晚于活跃施工计划的 `updated`，需核对是否存在契约漂移。

## 三 工程不变量（硬约束）

1. **Spec-First 同步演进**：任何 `.ws.yaml` 字段、CLI 子命令/参数、校验规则码或退出码的调整，必须在同一次提交内同步更新 `docs/specs/` 对应文档。
2. **四层单向依赖**：严格维持 `config -> loader -> validator -> renderer / mutate` 单向数据流。禁止反向依赖，禁止引入包级可变全局状态（严禁全局 `errors`/`warnings` 切片）。
3. **YAML AST 保真度**：Frontmatter 解析与写回统一通过 `internal/frontmatter` 基于 `yaml.Node` 实现，必须保留精确 `Line`/`Column` 定位，严格区分裸 ISO 日期与带引号字符串，写回时保持键序、裸日期与无 alias。
4. **最小外部依赖**：第三方运行时依赖收敛为 `github.com/spf13/cobra` 与 `gopkg.in/yaml.v3`，其余优先使用 Go 标准库。
5. **原子写与安全边界**：写操作（`issue new` / `issue log` / `export` / `init`）必须先校验目标路径合法性（如导出目录严禁落在仓库内），写盘前在内存中完成 Schema 校验，通过临时文件写入后原子替换。
6. **通用性与禁止硬编码**：禁止将特定团队名称、特定方向列表（如固定业务线 ID）或特定客户项目名称写死在 Go 代码中；所有业务特征枚举与开关必须从 `.ws.yaml` 读取。

## 四 开发、验证与提交纪律

- **TDD 开发节奏与 RED 硬判据**：默认采用 TDD 节奏开发，按“定接口与类型契约（配最小桩实现 stub）→ 写测试并运行确认 RED → 写实现转 GREEN → 重构”推进。**编译不通过（如类型未定义、方法或函数签名缺失/不匹配）不算 RED；只有测试代码正常编译通过且运行后因断言失败退出，才算有效 RED。** 严禁在接口尚未定义清楚时抢跑写无法编译的测试。
- 每次代码改动后必须运行 `go test -race ./...`，并按 [docs/specs/02-acceptance-spec.md](docs/specs/02-acceptance-spec.md) 与当前施工计划要求执行黑盒集成测试与真实工作区对拍。
- 只用显式路径暂存（`git add <具体文件>`），禁止 `git add -A`。
- 仓库内文档一律使用仓库相对路径，禁止出现本机绝对路径、波浪线用户路径或系统临时目录路径。
