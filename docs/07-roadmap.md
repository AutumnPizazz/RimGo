# 路线图与决策记录

## 里程碑

**M1：只读内核（已完成）**
路径自动探测（Steam 库、游戏目录、本地 `Mods/`、工坊目录、用户数据目录）、模组扫描、`About.xml` / `ModsConfig.xml` 解析、诊断。产出可以命令行或测试直接调用，没有 UI。测试使用临时目录构造最小模组集，不依赖开发机的真实订阅内容。

**M2：WebUI 最小闭环（已完成）**
只读页面加启用列表的读写、保存和备份。首次启动设置、模组列表、保存动作。可以不用自动排序。

**M3：排序与方案（已完成）**
分层与拓扑排序、社区规则下载与缓存、冲突诊断展示、配置方案的保存与对比、备份恢复。

**M4：跨平台打磨（进行中）**
Linux 自动验收已覆盖五个目标交叉编译、全量竞态检测、Windows 路径/进程与替换回滚夹具、真实 Chromium 核心流程及带许可证和文档的分发目录验证。Windows/macOS 实机验证与发布前人工检查项待跑，未将交叉编译或平台注入测试等同于实机通过。

本轮小阶段及验收状态见 [M4 阶段目标与发布验收](08-release-checklist.md)。

**WebUI 工作台改造（已完成）**
顶部导航、详情与双列表、问题抽屉、排序预览、统一模态与草稿保护，以及方案/备份/设置和密度/分栏适配已实现。分阶段提交和实际验收范围见 [WebUI 工作台改造与验收](09-webui-refresh.md)，不将本轮界面改造扩大到下载、分组或排序算法调整。

## 当前实现对照

- 领域层：`internal/rimworld`（XML 树、`About.xml`、`ModsConfig.xml`、`LoadFolders.xml`、旧式 packageId、静态诊断、副本选择与 `_steam` 后缀）
- 扫描：`internal/scan`（三平台探测、官方 `ExpansionDefs.xml` 兜底、本地/工坊扫描、按目录 mtime 缓存）
- 排序：`internal/sort`（原生/用户/社区规则合并、四层分层、带优先级 Kahn、加权破环、顺序诊断）
- 存储：`internal/store`（配置、方案、备份、原子写入、进程检测、`ModsConfig.xml` 保存与恢复）
- 服务与界面：`internal/server`（JSON API、Host/Origin/X-Token/Content-Type 防护、`go:embed` 内嵌原生 HTML/CSS/JS 单页）
- 入口：`cmd/rimgo`（`-addr`、`-no-browser`、`-data-dir`、`-version`；仅监听环回地址）

**之后按需评估**
工坊搜索与下载、日志分析、贴图优化、导入导出分享码、多环境隔离、场景模组 `.rsc`、外部元数据库（SteamDB、Use This Instead、No Version Warning）、RimCrow 的联锁组、语言包贴靠、智能插入。

## 测试数据

开发机 `ModsConfig.xml` 有 177 个已启用模组，`RimWorld/Mods/` 为空，工坊目录里有 1 个已订阅模组。测试不依赖真实模组目录：单元与接口测试用临时目录构造包含依赖、替代依赖、冲突、环、`About.xml.disabled`、`LoadFolders.xml` 与三平台路径的夹具；另有少量只读检查开发机真实目录和 `ModsConfig.xml` 的测试，环境不存在时自动跳过。

## 已确定的决策

- **许可证**：MITNC-1.0（MIT + NO CLAUDE License），全文在根目录 `LICENSE`，版权行改为项目作者 AutumnPizazz。它是 source-available 许可，不是 OSI 开源许可，GitHub 会显示为 Other；不能与 GPL/AGPL 代码混用。
- **社区规则**：沿用 RimSort `communityRules.json` 格式和地址，第一版不内置快照，设置页手动下载并缓存，全部按软约束处理，详见 `04-sorting.md`。
- **用户规则**：第一版只支持单模组的 `loadAfter`、`loadBefore`、`loadTop`、`loadBottom`，存 `rules/user.json`，结构同社区规则的单条记录；不做“动态规则”。
- **About.xml.disabled**：扫描时识别为已安装但物理禁用，照常解析元数据；第一版不做改名的物理切换，启用和停用只写 `ModsConfig.xml`。官方模块缺失 `About.xml` 时从 `ExpansionDefs.xml` 兜底读取名称和描述。
- **缺失模组**：`activeMods` 里找不到模组的 ID 原样保留，只报告 `missing_mod`。
- **重复 packageId 与 `_steam` 后缀**：重复仍报告 `duplicate_package_id`，但解析和写回按 ID 是否带 `_steam` 后缀与来源优先级选择副本（裸 ID：LUDEON → LOCAL → STEAM_WORKSHOP；带 `_steam`：工坊优先；同来源多副本按路径稳定排序取第一个），`_steam` 后缀写回保留。
- **版本块**：`*ByVersion` 命中 `<v1.7>` 时非追加式替换基础块，空块等同清空；`forceLoad*` 始终叠加，不受版本块影响。
- **supportedVersions 分级**：存在但不含 1.7 报 `unsupported_version`，缺失报 `unknown_version`，只声明 1.6 及以上按软警告。
- **环消解**：按来源优先级加权（社区 < 原生普通 < 用户 < 依赖与 `forceLoad*`），反复删除权重最小的边，平手按包名稳定，记录完整环路径和肇事规则。
- **内置分层名单**：第 0 层和第 1 层内置 RimSort 的 `KNOWN_TIER_ZERO_MODS` / `KNOWN_TIER_ONE_MODS`，第 1 层另加 RimCrow 的 `framework` / `.lib` / `library` 模糊判定，仍按软约束路由。
- **旧式 packageId**：缺失时按 RimWorld / RimSort 的旧式 ID 算法生成并标记，生成失败才记无法解析。
- **缺少 `ModsConfig.xml`**：用户明确确认后新建，`version` 取 `Version.txt`，`knownExpansions` 取探测到的官方 DLC。
- **保存前官方内容校验**：Core 和已启用的官方 DLC 必须在配置的 `Data/` 下识别，否则弹出“仍然保存”确认，默认取消。
- **非 Steam 安装与 Proton 前缀**：有界浅层探测（最多 2 层、每目录 500 项、跳过符号链接和隐藏目录）、Heroic 元数据、GOG 注册表；Linux 用户数据目录候选包含 `compatdata/294100/pfx/.../Config`。
- **分层强度**：第 0 层（内置名单及递归依赖）是硬约束；第 1 层和第 3 层（`loadTop`、框架、`loadBottom`）按软约束路由，违反时只提示。
- **端口**：默认 `-addr 127.0.0.1:0` 每次由系统分配，已用端口只记录不复用；显式传 `-addr` 时才固定端口。
- **配置方案导入导出**：导出用 RimSort 的 JSON 格式（`version`、`activeMods`、`knownExpansions`）；导入同时接受 RimSort JSON 和 RimSort 能读的 XML 列表（`ModsConfigData`、`.rml`、`.rws` 存档的 `modIds`）。文档参考 RimSort 的 `app/services/mod_list_parser.py` 和 `app/controllers/troubleshooting_controller.py`。
- **Windows 验证方式**：参考 RimCrow，不依赖 Windows 实机跑测试。路径逻辑把平台名、环境变量和注册表读取做成可注入的依赖，测试里用 `Windows` 平台名加临时目录里构造的 `libraryfolders.vdf`、`appmanifest_294100.acf` 和假注册表验证；进程检测把进程列表来源做成可替换的，测试里传入假的进程名列表验证匹配逻辑，进程名覆盖 `RimWorld.exe`、`RimWorldWin64.exe`、`RimWorldWin.exe`、`RimWorld.dll`、`RimWorld`、`RimWorldLinux`、`RimWorldLinux.x86_64`、`RimWorldMac`。真实 Windows 上的打包产物和原子写入由用户实测，作为发布前的人工检查项。

## 风险

- 游戏运行时会覆盖 `ModsConfig.xml`，写入前后检测进程是唯一防线；检测不到时只能靠提示和备份兜底。
- 模组数量大时 `About.xml` 解析可能遇到畸形文件，解析失败不能让整个扫描失败，必须逐个容错。
- 三平台路径差异和大小写文件系统差异主要靠夹具测试覆盖，Windows 实机行为（尤其是原子重命名覆盖）仍需要在发布前人工确认。
