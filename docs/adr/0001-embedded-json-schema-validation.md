---
id: "0001"
title: 内置 Draft 2020-12 JSON Schema 校验引擎与 wsctl schema 导出
summary: 将 8 类核心实体的单文件字段结构校验收口至内置 go:embed JSON Schema，配合 .ws.yaml 动态枚举注入与 yaml.Node 桥接，否决外部业务仓覆写内置模型和自定义 Go DSL 两种备选
doc_type: adr
decision_status: accepted
date: 2026-12-03
supersedes: []
superseded_by: ""
based_on:
  - docs/specs/01-architecture-and-contract.md
  - docs/plans/20261203-embedded-json-schema.md
---

# ADR-0001：内置 Draft 2020-12 JSON Schema 校验引擎与 `wsctl schema` 导出

## 一 背景与问题

`wsctl` v1（M1 至 M4）将实体 frontmatter 与 YAML 字段规则以过程式 `if` 语句分散写在 `internal/loader/` 下 7 个 Go 文件中。随着实体数增至 8 类，这种方式暴露出三个可维护性问题：

1. **契约不可一眼审视**：要查看某个实体的完整字段清单、必填项与约束，必须通读对应 loader 源码，人和 AI 都难以核对。
2. **样板校验重复**：必填项、类型判断、数组元素与废弃字段检查在多个 loader 中反复手写。
3. **缺少未知字段拦截**：除显式硬编码的 `status` 与 `review_by` 外，拼错的键名（如 `next_reivew`）会被静默忽略。

## 二 决策结论

1. **内置标准 JSON Schema（`//go:embed`）**：在 `internal/schema/schemas/` 维护 8 份标准 Draft 2020-12 `.schema.json` 文件（覆盖 `doc`、`project`、`block-status`、`decision`、`archive`、`reference`、`issue`、`person`），编译打进二进制，作为单文件字段结构的唯一事实源（SSOT）。
2. **动态枚举运行时注入（`x-ws-enum`）**：内置状态机直接写死在 `.schema.json` 中；随团队变化的枚举（`health`、`project_status`、`source_types`、`roles`、`portfolio.blocks` 等）继续只维护在 `.ws.yaml`，运行时由 `internal/schema` 注入内存 Schema 副本用于校验与导出，杜绝枚举双写。
3. **引入纯 Go 引擎并保留 YAML AST 精度**：将运行时第三方依赖从 2 个放宽为 3 个，新增纯 Go、零 CGo 的 `github.com/santhosh-tekuri/jsonschema/v6`；通过 `yamlbridge` 在 AST 层保留裸 ISO 日期无引号检查（`WS-DATE-002`），并将 JSON Schema 报错的 JSON Pointer 反查回 `*yaml.Node` 以保持精确 `file:line:col` 定位。
4. **分层职责清晰**：JSON Schema 仅负责单文件字段结构、类型、必填、未知字段拦截（`additionalProperties: false`，规则码 `WS-SCHEMA-007`）与单文件枚举；跨字段时序、文件名一致性、跨文件外键与正文结构门禁继续由 Go 层负责。
5. **提供 `wsctl schema` 导出子命令**：对外实时输出合并当前工作区 `.ws.yaml` 枚举后的标准 JSON Schema 或 Markdown 字段表，支持 `--raw` 离线查看与 `--all --out <仓外目录>` 批量导出。

## 三 备选方案与否决理由

### 备选 A：允许各业务代码仓自己维护内置实体的 JSON Schema，并在 `.ws.yaml` 中指定路径

**否决理由**：

1. **契约与消费者撕裂（破坏 SSOT）**：`wsctl` 不只是纯 linter，还包含强依赖固定 `model.*` 字段与状态机的视图渲染（`overview`/`milestones`/`weekly-draft`）和写回命令（`issue new`/`issue log`）。若业务仓自行改名、删减或扩展内置实体 Schema，必然出现“校验通过但渲染空表”或“写回文件反被外部 Schema 拒绝”的双源漂移。
2. **枚举配置双写**：渲染层仍需读取 `.ws.yaml` 中的角色排序权重与收口态子集，把枚举抄进外部 `.schema.json` 会制造两份同步源。

### 备选 B：在 Go 代码中编写集中式声明表（自定义 Go DSL），零新增依赖并反向生成 JSON Schema

**否决理由**：

1. 仓库内的源定义仍是自定义 Go 结构而非标准 JSON Schema，人、AI 和 IDE 无法在不运行命令的前提下直接读取或审阅标准契约，也与团队其他仓（如 Draft 2020-12 JSON Schema 实践）割裂。
2. 自行维护自定义 DSL 及其向 JSON Schema 的投影转换器，长期维护成本高于引入一个成熟、纯 Go、零 CGo 的标准库（`santhosh-tekuri/jsonschema/v6`）。

## 四 影响与同步范围

本决策由 `proposed` 转为 `accepted` 并进入实施时，须在同一次提交内同步更新以下文档与代码：

- **持久契约**：[docs/specs/01-architecture-and-contract.md](../specs/01-architecture-and-contract.md)（依赖清单、`internal/schema` 包边界、`WS-SCHEMA-007` 规则码、`wsctl schema` 子命令契约）与 [docs/specs/02-acceptance-spec.md](../specs/02-acceptance-spec.md)（L1/L2 验收矩阵）。
- **入口与规章**：[README.md](../../README.md)（命令树）与 [AGENTS.md](../../AGENTS.md)（四层依赖与第三方依赖清单）。
- **兼容性**：开启 `additionalProperties: false`（`WS-SCHEMA-007`）前，须先对既有真实工作区执行全量 frontmatter 键审计，确认不误伤存量合法字段。
- **施工计划**：分阶段排期与验收门禁见 [docs/plans/20261203-embedded-json-schema.md](../plans/20261203-embedded-json-schema.md)。
