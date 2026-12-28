# 路线图与决策记录

## 里程碑

**M1：只读内核**
路径自动探测（Steam 库、游戏目录、本地 `Mods/`、工坊目录、用户数据目录）、模组扫描、`About.xml` / `ModsConfig.xml` 解析、诊断。产出可以命令行或测试直接调用，没有 UI。开发机上本体 `Data/` 有 6 个官方模块，但 `Mods/` 和工坊目录目前为空，需要准备一份测试模组集（可以是从配置里出现的 ID 构造的最小 `About.xml` 夹具）。

**M2：WebUI 最小闭环**
只读页面加启用列表的读写、保存和备份。首次启动设置、模组列表、保存动作。可以不用自动排序。

**M3：排序与方案**
分层与拓扑排序、社区规则下载与缓存、冲突诊断展示、配置方案的保存与对比、备份恢复。

**M4：跨平台打磨**
交叉编译 `GOOS=windows` / `darwin` 产物，Windows 路径探测和进程检测按 RimCrow 的做法用平台注入和夹具测试，打包脚本，Windows 下原子写入的边界情况。

**之后按需评估**
工坊搜索与下载、日志分析、贴图优化、导入导出分享码、多环境隔离。

## 测试数据

开发机 `ModsConfig.xml` 有 177 个已启用模组，但 `RimWorld/Mods/` 和工坊目录都是空的。M1 需要构造一份包含依赖、替代依赖、冲突和环的测试夹具（最小 `About.xml` 目录集），不依赖真实模组目录。

## 已确定的决策

- **许可证**：MITNC-1.0（MIT + NO CLAUDE License），全文在根目录 `LICENSE`，版权行改为项目作者 AutumnPizazz。它是 source-available 许可，不是 OSI 开源许可，GitHub 会显示为 Other；不能与 GPL/AGPL 代码混用。
- **社区规则**：沿用 RimSort `communityRules.json` 格式和地址，第一版不内置快照，设置页手动下载并缓存，全部按软约束处理，详见 `04-sorting.md`。
- **用户规则**：第一版只支持单模组的 `loadAfter`、`loadBefore`、`loadTop`、`loadBottom`，存 `rules/user.json`，结构同社区规则的单条记录；不做“动态规则”。
- **About.xml.disabled**：扫描时识别为已安装但物理禁用，照常解析元数据；第一版不做改名的物理切换，启用和停用只写 `ModsConfig.xml`。官方模块缺失 `About.xml` 时从 `ExpansionDefs.xml` 兜底读取名称和描述。
- **缺失与重复**：`activeMods` 里找不到模组的 ID 原样保留，只报告 `missing_mod`；重复 packageId 只报告 `duplicate_package_id`，排序和保存都不自动取舍。
- **分层强度**：第 0 层（Harmony、Prepatcher、本体、DLC 及其依赖）是硬约束；第 1 层和第 3 层（`loadTop`、框架、`loadBottom`）按软约束路由，违反时只提示。
- **端口**：默认 `-addr 127.0.0.1:0` 每次由系统分配，已用端口只记录不复用；显式传 `-addr` 时才固定端口。
- **配置方案导入导出**：导出用 RimSort 的 JSON 格式（`version`、`activeMods`、`knownExpansions`）；导入同时接受 RimSort JSON 和 RimSort 能读的 XML 列表（`ModsConfigData`、`.rml`、`.rws` 存档的 `modIds`）。文档参考 RimSort 的 `app/services/mod_list_parser.py` 和 `app/controllers/troubleshooting_controller.py`。
- **Windows 验证方式**：参考 RimCrow，不依赖 Windows 实机跑测试。路径逻辑把平台名、环境变量和注册表读取做成可注入的依赖，测试里用 `Windows` 平台名加临时目录里构造的 `libraryfolders.vdf`、`appmanifest_294100.acf` 和假注册表验证；进程检测把进程列表来源做成可替换的，测试里传入假的进程名列表验证匹配逻辑，进程名覆盖 `RimWorld.exe`、`RimWorldWin64.exe`、`RimWorldWin.exe`、`RimWorld.dll`、`RimWorld`、`RimWorldLinux`、`RimWorldLinux.x86_64`、`RimWorldMac`。真实 Windows 上的打包产物和原子写入由用户实测，作为发布前的人工检查项。

## 风险

- 游戏运行时会覆盖 `ModsConfig.xml`，写入前后检测进程是唯一防线；检测不到时只能靠提示和备份兜底。
- 模组数量大时 `About.xml` 解析可能遇到畸形文件，解析失败不能让整个扫描失败，必须逐个容错。
- 三平台路径差异和大小写文件系统差异主要靠夹具测试覆盖，Windows 实机行为（尤其是原子重命名覆盖）仍需要在发布前人工确认。
