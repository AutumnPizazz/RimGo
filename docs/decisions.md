# 已确定的决策

本文件记录已经确定、并影响实现或发布的事项；尚未决定的内容见 [roadmap.md](roadmap.md)。

## 许可与规则来源

- **许可证**：MITNC-1.0（MIT + NO CLAUDE License），版权行为项目作者 AutumnPizazz，全文在根目录 `LICENSE`。它是 source-available 许可而不是 OSI 开源许可，GitHub 会显示为 Other；不能与 GPL/AGPL 代码混用。
- **社区规则**：沿用 RimSort `communityRules.json` 的格式和地址，第一版不内置快照、启动不联网，设置页手动下载并缓存，全部按软约束处理，详见 [sorting.md](sorting.md)。
- **用户规则**：第一版只支持单模组的 `loadAfter`、`loadBefore`、`loadTop`、`loadBottom`，存 `rules/user.json`，结构同社区规则的单条记录；不做“动态规则”。
- **方案导入导出**：导出 RimSort 的 JSON 格式（`version`、`activeMods`、`knownExpansions`）；导入同时接受 RimSort JSON 和 RimSort 能读的 XML 列表（`ModsConfigData`、`.rml`、`.rws` 存档的 `modIds`）。参考 RimSort 的 `app/services/mod_list_parser.py` 和 `app/controllers/troubleshooting_controller.py`。

## 扫描、路径与解析

- **About.xml.disabled**：扫描时识别为已安装但物理禁用并照常解析元数据；官方模块缺失 `About.xml` 时从 `ExpansionDefs.xml` 兜底读取名称和描述。RimGo 支持本地、工坊与官方模组的物理禁用/解除（改名 `About.xml` ↔ `About.xml.disabled`，操作可逆）；禁用启用草稿中的模组确认后同时从草稿移除，解除不自动启用；不覆盖或删除冲突文件；不做严格禁用模式，见 [safe-writes.md](safe-writes.md)、[ui.md](ui.md)。
- **缺失与重复模组**：`activeMods` 中找不到模组的 ID 原样保留并报告缺失；重复 packageId 仍报告，副本选择和 `_steam` 后缀规则见 [data-and-paths.md](data-and-paths.md)。
- **版本块与旧式 ID**：`*ByVersion` 命中 `<v1.7>` 时整体替换基础块，空块等同清空，`forceLoad*` 始终叠加；缺失 packageId 时生成旧式 ID 并标记，规则见 [data-and-paths.md](data-and-paths.md)。
- **supportedVersions 分级**：存在但不含 1.7 报 `unsupported_version`，普通模组缺失报 `unknown_version`，只声明 1.6 及以上按软警告；官方 `LUDEON` 模块缺失时用探测到的游戏版本主次号补全（如 Core 的 `About.xml` 不声明版本），避免误报版本未知。解析规则见 [data-and-paths.md](data-and-paths.md)，诊断项见 [sorting.md](sorting.md)。
- **路径手动覆盖与回退**：手动标记按字段独立保存，只覆盖修改过的路径；设置页每条路径只展示一次并可直接编辑，手动项可回退自动探测，回退后恢复探测默认值并清除手动标记，未修改字段随重新探测更新，规则见 [data-and-paths.md](data-and-paths.md)。
- **非 Steam 安装与 Proton**：有界浅层探测、Heroic 元数据、GOG 注册表和 Linux Proton 前缀候选，规则见 [data-and-paths.md](data-and-paths.md)。

## 排序与诊断

- **分层强度**：第 0 层（内置名单及其递归依赖）是硬约束；第 1 层和第 3 层（`loadTop`、框架、`loadBottom`）按软约束路由，被挤出时只提示，第 1 层含 RimCrow 的框架模糊判定，见 [sorting.md](sorting.md)。
- **环消解**：按来源优先级加权（社区 < 原生普通 < 用户 < 依赖与 `forceLoad*`），反复删除权重最小的边，平手按包名稳定，并记录完整环路径和肇事规则，见 [sorting.md](sorting.md)。

## 写入与物理禁用

- **新建与保存校验**：缺少 `ModsConfig.xml` 时经用户确认后新建；保存前校验 Core 和已启用的官方 DLC，识别异常时默认取消“仍然保存”确认，见 [safe-writes.md](safe-writes.md)。

## 界面与交互

- **工作台多选与批量操作**：借鉴 RimSort 的扩展选择、批量拖拽与 RimCrow 的修饰键选择、选择序号和置顶置底思路，不复用代码；采用修饰键点选而非勾选框，保留单击查看详情和行内启停。选择按列表隔离，搜索、筛选或范围变化时清空对应选择；批量操作只作用于可见项，普通启停与排序只改草稿，物理禁用/解除作为独立文件操作需要确认，也不引入“移除”第二语义；库批量启用按选择顺序追加末尾、不做智能插入；选择只保存在本次页面会话。交互细节见 [ui.md](ui.md)。

## 进程与平台验证

- **端口**：默认 `-addr 127.0.0.1:0` 每次由系统分配，已用端口只记录不复用；显式传 `-addr` 才固定端口。
- **Windows 验证**：参考 RimCrow，不依赖 Windows 实机跑测试。路径逻辑把平台名、环境变量和注册表读取做成可注入依赖，进程检测把进程列表来源做成可替换的，用临时夹具验证；真实 Windows 上的打包产物和原子写入由用户实测，作为发布前人工检查项。
