# 路线图与决策记录

## 里程碑

- **M1：只读内核（已完成）**：路径自动探测、模组扫描、`About.xml`/`ModsConfig.xml` 解析和诊断；无 UI，可由测试或命令行直接调用。
- **M2：WebUI 最小闭环（已完成）**：只读页面、启用列表读写、保存和备份、首次启动设置；不依赖自动排序。
- **M3：排序与方案（已完成）**：分层与拓扑排序、社区规则下载与缓存、冲突诊断、配置方案对比、备份恢复。
- **M4：跨平台打磨（进行中）**：自动验收覆盖五个目标交叉编译、竞态检测、Windows 路径/进程与替换回滚夹具、真实 Chromium 核心流程和带许可证与文档的分发目录；Windows/macOS 实机项待跑，不把交叉编译或注入测试等同于实机通过。阶段目标与发布验收见 [发布验收与实机清单](08-release-checklist.md)。
- **WebUI 工作台改造（已完成）**：顶部导航、详情与双列表、问题抽屉、排序预览、统一模态与草稿保护，以及方案/备份/设置和密度/分栏适配均已完成；不扩大到下载、分组或排序算法调整。

## 测试策略

测试不依赖真实模组目录。单元和接口测试使用临时目录夹具，覆盖依赖与替代依赖、冲突、环、物理禁用和三平台路径；少量只读检查开发机真实目录与 `ModsConfig.xml` 的测试在环境不存在时自动跳过。浏览器验收使用隔离夹具，见 08。

## 已确定的决策

- **许可证**：MITNC-1.0（MIT + NO CLAUDE License），版权行为项目作者 AutumnPizazz，全文在根目录 `LICENSE`。它是 source-available 许可而不是 OSI 开源许可，GitHub 会显示为 Other；不能与 GPL/AGPL 代码混用。
- **社区规则**：沿用 RimSort `communityRules.json` 的格式和地址，第一版不内置快照、启动不联网，设置页手动下载并缓存，全部按软约束处理，详见 `04-sorting.md`。
- **用户规则**：第一版只支持单模组的 `loadAfter`、`loadBefore`、`loadTop`、`loadBottom`，存 `rules/user.json`，结构同社区规则的单条记录；不做“动态规则”。
- **About.xml.disabled**：扫描时识别为已安装但物理禁用并照常解析元数据；官方模块缺失 `About.xml` 时从 `ExpansionDefs.xml` 兜底读取名称和描述。RimGo 支持本地、工坊与官方模组的物理禁用/解除（改名 `About.xml` ↔ `About.xml.disabled`，操作可逆）；禁用启用草稿中的模组确认后同时从草稿移除，解除不自动启用；不覆盖或删除冲突文件；不做严格禁用模式，见 05、06。
- **缺失与重复模组**：`activeMods` 中找不到模组的 ID 原样保留并报告缺失；重复 packageId 仍报告，副本选择和 `_steam` 后缀规则见 `03-data-and-paths.md`。
- **版本块与旧式 ID**：`*ByVersion` 命中 `<v1.7>` 时整体替换基础块，空块等同清空，`forceLoad*` 始终叠加；缺失 packageId 时生成旧式 ID 并标记，规则见 `03-data-and-paths.md`。
- **新建与保存校验**：缺少 `ModsConfig.xml` 时经用户确认后新建；保存前校验 Core 和已启用的官方 DLC，识别异常时默认取消“仍然保存”确认，见 `05-safe-writes.md`。
- **分层强度**：第 0 层（内置名单及其递归依赖）是硬约束；第 1 层和第 3 层（`loadTop`、框架、`loadBottom`）按软约束路由，被挤出时只提示，第 1 层含 RimCrow 的框架模糊判定，见 `04-sorting.md`。
- **环消解**：按来源优先级加权（社区 < 原生普通 < 用户 < 依赖与 `forceLoad*`），反复删除权重最小的边，平手按包名稳定，并记录完整环路径和肇事规则，见 `04-sorting.md`。
- **supportedVersions 分级**：存在但不含 1.7 报 `unsupported_version`，普通模组缺失报 `unknown_version`，只声明 1.6 及以上按软警告；官方 `LUDEON` 模块缺失时用探测到的游戏版本主次号补全（如 Core 的 `About.xml` 不声明版本），避免误报版本未知。
- **工作台多选与批量操作**：借鉴 RimSort 的扩展选择、批量拖拽与 RimCrow 的修饰键选择、选择序号和置顶置底思路，不复用代码；采用修饰键点选而非勾选框，保留单击查看详情和行内启停。选择按列表隔离，搜索、筛选或范围变化时清空对应选择；批量操作只作用于可见项，普通启停与排序只改草稿，物理禁用/解除作为独立文件操作需要确认，也不引入“移除”第二语义；库批量启用按选择顺序追加末尾、不做智能插入；选择只保存在本次页面会话。交互细节见 06。
- **端口**：默认 `-addr 127.0.0.1:0` 每次由系统分配，已用端口只记录不复用；显式传 `-addr` 才固定端口。
- **方案导入导出**：导出 RimSort 的 JSON 格式（`version`、`activeMods`、`knownExpansions`）；导入同时接受 RimSort JSON 和 RimSort 能读的 XML 列表（`ModsConfigData`、`.rml`、`.rws` 存档的 `modIds`）。参考 RimSort 的 `app/services/mod_list_parser.py` 和 `app/controllers/troubleshooting_controller.py`。
- **非 Steam 安装与 Proton**：有界浅层探测、Heroic 元数据、GOG 注册表和 Linux Proton 前缀候选，规则见 `03-data-and-paths.md`。
- **Windows 验证**：参考 RimCrow，不依赖 Windows 实机跑测试。路径逻辑把平台名、环境变量和注册表读取做成可注入依赖，进程检测把进程列表来源做成可替换的，用临时夹具验证；真实 Windows 上的打包产物和原子写入由用户实测，作为发布前人工检查项。

## 风险

- 游戏运行时会覆盖 `ModsConfig.xml`，写入前后检测进程是唯一防线；检测不到时靠提示和备份兜底。物理禁用依赖模组目录里的 About 文件名，Steam 更新、文件校验或外部操作可能把 `.disabled` 改回；RimGo 不做严格禁用自动恢复，重新扫描后按实际文件显示。
- 模组数量大时 `About.xml` 可能畸形，解析失败不能让整个扫描失败，必须逐个容错。
- 三平台路径差异和大小写文件系统差异主要靠夹具测试覆盖，Windows 实机行为（尤其是原子重命名覆盖）仍需在发布前人工确认。
