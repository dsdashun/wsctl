---
title: wsctl v0.3 上下文感知动态菜单与五层统一只读子命令施工计划
summary: 基于 ADR-0003 落地按 .ws.yaml 动态裁剪的三组 CLI 菜单与 5 个标准 Layer 统一只读子命令（list/show），附分阶段 TDD 路线与五层验收方案
doc_type: plan
plan_status: completed
created: 2026-12-14
updated: 2026-12-14
based_on:
  - docs/specs/01-architecture-and-contract.md
  - docs/specs/02-acceptance-spec.md
  - docs/adr/0003-context-aware-cli-and-unified-layer-commands.md
---

# wsctl v0.3 上下文感知动态菜单与五层统一只读子命令施工计划

本计划对应 [ADR-0003](../adr/0003-context-aware-cli-and-unified-layer-commands.md)，将 [架构设计与契约规范 §五](../specs/01-architecture-and-contract.md#五-cli-命令树与退出码契约) 与 [CLI 验收标准规范](../specs/02-acceptance-spec.md) 中定稿的 v0.3 CLI 重构拆解为 4 个可独立验证的 TDD 阶段。

> **范围红线**：本版本严格聚焦**动态菜单裁剪**与 **5 个标准 Layer 统一只读子命令（`list` / `show`）**；不引入 Layer 写命令（如 `new`/`close`/`supersede`/`archive move`），不新增任何第三方依赖，不破坏存量知识工作区 13 组对拍与 `WS-CFG-004` 退出码契约。

---

## 一 施工目标与包变更蓝图

```text
internal/
├── layer/
│   ├── layer.go          # 新增纯声明式 CommandSpec 结构体与 Layer.CommandSpec() 接口方法（严禁引入 cobra）
│   ├── builtin.go        # 为 specs / adr / runbooks / plans / archive 补齐各自 CommandSpec（Use/Short/AllowedStatuses/DefaultStatuses/匹配特征）
│   └── layer_test.go     # 补齐 5 层 CommandSpec 完整性与 Schema 状态枚举一致性防漂移单测
├── renderer/
│   ├── layers.go         # 扩展统一单层查询与渲染：FilterLayerDocs / ResolveLayerDoc / RenderLayerList(md|json) / RenderLayerShow(md|json，含实时反算 referenced_by)
│   └── renderer_test.go  # 覆盖 5 层筛选、关键字匹配、ADR 编号/Plan 日期解析、歧义拦截、referenced_by 反算与 JSON 序列化
└── cli/
    ├── probe.go          # 新增：Execute 前轻量预探测 --root 与 .ws.yaml（非致命，失败降级为无上下文模式）
    ├── layers.go         # 新增：由 layer.CommandSpec 驱动的统一构造器 newLayerCmd（装配 <layer> [list] 与 <layer> show <target>）
    ├── root.go           # 接入三组 Cobra Command Groups（core/domain/tooling）、按预探测配置设置可见性与 Hidden:true、无上下文提示
    ├── views.go          # 协调 adr 与 decisions 主从呈现（layers 仓主显 adr / decisions 隐藏兼容；知识仓主显 decisions / adr 隐藏兼容）
    └── plans.go          # 合并收口至统一 newLayerCmd（删除特例分支，保留 wsctl plans [--all] 全部既有行为）
e2e/
├── cli_test.go           # 新增 L2/L4 黑盒测试：6 种上下文 --help 菜单裁剪、隐藏命令 WS-CFG-004 拦截、5 层 list/show 全闭环
└── dependencies_test.go  # 强化门禁：显式断言 internal/layer 禁止导入 github.com/spf13/cobra
```

---

## 二 分阶段 TDD 施工路线（Phase 1 – Phase 4）

每阶段均严格执行：**定接口与最小桩 → 写测试并运行确认编译通过且断言失败（有效 RED）→ 写实现转 GREEN → `go test -count=1 -race ./...` + 存量回归**。

### Phase 1：声明式 `CommandSpec` 与包依赖门禁（`internal/layer`、`e2e/dependencies_test.go`）

- **改动内容**：
  - 在 `internal/layer/layer.go` 定义 `CommandSpec`（`Use`、`Short`、`AllowedStatuses`、`DefaultStatuses`、`HasIDPrefix`、`HasDatePrefix`）并在 `Layer` 接口增加 `CommandSpec() CommandSpec`。
  - 在 `internal/layer/builtin.go` 为 5 个标准 Layer 填齐契约，确保默认状态筛选、合法状态枚举与 [架构设计与契约规范 §5.4](../specs/01-architecture-and-contract.md#54-五个标准-layer-统一只读子命令契约list-与-show) 完全一致。
  - 在 `internal/layer/layer_test.go` 增加防漂移单测：核对 5 个 Layer 的 `AllowedStatuses` 与对应内置 JSON Schema 枚举集合完全一致、`DefaultStatuses` 是 `AllowedStatuses` 的子集。
  - 在 `e2e/dependencies_test.go` 增加断言：`internal/layer` 不得直接或间接依赖 `github.com/spf13/cobra`。
- **阶段门禁**：`go test -count=1 -race ./internal/layer ./e2e` 全绿。

### Phase 2：统一单层筛选、目标解析与 `list`/`show` 渲染引擎（`internal/renderer`）

- **改动内容**：
  - 实现 `LayerListFilter`（`Statuses []string`、`All bool`、`Query string`）及校验逻辑：非法 `--status` 返回明确错误（列出该层合法状态枚举）。
  - 实现 `RenderLayerList`（Markdown 与结构化 JSON）：
    - `specs`/`runbooks`/`archive` 展示 `文档 | 状态 | 更新 | 摘要`；
    - `adr` 复用含 `取代关系` 列的 6 列表格（与 `wsctl decisions` 视觉一致）；
    - `plans` 展示 `计划 | 状态 | 创建 | 更新 | 摘要` 并附契约漂移区块（兼容既有 `wsctl plans [--all]`）。
    - JSON 输出固定结构 `{layer, path, title, count, items, drifts?}`。
  - 实现 `ResolveLayerDoc`（按精确路径 → 层内相对路径 → slug → ADR 短编号 `2`/`0002`/`ADR-0002` → Plan 日期/唯一前缀依次匹配；0 命中与多命中歧义均返回可读错误）。
  - 实现 `ComputeReferencedBy`（扫描 `ws.LayerDocs` 的 `BasedOn` 实时反算被引用路径列表，去重排序，零双写）与 `RenderLayerShow`（Markdown 元数据卡片 + 可选正文 / `--meta-only`；结构化 JSON）。
- **阶段门禁**：`go test -count=1 -race ./internal/renderer` 全绿，覆盖 5 层全部正反例。

### Phase 3：上下文预探测、三组动态菜单与统一 Layer 子命令装配（`internal/cli`）

- **改动内容**：
  - 实现 `internal/cli/probe.go`：从 `args` 提取 `--root <dir>` / `--root=<dir>`（支持 `--root` 在子命令前后任意位置，忽略 `--` 之后参数）；无 `--root` 时从 `os.Getwd()` 调用 `config.FindRoot` 并加载 `.ws.yaml`。任意错误静默返回 `nil`（无上下文降级），绝不打断 `--help` / `version` / `init` / `schema`。
  - 重构 `internal/cli/root.go`：
    - 定义三个 Cobra Command Group：`core`（`工作区通用命令`）、`domain`（`当前仓库领域命令`）、`tooling`（`初始化与工具命令`）。
    - 依据预探测结果设置每个领域命令的 `Hidden` 与 `GroupID`：
      - `layers` 仓：仅显示已挂载 Layer 命令（含 `adr` 主显）及已开启叠加模块（如 `issues`），隐藏其余全部领域命令与 `decisions`（`decisions` 保留为隐藏兼容命令指向同一执行逻辑）。
      - 传统 `modules` 知识仓：仅显示已开启模块（`portfolio`/`projects`/`team`/`decisions`/`issues` 与 `weekly-draft`），隐藏 5 个 Layer 命令（`adr` 保留为隐藏兼容别名）。
      - 无上下文模式：隐藏全部领域命令，在根命令 `Long` / 帮助模板附一行寻根与 `wsctl init` 引导提示。
  - 实现 `internal/cli/layers.go`：遍历 5 个标准 Layer，用统一构造器生成 `wsctl <layer>`（无参等价 `list`）、`wsctl <layer> list`、`wsctl <layer> show <target>`，统一挂接 `--status`、`--all`、`--q`、`--meta-only` 与全局 `--format`/`--strict`/`--verbose`。
  - 保持所有隐藏命令在直接调用时触发 `WS-CFG-004`（退出码 `2`）；删除 `internal/cli/plans.go` 中的重复特例代码；更新 `internal/cli/root.go` 中默认 `Version` 与 `Makefile` `VERSION` 为 `0.3.0`。
- **阶段门禁**：`go test -count=1 -race ./...` 全绿，人工检查 4 类目录的 `wsctl --help` 输出干净无噪音。

### Phase 4：L2–L5 黑盒集成、多仓实测与收口冻结

- **改动内容**：
  - 在 `e2e/cli_test.go` 补齐 [CLI 验收标准规范 §3.2 第 7 项](../specs/02-acceptance-spec.md#32-l2cli-二进制黑盒写路径闭环用例) 全部黑盒用例（6 种上下文 `--help` 菜单裁剪 + `--root` 预探测 + 隐藏命令 `WS-CFG-004` 退码 `2` + 5 层 `list`/`show` 与 `referenced_by`/`--format json`/`--meta-only`/非法状态/歧义目标）。
  - 执行全量回归与多仓实测（见第三节），在本计划末尾记录一手验收结果，并将 `plan_status` 变更为 `completed`。

---

## 三 验收方案与硬判据

1. **L1 单元、契约与依赖门禁**：`go test -count=1 -race ./...` 全部通过（0 竞态）；`internal/layer` 零 `cobra` 依赖审计通过；5 层 `CommandSpec` 状态集与内置 Schema 100% 对齐。
2. **L2 真实二进制黑盒验证**：6 种上下文 `--help` 输出逐项断言精确分组与零噪音（5 层代码仓、3 层自举仓、混搭仓、传统知识仓、无 `.ws.yaml` 空目录、损坏 `.ws.yaml` 目录，另含仓外 `--root <repo> --help`）；显式调用隐藏命令均返回退出码 `2`（`WS-CFG-004`）；5 层 `list` / `show` 全部标志与错误边界闭环通过。
3. **L3 多形态真实仓验证**：
   - 存量多方向知识仓执行 `PARITY_REPO=<repo> make parity`，13 组全部 `PASS`（0 回归），且在该仓运行 `wsctl --help` 不出现 `specs`/`runbooks`/`plans`/`archive`。
   - `wsctl` 自身 3 层自举仓运行 `wsctl --help` 仅显现 `specs`/`adr`/`plans`；运行 `wsctl specs show 01-architecture-and-contract --meta-only` 实时反算出全部下游 ADR 与 Plan 引用；运行 `wsctl adr show 3` 与 `wsctl plans --all --format json | jq .` 准确无误；`wsctl check --strict` 0 ERROR / 0 WARN。
   - 参考 5 层代码仓运行 `wsctl --help` 仅显现 `specs`/`adr`/`runbooks`/`plans`/`archive`，彻底清零 `issue`/`team`/`overview`/`milestones`/`engagements`/`weekly-draft`；逐一抽测 5 层 `list` / `show` 与 `--q` 过滤。
4. **L5 性能与跨平台构建**：三仓冷启动仍 `< 100ms`（配置预探测仅读 1 个 `.ws.yaml`，开销 `< 1ms`）；`make build-all` 五平台零 CGo 构建与 `checksums.txt` 校验全绿。

---

## 四 实测验收记录

| 验收层级 | 验证项 | 实测结果 | 结论 |
|---|---|---|---|
| **L1** | `go test -count=1 -race ./...`（含包依赖门禁与 5 层 `CommandSpec` 防漂移单测） | 全部测试包通过（0 竞态），`internal/layer` 零 `cobra` 依赖 | PASS |
| **L2 / L4** | 黑盒集成测试（6 种上下文 `--help` 裁剪、`--root` 预探测、隐藏命令 `WS-CFG-004` 退码 `2`、5 层 `list`/`show` 全标志与错误边界） | 全部端到端黑盒用例通过 | PASS |
| **L3（参考知识工作区）** | `make parity` 13 组全量对拍 + `--root ... --help` 菜单核查 | 13 组全 `PASS`，`--help` 仅展示传统模块命令，无 5 个 Layer 命令 | PASS |
| **L3（本仓 3 层自举）** | `wsctl check --strict`、`wsctl --help`、`specs show ... --meta-only`、`adr show 3`、`plans --all --format json` | 0 ERROR / 0 WARN；`--help` 仅显现 `specs`/`adr`/`plans`；`referenced_by` 实时反算准确 | PASS |
| **L3（参考 5 层代码仓）** | 只读实测 `--help`、`check --strict` 与 5 层 `list`/`--q`/`show` | `--help` 仅显现 `specs`/`adr`/`runbooks`/`plans`/`archive`，0 ERROR / 0 WARN | PASS |
| **L5** | 三仓冷启动耗时（各 10 次）与五平台零 CGo 构建校验 | 知识仓中位 `60.80ms`、3 层自举仓 `14.00ms`、5 层代码仓 `28.25ms`（均 `< 100ms`）；五平台静态编译与 `sha256sum -c` 通过 | PASS |
