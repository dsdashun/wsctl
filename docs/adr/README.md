# 架构决策记录（ADR）

本目录存放 `wsctl` 的架构决策记录（Architecture Decision Records），与 `docs/specs/`、`docs/plans/` 构成三层正交文档体系：

| 目录 | 唯一回答的问题 | 演进方式 |
|---|---|---|
| `docs/specs/` | 系统当前是什么（契约、架构与验收标准） | `Spec-Anchored`，随代码实现原地同步更新，不留历史包袱 |
| `docs/adr/` | 为什么从旧设计演进到新设计（取舍、否决项与影响） | 按编号追加留痕；旧决策被推翻时标为 `superseded` 并与新 ADR 双向互指 |
| `docs/plans/` | 某次变更如何分阶段施工与验收 | 阶段性文档，收口后原地改状态冻结 |

## 触发条件（何时必须写 ADR）

每次修改 [架构设计与契约规范](../specs/01-architecture-and-contract.md) 涉及以下任一变化时，必须在**同一次提交**中新增或更新对应 ADR，禁止只改 Spec 不留演进脉络：

1. 包边界、数据流方向或核心校验/渲染/写回机制变化
2. 第三方运行时依赖增删或替换
3. `.ws.yaml` 契约破坏性变更或版本升级（`schema_version`）
4. CLI 顶层契约、退出码或安全边界调整
5. 实体模型拆分/合并或校验严格度（如未知字段策略）变化

## 命名与 Frontmatter 规范

- 文件命名：`NNNN-<slug>.md`（4 位递增数字前缀 + 英文短横线 slug，如 `0001-embedded-json-schema-validation.md`）。
- 顶部 YAML Frontmatter 必填字段：
  - `id`：4 位字符串编号（加引号如 `"0001"`），与文件名前缀一致
  - `title`：命题式决策标题
  - `summary`：一句话概括决策结论与核心原因
  - `doc_type`：固定 `adr`
  - `decision_status`：`proposed | accepted | superseded | rejected`
  - `date`：决策日期（裸 ISO 格式 `YYYY-MM-DD`）
  - `supersedes`：被本决策取代的旧 ADR 相对路径列表（无则写 `[]`）
  - `superseded_by`：取代本决策的新 ADR 相对路径（无则写 `""`）
  - `based_on`：依赖的上游文档仓根相对路径列表

## 标准四段正文模板

1. **背景与问题**：为什么必须做这次决策，旧设计暴露了什么具体问题。
2. **决策结论**：明确选定方案、关键边界与不变量。
3. **备选方案与否决理由**：列举认真评估过的替代方案及被否决的具体硬伤，避免后人重复踩坑。
4. **影响与同步范围**：列出本次决策波及的 Spec 文档、代码包、依赖、测试与兼容性影响。

## 决策索引

| 编号 | 状态 | 日期 | 标题 | 文件 |
|---|---|---|---|---|
| `0001` | `accepted` | 2026-12-03 | 内置 Draft 2020-12 JSON Schema 校验引擎与 `wsctl schema` 导出 | [0001-embedded-json-schema-validation.md](0001-embedded-json-schema-validation.md) |
| `0002` | `accepted` | 2026-12-12 | 采用编译期内置标准 Layer 插件架构支持多形态仓库文档治理 | [0002-builtin-layer-plugin-architecture.md](0002-builtin-layer-plugin-architecture.md) |
