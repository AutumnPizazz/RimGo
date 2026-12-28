# 排序规则

## 约束的来源

排序器不凭空发明顺序，它收集下列约束，再在一个已有顺序的基础上做最小调整。约束按强度分三级：

| 强度 | 来源 | 违反后果 |
| --- | --- | --- |
| 硬约束 | 游戏本体固定位置（Harmony 与 Prepatcher 置顶；Core 之后按固定顺序排 DLC）、`forceLoadAfter` / `forceLoadBefore`、依赖关系 | 排序结果必须满足，无法同时满足时进入冲突报告 |
| 用户规则 | 用户在界面里为某模组设置的“必须在某模组前/后”或“置顶/置底” | 优先级高于社区软约束，低于硬约束 |
| 软约束 | `loadAfter` / `loadBefore`、社区规则的普通前后关系、`loadTop` / `loadBottom` 的分层路由 | 尽量满足，违反时在诊断中提示 |

只处理 RimWorld 1.7：`modDependenciesByVersion`、`loadAfterByVersion` 等按版本生效的字段在命中 `<v1.7>` 时非追加式替换基础块，空块等同清空；`forceLoadAfter` / `forceLoadBefore` 始终叠加，不受版本块影响。`supportedVersions` 不含 1.7 的模组在诊断里标记为不支持，但仍然参与排序。

规则来源合并规则借鉴 RimCrow：同一对模组的同一类关系由不同来源同时定义时，强制规则覆盖非强制规则；同为强制或同为非强制时，按来源优先级（用户、原生、社区）取高者，被覆盖的来源保留下来用于解释冲突。第一版不做 RimCrow 的“动态规则”。

## 分层与固定顺序

排序前先把启用列表分成四层，每层内部单独排序再按层拼接，分层规则参考 RimSort 文档、RimCrow 的权重模型和社区规则库的用法：

- **第 0 层**：内置的固定名单，取自 RimSort 的 `KNOWN_TIER_ZERO_MODS`：`zetrith.prepatcher`、`brrainz.harmony`、`brrainz.visualexceptions`、`ludeon.rimworld`、`ludeon.rimworld.royalty`、`ludeon.rimworld.ideology`、`ludeon.rimworld.biotech`、`ludeon.rimworld.anomaly`、`ludeon.rimworld.odyssey`，以及递归依赖这些模组的模组。层内顺序由本体 `Data/` 下各 DLC 的 `forceLoadBefore` 等硬约束决定：Harmony 与 Prepatcher 最前，`Ludeon.RimWorld` 紧随其后，DLC 按 Royalty → Ideology → Biotech → Anomaly → Odyssey 排列。
- **第 1 层**：内置的 `KNOWN_TIER_ONE_MODS`（`adaptive.storage.framework`、`aoba.framework`、`aoba.exosuit.framework`、`ebsg.framework`、`imranfish.xmlextensions`、`thesepeople.ritualattachableoutcomes`、`ohno.asf.ab.local`、`oskarpotocki.vanillafactionsexpanded.core`、`owlchemist.cherrypicker`、`redmattis.betterprerequisites`、`smashphil.vehicleframework`、`unlimitedhugs.hugslib`、`vanillaexpanded.backgrounds`）、带 `loadTop` 标记的模组、包名含 `framework` / `.lib` / `library` 的框架模组（RimCrow 的模糊判定）及其递归依赖。
- **第 2 层**：其余模组。
- **第 3 层**：带 `loadBottom` 标记的模组及其递归依赖。

`loadTop` / `loadBottom` 不直接改变模组在层内的位置，而是把模组路由到对应层级。它们来自社区规则库或用户规则。第 0 层的位置是硬约束；第 1 层和第 3 层按软约束路由，被其他约束挤出时只在诊断中提示。

## 算法

第一版采用带优先级的 Kahn 拓扑排序，设计目标是“尽量少动用户当前的顺序”：

1. 输入是当前启用列表的模组顺序，以及所有硬约束和用户规则构成的边。
2. 每个模组计算入度，入度为 0 的进入候选集。
3. 每次从候选集取“在用户当前顺序里最靠前”的模组输出。这样当约束不冲突时，结果与用户原顺序一致。
4. 输出完所有模组后，用软约束检查结果；违反的软约束进入诊断提示，不自动再调整，避免排序结果过度偏离用户意图。

如果候选集为空但还有剩余模组，说明有环，进入下面的冲突处理。这个算法在约束少时近似线性，上百个模组的规模不需要特别优化。

## 冲突与环

出现环或无法满足的硬约束时，不静默丢弃约束，也不删除模组：

1. 每条约束边按来源优先级赋权：`(10 - 优先级序号) * 1000`，默认来源优先级为用户（0）、原生（1）、社区（2）；强制规则（依赖、`forceLoad*`）再加 `1,000,000`。
2. 反复寻找环，删除环上权重最小的边，权重相同按包名稳定决定，直到图无环。权重越低越先被放弃，顺序大致是社区规则 → 原生 `loadAfter`/`loadBefore` → 用户规则 → 依赖与 `forceLoad*`。
3. 每次破环把完整环路径、涉及的模组、肇事规则和来源写进诊断；被放弃的边在结果里标为“未满足”，用户能看到。
4. 用户决定保留哪一项；界面提供“查看冲突”入口，而不是弹错误框直接中止。

依赖缺失、依赖未启用与顺序冲突分开报告：前者是数据问题，后者是顺序问题。

## 诊断项

诊断接口返回一组结构化发现，每条带严重级别、涉及的模组、来源字段：

- `missing_dependency`：启用的模组依赖某个未安装或未启用的 packageId；给出缺失项；`alternativePackageIds` 列出的替代 ID 满足一项即算满足。
- `duplicate_package_id`：多个已扫描模组使用同一 packageId（忽略大小写）。
- `unsupported_version`：`supportedVersions` 存在但不包含 `1.7`；只声明 1.6 及以上版本时按软警告处理。
- `unknown_version`：`supportedVersions` 缺失，版本是否兼容未知，仅作提示。
- `legacy_package_id`：模组没有 `packageId`，使用了旧式 ID 算法生成的 ID，仅作提示。
- `incompatible`：两个启用的模组互相声明不兼容。
- `load_order_violation`：当前启用的顺序违反某个约束，按约束级别区分警告和错误。
- `unresolvable_order`：硬约束冲突，列出涉及的约束。
- `unparseable_mod`：`About.xml` 解析失败，给出路径和原因。
- `missing_mod`：启用列表里的 packageId 找不到对应模组目录，常见于取消订阅后残留或换机后未装。

## 保存当前顺序还是自动排序

界面提供两个动作，不混用：“应用推荐顺序”按上面的算法生成新顺序；“保存当前顺序”只写回用户拖拽后的顺序。写回 `ModsConfig.xml` 前都会先过一遍诊断，有错误时二次确认。

## 社区规则

社区规则作为软约束的第二来源，格式与 RimSort 的 `communityRules.json` 兼容（外层 `{timestamp, rules}`，`rules` 按 packageId 小写索引，每个模组可含 `loadAfter`、`loadBefore`、`loadTop`、`loadBottom`、`incompatibleWith`），下载地址是 `https://raw.githubusercontent.com/RimSort/Community-Rules-Database/main/communityRules.json`。第一版按只读方式使用：

- 不内置规则快照，启动时不联网。用户可在设置页手动触发一次下载，结果缓存到应用数据目录；下载失败时保留旧缓存，没有缓存时只用原生规则和用户规则。
- 社区规则全部是软约束：与原生规则冲突时按上面的来源合并规则处理；被社区规则标记 `loadTop` / `loadBottom` 的模组进入对应分层。
- 每条社区规则保留来源标记，诊断里能看到是哪条规则造成的顺序或冲突，方便用户判断是否忽略。
- 与 RimCrow 的社区规则实现一样，提供总开关和按模组禁用的能力，同时支持类似 RimCrow 的规则来源优先级设置（默认用户、原生、社区）。

## 用户规则

第一版支持用户为单个模组设置 `loadAfter`、`loadBefore`、`loadTop`、`loadBottom` 四类规则，保存在 `<应用数据目录>/rules/user.json`，按 packageId 小写索引，结构与社区规则的单条记录一致（`{"<packageId>": {"loadAfter": {"<packageId>": {"comment": "..."}}, "loadTop": {"value": true, "comment": "..."}}}`），导入时直接接受 RimSort 社区规则格式中单个模组的片段。编辑入口在模组详情面板，见 `06-ui.md`。

## 后续版本再评估

是否内置一份社区规则快照。第一版不内置，由用户在设置页手动更新。
