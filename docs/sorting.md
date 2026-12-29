# 排序规则

## 约束来源

排序器不凭空发明顺序：它收集下列约束，再在用户已有顺序的基础上做最小调整。约束分三级：

| 强度 | 来源 | 违反后果 |
| --- | --- | --- |
| 硬约束 | 本体固定位置（Harmony 与 Prepatcher 置顶，Core 之后按固定顺序排 DLC）、`forceLoadAfter`/`forceLoadBefore`、依赖关系 | 结果必须满足；无法同时满足时进入冲突报告 |
| 用户规则 | 用户在界面设置的“必须在某模组前/后”或“置顶/置底” | 高于社区软约束、低于硬约束 |
| 软约束 | `loadAfter`/`loadBefore`、社区规则的普通前后关系、`loadTop`/`loadBottom` 的分层路由 | 尽量满足，违反时在诊断中提示 |

只处理 RimWorld 1.7，版本化字段和 `forceLoad*` 的解析见 [data-and-paths.md](data-and-paths.md)；`supportedVersions` 不含 1.7 的模组会在诊断中标记，但仍参与排序。

同一对模组的同一类关系由多个来源定义时，强制规则覆盖非强制规则；同级按来源优先级（默认用户、原生、社区）取高者。被覆盖的来源保留下来用于解释冲突。第一版不做 RimCrow 的“动态规则”。

## 分层与固定顺序

排序前先把启用列表分成四层，每层内部单独排序再按层拼接。分层规则参考 RimSort 文档、RimCrow 的权重模型和社区规则库：

- **第 0 层**：RimSort 的 `KNOWN_TIER_ZERO_MODS` 固定名单，以及递归依赖这些模组的模组。层内顺序由本体硬约束决定：Harmony 与 Prepatcher 最前，`Ludeon.RimWorld` 紧随其后，DLC 按 Royalty → Ideology → Biotech → Anomaly → Odyssey 排列。
- **第 1 层**：`KNOWN_TIER_ONE_MODS` 名单、带 `loadTop` 标记的模组、包名含 `framework`/`.lib`/`library` 的框架模组（RimCrow 的模糊判定）及递归依赖。
- **第 2 层**：其余模组。
- **第 3 层**：带 `loadBottom` 标记的模组及其递归依赖。

`loadTop`/`loadBottom` 不改变层内位置，只把模组路由到对应层级，来源可以是社区规则或用户规则。第 0 层的位置是硬约束；第 1 层和第 3 层的路由是软约束，被其他约束挤出时只在诊断中提示。内置名单在代码中维护。

## 算法

第一版使用带优先级的 Kahn 拓扑排序，目标是尽量少动用户当前的顺序：输入当前启用列表和所有硬约束、用户规则构成的边；每次从入度为 0 的候选集中取用户当前顺序里最靠前的模组输出。约束不冲突时，结果与用户原顺序一致。

排序完成后用软约束检查结果，违反项进入诊断提示，不自动再调整，避免结果过度偏离用户意图。约束少时算法近似线性，上百个模组的规模不需要特别优化。

## 冲突与环

出现环或无法同时满足的硬约束时，不静默丢弃约束，也不删除模组。约束边按来源优先级加权，强制规则（依赖、`forceLoad*`）权重最高，其余依次为用户规则、原生 `loadAfter`/`loadBefore`、社区规则；反复删除环上权重最小的边（权重相同按包名稳定决定）直到无环。

每次破环把完整环路径、涉及模组、肇事规则和来源写入诊断，被放弃的边标为“未满足”，由用户决定保留哪一项；界面提供“查看冲突”入口，而不是弹错误框中止。

依赖缺失、依赖未启用与顺序冲突分开报告：前者是数据问题，后者是顺序问题。

## 诊断项

诊断接口返回一组结构化发现，每条带严重级别、涉及的模组和来源字段：

| 标识 | 含义 |
| --- | --- |
| `missing_dependency` | 启用的模组依赖未安装或未启用的 packageId；`alternativePackageIds` 满足任一即算满足 |
| `duplicate_package_id` | 多个已扫描模组使用同一 packageId（忽略大小写） |
| `unsupported_version` | `supportedVersions` 存在但不含 `1.7`；只声明 1.6 及以上时按软警告处理 |
| `unknown_version` | `supportedVersions` 缺失，兼容性未知 |
| `legacy_package_id` | 模组没有 `packageId`，使用旧式 ID 算法生成 |
| `incompatible` | 两个启用的模组互相声明不兼容 |
| `load_order_violation` | 当前启用顺序违反某个约束，按约束级别区分警告和错误 |
| `unresolvable_order` | 硬约束冲突，列出涉及的约束 |
| `unparseable_mod` | `About.xml` 解析失败，给出路径和原因 |
| `missing_mod` | 启用列表里的 packageId 找不到对应模组目录，常见于取消订阅后残留或换机后未装 |

界面提供两个不混用的动作：“应用推荐顺序”按上述算法生成新顺序；“保存当前顺序”写回用户拖拽后的顺序。写回前的诊断确认见 [safe-writes.md](safe-writes.md)。

## 社区规则与用户规则

社区规则作为软约束的第二来源，格式兼容 RimSort 的 `communityRules.json`（外层 `{timestamp, rules}`，按 packageId 小写索引，可含 `loadAfter`、`loadBefore`、`loadTop`、`loadBottom`、`incompatibleWith`），下载地址是 `https://raw.githubusercontent.com/RimSort/Community-Rules-Database/main/communityRules.json`。第一版不内置规则快照、启动时不联网；用户在设置页手动触发下载并缓存，下载失败保留旧缓存，没有缓存时只用原生规则和用户规则。

所有社区规则都是软约束，每条保留来源标记，诊断里能看到是哪条规则造成的顺序或冲突；提供总开关、按模组禁用和来源优先级设置（默认用户、原生、社区）。是否内置规则快照留待后续版本评估。

第一版支持为单个模组设置 `loadAfter`、`loadBefore`、`loadTop`、`loadBottom` 四类用户规则，保存在 `<应用数据目录>/rules/user.json`，按 packageId 小写索引，结构与社区规则的单条记录一致，直接接受 RimSort 社区规则格式中单个模组的片段。编辑入口在模组详情面板，见 [ui.md](ui.md)。
